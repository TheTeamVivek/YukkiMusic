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

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/platforms"
	"yukkimusic/internal/utils"
	"yukkimusic/ntgcalls"
)

func streamEndHandler(
	chatID int64,
	streamType ntgcalls.StreamType,
	_ ntgcalls.StreamDevice,
) {
	if streamType == ntgcalls.VideoStream {
		utils.Log.Debug("[onStreamEndHandler] Video stream ended, returning")
		return
	}

	utils.Log.Debugf("[onStreamEndHandler] Stream ended in chat %d", chatID)
	r, ok := core.Rooms.Get(chatID)
	if !ok {
		return
	}

	c := core.Bot
	cid := r.ControlChatID

	var (
		t                  *state.Track
		wasLooping         bool
		autoplayCandidates []*state.Track
	)
	if r.QueueLen() == 0 && r.Loop() == 0 {
		autoplayCandidates = pickAutoplayTracks(r, r.Track())
		if len(autoplayCandidates) == 0 {
			core.Rooms.Delete(chatID)
			if _, err := c.SendMessage(cid, F(cid, "stream_queue_finished"), nil); err != nil {
				utils.Log.Error(err.Error())
			}
			return
		}
	} else {
		wasLooping = r.Loop() > 0
		t = r.NextTrack()
	}

	var (
		statusMsg *td.Message
		filePath  string
		err       error
	)
	if len(autoplayCandidates) > 0 {
		statusMsg, err = c.SendMessage(cid, autoplayStatusText(cid, autoplayCandidates[0]), nil)
		if err != nil {
			utils.Log.Errorf("[call.go] Failed to send msg: %v", err)
		}
		t, filePath, err = downloadAutoplayTrack(context.Background(), r, autoplayCandidates, statusMsg)
	} else if wasLooping && t != nil && r.FilePath() != "" {
		statusMsg, err = c.SendMessage(cid, F(cid, "cb_replaying"), nil)
		if err != nil {
			utils.Log.Errorf("[call.go] Failed to send msg: %v", err)
		}
		filePath = r.FilePath()
	} else {
		for t != nil {
			var msg *td.Message
			filePath, msg, err = downloadQueuedTrack(r, t, func() *td.Message {
				if statusMsg != nil {
					return statusMsg
				}
				m, sendErr := c.SendMessage(cid, F(cid, "stream_downloading_next"), nil)
				if sendErr != nil {
					utils.Log.Errorf("[call.go] Failed to send msg: %v", sendErr)
				}
				return m
			})
			if msg != nil {
				statusMsg = msg
			}
			if err == nil || r.QueueLen() == 0 {
				break
			}
			utils.Log.Warnf("[onStreamEndHandler] Download failed for %s, switching to next: %v", t.URL, err)
			t = r.NextTrack()
		}
	}

	if err != nil {
		utils.Log.Errorf("[onStreamEndHandler] Download failed: %v", err)
		utils.EOR(c, statusMsg, F(cid, "stream_download_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		core.Rooms.Delete(chatID)
		return
	}

	if err := r.Play(t, filePath, true); err != nil {
		utils.Log.Errorf(
			"[onStreamEndHandler] Play failed for %s: %v",
			t.URL,
			err,
		)
		utils.EOR(c, statusMsg, F(cid, "stream_play_fail"), nil)
		core.Rooms.Delete(chatID)

		return
	}

	statusMsg = sendNowPlaying(c, statusMsg, cid, r, t)
	r.SetStatusMsg(statusMsg)
}

func callDropHandler(chatID int64) {
	if _, ok := core.Rooms.Get(chatID); !ok {
		return
	}
	utils.Log.Errorf("[callDropHandler] Call dropped in chat %d; cleaning up room", chatID)
	core.Rooms.Delete(chatID)
}

func downloadQueuedTrack(
	r *core.Room,
	t *state.Track,
	sendStatus func() *td.Message,
) (string, *td.Message, error) {
	if r.HasReadyPreDownload(t) {
		if path, ok := r.TakePreDownload(t); ok {
			return path, nil, nil
		}
	}

	statusMsg := sendStatus()
	if path, ok := r.TakePreDownload(t); ok {
		return path, statusMsg, nil
	}
	path, err := platforms.Download(context.Background(), t, statusMsg)
	return path, statusMsg, err
}
