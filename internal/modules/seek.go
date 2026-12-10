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
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/seek"] = `<aside>Seek forward in the currently playing track.</aside>
<table bordered striped compact>
<tr><td><code>/seek &lt;seconds&gt;</code></td><td>Skip forward (e.g. <code>/seek 30</code>)</td></tr>
<tr><td><code>/cseek &lt;seconds&gt;</code></td><td>Linked channel variant</td></tr>
</table>
<footer>Leaves a 10-second buffer before the end of the track.</footer>`

	helpTexts["/seekback"] = `<aside>Seek backward in the currently playing track.</aside>
<table bordered striped compact>
<tr><td><code>/seekback &lt;seconds&gt;</code></td><td>Rewind (e.g. <code>/seekback 15</code>)</td></tr>
<tr><td><code>/cseekback &lt;seconds&gt;</code></td><td>Linked channel variant</td></tr>
</table>`

	helpTexts["/jump"] = `<aside>Jump directly to an exact timestamp (in seconds) in the current track.</aside>
<table bordered striped compact>
<tr><td><code>/jump &lt;seconds&gt;</code></td><td>Jump to position (e.g. <code>/jump 90</code> for 1:30)</td></tr>
<tr><td><code>/jump 0</code></td><td>Restart from beginning</td></tr>
<tr><td><code>/cjump &lt;seconds&gt;</code></td><td>Linked channel variant</td></tr>
</table>`
}

func seekHandler(c *td.Client, m *td.Message) error {
	return handleSeek(c, m, false, false)
}

func cseekHandler(c *td.Client, m *td.Message) error {
	return handleSeek(c, m, true, false)
}

func seekbackHandler(c *td.Client, m *td.Message) error {
	return handleSeek(c, m, false, true)
}

func cseekbackHandler(c *td.Client, m *td.Message) error {
	return handleSeek(c, m, true, true)
}

func jumpHandler(c *td.Client, m *td.Message) error {
	return handleJump(c, m, false)
}

func cjumpHandler(c *td.Client, m *td.Message) error {
	return handleJump(c, m, true)
}

func handleSeek(c *td.Client, m *td.Message, cplay, isBack bool) error {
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
	t := r.Track()
	if !r.Active() || t == nil {
		_, err := m.ReplyText(c, F(chatID, "seek_no_active"), nil)
		return err
	}

	args := strings.Fields(m.Text())
	if len(args) < 2 {
		_, err := m.ReplyText(c, F(chatID, "seek_usage", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	seconds, err := strconv.Atoi(args[1])
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "seek_invalid_seconds", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	var direction, emoji string
	var seekErr error

	if isBack {
		if (r.Position() - seconds) <= 10 {
			_, err := m.ReplyText(c, F(chatID, "seek_too_close_start", locales.Arg{
				"seconds": seconds,
			}), nil)
			return err
		}
		seekErr = r.Seek(-seconds)
		direction = "backward"
		emoji = "⏪"
	} else {
		if (t.Duration - (r.Position() + seconds)) <= 10 {
			_, err := m.ReplyText(c, F(chatID, "seek_too_close_end", locales.Arg{
				"seconds": seconds,
			}), nil)
			return err
		}
		seekErr = r.Seek(seconds)
		direction = "forward"
		emoji = "⏩"
	}

	if seekErr != nil {
		if _, rerr := m.ReplyText(c, F(chatID, "seek_failed", locales.Arg{
			"direction": direction,
			"seconds":   seconds,
			"error":     seekErr,
		}), nil); rerr != nil {
			return rerr
		}
	} else {
		if _, rerr := m.ReplyText(c, F(chatID, "seek_success", locales.Arg{
			"emoji":     emoji,
			"direction": direction,
			"position":  utils.FormatDuration(r.Position()),
			"duration":  utils.FormatDuration(t.Duration),
		}), nil); rerr != nil {
			return rerr
		}
	}

	return nil
}

func handleJump(c *td.Client, m *td.Message, cplay bool) error {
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
	t := r.Track()

	if !r.Active() || t == nil {
		_, err := m.ReplyText(c, F(chatID, "jump_no_active"), nil)
		return err
	}

	args := strings.Fields(m.Text())
	if len(args) < 2 {
		_, err := m.ReplyText(c, F(chatID, "jump_usage", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	seconds, err := strconv.Atoi(args[1])
	if err != nil || seconds < 0 {
		_, err := m.ReplyText(c, F(chatID, "jump_invalid_position", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	if t.Duration-seconds <= 10 {
		_, err := m.ReplyText(c, F(chatID, "jump_too_close_end", locales.Arg{
			"position": utils.FormatDuration(seconds),
		}), nil)
		return err
	}

	if err := r.Seek(seconds - r.Position()); err != nil {
		if _, rerr := m.ReplyText(c, F(chatID, "jump_failed", locales.Arg{
			"position": utils.FormatDuration(seconds),
			"error":    err,
		}), nil); rerr != nil {
			return rerr
		}
	} else {
		if _, rerr := m.ReplyText(c, F(chatID, "jump_success", locales.Arg{
			"position": utils.FormatDuration(seconds),
			"duration": utils.FormatDuration(t.Duration),
		}), nil); rerr != nil {
			return rerr
		}
	}

	return nil
}
