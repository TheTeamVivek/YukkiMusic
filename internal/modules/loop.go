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
	"strconv"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/locales"
)

func init() {
	helpTexts["/loop"] = `<aside>Repeat the currently playing track 1 to 10 times, or check the remaining loop count.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/loop</code></td><td>Show current loop count</td></tr>
<tr><td><code>/loop 0</code></td><td>Disable looping</td></tr>
<tr><td><code>/loop &lt;1-10&gt;</code></td><td>Repeat the current track N times</td></tr>
<tr><td><code>/cloop &lt;0-10&gt;</code></td><td>Set loop count for linked channel VC</td></tr>
</table>
<h4>⚙️ Behavior</h4>
<ul>
<li>Loop counter decrements after each completed playback</li>
<li>Force-skipping with <code>/skip</code> resets the loop automatically</li>
</ul>`
	helpTexts["/cloop"] = helpTexts["/loop"]
}

func loopHandler(c *td.Client, m *td.Message) error {
	return handleLoop(c, m, false)
}

func cloopHandler(c *td.Client, m *td.Message) error {
	return handleLoop(c, m, true)
}

func handleLoop(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if !filterAuthUsers(c, m) {
		return nil
	}

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}
	chatID := m.ChatID()
	args := strings.Fields(m.Text())
	currentLoop := r.Loop()

	if !r.Active() {
		_, err := m.ReplyText(c, F(chatID, "room_no_active"), nil)
		return err
	}

	if len(args) < 2 {
		countLine := ""
		if currentLoop > 0 {
			countLine = "\n" + F(chatID, "loop_current", locales.Arg{
				"count": currentLoop,
			})
		}

		msg := F(chatID, "loop_usage", locales.Arg{
			"cmd":        getCommand(m),
			"count_line": countLine,
		})
		_, err := m.ReplyText(c, msg, nil)
		return err
	}

	newLoop, err := strconv.Atoi(args[1])
	if err != nil || newLoop < 0 || newLoop > 10 {
		_, err := m.ReplyText(c, F(chatID, "loop_invalid"), nil)
		return err
	}

	if newLoop == currentLoop {
		_, err := m.ReplyText(c, F(chatID, "loop_already_set", locales.Arg{
			"count": currentLoop,
		}), nil)
		return err
	}

	r.SetLoop(newLoop)

	sender, _ := m.GetUser(c)
	mention := mention(sender, m.SenderID())
	var msg string
	if newLoop == 0 {
		msg = F(chatID, "loop_disabled", locales.Arg{
			"user": mention,
		})
	} else {
		msg = F(chatID, "loop_set", locales.Arg{
			"count": newLoop,
			"user":  mention,
		})
	}
	_, rerr := m.ReplyText(c, msg, nil)
	return rerr
}
