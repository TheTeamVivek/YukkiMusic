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
	"cmp"
	"fmt"
	"html"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	"yukkimusic/internal/locales"
)

var helpTexts = map[string]string{}

func init() {
	helpTexts["/help"] = fmt.Sprintf(`ℹ️ <b>Help Command</b>
<i>Displays general bot help or detailed information about a specific command.</i>

<u>Usage:</u>
<code>/help</code> — Show the main help menu.  
<code>/help &lt;command&gt;</code> — Show help for a specific command.

For more info, visit our <a href="%s">Support Chat</a>.`, config.SupportChat)
}

func helpHandler(c *td.Client, m *td.Message) error {
	if isChannel(c, m) {
		return nil
	}

	args := strings.Fields(m.Text())
	if len(args) > 1 {
		cmd := args[1]
		if cmd != "pm_help" {
			if !strings.HasPrefix(cmd, "/") {
				cmd = "/" + cmd
			}
			return showHelpFor(c, m, cmd)
		}
	}

	if !m.IsPrivate() {
		_, err := m.ReplyText(c, F(m.ChatID(), "help_private_only"), &td.SendMessageOpts{
			ReplyMarkup: core.GetGroupHelpKeyboard(m.ChatID()),
		})
		return err
	}

	_, err := m.ReplyRichMessage(c, helpRich(m.ChatID(), "help_main"), &td.SendMessageOpts{
		ReplyMarkup: core.GetHelpKeyboard(m.ChatID()),
	})
	return err
}

// helpRich builds a rich help message for the given locale key. On the main
// help menu it links the support chat.
func helpRich(chatID int64, key string) *td.InputRichMessage {
	var args locales.Arg
	if key == "help_main" {
		support := cmp.Or(config.SupportChat, config.SupportChannel, "https://t.me/TheTeamVk")
		args = locales.Arg{"support": html.EscapeString(support)}
	}

	return &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{Text: F(chatID, key, args)},
	}
}

func editHelpMessage(c *td.Client, cb *td.UpdateNewCallbackQuery, suffix string) error {
	cb.Answer(c, "", nil)

	msg, err := cb.GetMessage(c)
	if err != nil {
		return err
	}

	btn := core.GetBackKeyboard(cb.ChatId)
	if suffix == "main" {
		btn = core.GetHelpKeyboard(cb.ChatId)
	}

	rich := &td.InputMessageRichMessage{Message: helpRich(cb.ChatId, "help_"+suffix)}
	_, err = c.EditContent(cb.ChatId, msg.Id, rich, &td.EditMessageMediaOpts{ReplyMarkup: btn})
	return err
}

func helpCB(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	return editHelpMessage(c, cb, "main")
}

func helpCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	suffix, ok := strings.CutPrefix(cb.DataString(), "help:")
	if !ok {
		cb.Answer(c, "", nil)
		return nil
	}
	switch suffix {
	case "admin", "public", "autoplay", "playlist", "owner", "sudo", "main":
		return editHelpMessage(c, cb, suffix)
	default:
		cb.Answer(c, "", nil)
		return nil
	}
}

func showHelpFor(c *td.Client, m *td.Message, cmd string) error {
	helpText := helpTexts[cmd]
	if helpText == "" {
		helpText = helpTexts[strings.TrimPrefix(cmd, "/")]
	}

	escaped := html.EscapeString(cmd)
	text := "📘 <b>Help for</b> <code>" + escaped + "</code>:\n\n" + helpText
	if helpText == "" {
		text = "⚠️ <i>No help found for command <code>" + escaped + "</code></i>"
	}

	_, err := m.ReplyText(c, text, nil)
	return err
}
