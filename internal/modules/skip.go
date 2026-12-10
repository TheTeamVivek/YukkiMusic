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
	"context"
	"strconv"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/skip"] = `<aside>Skip the current song and move straight to the next track in the queue (or autoplay recommendations if enabled).</aside>
<table bordered striped compact>
<tr><td><code>/skip</code></td><td>Skip current track</td></tr>
<tr><td><code>/cskip</code></td><td>Skip in linked channel</td></tr>
</table>
<footer>If the queue is empty and autoplay is off, playback stops.</footer>`
}

func skipHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	return handleSkip(c, m, false)
}

func cskipHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	return handleSkip(c, m, true)
}

func handleSkip(c *td.Client, m *td.Message, cplay bool) error {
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

	sender, _ := m.GetUser(c)
	mention := mention(sender, m.SenderID())
	skipCount := 1

	if args := m.Args(); args != "" {
		parsed, parseErr := strconv.Atoi(args)
		if parseErr != nil {
			_, err := m.ReplyText(c, F(chatID, "skip_invalid_number"), nil)
			return err
		}

		queuedTracks := r.QueueLen()
		if queuedTracks == 0 {
			_, err := m.ReplyText(c, F(chatID, "skip_queue_empty_for_count"), nil)
			return err
		}

		if parsed < 1 || parsed > queuedTracks {
			_, err := m.ReplyText(c, F(chatID, "skip_count_exceeds_queue", locales.Arg{
				"requested": parsed,
				"available": queuedTracks,
			}), nil)
			return err
		}

		// /skip N means: skip current + N queued tracks.
		skipCount = parsed + 1
	}

	stopAndReply := func() error {
		core.Rooms.Delete(r.ChatID)
		_, err := m.ReplyText(c, F(chatID, "skip_stopped", locales.Arg{
			"user": mention,
		}), nil)
		return err
	}

	r.SetLoop(0)

	for i := 1; i < skipCount; i++ {
		if r.QueueLen() == 0 {
			return stopAndReply()
		}
		_ = r.NextTrack()
	}

	var (
		t                  = r.NextTrack()
		autoplayCandidates []*state.Track
	)
	if t == nil {
		autoplayCandidates = pickAutoplayTracks(r, r.Track())
		if len(autoplayCandidates) == 0 {
			return stopAndReply()
		}
	}

	var (
		statusMsg *td.Message
		path      string
	)
	if len(autoplayCandidates) > 0 {
		statusMsg, err = core.Bot.SendMessage(chatID, autoplayStatusText(chatID, autoplayCandidates[0]), nil)
		if err != nil {
			utils.Log.Errorf("[skip.go] err: %v", err)
		}
		t, path, err = downloadAutoplayTrack(context.Background(), r, autoplayCandidates, statusMsg)
	} else {
		for t != nil {
			var msg *td.Message
			path, msg, err = downloadQueuedTrack(r, t, func() *td.Message {
				if statusMsg != nil {
					return statusMsg
				}
				m, sendErr := core.Bot.SendMessage(chatID, F(chatID, "stream_downloading_next"), nil)
				if sendErr != nil {
					utils.Log.Errorf("[skip.go] err: %v", sendErr)
				}
				return m
			})
			if msg != nil {
				statusMsg = msg
			}
			if err == nil || r.QueueLen() == 0 {
				break
			}
			utils.Log.Warnf("[skip.go] Download failed for %s, switching to next: %v", t.URL, err)
			t = r.NextTrack()
		}
	}
	if err != nil {
		txt := F(chatID, "stream_download_fail", locales.Arg{
			"error": err.Error(),
		})

		if statusMsg != nil {
			utils.EOR(c, statusMsg, txt, nil)
		} else {
			core.Bot.SendMessage(chatID, txt, nil)
		}

		core.Rooms.Delete(r.ChatID)
		return nil
	}

	if err := r.Play(t, path, true); err != nil {
		txt := F(chatID, "stream_play_fail")
		if statusMsg != nil {
			utils.EOR(c, statusMsg, txt, nil)
		} else {
			core.Bot.SendMessage(chatID, txt, nil)
		}
		core.Rooms.Delete(r.ChatID)
		return nil
	}

	statusMsg = sendNowPlaying(c, statusMsg, chatID, r, t)
	if statusMsg != nil {
		r.SetStatusMsg(statusMsg)
	}

	return nil
}
