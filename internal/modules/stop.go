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
	"time"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/core"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

const stopConfirmSuggestionCooldown = 4 * time.Second

func init() {
	helpTexts["/end"] = `<aside>Stop playback, clear the queue, and leave the voice chat.</aside>
<table bordered striped compact>
<tr><td><code>/stop</code> / <code>/end</code></td><td>Stop and leave VC</td></tr>
<tr><td><code>/cstop</code> / <code>/cend</code></td><td>Linked channel variant</td></tr>
</table>
<footer>Use <code>/pause</code> if you only want to pause temporarily.</footer>`
	helpTexts["/stop"] = helpTexts["/end"]
}

func stopHandler(c *td.Client, m *td.Message) error {
	if m.Args() != "" {
		return nil
	}
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	return handleStop(c, m, false)
}

func cstopHandler(c *td.Client, m *td.Message) error {
	if m.Args() != "" {
		return nil
	}
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	return handleStop(c, m, true)
}

func handleStop(c *td.Client, m *td.Message, cplay bool) error {
	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}
	snap := r.Snapshot()
	if !snap.Active() {
		_, err := m.ReplyText(c, F(m.ChatID(), "room_no_active"), nil)
		return err
	}

	isPaused := snap.Playback == core.PlaybackPaused
	isMuted := snap.Playback == core.PlaybackMuted

	if isPaused || isMuted {
		stopSuggestFloodKey := fmt.Sprintf(
			"stop_suggest:%d",
			r.ChatID,
		)
		if utils.GetFlood(stopSuggestFloodKey) <= 0 {
			utils.SetFlood(stopSuggestFloodKey, stopConfirmSuggestionCooldown)
			msgKey := "stop_confirm_paused"
			if isMuted {
				msgKey = "stop_confirm_muted"
			}
			_, err := m.ReplyText(c, F(m.ChatID(), msgKey), &td.SendMessageOpts{
				ReplyMarkup: core.GetStopConfirmMarkup(m.ChatID(), r, isPaused),
			})
			return err
		}
	}

	core.Rooms.Delete(r.ChatID)
	sender, _ := m.GetUser(c)
	_, rerr := m.ReplyText(
		c,
		F(
			m.ChatID(),
			"stopped",
			locales.Arg{"user": mention(sender, m.SenderID())},
		),
		nil,
	)
	return rerr
}
