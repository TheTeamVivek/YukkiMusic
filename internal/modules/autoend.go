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

const autoEndDelay = 120 * time.Second

var autoEndSvc = &autoEndService{}

type autoEndService struct {
	enabled atomic.Bool
}

func init() {
	helpTexts["/autoend"] = `<aside>Save server bandwidth by automatically stopping playback and leaving empty voice chats when no listeners remain.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/autoend</code></td><td>Open the interactive auto-end control panel</td></tr>
<tr><td><code>/autoend enable</code></td><td>Enable automatic empty-VC cleanup</td></tr>
<tr><td><code>/autoend disable</code></td><td>Disable auto-end</td></tr>
</table>
<h4>⚙️ Behavior</h4>
<ul>
<li>Monitors active voice chats for listener presence</li>
<li>If all listeners leave, waits <b>120 seconds</b> before stopping</li>
<li>Clears the queue, leaves the VC, and notifies the group</li>
</ul>
<footer>Sudo users &amp; Owner only.</footer>`

	dashboards["autoend"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "autoend_title") },
		description: func(chatID int64) string { return F(chatID, "autoend_desc") },
		canUse: func(c *td.Client, u *td.UpdateNewCallbackQuery) bool {
			if isOwnerOrSudo(u.SenderUserId) {
				return true
			}
			u.Answer(c, F(u.ChatId, "only_sudo_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return false
		},
		get: func(int64) (bool, error) { return database.AutoEnd() },
		set: func(_ int64, on bool) error {
			if err := database.SetAutoEnd(on); err != nil {
				return err
			}
			autoEndSvc.SetEnabled(on)
			return nil
		},
	}
}

func (s *autoEndService) Start() {
	if on, err := database.AutoEnd(); err == nil {
		s.enabled.Store(on)
	}
}

func (s *autoEndService) Enabled() bool {
	return s.enabled.Load()
}

func (s *autoEndService) SetEnabled(on bool) {
	s.enabled.Store(on)
}

func autoendHandler(c *td.Client, m *td.Message) error {
	if !checkSudo(c, m) {
		return nil
	}
	chatID := m.ChatID()

	args := strings.Fields(m.Text())
	if len(args) < 2 {
		return sendDashboard(c, m, "autoend")
	}

	current, err := database.AutoEnd()
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "autoend_fetch_fail"), nil)
		return err
	}

	enabled, err := utils.ParseBool(args[1])
	if err == nil && enabled != current {
		if err := database.SetAutoEnd(enabled); err != nil {
			_, err := m.ReplyText(c, F(chatID, "autoend_update_fail"), nil)
			return err
		}
		autoEndSvc.SetEnabled(enabled)
	}

	return sendDashboard(c, m, "autoend")
}

// checkRoomAutoEnd stops active rooms that have had no other listeners in the
// voice chat for autoEndDelay. Returns true if the room was stopped.
func checkRoomAutoEnd(r *core.Room) bool {
	if !autoEndSvc.Enabled() || r.Paused() {
		if !r.EmptySince().IsZero() {
			r.SetEmptySince(time.Time{})
		}
		return false
	}

	ass := r.Assistant
	if ass == nil || ass.Ntg == nil {
		return false
	}

	hasListeners, err := ass.Ntg.HasOtherListeners(r.ChatID)
	if err != nil {
		return false
	}
	if hasListeners {
		if !r.EmptySince().IsZero() {
			r.SetEmptySince(time.Time{})
		}
		return false
	}

	emptySince := r.EmptySince()
	if emptySince.IsZero() {
		r.SetEmptySince(time.Now())
		return false
	}
	if time.Since(emptySince) < autoEndDelay {
		return false
	}

	if !core.Rooms.DeleteIf(r.ChatID, r) {
		return true
	}

	utils.Log.Infof("[autoend] Stopped inactive stream in chat %d (no listeners for %s)", r.ChatID, autoEndDelay)
	if r.ControlChatID != 0 {
		if _, err := core.Bot.SendMessage(r.ControlChatID, F(r.ControlChatID, "autoend_stopped"), nil); err != nil {
			utils.Log.Debugf("[autoend] Failed to notify chat %d: %v", r.ControlChatID, err)
		}
	}
	return true
}
