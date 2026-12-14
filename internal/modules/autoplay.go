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
	"context"
	"errors"
	"math/rand"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/platforms"
	"yukkimusic/internal/utils"
)

var errNoRoom = errors.New("no active room")

func init() {
	helpTexts["/autoplay"] = `<aside>Keep music going automatically with YouTube recommendations after the queue finishes.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/autoplay</code></td><td>Open toggle panel for group VC</td></tr>
<tr><td><code>/autoplay enable</code></td><td>Turn autoplay on</td></tr>
<tr><td><code>/autoplay disable</code></td><td>Turn autoplay off</td></tr>
<tr><td><code>/cautoplay</code></td><td>Toggle autoplay for the linked channel VC</td></tr>
</table>
<h4>💡 How It Works</h4>
<ul>
<li>Picks similar tracks based on the last played song and avoids repeating tracks already in the queue.</li>
<li>Resets automatically when playback stops or the room closes.</li>
</ul>`
	helpTexts["/cautoplay"] = helpTexts["/autoplay"]

	dashboards["autoplay"] = newAutoplayDashboard(false)
	dashboards["cautoplay"] = newAutoplayDashboard(true)
}

func newAutoplayDashboard(cplay bool) dashboardDef {
	return dashboardDef{
		title:       func(chatID int64) string { return F(chatID, "autoplay_title") },
		description: func(chatID int64) string { return F(chatID, "autoplay_desc") },
		canUse: func(c *td.Client, u *td.UpdateNewCallbackQuery) bool {
			if !canUseAdminCallback(c, u) {
				return false
			}
			r, err := getEffectiveRoom(u.ChatId, cplay)
			if err != nil || !r.Active() {
				msg := F(u.ChatId, "room_no_active")
				if err != nil {
					msg = err.Error()
				}
				u.Answer(c, msg, &td.CallbackAnswerOpts{ShowAlert: true})
				return false
			}
			return true
		},
		get: func(chatID int64) (bool, error) {
			r, err := getEffectiveRoom(chatID, cplay)
			if err != nil {
				return false, errNoRoom
			}
			return r.Autoplay(), nil
		},
		set: func(chatID int64, on bool) error {
			r, err := getEffectiveRoom(chatID, cplay)
			if err != nil {
				return errNoRoom
			}
			r.SetAutoplay(on)
			return nil
		},
	}
}

func autoplayHandler(c *td.Client, m *td.Message) error {
	return handleAutoplay(c, m, false)
}

func cautoplayHandler(c *td.Client, m *td.Message) error {
	return handleAutoplay(c, m, true)
}

func handleAutoplay(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}

	chatID := m.ChatID()
	r, err := getEffectiveRoom(chatID, cplay)
	if err != nil {
		_, rerr := m.ReplyText(c, err.Error(), nil)
		return rerr
	}
	if !r.Active() {
		_, err := m.ReplyText(c, F(chatID, "room_no_active"), nil)
		return err
	}

	if args := strings.Fields(m.Text()); len(args) > 1 {
		if enabled, err := utils.ParseBool(args[1]); err == nil && enabled != r.Autoplay() {
			r.SetAutoplay(enabled)
		}
	}

	name := "autoplay"
	if cplay {
		name = "cautoplay"
	}
	return sendDashboard(c, m, name)
}

// pickAutoplayTracks returns shuffled, unseen recommended tracks to keep
// playback going once the user queue is empty.
func pickAutoplayTracks(r *core.Room, last *state.Track) []*state.Track {
	if r == nil || last == nil || !r.Autoplay() {
		return nil
	}

	maxHistory := max(config.QueueLimit, 25)
	if r.AutoplayHistoryLen() >= maxHistory {
		utils.Log.Infof("[autoplay] reached history limit (%d) in chat %d", maxHistory, r.ChatID)
		return nil
	}

	limit := config.QueueLimit
	if limit <= 0 {
		limit = 10
	}

	raw, err := platforms.AutoplayTracks(last, limit)
	if err != nil || len(raw) == 0 {
		utils.Log.Warnf("[autoplay] no recommendations for %s: %v", last.ID, err)
		return nil
	}

	seen := make(map[string]struct{}, limit+1)
	if last.ID != "" {
		seen[last.ID] = struct{}{}
	}
	for _, t := range r.Queue() {
		if t == nil {
			continue
		}
		seen[t.ID] = struct{}{}
		seen[t.URL] = struct{}{}
	}

	requester := F(r.ControlChatID, "autoplay_requester")
	candidates := make([]*state.Track, 0, len(raw))
	for _, t := range raw {
		if t == nil || t.ID == "" || t.Duration <= 0 {
			continue
		}
		if config.DurationLimit > 0 && t.Duration > config.DurationLimit {
			continue
		}
		if _, dup := seen[t.ID]; dup || r.HasAutoplayHistory(t.ID) {
			continue
		}
		t.Requester = requester
		candidates = append(candidates, t)
	}

	if len(candidates) == 0 {
		utils.Log.Infof("[autoplay] all %d recommendations were filtered", len(raw))
		return nil
	}

	rand.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})
	return candidates
}

// downloadAutoplayTrack tries up to 3 recommended candidates until one
// downloads cleanly, recording played IDs in the room's autoplay history.
func downloadAutoplayTrack(
	ctx context.Context,
	r *core.Room,
	candidates []*state.Track,
	statusMsg *td.Message,
) (*state.Track, string, error) {
	if cur := r.Track(); cur != nil && cur.ID != "" {
		r.AddAutoplayHistory(cur.ID)
	}

	attempts := min(len(candidates), 3)
	var lastErr error
	for _, t := range candidates[:attempts] {
		path, err := platforms.Download(ctx, t, statusMsg)
		if err == nil {
			r.AddAutoplayHistory(t.ID)
			return t, path, nil
		}
		lastErr = err
		utils.Log.Warnf("[autoplay] download failed for %s: %v", t.ID, err)
	}
	return nil, "", lastErr
}

func autoplayStatusText(chatID int64, t *state.Track) string {
	return F(chatID, "stream_autoplay_next", locales.Arg{
		"title": utils.EscapeHTML(utils.ShortTitle(t.Title, 25)),
	})
}
