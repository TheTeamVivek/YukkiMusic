/*
 * ● YukkiMusic
 * ○ A high-performance engine for streaming music in Telegram voicechats.
 *
 * Copyright (C) 2026 TheTeamVivek
 *
 * This program is free software: you can redistribute it and/or modify it under the
 * terms of the GNU General Public License as published by the Free Software Foundation,
 * either version 3 of the License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful, but WITHOUT ANY
 * WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
 * PARTICULAR PURPOSE. See the GNU General Public License for more details.
 *
 * Repository: https://github.com/TheTeamVivek/YukkiMusic
 */

package modules

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"uuid"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
)

func init() {
	helpTexts["/sh"] = `<aside>Execute shell commands directly on the host server.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/sh &lt;command&gt;</code></td><td>Run a shell command and return stdout/stderr</td></tr>
</table>
<footer>Owner only. Use with caution.</footer>`
	helpTexts["/bash"] = helpTexts["/sh"]
	helpTexts["/shell"] = helpTexts["/sh"]

	helpTexts["/json"] = `<aside>Inspect the raw TDLib JSON representation of a message, sender, chat, or media object.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/json</code></td><td>Current or replied message JSON</td></tr>
<tr><td><code>/json -s</code></td><td>Sender user JSON</td></tr>
<tr><td><code>/json -c</code></td><td>Current chat JSON</td></tr>
<tr><td><code>/json -m</code></td><td>Message content/media JSON</td></tr>
<tr><td><code>/json -f</code></td><td>Send full JSON as a file</td></tr>
</table>
<footer>Sudo users only.</footer>`

	helpTexts["/logs"] = `<aside>Download the bot's current log file for debugging.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/logs</code></td><td>Send the current bot log file</td></tr>
</table>
<footer>Sudo users only.</footer>`
}

func logsHandler(c *td.Client, m *td.Message) error {
	if !checkSudo(c, m) {
		return nil
	}
	chatID := m.ChatID()
	logFile := "logs.txt"

	info, err := os.Stat(logFile)
	if err != nil || info.Size() == 0 {
		_, err := m.ReplyText(c, F(chatID, "logs_empty"), nil)
		return err
	}

	_, err = m.ReplyDocument(c, &td.InputFileLocal{Path: logFile}, nil)
	if err != nil {
		if _, rerr := m.ReplyText(c, err.Error(), nil); rerr != nil {
			return rerr
		}
	}

	return nil
}

func shellHandler(c *td.Client, m *td.Message) error {
	if m.SenderID() != config.OwnerID {
		return nil
	}
	cmd := m.Args()
	var cmdArgs []string
	if cmd == "" {
		_, err := m.ReplyText(c, "No command provided", nil)
		return err
	}

	if runtime.GOOS == "windows" {
		cmd = "cmd"
		cmdArgs = append([]string{"/C"}, strings.Split(m.Args(), " ")...)
	} else {
		parts := strings.Split(cmd, " ")
		cmd = parts[0]
		cmdArgs = parts[1:]
	}
	cmx := exec.Command(cmd, cmdArgs...)
	var out bytes.Buffer
	cmx.Stdout = &out
	var errx bytes.Buffer
	cmx.Stderr = &errx
	err := cmx.Run()

	html := &td.SendMessageOpts{ParseMode: "HTML"}

	if errx.String() == "" && out.String() == "" {
		if err != nil {
			_, err := m.ReplyText(c, "<code>Error:</code> <b>"+err.Error()+"</b>", html)
			return err
		}
		_, err := m.ReplyText(c, "<code>No Output</code>", html)
		return err
	}

	if out.String() != "" {
		if _, rerr := m.ReplyText(
			c,
			`<pre lang="bash">`+strings.TrimSpace(out.String())+`</pre>`,
			html,
		); rerr != nil {
			return rerr
		}
	} else {
		if _, rerr := m.ReplyText(c, `<pre lang="bash">`+strings.TrimSpace(errx.String())+`</pre>`, html); rerr != nil {
			return rerr
		}
	}
	return nil
}

func jsonHandle(c *td.Client, m *td.Message) error {
	if !checkSudo(c, m) {
		return nil
	}

	var jsonString []byte
	html := &td.SendMessageOpts{ParseMode: "HTML"}
	if m.ReplyToMessageID() == 0 {
		switch {
		case strings.Contains(m.Args(), "-s"):
			if u, err := c.GetUser(m.SenderID()); err == nil && u != nil {
				jsonString, _ = json.MarshalIndent(u, "", "  ")
			}
		case strings.Contains(m.Args(), "-m"):
			jsonString, _ = json.MarshalIndent(m.Content, "", "  ")
		case strings.Contains(m.Args(), "-c"):
			if ch, err := c.GetChat(m.ChatID()); err == nil && ch != nil {
				jsonString, _ = json.MarshalIndent(ch, "", "  ")
			}
		default:
			jsonString, _ = json.MarshalIndent(m, "", "  ")
		}
	} else {
		r, err := m.GetRepliedMessage(c)
		if err != nil || r == nil {
			_, err := m.ReplyText(c, "<code>Error:</code> <b>could not fetch replied message</b>", html)
			return err
		}
		switch {
		case strings.Contains(m.Args(), "-s"):
			if u, err := c.GetUser(r.SenderID()); err == nil && u != nil {
				jsonString, _ = json.MarshalIndent(u, "", "  ")
			}
		case strings.Contains(m.Args(), "-m"):
			jsonString, _ = json.MarshalIndent(r.Content, "", "  ")
		case strings.Contains(m.Args(), "-c"):
			if ch, err := c.GetChat(r.ChatID()); err == nil && ch != nil {
				jsonString, _ = json.MarshalIndent(ch, "", "  ")
			}
		case strings.Contains(m.Args(), "-f"):
			jsonString, _ = json.MarshalIndent(r.Content, "", "  ")
		default:
			jsonString, _ = json.MarshalIndent(r, "", "  ")
		}
	}

	// find all "Data": "<base64>" and decode and replace with actual data
	dataFieldRegex := regexp.MustCompile(`"Data": "([a-zA-Z0-9+/]+={0,2})"`)
	dataFields := dataFieldRegex.FindAllStringSubmatch(string(jsonString), -1)
	for _, v := range dataFields {
		decoded, err := base64.StdEncoding.DecodeString(v[1])
		if err != nil {
			_, err := m.ReplyText(c, "Error: "+err.Error(), html)
			return err
		}
		jsonString = []byte(
			strings.ReplaceAll(
				string(jsonString),
				v[0],
				`"Data": "`+string(decoded)+`"`,
			),
		)
	}

	if len(jsonString) > 4095 {
		tmpName := "message-" + uuid.New().String() + ".json"
		tmpFile, err := os.Create(tmpName)
		if err != nil {
			_, err := m.ReplyText(c, "Error: "+err.Error(), html)
			return err
		}
		defer func() {
			_ = tmpFile.Close()
			_ = os.Remove(tmpName)
		}()

		if _, err = tmpFile.Write(jsonString); err != nil {
			_, err := m.ReplyText(c, "Error: "+err.Error(), html)
			return err
		}

		_, err = m.ReplyDocument(
			c,
			&td.InputFileLocal{Path: tmpName},
			&td.SendDocumentOpts{Caption: "Message JSON"},
		)
		if err != nil {
			if _, rerr := m.ReplyText(c, "Error: "+err.Error(), html); rerr != nil {
				return rerr
			}
		}
	} else {
		if _, rerr := m.ReplyText(c, "<pre lang='json'>"+string(jsonString)+"</pre>", html); rerr != nil {
			return rerr
		}
	}

	return nil
}
