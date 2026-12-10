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

	"yukkimusic/internal/database"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/nothumb"] = `<aside>Toggle track artwork/thumbnail display in Now Playing messages for this chat.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/nothumb</code></td><td>Open the interactive thumbnail setting panel</td></tr>
<tr><td><code>/nothumb enable</code></td><td>Hide track artwork (text-only player cards)</td></tr>
<tr><td><code>/nothumb disable</code></td><td>Show track artwork in player cards</td></tr>
</table>`
	dashboards["nothumb"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "nothumb_title") },
		description: func(chatID int64) string { return F(chatID, "nothumb_desc") },
		canUse:      canUseAdminCallback,
		get:         func(chatID int64) (bool, error) { return database.ThumbnailsDisabled(chatID) },
		set:         func(chatID int64, on bool) error { return database.SetThumbnailsDisabled(chatID, on) },
	}
}

func nothumbHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	chatID := m.ChatID()

	if args := strings.Fields(m.Text()); len(args) > 1 {
		if enabled, err := utils.ParseBool(args[1]); err == nil {
			if current, cerr := database.ThumbnailsDisabled(chatID); cerr == nil && enabled != current {
				if err := database.SetThumbnailsDisabled(chatID, enabled); err != nil {
					return err
				}
			}
		}
	}

	return sendDashboard(c, m, "nothumb")
}
