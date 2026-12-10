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

	"yukkimusic/config"
	"yukkimusic/internal/core"
	"yukkimusic/internal/database"
	"yukkimusic/internal/locales"
)

func init() {
	helpTexts["/start"] = `<aside>Start the bot in DM to access the main dashboard, support links, and interactive help menu.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/start</code></td><td>Open the bot welcome screen in DM or check bot status in a group</td></tr>
</table>
<h4>✨ Features</h4>
<ul>
<li>Quick access to add the bot to your group</li>
<li>Direct links to support chat, updates channel, and command guide</li>
</ul>`
}

func startHandler(c *td.Client, m *td.Message) error {
	if isChannel(c, m) {
		return nil
	}

	if !m.IsPrivate() {
		database.AddServedChat(m.ChatID())
		text := F(m.ChatID(), "start_group", locales.Arg{
			"bot":             c.Me().Mention(td.ParseModeHTML),
			"support_chat":    html.EscapeString(config.SupportChat),
			"support_channel": html.EscapeString(config.SupportChannel),
		})
		_, err := m.ReplyRichMessageHTML(c, text, nil)
		return err
	}

	database.AddServedUser(m.ChatID())
	sender, _ := m.GetUser(c)

	arg := strings.TrimSpace(m.Args())
	switch {
	case arg == "pm_help":
		if err := helpHandler(c, m); err != nil {
			return err
		}
	case strings.HasPrefix(arg, "help_"):
		cmd := "/" + strings.ToLower(strings.TrimLeft(strings.TrimPrefix(arg, "help_"), "/"))
		if err := showHelpFor(c, m, cmd); err != nil {
			return err
		}
	default:
		chatID := m.ChatID()
		if _, err := c.SendRichMessage(chatID, startRich(c, chatID, sender, m.SenderID()), &td.SendMessageOpts{
			ReplyMarkup: core.GetStartMarkup(chatID),
		}); err != nil {
			return err
		}
	}

	logStart(c, m, sender)
	return nil
}

// startRich builds the rich-formatted private start message, embedding the
// configured start image (if any) as a media block.
func startRich(c *td.Client, chatID int64, sender *td.User, fallbackID int64) *td.InputRichMessage {
	text := F(chatID, "start_private", locales.Arg{
		"user": mention(sender, fallbackID),
		"bot":  c.Me().Mention(td.ParseModeHTML),
	})

	if image := config.StartImage(); image != "" {
		text = `<figure><img src="` + html.EscapeString(image) + `"/></figure>` + "\n" + text
	}

	return &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{Text: text},
	}
}

func startCB(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	cb.Answer(c, "", nil)

	msg, err := cb.GetMessage(c)
	if err != nil {
		return err
	}

	chatID := cb.ChatId
	user, _ := c.GetUser(cb.SenderUserId)

	rich := &td.InputMessageRichMessage{Message: startRich(c, chatID, user, cb.SenderUserId)}

	_, err = c.EditContent(chatID, msg.Id, rich, &td.EditMessageMediaOpts{ReplyMarkup: core.GetStartMarkup(chatID)})
	return err
}

func isPhotoMessage(m *td.Message) bool {
	_, ok := m.Content.(*td.MessagePhoto)
	return ok
}

// logStart reports a bot start to the configured logger chat, if enabled.
func logStart(c *td.Client, m *td.Message, sender *td.User) {
	if config.LoggerID == 0 || !isLoggerEnabled() || m.SenderID() == config.OwnerID {
		return
	}

	uName := "N/A"
	if sender != nil && sender.Usernames != nil && len(sender.Usernames.ActiveUsernames) > 0 {
		uName = "@" + sender.Usernames.ActiveUsernames[0]
	}

	msg := F(config.LoggerID, "logger_bot_started", locales.Arg{
		"mention":       mention(sender, m.SenderID()),
		"user_id":       m.SenderID(),
		"user_username": uName,
	})

	if _, err := c.SendMessage(config.LoggerID, msg, nil); err != nil {
		c.Logger.Error("Logger send failed", "error", err)
	}
}
