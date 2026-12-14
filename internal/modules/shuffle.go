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
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/locales"
)

func init() {
	helpTexts["/shuffle"] = `<aside>Toggle queue shuffle mode to randomize upcoming tracks.</aside>
<table bordered striped compact>
<tr><td><code>/shuffle</code></td><td>Show current shuffle state</td></tr>
<tr><td><code>/shuffle on</code> / <code>off</code></td><td>Enable or disable shuffle</td></tr>
<tr><td><code>/cshuffle</code></td><td>Linked channel variant</td></tr>
</table>`
}

func shuffleHandler(c *td.Client, m *td.Message) error {
	return handleShuffle(c, m, false)
}

func cshuffleHandler(c *td.Client, m *td.Message) error {
	return handleShuffle(c, m, true)
}

func handleShuffle(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if !filterAuthUsers(c, m) {
		return nil
	}

	arg := strings.ToLower(m.Args())

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}
	chatID := m.ChatID()

	if !r.Active() {
		_, err := m.ReplyText(c, F(chatID, "room_no_active"), nil)
		return err
	}

	if arg == "" {
		state := F(chatID, "disabled")
		cmd := getCommand(m) + " on"
		if r.Shuffle() {
			state = F(chatID, "enabled")
			cmd = getCommand(m) + " off"
		}
		_, err := m.ReplyText(c, F(chatID, "shuffle_current_state", locales.Arg{
			"state": state,
			"cmd":   cmd,
		}), nil)
		return err
	}

	var newState bool
	switch arg {
	case "on", "enable", "true", "1":
		newState = true
	case "off", "disable", "false", "0":
		newState = false
	}

	r.SetShuffle(newState)

	state := F(chatID, "disabled")
	if newState {
		state = F(chatID, "enabled")
	}

	sender, _ := m.GetUser(c)
	mention := mention(sender, m.SenderID())
	_, rerr := m.ReplyText(c, F(chatID, "shuffle_updated", locales.Arg{
		"state": state,
		"user":  mention,
	}), nil)
	return rerr
}
