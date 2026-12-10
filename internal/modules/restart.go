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
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/restart"] = `<aside>Cleanly shut down all active voice chats, wipe temporary downloaded media, and restart the bot process.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/restart</code></td><td>Restart the bot (asks for confirmation if a stream is active)</td></tr>
</table>
<h4>⚙️ Behavior</h4>
<ul>
<li>Notifies active voice chats before stopping playback</li>
<li>Deletes cached temporary download files to free disk space</li>
<li>Re-launches the bot process and reloads state</li>
</ul>
<footer>Owner only.</footer>`
}

func handleRestart(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	chatID := m.ChatID()
	r, ok := getActiveRoomForChat(chatID)
	if ok && r.Track() != nil {
		_, err := m.ReplyText(c, F(chatID, "restart_confirm_running"), &td.SendMessageOpts{
			ReplyMarkup: core.GetRestartConfirmMarkup(chatID),
		})
		return err
	}
	return performRestart(c, m, chatID)
}

func performRestart(c *td.Client, m *td.Message, chatID int64) error {
	statusMsg, err := m.ReplyText(c, F(chatID, "restart"), nil)
	if err != nil {
		utils.Log.Error("Failed to send restart message: " + err.Error())
	}
	return executeRestart(c, chatID, statusMsg)
}

func getActiveRoomForChat(chatID int64) (*core.Room, bool) {
	r, ok := core.Rooms.Get(chatID)
	if !ok || !r.Active() || r.Track() == nil {
		return nil, false
	}
	return r, true
}

func restartConfirmHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId

	if u.SenderUserId != config.OwnerID {
		_ = u.Answer(c, F(chatID, "only_owner"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	action := strings.TrimPrefix(u.DataString(), "restart:")
	switch action {
	case "bot":
		_ = u.Answer(c, F(chatID, "restart_confirm_bot"), nil)
		statusMsg, _ := u.EditMessageText(c, F(chatID, "restart"), nil)
		return executeRestart(c, chatID, statusMsg)
	case "replay":
		r, ok := getActiveRoomForChat(chatID)
		if !ok {
			_ = u.Answer(c, F(chatID, "room_no_active"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		if err := r.Replay(); err != nil {
			_ = u.Answer(c, F(chatID, "replay_failed", locales.Arg{"error": err}), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		_, _ = u.EditMessageText(c, F(chatID, "restart_confirm_replay_done"), nil)
		_ = u.Answer(c, F(chatID, "restart_confirm_replay_done"), &td.CallbackAnswerOpts{ShowAlert: true})
	}

	return nil
}

func executeRestart(
	c *td.Client,
	chatID int64,
	statusMsg *td.Message,
) error {
	exePath, err := os.Executable()
	if err != nil {
		utils.EOR(c, statusMsg, F(chatID, "restart_exepath_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return nil
	}

	exePath, err = filepath.EvalSymlinks(exePath)
	if err != nil {
		utils.EOR(c, statusMsg, F(chatID, "restart_symlink_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
		return nil
	}

	for roomChatID := range core.Rooms.All() {
		core.Rooms.Delete(roomChatID)
		if _, err := c.SendMessage(roomChatID, F(roomChatID, "restart_service", locales.Arg{
			"bot": mention(c.Me(), c.Me().Id),
		}), nil); err != nil {
			return err
		}
		time.Sleep(time.Second)
	}

	utils.EOR(c, statusMsg, F(chatID, "restart_initiated"), nil)

	_ = os.RemoveAll("downloads")
	_ = os.RemoveAll("cache")

	if err := syscall.Exec(exePath, os.Args, os.Environ()); err != nil {
		utils.EOR(c, statusMsg, F(chatID, "restart_fail", locales.Arg{
			"error": err.Error(),
		}), nil)
	}

	return nil
}
