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
	"cmp"
	"fmt"
	"html"
	"regexp"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	"yukkimusic/internal/locales"
)

var helpTexts = map[string]string{}

func init() {
	helpTexts["/help"] = fmt.Sprintf(`<aside>Browse all bot commands by category or inspect any command in detail.</aside>
<table bordered striped compact>
<tr><td><code>/help</code></td><td>Open the interactive help menu</td></tr>
<tr><td><code>/help &lt;command&gt;</code></td><td>View detailed guide &amp; tips for a command</td></tr>
</table>
<footer>Need help? Visit our <a href="%s">Support Chat</a>.</footer>`, html.EscapeString(config.SupportChat))
}

func helpHandler(c *td.Client, m *td.Message) error {
	if isChannel(c, m) {
		return nil
	}

	args := strings.Fields(m.Text())
	if len(args) > 1 {
		cmd := strings.TrimLeft(args[1], "/")
		if cmd != "pm_help" {
			clean := strings.ToLower(cmd)
			if !m.IsPrivate() {
				_, err := m.ReplyRichMessageHTML(c, F(m.ChatID(), "help_private_only"), &td.SendRichTextOpts{
					SendMessageOpts: td.SendMessageOpts{
						ReplyMarkup: core.GetGroupHelpKeyboard(m.ChatID(), "help_"+clean),
					},
				})
				return err
			}
			return showHelpFor(c, m, "/"+clean)
		}
	}

	if !m.IsPrivate() {
		_, err := m.ReplyRichMessageHTML(c, F(m.ChatID(), "help_private_only"), &td.SendRichTextOpts{
			SendMessageOpts: td.SendMessageOpts{
				ReplyMarkup: core.GetGroupHelpKeyboard(m.ChatID()),
			},
		})
		return err
	}

	_, err := m.ReplyRichMessage(c, helpRich(m.ChatID(), "help_main"), &td.SendMessageOpts{
		ReplyMarkup: core.GetHelpKeyboard(m.ChatID()),
	})
	return err
}

var helpTableCmdRe = regexp.MustCompile(`<tr><td><code>/([a-zA-Z0-9_]+)</code></td>`)

func linkifyHelpCommands(section, text string) string {
	return helpTableCmdRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := helpTableCmdRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		cmdName := sub[1]
		if helpTexts["/"+cmdName] == "" && helpTexts[cmdName] == "" {
			return match
		}
		return fmt.Sprintf(`<tr><td><tg-button type="callback_data" data="help:cmd:%s:%s">/%s</tg-button></td>`, section, cmdName, cmdName)
	})
}

// helpRich builds a rich help message for the given locale key. On the main
// help menu it links the support chat.
func helpRich(chatID int64, key string) *td.InputRichMessage {
	var args locales.Arg
	if key == "help_main" {
		support := cmp.Or(config.SupportChat, config.SupportChannel, "https://t.me/TheTeamVk")
		args = locales.Arg{"support": html.EscapeString(support)}
	}

	text := F(chatID, key, args)
	if section, ok := strings.CutPrefix(key, "help_"); ok && section != "main" {
		text = linkifyHelpCommands(section, text)
	}

	return &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{Text: text},
	}
}

func editHelpMessage(c *td.Client, cb *td.UpdateNewCallbackQuery, suffix string) error {
	cb.Answer(c, "", nil)

	msg, err := cb.GetMessage(c)
	if err != nil {
		return err
	}

	btn := core.GetBackKeyboard(cb.ChatId)
	if suffix == "main" {
		btn = core.GetHelpKeyboard(cb.ChatId)
	}

	rich := &td.InputMessageRichMessage{Message: helpRich(cb.ChatId, "help_"+suffix)}
	_, err = c.EditContent(cb.ChatId, msg.Id, rich, &td.EditMessageMediaOpts{ReplyMarkup: btn})
	return err
}

func helpCB(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	return editHelpMessage(c, cb, "main")
}

func isHelpSection(s string) bool {
	switch s {
	case "admin", "public", "autoplay", "playlist", "owner", "sudo", "main":
		return true
	default:
		return false
	}
}

func helpCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	suffix, ok := strings.CutPrefix(cb.DataString(), "help:")
	if !ok {
		cb.Answer(c, "", nil)
		return nil
	}
	if isHelpSection(suffix) {
		return editHelpMessage(c, cb, suffix)
	}
	if cmdRest, ok := strings.CutPrefix(suffix, "cmd:"); ok {
		section, cmdName, found := strings.Cut(cmdRest, ":")
		if !found || !isHelpSection(section) || cmdName == "" {
			cb.Answer(c, "", nil)
			return nil
		}
		cb.Answer(c, "", nil)
		msg, err := cb.GetMessage(c)
		if err != nil {
			return err
		}
		text, _ := buildHelpCmdText(c, "/"+cmdName)
		rich := &td.InputMessageRichMessage{
			Message: &td.InputRichMessage{
				Source: &td.RichMessageSourceHtml{Text: text},
			},
		}
		_, err = c.EditContent(cb.ChatId, msg.Id, rich, &td.EditMessageMediaOpts{
			ReplyMarkup: core.GetBackKeyboard(cb.ChatId, "help:"+section),
		})
		return err
	}
	cb.Answer(c, "", nil)
	return nil
}

func buildHelpCmdText(c *td.Client, cmd string) (string, bool) {
	clean := strings.TrimLeft(strings.TrimSpace(cmd), "/")
	display := "/" + clean
	helpText := helpTexts[display]
	if helpText == "" {
		helpText = helpTexts[clean]
	}

	escaped := html.EscapeString(display)
	if helpText == "" {
		return "<h3>⚠️ Command Not Found</h3>\n<aside>No help found for <code>" + escaped + "</code>. Tap Back to browse all commands.</aside>", false
	}

	botTag := "@bot"
	if me := c.Me(); me != nil && me.Usernames != nil && len(me.Usernames.ActiveUsernames) > 0 {
		botTag = "@" + html.EscapeString(me.Usernames.ActiveUsernames[0])
	}
	helpText = strings.ReplaceAll(helpText, "{bot}", botTag)
	return "<h3>📘 <code>" + escaped + "</code></h3>\n" + helpText, true
}

func showHelpFor(c *td.Client, m *td.Message, cmd string) error {
	text, _ := buildHelpCmdText(c, cmd)
	_, err := m.ReplyRichMessageHTML(c, text, &td.SendRichTextOpts{
		SendMessageOpts: td.SendMessageOpts{
			ReplyMarkup: core.GetBackKeyboard(m.ChatID()),
		},
	})
	return err
}
