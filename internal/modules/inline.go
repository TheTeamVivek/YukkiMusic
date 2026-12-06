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
	"sync"
	"sync/atomic"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/database"
	"yukkimusic/internal/platforms"
	"yukkimusic/internal/utils"
)

const (
	maxInlineResults       = 10
	maxInlineURLs          = 2048
	inlineVidBotID   int64 = 90832338
)

var (
	inlineURLMu  sync.RWMutex
	inlineURLs   = make(map[string]string)
	inlineURLSeq atomic.Uint64
)

func storeInlineURL(rawURL string) string {
	token := strconv.FormatUint(inlineURLSeq.Add(1), 36)
	inlineURLMu.Lock()
	if len(inlineURLs) >= maxInlineURLs {
		clear(inlineURLs)
	}
	inlineURLs[token] = rawURL
	inlineURLMu.Unlock()
	return token
}

func lookupInlineURL(token string) (string, bool) {
	inlineURLMu.RLock()
	u, ok := inlineURLs[token]
	inlineURLMu.RUnlock()
	return u, ok
}

func isHTTPURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func inlineQueryHandler(c *td.Client, u *td.UpdateNewInlineQuery) error {
	query := strings.TrimSpace(u.Query)
	if query == "" {
		return answerInlineIntro(c, u)
	}

	if isHTTPURL(query) {
		return answerInlineURL(c, u, query)
	}

	tracks, err := platforms.SearchYouTube(query)
	if err != nil || len(tracks) == 0 {
		return answerInlineNotFound(c, u, "No matching YouTube tracks found.")
	}

	results := buildInlineTrackResults(tracks, maxInlineResults)
	if err := u.Answer(c, results, &td.AnswerInlineQueryOpts{
		CacheTime: 60,
	}); err != nil {
		utils.Log.Debugf("[inline] AnswerInlineQuery failed: %v", err)
	}
	return nil
}

func answerInlineURL(c *td.Client, u *td.UpdateNewInlineQuery, rawURL string) error {
	tracks, err := platforms.ResolveURL(rawURL)
	if err != nil || len(tracks) == 0 {
		return answerInlineNotFound(c, u, "Nothing found for this URL.")
	}

	results := make([]td.InputInlineQueryResult, 0, maxInlineResults)
	if len(tracks) > 1 {
		var thumb string
		if tracks[0] != nil {
			thumb = utils.CleanURL(tracks[0].Artwork)
		}
		firstTitle := ""
		if tracks[0] != nil && tracks[0].Title != "" {
			firstTitle = " — " + tracks[0].Title
		}
		results = append(results, &td.InputInlineQueryResultArticle{
			Id:              "playlist",
			Title:           fmt.Sprintf("📜 Playlist (%d tracks)%s", len(tracks), firstTitle),
			Description:     "Tap to send playlist URL",
			Url:             rawURL,
			ThumbnailUrl:    thumb,
			ThumbnailWidth:  480,
			ThumbnailHeight: 360,
			InputMessageContent: &td.InputMessageText{
				Text: &td.FormattedText{Text: rawURL},
			},
		})
	}

	remaining := maxInlineResults - len(results)
	results = append(results, buildInlineTrackResults(tracks, remaining)...)

	if err := u.Answer(c, results, &td.AnswerInlineQueryOpts{
		CacheTime: 60,
	}); err != nil {
		utils.Log.Debugf("[inline] AnswerInlineQuery URL failed: %v", err)
	}
	return nil
}

func answerInlineNotFound(c *td.Client, u *td.UpdateNewInlineQuery, desc string) error {
	htmlText := fmt.Sprintf(
		"<h3>❌ Nothing Found</h3>\n<aside>%s</aside>",
		utils.EscapeHTML(desc),
	)
	results := []td.InputInlineQueryResult{
		&td.InputInlineQueryResultArticle{
			Id:          "notfound",
			Title:       "❌ Nothing found",
			Description: desc,
			InputMessageContent: &td.InputMessageRichMessage{
				Message: &td.InputRichMessage{
					Source: &td.RichMessageSourceHtml{Text: htmlText},
				},
			},
		},
	}
	if err := u.Answer(c, results, &td.AnswerInlineQueryOpts{
		CacheTime: 10,
	}); err != nil {
		utils.Log.Debugf("[inline] AnswerInlineQuery notfound failed: %v", err)
	}
	return nil
}

func buildInlineTrackResults(tracks []*state.Track, limit int) []td.InputInlineQueryResult {
	n := min(len(tracks), limit)
	results := make([]td.InputInlineQueryResult, 0, n)
	for i := range n {
		t := tracks[i]
		if t == nil || t.URL == "" {
			continue
		}

		id := t.ID
		if id == "" {
			id = strconv.Itoa(i)
		}

		title := t.Title
		if title == "" {
			title = "Untitled Track"
		}

		desc := fmt.Sprintf("⏱️ %s • 🎵 %s", utils.FormatDuration(t.Duration), t.Source)
		if t.Duration <= 0 {
			desc = fmt.Sprintf("🔴 Live • 🎵 %s", t.Source)
		}

		results = append(results, &td.InputInlineQueryResultArticle{
			Id:              id,
			Title:           title,
			Description:     desc,
			Url:             t.URL,
			ThumbnailUrl:    utils.CleanURL(t.Artwork),
			ThumbnailWidth:  480,
			ThumbnailHeight: 360,
			InputMessageContent: &td.InputMessageText{
				Text: &td.FormattedText{Text: t.URL},
			},
		})
	}
	return results
}

func answerInlineIntro(c *td.Client, u *td.UpdateNewInlineQuery) error {
	me := c.Me()
	botName := "YukkiMusic"
	username := ""
	if me != nil {
		if me.FirstName != "" {
			botName = me.FirstName
		}
		if me.Usernames != nil && len(me.Usernames.ActiveUsernames) > 0 {
			username = me.Usernames.ActiveUsernames[0]
		}
	}

	handle := "@" + username
	if username == "" {
		handle = botName
	}

	introHTML := fmt.Sprintf(
		"<h3>🎵 %s</h3>\n"+
			"<aside><i>High-performance music &amp; video streaming bot for Telegram voice chats.</i></aside>\n"+
			"<table bordered striped compact>\n"+
			"<tr><td><b>🔎 Inline Search</b></td><td><code>%s &lt;song or URL&gt;</code></td></tr>\n"+
			"<tr><td><b>▶️ Voice Chat</b></td><td><code>/play &lt;song or URL&gt;</code></td></tr>\n"+
			"<tr><td><b>📜 Playlists</b></td><td>YouTube, Spotify &amp; more</td></tr>\n"+
			"</table>\n"+
			"<footer>Add me to a group, start a voice chat, and enjoy!</footer>",
		utils.EscapeHTML(botName),
		utils.EscapeHTML(handle),
	)

	var thumb string
	if startImg := config.StartImage(); strings.HasPrefix(startImg, "http://") || strings.HasPrefix(startImg, "https://") {
		thumb = startImg
	}

	var kb *td.ReplyMarkupInlineKeyboard
	if username != "" {
		kb = &td.ReplyMarkupInlineKeyboard{
			Rows: [][]td.InlineKeyboardButton{
				{
					{
						Text: "➕ Add Me to Group",
						Type: &td.InlineKeyboardButtonTypeUrl{
							Url: "https://t.me/" + username + "?startgroup=true",
						},
					},
					{
						Text: "🔎 Search Song",
						Type: &td.InlineKeyboardButtonTypeSwitchInline{
							Query:      "",
							TargetChat: &td.TargetChatCurrent{},
						},
					},
				},
			},
		}
	}

	results := []td.InputInlineQueryResult{
		&td.InputInlineQueryResultArticle{
			Id:           "intro",
			Title:        botName + " — Music & Video Streamer",
			Description:  "Type a song name or URL, or tap to introduce the bot.",
			ThumbnailUrl: thumb,
			ReplyMarkup:  kb,
			InputMessageContent: &td.InputMessageRichMessage{
				Message: &td.InputRichMessage{
					Source: &td.RichMessageSourceHtml{Text: introHTML},
				},
			},
		},
	}

	if err := u.Answer(c, results, &td.AnswerInlineQueryOpts{
		CacheTime: 300,
	}); err != nil {
		utils.Log.Debugf("[inline] AnswerInlineQuery intro failed: %v", err)
	}
	return nil
}

func inlineViaBotMessageHandler(c *td.Client, u *td.UpdateNewMessage) error {
	m := u.Message
	if m == nil || m.ChatId >= 0 || m.SendingState != nil {
		return td.ContinueGroups
	}

	me := c.Me()
	if me == nil || (m.ViaBotUserId != me.Id && m.ViaBotUserId != inlineVidBotID) {
		return td.ContinueGroups
	}

	senderID := m.SenderID()
	if senderID <= 0 {
		return td.ContinueGroups
	}

	rawURL := strings.TrimSpace(m.Text())
	if !isHTTPURL(rawURL) {
		if urls, _ := utils.ExtractURLs(c, m); len(urls) > 0 {
			rawURL = urls[0]
		}
	}
	if !isHTTPURL(rawURL) || !platforms.IsSupportedURL(rawURL) {
		return td.ContinueGroups
	}

	if blocked, _ := database.IsBlacklistedChat(m.ChatId); blocked {
		return td.ContinueGroups
	}
	if blocked, _ := database.IsBlacklistedUser(senderID); blocked {
		return td.ContinueGroups
	}

	var target string
	if videoID := platforms.ExtractYouTubeID(rawURL); videoID != "" {
		target = "yt:" + videoID
	} else {
		target = "u:" + storeInlineURL(rawURL)
	}

	markup := &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				{
					Text: F(m.ChatId, "CLOSE_BTN"),
					Type: &td.InlineKeyboardButtonTypeCallback{
						Data: []byte(fmt.Sprintf("icls:%d", senderID)),
					},
				},
				{
					Text: "▶️ Play",
					Type: &td.InlineKeyboardButtonTypeCallback{
						Data: []byte(fmt.Sprintf("iplay:%d:%s", senderID, target)),
					},
				},
			},
		},
	}

	if _, err := m.ReplyRichMessageHTML(
		c,
		"<h3>🎵 Ready to Play</h3>\n<aside>Tap <b>Play</b> below to stream this track in the voice chat.</aside>",
		&td.SendRichTextOpts{
			SendMessageOpts: td.SendMessageOpts{ReplyMarkup: markup},
		},
	); err != nil {
		utils.Log.Errorf("[inline] Failed to reply with Play button in chat %d: %v", m.ChatId, err)
	}
	return td.ContinueGroups
}

func inlinePlayCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	parts := strings.SplitN(u.DataString(), ":", 4)
	if len(parts) != 4 {
		return nil
	}

	ownerID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || ownerID <= 0 {
		return nil
	}

	if u.SenderUserId != ownerID {
		_ = u.Answer(c, "⚠️ Only the user who shared this track can tap Play.", &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	var targetURL string
	switch parts[2] {
	case "yt":
		if parts[3] != "" {
			targetURL = "https://www.youtube.com/watch?v=" + parts[3]
		}
	case "u":
		targetURL, _ = lookupInlineURL(parts[3])
	}
	if targetURL == "" {
		_ = u.Answer(c, "⚠️ This inline track link has expired. Please share it again.", &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	_ = u.Answer(c, "▶️ Starting playback...", nil)

	chatID := u.ChatId
	statusMsg, _ := u.GetMessage(c)

	var replyToID int64
	if statusMsg != nil {
		replyToID = statusMsg.ReplyToMessageID()
	}

	synthetic := &td.Message{
		Id:       replyToID,
		ChatId:   chatID,
		SenderId: &td.MessageSenderUser{UserId: u.SenderUserId},
		Content: &td.MessageText{
			Text: &td.FormattedText{Text: "/play " + targetURL},
		},
	}

	p := &playReq{
		c:      c,
		m:      synthetic,
		chatID: chatID,
		status: statusMsg,
	}
	for _, step := range []func() error{p.allow, p.prepare, p.fetch, p.admit, p.start} {
		if err := step(); err != nil {
			p.fail(err)
			return p.cause
		}
	}
	return nil
}

func inlineCloseCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	parts := strings.SplitN(u.DataString(), ":", 2)
	if len(parts) != 2 {
		return nil
	}

	ownerID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return nil
	}

	if u.SenderUserId != ownerID {
		if isAdmin, _ := utils.IsChatAdmin(c, u.ChatId, u.SenderUserId); !isAdmin {
			_ = u.Answer(c, "⚠️ Only the sender or a chat admin can close this.", &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
	}

	_ = u.Answer(c, "", nil)
	if msg, err := u.GetMessage(c); err == nil && msg != nil {
		_ = msg.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
	}
	return nil
}
