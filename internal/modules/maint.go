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

	"yukkimusic/internal/core"
	"yukkimusic/internal/database"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/maintenance"] = `<aside>Put the bot into maintenance mode so you can safely update or restart without active streams getting interrupted mid-play.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/maintenance</code></td><td>Open the interactive maintenance control panel</td></tr>
<tr><td><code>/maintenance enable</code></td><td>Enable maintenance mode immediately</td></tr>
<tr><td><code>/maintenance disable</code></td><td>Disable maintenance mode and resume normal access</td></tr>
</table>
<h4>⚙️ What Happens When Enabled</h4>
<ul>
<li>All active voice chat rooms are stopped cleanly</li>
<li>Regular users receive a maintenance notice instead of running commands</li>
<li>Only the Bot Owner can continue using commands</li>
</ul>
<footer>Owner only. Alias: <code>/maint</code>.</footer>`
	helpTexts["/maint"] = helpTexts["/maintenance"]

	dashboards["maintenance"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "maint_title") },
		description: func(chatID int64) string { return F(chatID, "maint_desc") },
		canUse: func(c *td.Client, u *td.UpdateNewCallbackQuery) bool {
			if isOwner(u.SenderUserId) {
				return true
			}
			u.Answer(c, F(u.ChatId, "only_owner_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return false
		},
		get: func(int64) (bool, error) { return database.GetMaintenance() },
		set: func(_ int64, on bool) error { return applyMaintenance(on) },
	}
}

func handleMaintenance(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}

	if args := strings.Fields(m.Text()); len(args) > 1 {
		if enabled, err := utils.ParseBool(args[1]); err == nil {
			if current, cerr := database.GetMaintenance(); cerr == nil && enabled != current {
				if err := applyMaintenance(enabled); err != nil {
					return err
				}
			}
		}
	}

	return sendDashboard(c, m, "maintenance")
}

func applyMaintenance(on bool) error {
	if err := database.SetMaintenance(on); err != nil {
		return err
	}
	if on {
		go stopAllRooms()
	}
	return nil
}

// stopAllRooms destroys every active room.
func stopAllRooms() {
	for chatID := range core.Rooms.All() {
		core.Rooms.Delete(chatID)
	}
}
