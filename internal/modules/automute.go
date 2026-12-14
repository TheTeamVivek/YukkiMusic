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
	"sync/atomic"
	"time"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/core"
	"yukkimusic/internal/database"
	"yukkimusic/internal/utils"
)

const autoMuteDelay = 5 * time.Minute

var autoMuteSvc = &autoMuteService{}

type autoMuteService struct {
	enabled atomic.Bool
}

func init() {
	helpTexts["/automute"] = `<aside>Protect active queues when an admin mutes the assistant inside a voice chat.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/automute</code></td><td>Open the interactive auto-mute control panel</td></tr>
<tr><td><code>/automute enable</code></td><td>Enable auto-mute protection</td></tr>
<tr><td><code>/automute disable</code></td><td>Disable auto-mute protection</td></tr>
</table>
<h4>⚙️ Behavior</h4>
<ul>
<li>Pauses playback automatically when the assistant is server-muted in VC</li>
<li>Resumes playback automatically if the assistant is unmuted in time</li>
<li>Stops playback and clears the room if still muted after <b>5 minutes</b></li>
</ul>
<footer>Sudo users &amp; Owner only.</footer>`

	dashboards["automute"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "automute_title") },
		description: func(chatID int64) string { return F(chatID, "automute_desc") },
		canUse: func(c *td.Client, u *td.UpdateNewCallbackQuery) bool {
			if isOwnerOrSudo(u.SenderUserId) {
				return true
			}
			u.Answer(c, F(u.ChatId, "only_sudo_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return false
		},
		get: func(int64) (bool, error) { return database.AutoMute() },
		set: func(_ int64, on bool) error {
			if err := database.SetAutoMute(on); err != nil {
				return err
			}
			autoMuteSvc.SetEnabled(on)
			return nil
		},
	}
}

func (s *autoMuteService) Start() {
	if on, err := database.AutoMute(); err == nil {
		s.enabled.Store(on)
	}
}

func (s *autoMuteService) Enabled() bool {
	return s.enabled.Load()
}

func (s *autoMuteService) SetEnabled(on bool) {
	s.enabled.Store(on)
}

func automuteHandler(c *td.Client, m *td.Message) error {
	if !checkSudo(c, m) {
		return nil
	}
	chatID := m.ChatID()

	args := strings.Fields(m.Text())
	if len(args) < 2 {
		return sendDashboard(c, m, "automute")
	}

	current, err := database.AutoMute()
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "automute_fetch_fail"), nil)
		return err
	}

	enabled, err := utils.ParseBool(args[1])
	if err == nil && enabled != current {
		if err := database.SetAutoMute(enabled); err != nil {
			_, err := m.ReplyText(c, F(chatID, "automute_update_fail"), nil)
			return err
		}
		autoMuteSvc.SetEnabled(enabled)
	}

	return sendDashboard(c, m, "automute")
}

func adminMuteHandler(chatID int64, muted bool) {
	if !autoMuteSvc.Enabled() {
		return
	}

	r, ok := core.Rooms.Get(chatID)
	if !ok || !r.Active() {
		return
	}

	if muted {
		if r.AdminMutedSince().IsZero() {
			r.SetAdminMutedSince(time.Now())
		}
		if !r.Paused() {
			_ = r.Pause()
		}
		return
	}

	wasMuted := !r.AdminMutedSince().IsZero()
	r.SetAdminMutedSince(time.Time{})
	if wasMuted && r.Paused() {
		_ = r.Resume()
	}
}

// checkRoomAutoMute stops active rooms where the assistant has been
// server-muted in the voice chat for longer than autoMuteDelay.
func checkRoomAutoMute(r *core.Room) bool {
	if !autoMuteSvc.Enabled() {
		if !r.AdminMutedSince().IsZero() {
			r.SetAdminMutedSince(time.Time{})
		}
		return false
	}

	since := r.AdminMutedSince()
	if since.IsZero() || time.Since(since) < autoMuteDelay {
		return false
	}

	if !core.Rooms.DeleteIf(r.ChatID, r) {
		return true
	}

	utils.Log.Infof("[automute] Stopped stream in chat %d (assistant muted for %s)", r.ChatID, autoMuteDelay)
	if r.ControlChatID != 0 {
		if _, err := core.Bot.SendMessage(r.ControlChatID, F(r.ControlChatID, "automute_stopped"), nil); err != nil {
			utils.Log.Debugf("[automute] Failed to notify chat %d: %v", r.ControlChatID, err)
		}
	}
	return true
}
