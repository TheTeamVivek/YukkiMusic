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

	"yukkimusic/config"
	"yukkimusic/internal/core"
	"yukkimusic/internal/database"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/lang"] = `<aside>Change the bot's language for this chat or your DM.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/lang</code></td><td>Open language selector</td></tr>
<tr><td><code>/lang &lt;code&gt;</code></td><td>Switch directly (<code>en</code>, <code>hi</code>, <code>ar</code>, <code>tr</code>)</td></tr>
</table>`
	helpTexts["/language"] = helpTexts["/lang"]
}

func langHandler(c *td.Client, m *td.Message) error {
	if isChannel(c, m) {
		return nil
	}
	if m.IsPrivate() {
		return handleLangCmd(c, m)
	}
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	return handleLangCmd(c, m)
}

func handleLangCmd(c *td.Client, m *td.Message) error {
	arg := strings.TrimSpace(m.Args())
	if arg == "" {
		return showLangMenu(c, m)
	}

	target := ""
	for _, l := range locales.GetAvailableLanguages() {
		if strings.EqualFold(l, arg) {
			target = l
			break
		}
	}
	if target == "" {
		return showLangMenu(c, m)
	}

	chatID := m.ChatID()
	if cur, _ := database.Language(chatID); target == cur {
		_, err := m.ReplyText(c, F(chatID, "lang_same"), nil)
		return err
	}
	if err := database.SetLanguage(chatID, target); err != nil {
		utils.Log.Errorf("SetChatLanguage error: %v", err)
		_, rerr := m.ReplyText(c, F(chatID, "lang_fail"), nil)
		return rerr
	}

	langName := locales.Get(target, "name", nil)
	_, err := m.ReplyText(c, F(chatID, "lang_success", locales.Arg{"lang_name": langName}), nil)
	return err
}

func showLangMenu(c *td.Client, m *td.Message) error {
	chatID := m.ChatID()

	lang, err := database.Language(chatID)
	if err != nil {
		lang = config.DefaultLang
	}

	back := ""
	if m.IsPrivate() {
		back = "start"
	}

	markup := core.GetLangKeyboard(lang, back)

	_, err = m.ReplyText(c, F(chatID, "lang_select"), &td.SendMessageOpts{
		ParseMode:   td.ParseModeHTML,
		ReplyMarkup: markup,
	})
	return err
}

func langCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	data := u.DataString()
	parts := strings.SplitN(data, ":", 2)
	if len(parts) != 2 {
		_ = u.Answer(c, "⚠️ Invalid data.", &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}
	lang := parts[1]

	chatID := u.ChatId
	if chatID > 0 {
		return privateLangCallback(c, u, lang)
	}

	if isAdmin, _ := utils.IsChatAdmin(c, chatID, u.SenderUserId); !isAdmin {
		_ = u.Answer(c, F(chatID, "only_admin_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	if lang == "select" {
		cur, err := database.Language(chatID)
		if err != nil {
			cur = config.DefaultLang
		}
		_ = u.Answer(c, "", nil)
		markup := core.GetLangKeyboard(cur, "set:main")
		_, _ = c.EditRichMessageHTML(chatID, u.MessageId, F(chatID, "lang_select"), &td.EditRichTextOpts{
			ReplyMarkup: markup,
		})
		return nil
	}

	currentLang, _ := database.Language(chatID)

	if lang == currentLang {
		_ = u.Answer(c, F(chatID, "lang_same"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	langName := locales.Get(lang, "name", nil)

	if err := database.SetLanguage(chatID, lang); err != nil {
		utils.Log.Errorf("SetChatLanguage error: %v", err)
		_ = u.Answer(c, F(chatID, "lang_fail"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	msg := F(chatID, "lang_success", locales.Arg{"lang_name": langName})
	_ = u.Answer(c, msg, &td.CallbackAnswerOpts{ShowAlert: true})
	_, _ = c.EditRichMessageHTML(chatID, u.MessageId, F(chatID, "lang_select"), &td.EditRichTextOpts{
		ReplyMarkup: core.GetLangKeyboard(lang, "set:main"),
	})
	return nil
}

func privateLangCallback(c *td.Client, u *td.UpdateNewCallbackQuery, lang string) error {
	chatID := u.ChatId

	if lang == "select" {
		cur, err := database.Language(chatID)
		if err != nil {
			cur = config.DefaultLang
		}
		_ = u.Answer(c, "", nil)
		markup := core.GetLangKeyboard(cur, "start")
		_, _ = c.EditRichMessageHTML(chatID, u.MessageId, F(chatID, "lang_select"), &td.EditRichTextOpts{
			ReplyMarkup: markup,
		})
		return nil
	}

	currentLang, _ := database.Language(chatID)

	if lang == currentLang {
		_ = u.Answer(c, F(chatID, "lang_same"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	langName := locales.Get(lang, "name", nil)

	if err := database.SetLanguage(chatID, lang); err != nil {
		utils.Log.Errorf("SetChatLanguage error: %v", err)
		_ = u.Answer(c, F(chatID, "lang_fail"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	_ = u.Answer(c, F(chatID, "lang_success", locales.Arg{"lang_name": langName}), &td.CallbackAnswerOpts{ShowAlert: true})

	user, _ := c.GetUser(u.SenderUserId)
	if msg, err := u.GetMessage(c); err == nil {
		rich := &td.InputMessageRichMessage{Message: startRich(c, chatID, user, u.SenderUserId)}
		_, _ = c.EditContent(chatID, msg.Id, rich, &td.EditMessageMediaOpts{ReplyMarkup: core.GetStartMarkup(chatID)})
	}
	return nil
}
