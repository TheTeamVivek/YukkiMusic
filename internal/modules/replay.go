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
	"fmt"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/replay"] = `<aside>Restart the current track from <code>0:00</code> while keeping your active speed setting.</aside>
<table bordered striped compact>
<tr><td><code>/replay</code></td><td>Restart current track</td></tr>
<tr><td><code>/creplay</code></td><td>Restart in linked channel</td></tr>
</table>`
}

func replayHandler(c *td.Client, m *td.Message) error {
	return handleReplay(c, m, false)
}

func creplayHandler(c *td.Client, m *td.Message) error {
	return handleReplay(c, m, true)
}

func handleReplay(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if !filterAuthUsers(c, m) {
		return nil
	}

	chatID := m.ChatID()

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}

	if !r.Active() {
		_, err := m.ReplyText(c, F(chatID, "room_no_active"), nil)
		return err
	}
	t := r.Track()

	if err := r.Replay(); err != nil {
		if _, rerr := m.ReplyText(c, F(chatID, "replay_failed", locales.Arg{
			"error": err,
		}), nil); rerr != nil {
			return rerr
		}
	} else {
		trackTitle := utils.EscapeHTML(utils.ShortTitle(t.Title, 25))
		totalDuration := utils.FormatDuration(t.Duration)
		if _, rerr := m.ReplyText(c, F(chatID, "replay_success", locales.Arg{
			"title":    trackTitle,
			"duration": totalDuration,
			"speed":    fmt.Sprintf("%.2f", r.Speed()),
		}), nil); rerr != nil {
			return rerr
		}
	}

	return nil
}
