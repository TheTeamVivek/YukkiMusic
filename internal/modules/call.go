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

	statusText := F(cid, "stream_downloading_next")
	if len(autoplayCandidates) > 0 {
		statusText = autoplayStatusText(cid, autoplayCandidates[0])
	} else if wasLooping && t != nil && r.FilePath() != "" {
		statusText = F(cid, "cb_replaying")
	}

	statusMsg, err := c.SendMessage(cid, statusText, nil)
	if err != nil {
		utils.Log.Errorf("[call.go] Failed to send msg: %v", err)
	}

	var filePath string
	if len(autoplayCandidates) > 0 {
		t, filePath, err = downloadAutoplayTrack(context.Background(), r, autoplayCandidates, statusMsg)
	} else if wasLooping && t != nil && r.FilePath() != "" {
		filePath = r.FilePath()
	} else {
		filePath, err = platforms.Download(context.Background(), t, statusMsg)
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
