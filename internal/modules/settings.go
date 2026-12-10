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
	"html"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/database"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/settings"] = `<aside>Open the interactive chat settings panel to configure Play Mode, Admin Mode, Autoplay, Clean Mode, Command Delete, and Thumbnails.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/settings</code></td><td>Open the chat settings dashboard</td></tr>
</table>
<footer>Chat admins only.</footer>`

	helpTexts["/playmode"] = `<aside>Control who is allowed to use <code>/play</code> and add songs in this chat.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/playmode</code></td><td>Open the interactive play mode panel</td></tr>
<tr><td><code>/playmode enable</code></td><td>Only admins and authorized users can play</td></tr>
<tr><td><code>/playmode disable</code></td><td>Everyone can play (default)</td></tr>
</table>`

	cmdDeleteHelp := `<aside>Automatically delete user command messages after the bot handles them to keep the chat tidy.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/cmddelete</code></td><td>Open the command-delete toggle panel</td></tr>
<tr><td><code>/cmddelete enable</code></td><td>Auto-delete handled command messages</td></tr>
<tr><td><code>/cmddelete disable</code></td><td>Keep command messages (default)</td></tr>
</table>`

	helpTexts["/cmddelete"] = cmdDeleteHelp
	helpTexts["/commanddelete"] = cmdDeleteHelp

	dashboards["cmddelete"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "cmddelete_title") },
		description: func(chatID int64) string { return F(chatID, "cmddelete_desc") },
		canUse:      canUseAdminCallback,
		get:         func(chatID int64) (bool, error) { return database.CommandDelete(chatID) },
		set:         func(chatID int64, on bool) error { return database.SetCommandDelete(chatID, on) },
	}

	dashboards["cleanmode"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "cleanmode_title") },
		description: func(chatID int64) string { return F(chatID, "cleanmode_desc") },
		canUse:      canUseAdminCallback,
		get:         func(chatID int64) (bool, error) { return database.CleanMode(chatID) },
		set: func(chatID int64, on bool) error {
			if err := database.SetCleanMode(chatID, on); err != nil {
				return err
			}
			if !on {
				cleaner.Clear(chatID)
			}
			return nil
		},
	}

	cleanModeHelp := `<aside>Automatically delete the bot's reply and service messages after a short delay.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/cleanmode</code></td><td>Open the clean mode toggle panel</td></tr>
<tr><td><code>/cleanmode enable</code></td><td>Auto-delete bot replies after a delay</td></tr>
<tr><td><code>/cleanmode disable</code></td><td>Keep bot messages in chat (default)</td></tr>
</table>`

	helpTexts["/cleanmode"] = cleanModeHelp

	helpTexts["/adminmode"] = `<aside>Control who can use admin-level music commands (<code>/skip</code>, <code>/pause</code>, <code>/stop</code>, etc.) in this chat.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/adminmode</code></td><td>Open the interactive admin mode panel</td></tr>
<tr><td><code>/adminmode admin</code></td><td>Chat admins only</td></tr>
<tr><td><code>/adminmode adminauth</code></td><td>Chat admins + authorized users (default)</td></tr>
<tr><td><code>/adminmode everyone</code></td><td>Everyone in the chat</td></tr>
</table>`
	dashboards["playmode"] = dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "playmode_title") },
		description: func(chatID int64) string { return F(chatID, "playmode_desc") },
		canUse:      canUseAdminCallback,
		get:         func(chatID int64) (bool, error) { return database.PlayModeAdminsOnly(chatID) },
		set:         func(chatID int64, on bool) error { return database.SetPlayModeAdminsOnly(chatID, on) },
	}
}

func handleBoolDashboardCmd(c *td.Client, m *td.Message, name string) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	chatID := m.ChatID()
	def, ok := dashboards[name]
	if !ok {
		return nil
	}

	if args := strings.Fields(m.Text()); len(args) > 1 {
		if enabled, err := utils.ParseBool(args[1]); err == nil {
			if current, cerr := def.get(chatID); cerr == nil && enabled != current {
				if err := def.set(chatID, enabled); err != nil {
					return err
				}
			}
		}
	}

	return sendDashboard(c, m, name)
}

func playmodeHandler(c *td.Client, m *td.Message) error {
	return handleBoolDashboardCmd(c, m, "playmode")
}

func cmdDeleteHandler(c *td.Client, m *td.Message) error {
	return handleBoolDashboardCmd(c, m, "cmddelete")
}

func cleanModeHandler(c *td.Client, m *td.Message) error {
	return handleBoolDashboardCmd(c, m, "cleanmode")
}

func adminModeHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	args := strings.Fields(m.Text())
	chatID := m.ChatID()

	current, err := database.GetAdminMode(chatID)
	if err != nil {
		return err
	}

	if len(args) < 2 {
		_, err := m.ReplyText(c, F(chatID, "adminmode_help", locales.Arg{
			"status": F(chatID, adminModeStatusKey(current)),
		}), &td.SendMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}

	mode, ok := parseAdminMode(args[1])
	if !ok {
		_, err := m.ReplyText(c, F(chatID, "adminmode_invalid"), nil)
		return err
	}

	if err := database.SetAdminMode(chatID, mode); err != nil {
		return err
	}
	_, rerr := m.ReplyText(c, F(chatID, "adminmode_updated", locales.Arg{
		"status": F(chatID, adminModeStatusKey(mode)),
	}), &td.SendMessageOpts{ParseMode: td.ParseModeHTML})
	return rerr
}

func adminModeStatusKey(mode database.AdminMode) string {
	switch mode {
	case database.AdminModeAdminsOnly:
		return "adminmode_status_admin"
	case database.AdminModeEveryone:
		return "adminmode_status_everyone"
	default:
		return "adminmode_status_adminauth"
	}
}

func parseAdminMode(input string) (database.AdminMode, bool) {
	switch strings.ToLower(strings.TrimSpace(input)) {
	case "admin", "admins", "adminonly", "adminsonly", "admins_only":
		return database.AdminModeAdminsOnly, true
	case "adminauth", "auth", "admin+auth", "dj", "admin_auth":
		return database.AdminModeAdminAuth, true
	case "everyone", "all":
		return database.AdminModeEveryone, true
	default:
		return "", false
	}
}

func settingsPanelHTML(c *td.Client, chatID int64) string {
	title := "Chat"
	if chat, err := c.GetChat(chatID); err == nil && chat != nil && chat.Title != "" {
		title = chat.Title
	}
	return F(chatID, "settings_main", locales.Arg{
		"title": html.EscapeString(title),
		"id":    chatID,
	})
}

func editSettingsPanel(c *td.Client, chatID, msgID int64, settings *database.ChatSettings) {
	_, _ = c.EditContent(chatID, msgID, &td.InputMessageRichMessage{
		Message: &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: settingsPanelHTML(c, chatID)}},
	}, &td.EditMessageMediaOpts{ReplyMarkup: buildSettingsMarkup(chatID, settings)})
}

func settingsHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	chatID := m.ChatID()
	settings, err := database.GetChatSettings(chatID)
	if err != nil {
		return err
	}

	_, err = m.ReplyRichMessage(c, &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{Text: settingsPanelHTML(c, chatID)},
	}, &td.SendMessageOpts{ReplyMarkup: buildSettingsMarkup(chatID, settings)})
	return err
}

func settingsCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId
	kind, action, ok := strings.Cut(u.DataString(), ":")
	if !ok || action == "" {
		return nil
	}

	if !canUseAdminCallback(c, u) {
		return nil
	}

	if kind == "info" {
		_ = u.Answer(c, F(chatID, "settings_info_"+action), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	settings, err := database.GetChatSettings(chatID)
	if err != nil {
		_ = u.Answer(c, F(chatID, "dashboard_fail_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	if action == "main" {
		_ = u.Answer(c, "", nil)
		editSettingsPanel(c, chatID, u.MessageId, settings)
		return nil
	}

	if !applySettingAction(chatID, settings, action) {
		_ = u.Answer(c, F(chatID, "invalid_request"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	if err := database.UpdateChatSettings(settings); err != nil {
		_ = u.Answer(c, F(chatID, "dashboard_fail_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	_ = u.Answer(c, F(chatID, "settings_updated"), nil)
	editSettingsPanel(c, chatID, u.MessageId, settings)
	return nil
}

func applySettingAction(chatID int64, settings *database.ChatSettings, action string) bool {
	switch action {
	case "playmode":
		settings.PlayModeAdminsOnly = !settings.PlayModeAdminsOnly
	case "adminmode":
		switch settings.AdminMode {
		case database.AdminModeAdminsOnly:
			settings.AdminMode = database.AdminModeAdminAuth
		case database.AdminModeAdminAuth:
			settings.AdminMode = database.AdminModeEveryone
		default:
			settings.AdminMode = database.AdminModeAdminsOnly
		}
	case "cmddelete":
		settings.CommandDelete = !settings.CommandDelete
	case "cleanmode":
		settings.CleanMode = !settings.CleanMode
		if !settings.CleanMode {
			cleaner.Clear(chatID)
		}
	case "cleanduration":
		next := cleanModeDurationOptions[0]
		for i, v := range cleanModeDurationOptions {
			if v == settings.CleanModeDurationMins {
				next = cleanModeDurationOptions[(i+1)%len(cleanModeDurationOptions)]
				break
			}
		}
		settings.CleanModeDurationMins = next
	case "nothumb":
		settings.ThumbnailsDisabled = !settings.ThumbnailsDisabled
	default:
		return false
	}
	return true
}

func settingRow(label, status, name string) []td.InlineKeyboardButton {
	return []td.InlineKeyboardButton{
		cbBtn(label, "info:"+name),
		cbBtn(status, "set:"+name),
	}
}

func buildSettingsMarkup(chatID int64, s *database.ChatSettings) *td.ReplyMarkupInlineKeyboard {
	cleanDuration := s.CleanModeDurationMins
	if cleanDuration <= 0 {
		cleanDuration = 15
	}

	rows := [][]td.InlineKeyboardButton{
		settingRow(
			F(chatID, "settings_btn_adminmode"),
			F(chatID, adminModeStatusKey(s.AdminMode)),
			"adminmode",
		),
		settingRow(
			F(chatID, "settings_btn_playmode"),
			F(chatID, utils.IfElse(s.PlayModeAdminsOnly, "playmode_status_admins", "playmode_status_everyone")),
			"playmode",
		),
		settingRow(
			F(chatID, "settings_btn_cmddelete"),
			F(chatID, utils.IfElse(s.CommandDelete, "enabled", "disabled")),
			"cmddelete",
		),
		settingRow(
			F(chatID, "settings_btn_cleanmode"),
			F(chatID, utils.IfElse(s.CleanMode, "enabled", "disabled")),
			"cleanmode",
		),
		settingRow(
			F(chatID, "settings_btn_cleanduration"),
			utils.IntToStr(cleanDuration)+"m",
			"cleanduration",
		),
		settingRow(
			F(chatID, "settings_btn_nothumb"),
			F(chatID, utils.IfElse(!s.ThumbnailsDisabled, "enabled", "disabled")),
			"nothumb",
		),
		{
			cbBtn(F(chatID, "settings_btn_lang"), "info:lang"),
			cbBtn(F(chatID, "name"), "lang:select"),
		},
		{cbBtn(F(chatID, "CLOSE_BTN"), "close")},
	}

	return &td.ReplyMarkupInlineKeyboard{Rows: rows}
}
