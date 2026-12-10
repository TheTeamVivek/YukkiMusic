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
	"fmt"
	"strconv"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/database"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/addsudo"] = `<aside>Grant a user sudo permissions to manage bot-wide settings, stats, and diagnostics.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/addsudo [reply]</code></td><td>Promote the replied user to sudo</td></tr>
<tr><td><code>/addsudo &lt;id / @user&gt;</code></td><td>Promote a user by Telegram ID or username</td></tr>
</table>
<footer>Owner only.</footer>`

	helpTexts["/delsudo"] = `<aside>Revoke sudo permissions from an existing sudo user.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/delsudo [reply]</code></td><td>Remove sudo access from the replied user</td></tr>
<tr><td><code>/delsudo &lt;id / @user&gt;</code></td><td>Remove sudo access by Telegram ID or username</td></tr>
</table>
<footer>Owner only.</footer>`

	helpTexts["/sudolist"] = `<aside>View the bot owner and all users currently granted sudo access.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/sudolist</code></td><td>Display the owner and sudo users list</td></tr>
</table>`
}

func handleAddSudo(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	chatID := m.ChatID()

	// No args + no reply -> ask for user
	if m.Args() == "" && m.ReplyToMessageID() == 0 {
		_, err := m.ReplyText(c, F(chatID, "auth_no_user", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	// Extract target user
	targetID, err := utils.ExtractUser(c, m)
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "user_extract_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return err
	}

	// Owner trying to self
	if targetID == config.OwnerID {
		_, err := m.ReplyText(c, F(chatID, "sudo_owner_self"), nil)
		return err
	}

	// Trying to add the bot itself
	if targetID == c.Me().Id {
		_, err := m.ReplyText(c, F(chatID, "sudo_bot_self"), nil)
		return err
	}

	// Fetch user info
	user, err := c.GetUser(targetID)
	if err != nil {
		if _, err := m.ReplyText(c, F(chatID, "sudo_fetch_user_fail", locales.Arg{
			"error": err.Error(),
		}), nil); err != nil {
			return err
		}
		utils.Log.Error("Failed to get user: " + err.Error())
		return nil
	}

	// Bots cannot be sudoers
	if user.Type != nil {
		if _, isBot := user.Type.(*td.UserTypeBot); isBot {
			_, err := m.ReplyText(c, F(chatID, "sudo_bot_user"), nil)
			return err
		}
	}

	// Username / mention
	uname := mention(user, targetID)
	if user.Usernames != nil && len(user.Usernames.ActiveUsernames) > 0 {
		uname = "@" + user.Usernames.ActiveUsernames[0]
	}
	idStr := strconv.FormatInt(targetID, 10)

	// Check if already sudo
	exists, err := database.IsSudo(targetID)
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "sudo_check_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return err
	}

	if exists {
		_, err := m.ReplyText(c, F(chatID, "sudo_already", locales.Arg{
			"user": uname,
			"id":   idStr,
		}), nil)
		return err
	}

	// Add to sudo
	if err := database.AddSudo(targetID); err != nil {
		_, err := m.ReplyText(c, F(chatID, "sudo_add_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return err
	}
	if _, err := m.ReplyText(c, F(chatID, "sudo_add_success", locales.Arg{
		"user": uname,
		"id":   idStr,
	}), nil); err != nil {
		return err
	}

	if config.SetCmds {
		// Update commands for this sudo user
		sudoCommands := concatCommands(
			AllCommands.PrivateUserCommands,
			AllCommands.PrivateSudoCommands,
		)

		if err := c.SetCommands(
			sudoCommands,
			&td.SetCommandsOpts{
				Scope: &td.BotCommandScopeChat{ChatId: targetID},
			},
		); err != nil {
			utils.Log.Error("Failed to set PrivateSudoCommands " + err.Error())
		}
	}

	return nil
}

func handleDelSudo(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	chatID := m.ChatID()

	// No args + no reply -> ask for user
	if m.Args() == "" && m.ReplyToMessageID() == 0 {
		_, err := m.ReplyText(c, F(chatID, "auth_no_user", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	// Extract target user
	targetID, err := utils.ExtractUser(c, m)
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "user_extract_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return err
	}

	// Cannot remove owner
	if targetID == config.OwnerID {
		_, err := m.ReplyText(c, F(chatID, "sudo_owner_remove_block"), nil)
		return err
	}

	// Fetch user info
	user, _ := c.GetUser(targetID)

	var uname string
	if user != nil {
		uname = mention(user, user.Id)
		if user.Usernames != nil && len(user.Usernames.ActiveUsernames) > 0 {
			uname = "@" + user.Usernames.ActiveUsernames[0]
		}
	} else {
		uname = "User"
	}
	idStr := strconv.FormatInt(targetID, 10)

	// Check if sudo
	exists, err := database.IsSudo(targetID)
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "sudo_check_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return err
	}

	if !exists {
		_, err := m.ReplyText(c, F(chatID, "sudo_not_exists", locales.Arg{
			"user": uname,
			"id":   idStr,
		}), nil)
		return err
	}

	// Reset that user's bot commands
	if err := c.DeleteCommands(
		&td.DeleteCommandsOpts{
			Scope: &td.BotCommandScopeChat{ChatId: targetID},
		},
	); err != nil {
		utils.Log.Error("Failed to reset sudo commands: " + err.Error())
	}

	// Delete from DB
	if err := database.RemoveSudo(targetID); err != nil {
		_, err := m.ReplyText(c, F(chatID, "sudo_remove_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return err
	}
	_, rerr :=

		// Success
		m.ReplyText(c, F(chatID, "sudo_remove_success", locales.Arg{
			"user": uname,
			"id":   idStr,
		}), nil)
	return rerr
}

func handleGetSudoers(c *td.Client, m *td.Message) error {
	chatID := m.ChatID()

	list, err := database.Sudoers()
	if err != nil {
		_, rerr := m.ReplyText(c, F(chatID, "sudo_list_fetch_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return rerr
	}

	_, err = m.ReplyRichMessage(c, sudoRich(c, chatID, list), nil)
	return err
}

func sudoRich(c *td.Client, chatID int64, sudoers []int64) *td.InputRichMessage {
	var b strings.Builder

	ownerID := config.OwnerID
	fmt.Fprintf(&b, "<h3>%s</h3>\n", F(chatID, "sudo_list_owner_hdr"))
	fmt.Fprintf(&b, "<aside>%s · <code>%d</code></aside>\n", formatRichUserCell(c, chatID, ownerID), ownerID)
	b.WriteString("<hr/>\n")
	fmt.Fprintf(&b, "<h4>%s</h4>\n", F(chatID, "sudo_list_header"))

	extra := make([]int64, 0, len(sudoers))
	for _, id := range sudoers {
		if id != ownerID {
			extra = append(extra, id)
		}
	}

	if len(extra) == 0 {
		fmt.Fprintf(&b, "<aside>%s</aside>\n", F(chatID, "sudo_list_no_extra"))
	} else {
		b.WriteString("<table bordered striped compact>\n")
		fmt.Fprintf(
			&b,
			"<tr><th>%s</th><th>%s</th><th>\U0001F5D1\uFE0F</th></tr>\n",
			F(chatID, "authlist_col_user"),
			F(chatID, "authlist_col_id"),
		)
		for _, id := range extra {
			fmt.Fprintf(
				&b,
				"<tr><td>%s</td><td><code>%d</code></td>"+
					"<td><tg-button type=\"callback_data\" style=\"danger\" data=\"sudodel:%d\">\u2a2f</tg-button></td></tr>\n",
				formatRichUserCell(c, chatID, id),
				id,
				id,
			)
		}
		b.WriteString("</table>\n")
		fmt.Fprintf(&b, "<footer>%s</footer>\n", F(chatID, "authlist_hint"))
	}

	return &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{Text: b.String()},
	}
}

func sudoDeleteHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId

	if u.SenderUserId != config.OwnerID {
		_ = u.Answer(c, F(chatID, "only_owner_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	parts := strings.Split(u.DataString(), ":")
	if len(parts) != 2 || parts[0] != "sudodel" {
		return nil
	}
	targetID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return nil
	}
	if targetID == config.OwnerID {
		_ = u.Answer(c, F(chatID, "sudo_owner_remove_block"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	if err := database.RemoveSudo(targetID); err != nil {
		_ = u.Answer(c, F(chatID, "sudo_remove_fail", locales.Arg{"error": err.Error()}), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	_ = u.Answer(c, F(chatID, "authlist_delete_success"), &td.CallbackAnswerOpts{ShowAlert: true})

	list, err := database.Sudoers()
	if err != nil {
		return nil
	}
	if msg, gerr := u.GetMessage(c); gerr == nil && msg != nil {
		_, _ = msg.EditRichMessage(c, sudoRich(c, chatID, list), nil)
	}
	return nil
}
