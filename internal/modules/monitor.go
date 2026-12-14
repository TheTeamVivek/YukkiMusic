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
	"time"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/platforms"
)

func MonitorRooms() {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	sem := make(chan struct{}, 20)

	for range ticker.C {
		for _, room := range core.Rooms.All() {

			sem <- struct{}{}

			go func(r *core.Room) {
				defer func() { <-sem }()

				snap := r.Snapshot()
				if !snap.Active() {
					return
				}
				if checkRoomAutoEnd(r) {
					return
				}
				if checkRoomAutoMute(r) {
					return
				}
				if snap.Playback == core.PlaybackPaused {
					return
				}

				maybePreDownload(r, snap)

				track := snap.Track
				statusMsg := r.StatusMsg()
				if statusMsg == nil {
					return
				}

				text := nowPlayingText(r.ControlChatID, track)
				markup := core.GetPlayMarkup(r.ControlChatID, r.ChatID, snap, false)

				switch statusMsg.Content.(type) {
				case *td.MessageRichMessage:
					_, _ = statusMsg.EditReplyMarkup(core.Bot, &td.EditMessageReplyMarkupOpts{
						ReplyMarkup: markup,
					})
				case *td.MessagePhoto:
					_, _ = statusMsg.EditCaption(core.Bot, text, &td.EditMessageCaptionOpts{
						ParseMode:   td.ParseModeHTML,
						ReplyMarkup: markup,
					})
				default:
					_, _ = statusMsg.EditText(core.Bot, text, &td.EditMessageTextOpts{
						ParseMode:             td.ParseModeHTML,
						ReplyMarkup:           markup,
						DisableWebPagePreview: true,
					})
				}
			}(room)
		}
	}
}

const (
	preDownloadMinDuration = 60
	preDownloadLeadSeconds = 15
)

func maybePreDownload(r *core.Room, snap core.RoomState) {
	if snap.Track == nil || snap.Track.Duration <= preDownloadMinDuration ||
		snap.QueueLen == 0 || r.Loop() > 0 || r.Shuffle() {
		return
	}
	remaining := float64(snap.Track.Duration-snap.Position) / r.Speed()
	if remaining <= 0 || remaining > preDownloadLeadSeconds {
		return
	}
	if q := r.Queue(); len(q) > 0 && q[0] != nil {
		r.StartPreDownload(q[0], func(ctx context.Context, t *state.Track) (string, error) {
			return platforms.Download(ctx, t, nil)
		})
	}
}
