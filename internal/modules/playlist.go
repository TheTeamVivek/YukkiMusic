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
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/database"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/platforms"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/playlist"] = fmt.Sprintf(`<aside>Browse your personal playlists, inspect tracks, remove songs, or grab shareable playlist IDs.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/playlist</code></td><td>List all your playlists</td></tr>
<tr><td><code>/playlist pl_&lt;id&gt;</code></td><td>Open any playlist by ID (shareable!)</td></tr>
</table>
<h4>💡 Tips</h4>
<ul>
<li>Play your default list anytime with <code>/play favorites</code> (or <code>my_favorites</code>, <code>pl_fav</code>).</li>
<li>Play any specific playlist with <code>/play pl_&lt;id&gt;</code> or <code>/vplay pl_&lt;id&gt;</code>.</li>
<li>Limits: up to <b>%d playlists</b> per user, <b>%d tracks</b> per playlist.</li>
</ul>`, config.MaxPlaylistsPerUser, config.MaxTracksPerPlaylist)

	helpTexts["/myplaylist"] = helpTexts["/playlist"]
	helpTexts["/myplaylists"] = helpTexts["/playlist"]

	helpTexts["/createplaylist"] = fmt.Sprintf(`<aside>Create a new personal playlist with any name (spaces supported).</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/createplaylist &lt;name&gt;</code></td><td>Create a playlist (max %d per user)</td></tr>
</table>
<footer>You'll get a unique <code>pl_...</code> ID to add tracks or share with others.</footer>`, config.MaxPlaylistsPerUser)

	helpTexts["/addplaylist"] = `<aside>Save songs or entire YouTube/Spotify playlist URLs to your playlists.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/addplaylist</code></td><td>Save the currently playing VC song to Favorites</td></tr>
<tr><td><code>/addplaylist &lt;song or url&gt;</code></td><td>Add to your default Favorites playlist</td></tr>
<tr><td><code>/addplaylist pl_&lt;id&gt; &lt;song or url&gt;</code></td><td>Add to a specific playlist by ID</td></tr>
</table>
<footer>Tip: You can also tap the <b>+</b> button on the live player to quick-save to Favorites. Telegram files &amp; direct stream URLs cannot be saved.</footer>`

	helpTexts["/delplaylist"] = `<aside>Remove individual tracks or delete an entire playlist.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/delplaylist</code></td><td>Open interactive deletion menu</td></tr>
<tr><td><code>/delplaylist pl_&lt;id&gt;</code></td><td>Manage or delete a specific playlist</td></tr>
</table>`
}

func isPlaylistAllowedSource(src state.PlatformName) bool {
	return src != platforms.PlatformTelegram && src != platforms.PlatformDirectStream
}

func playlistHandler(c *td.Client, m *td.Message) error {
	userID := m.SenderID()
	if userID <= 0 {
		return nil
	}
	chatID := m.ChatID()

	args := strings.TrimSpace(m.Args())
	if args == "" {
		return sendPlaylistList(c, m, userID)
	}

	pl, err := database.GetPlaylist(args)
	if err != nil {
		_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_not_found"), nil)
		return rerr
	}

	text, markup := renderPlaylistView(chatID, userID, pl)
	_, err = m.ReplyRichMessageHTML(c, text, &td.SendRichTextOpts{
		SendMessageOpts: td.SendMessageOpts{ReplyMarkup: markup},
	})
	return err
}

func sendPlaylistList(c *td.Client, m *td.Message, userID int64) error {
	chatID := m.ChatID()
	list, err := database.GetUserPlaylists(userID)
	if err != nil {
		_, rerr := m.ReplyText(c, F(chatID, "playlist_fetch_fail"), nil)
		return rerr
	}
	text, markup := renderPlaylistList(chatID, userID, list)
	_, err = m.ReplyRichMessageHTML(c, text, &td.SendRichTextOpts{
		SendMessageOpts: td.SendMessageOpts{ReplyMarkup: markup},
	})
	return err
}

func createPlaylistHandler(c *td.Client, m *td.Message) error {
	userID := m.SenderID()
	if userID <= 0 {
		return nil
	}
	chatID := m.ChatID()

	name := strings.TrimSpace(m.Args())
	if name == "" {
		_, err := m.ReplyRichMessageHTML(c, F(chatID, "playlist_create_usage"), nil)
		return err
	}

	pl, err := database.CreatePlaylist(userID, name)
	switch {
	case errors.Is(err, database.ErrPlaylistLimit):
		_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_limit_reached", locales.Arg{"max": config.MaxPlaylistsPerUser}), nil)
		return rerr
	case err != nil:
		_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_create_fail"), nil)
		return rerr
	}

	_, err = m.ReplyRichMessageHTML(c, F(chatID, "playlist_created", locales.Arg{
		"name": html.EscapeString(pl.Name),
		"id":   pl.ID,
	}), nil)
	return err
}

func addPlaylistHandler(c *td.Client, m *td.Message) error {
	userID := m.SenderID()
	if userID <= 0 {
		return nil
	}
	chatID := m.ChatID()

	rawArgs := strings.TrimSpace(m.Args())
	var (
		targetPL *database.Playlist
		tracks   []*state.Track
		err      error
	)

	if rawArgs == "" {
		if chatID < 0 {
			if r, ok := core.Rooms.Get(chatID); ok && r.Active() && r.Track() != nil {
				tracks = []*state.Track{r.Track()}
			}
		}
		if len(tracks) == 0 {
			_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_add_usage"), nil)
			return rerr
		}
		targetPL, err = database.GetOrCreateDefaultPlaylist(userID)
		if err != nil {
			_, rerr := m.ReplyText(c, F(chatID, "playlist_fetch_fail"), nil)
			return rerr
		}
	} else {
		fields := strings.SplitN(rawArgs, " ", 2)
		songQuery := rawArgs
		if len(fields) == 2 && strings.HasPrefix(strings.ToLower(fields[0]), "pl_") {
			found, ferr := database.GetPlaylist(fields[0])
			if ferr != nil || found.UserID != userID {
				_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_not_found"), nil)
				return rerr
			}
			targetPL = found
			songQuery = strings.TrimSpace(fields[1])
		}
		if targetPL == nil {
			targetPL, err = database.GetOrCreateDefaultPlaylist(userID)
			if err != nil {
				_, rerr := m.ReplyText(c, F(chatID, "playlist_fetch_fail"), nil)
				return rerr
			}
		}

		if isHTTPURL(songQuery) {
			tracks, err = platforms.ResolveURL(songQuery)
		} else {
			tracks, err = platforms.SearchYouTube(songQuery, 1)
		}
		if err != nil || len(tracks) == 0 {
			_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_no_tracks_found"), nil)
			return rerr
		}
	}

	var (
		added      int
		skippedDup int
		skippedSrc int
		hitLimit   bool
		lastAdded  string
	)
	for _, t := range tracks {
		if t == nil || t.URL == "" {
			continue
		}
		if !isPlaylistAllowedSource(t.Source) {
			skippedSrc++
			continue
		}
		ok, aerr := database.AddTrackToPlaylist(targetPL.ID, userID, toPlaylistTrack(t))
		if errors.Is(aerr, database.ErrPlaylistTrackLimit) {
			hitLimit = true
			break
		}
		if aerr != nil {
			continue
		}
		if ok {
			added++
			lastAdded = t.Title
		} else {
			skippedDup++
		}
	}

	if added == 0 {
		switch {
		case hitLimit:
			_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_full", locales.Arg{
				"name": html.EscapeString(targetPL.Name),
				"max":  config.MaxTracksPerPlaylist,
			}), nil)
			return rerr
		case skippedSrc > 0 && skippedDup == 0:
			_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_unsupported_source"), nil)
			return rerr
		case skippedDup > 0:
			_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_already_in", locales.Arg{
				"name": html.EscapeString(targetPL.Name),
			}), nil)
			return rerr
		default:
			_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_add_fail"), nil)
			return rerr
		}
	}

	note := ""
	if hitLimit {
		note = F(chatID, "playlist_limit_note", locales.Arg{"max": config.MaxTracksPerPlaylist})
	}
	item := F(chatID, "playlist_tracks_added", locales.Arg{"count": added})
	if added == 1 {
		item = fmt.Sprintf("<b>%s</b>", html.EscapeString(utils.ShortTitle(lastAdded, 45)))
	}
	_, err = m.ReplyRichMessageHTML(c, F(chatID, "playlist_saved", locales.Arg{
		"item": item,
		"name": html.EscapeString(targetPL.Name),
		"id":   targetPL.ID,
		"note": note,
	}), nil)
	return err
}

func delPlaylistHandler(c *td.Client, m *td.Message) error {
	userID := m.SenderID()
	if userID <= 0 {
		return nil
	}
	chatID := m.ChatID()

	args := strings.TrimSpace(m.Args())
	if args == "" {
		return sendPlaylistList(c, m, userID)
	}

	pl, err := database.GetPlaylist(args)
	if err != nil || pl.UserID != userID {
		_, rerr := m.ReplyRichMessageHTML(c, F(chatID, "playlist_not_found"), nil)
		return rerr
	}

	text, markup := renderPlaylistView(chatID, userID, pl)
	_, err = m.ReplyRichMessageHTML(c, text, &td.SendRichTextOpts{
		SendMessageOpts: td.SendMessageOpts{ReplyMarkup: markup},
	})
	return err
}

func playlistCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	parts := strings.Split(u.DataString(), ":")
	if len(parts) < 3 {
		return nil
	}

	chatID := u.ChatId
	action := parts[1]
	switch action {
	case "addcur":
		roomID, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return nil
		}
		r, ok := core.Rooms.Get(roomID)
		if !ok || !r.Active() || r.Track() == nil {
			_ = u.Answer(c, F(chatID, "room_not_active_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		t := r.Track()
		if !isPlaylistAllowedSource(t.Source) {
			_ = u.Answer(c, F(chatID, "playlist_unsupported_source"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		pl, err := database.GetOrCreateDefaultPlaylist(u.SenderUserId)
		if err != nil {
			_ = u.Answer(c, F(chatID, "playlist_fetch_fail"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		added, err := database.AddTrackToPlaylist(pl.ID, u.SenderUserId, toPlaylistTrack(t))
		switch {
		case errors.Is(err, database.ErrPlaylistTrackLimit):
			_ = u.Answer(c, F(chatID, "playlist_full", locales.Arg{"name": pl.Name, "max": config.MaxTracksPerPlaylist}), &td.CallbackAnswerOpts{ShowAlert: true})
		case err != nil:
			_ = u.Answer(c, F(chatID, "playlist_add_fail"), &td.CallbackAnswerOpts{ShowAlert: true})
		case !added:
			_ = u.Answer(c, F(chatID, "playlist_already_in", locales.Arg{"name": pl.Name}), &td.CallbackAnswerOpts{ShowAlert: true})
		default:
			_ = u.Answer(c, F(chatID, "playlist_saved_cb", locales.Arg{
				"title": utils.ShortTitle(t.Title, 30),
				"name":  pl.Name,
			}), &td.CallbackAnswerOpts{ShowAlert: true})
		}
		return nil

	case "cls":
		ownerID, _ := strconv.ParseInt(parts[2], 10, 64)
		if ownerID != 0 && u.SenderUserId != ownerID {
			_ = u.Answer(c, F(chatID, "playlist_owner_only"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		_ = u.Answer(c, "", nil)
		if msg, err := u.GetMessage(c); err == nil && msg != nil {
			_ = msg.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
		}
		return nil

	case "list":
		ownerID, _ := strconv.ParseInt(parts[2], 10, 64)
		if ownerID != 0 && u.SenderUserId != ownerID {
			_ = u.Answer(c, F(chatID, "playlist_owner_only"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		list, err := database.GetUserPlaylists(ownerID)
		if err != nil {
			_ = u.Answer(c, F(chatID, "playlist_fetch_fail"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		_ = u.Answer(c, "", nil)
		text, markup := renderPlaylistList(chatID, ownerID, list)
		_, _ = c.EditRichMessageHTML(chatID, u.MessageId, text, &td.EditRichTextOpts{ReplyMarkup: markup})
		return nil

	case "view", "delconfirm", "delall":
		if len(parts) < 4 {
			return nil
		}
		plID := parts[2]
		ownerID, _ := strconv.ParseInt(parts[3], 10, 64)
		if ownerID != 0 && u.SenderUserId != ownerID {
			_ = u.Answer(c, F(chatID, "playlist_owner_only"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		if action == "delall" {
			if err := database.DeletePlaylist(plID, ownerID); err != nil {
				_ = u.Answer(c, F(chatID, "playlist_delete_fail_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
				return nil
			}
			_ = u.Answer(c, F(chatID, "playlist_deleted_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			list, _ := database.GetUserPlaylists(ownerID)
			text, markup := renderPlaylistList(chatID, ownerID, list)
			_, _ = c.EditRichMessageHTML(chatID, u.MessageId, text, &td.EditRichTextOpts{ReplyMarkup: markup})
			return nil
		}

		pl, err := database.GetPlaylist(plID)
		if err != nil {
			_ = u.Answer(c, F(chatID, "playlist_not_found_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		_ = u.Answer(c, "", nil)
		if action == "delconfirm" {
			text := renderPlaylistDeleteConfirm(chatID, pl, ownerID)
			_, _ = c.EditRichMessageHTML(chatID, u.MessageId, text, nil)
			return nil
		}
		text, markup := renderPlaylistView(chatID, ownerID, pl)
		_, _ = c.EditRichMessageHTML(chatID, u.MessageId, text, &td.EditRichTextOpts{ReplyMarkup: markup})
		return nil

	case "rm":
		if len(parts) < 5 {
			return nil
		}
		plID := parts[2]
		token := parts[3]
		ownerID, _ := strconv.ParseInt(parts[4], 10, 64)
		if ownerID != 0 && u.SenderUserId != ownerID {
			_ = u.Answer(c, F(chatID, "playlist_owner_only"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		pl, err := database.GetPlaylist(plID)
		if err != nil {
			_ = u.Answer(c, F(chatID, "playlist_not_found_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		var target *database.PlaylistTrack
		for i := range pl.Tracks {
			if playlistTrackToken(pl.Tracks[i]) == token {
				target = &pl.Tracks[i]
				break
			}
		}
		if target == nil {
			_ = u.Answer(c, F(chatID, "playlist_track_not_found_cb"), nil)
			return nil
		}
		key := target.ID
		if key == "" {
			key = target.URL
		}
		if _, err := database.RemoveTrackFromPlaylist(plID, ownerID, key); err != nil {
			_ = u.Answer(c, F(chatID, "playlist_track_remove_fail_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
			return nil
		}
		_ = u.Answer(c, F(chatID, "playlist_track_removed_cb"), nil)
		pl, _ = database.GetPlaylist(plID)
		if pl != nil {
			text, markup := renderPlaylistView(chatID, ownerID, pl)
			_, _ = c.EditRichMessageHTML(chatID, u.MessageId, text, &td.EditRichTextOpts{ReplyMarkup: markup})
		}
		return nil
	}

	return nil
}

func renderPlaylistList(chatID, userID int64, list []*database.Playlist) (string, *td.ReplyMarkupInlineKeyboard) {
	if len(list) == 0 {
		return F(chatID, "playlist_list_empty"), &td.ReplyMarkupInlineKeyboard{
			Rows: [][]td.InlineKeyboardButton{{core.DataBtnT(chatID, "CLOSE_BTN", fmt.Sprintf("pl:cls:%d", userID))}},
		}
	}

	var tableRows strings.Builder
	var rows [][]td.InlineKeyboardButton
	for _, pl := range list {
		fmt.Fprintf(&tableRows, "<tr><td><b>%s</b></td><td><code>%d/%d</code></td><td><code>%s</code></td></tr>\n",
			html.EscapeString(pl.Name), len(pl.Tracks), config.MaxTracksPerPlaylist, pl.ID)
		rows = append(rows, []td.InlineKeyboardButton{
			cbBtn(fmt.Sprintf("🎧 %s (%d)", utils.ShortTitle(pl.Name, 20), len(pl.Tracks)), fmt.Sprintf("pl:view:%s:%d", pl.ID, userID)),
		})
	}
	text := F(chatID, "playlist_list", locales.Arg{
		"rows":  tableRows.String(),
		"count": len(list),
		"max":   config.MaxPlaylistsPerUser,
	})
	rows = append(rows, []td.InlineKeyboardButton{core.DataBtnT(chatID, "CLOSE_BTN", fmt.Sprintf("pl:cls:%d", userID))})
	return text, &td.ReplyMarkupInlineKeyboard{Rows: rows}
}

func renderPlaylistView(chatID, userID int64, pl *database.Playlist) (string, *td.ReplyMarkupInlineKeyboard) {
	var b strings.Builder
	fmt.Fprintf(&b, "<h3>🎵 %s</h3>\n", html.EscapeString(pl.Name))
	fmt.Fprintf(&b, "<aside>ID: <code>%s</code> · <b>%d / %d</b></aside>\n", pl.ID, len(pl.Tracks), config.MaxTracksPerPlaylist)

	isOwner := pl.UserID == userID
	if len(pl.Tracks) > 0 {
		b.WriteString("<details open>\n" + F(chatID, "playlist_view_tracks_hdr") + "\n")
		b.WriteString("<table bordered striped compact>\n")
		for i, t := range pl.Tracks {
			if isOwner {
				tok := playlistTrackToken(t)
				fmt.Fprintf(&b, "<tr><td>%d</td><td><a href=\"%s\">%s</a></td><td><code>%s</code></td><td><tg-button type=\"callback_data\" style=\"danger\" data=\"pl:rm:%s:%s:%d\">⨯</tg-button></td></tr>\n",
					i+1, html.EscapeString(t.URL), html.EscapeString(utils.ShortTitle(t.Title, 28)), utils.FormatTime(t.Duration), pl.ID, tok, userID)
			} else {
				fmt.Fprintf(&b, "<tr><td>%d</td><td><a href=\"%s\">%s</a></td><td><code>%s</code></td></tr>\n",
					i+1, html.EscapeString(t.URL), html.EscapeString(utils.ShortTitle(t.Title, 28)), utils.FormatTime(t.Duration))
			}
		}
		b.WriteString("</table>\n</details>\n")
	} else {
		b.WriteString(F(chatID, "playlist_view_empty", locales.Arg{
			"name": html.EscapeString(pl.Name),
			"id":   pl.ID,
		}) + "\n")
	}

	if isOwner {
		fmt.Fprintf(&b, "<tg-button-row align=\"center\">\n<tg-button type=\"callback_data\" style=\"danger\" data=\"pl:delconfirm:%s:%d\">%s</tg-button>\n</tg-button-row>\n",
			pl.ID, userID, F(chatID, "playlist_btn_delete_all"))
	}

	markup := &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{core.DataBtnT(chatID, "BACK_BTN", fmt.Sprintf("pl:list:%d", userID))},
		},
	}
	return b.String(), markup
}

func toPlaylistTrack(t *state.Track) database.PlaylistTrack {
	return database.PlaylistTrack{
		ID:       t.ID,
		Title:    t.Title,
		Artwork:  t.Artwork,
		URL:      t.URL,
		Duration: t.Duration,
		Source:   string(t.Source),
	}
}

func playlistTrackToken(t database.PlaylistTrack) string {
	return trackDeleteToken(&state.Track{ID: t.ID, URL: t.URL})
}

func renderPlaylistDeleteConfirm(chatID int64, pl *database.Playlist, userID int64) string {
	return fmt.Sprintf(
		"%s\n"+
			"<tg-button-row align=\"center\">\n"+
			"<tg-button type=\"callback_data\" data=\"pl:view:%s:%d\">%s</tg-button>\n"+
			"<tg-button type=\"callback_data\" style=\"danger\" data=\"pl:delall:%s:%d\">%s</tg-button>\n"+
			"</tg-button-row>",
		F(chatID, "playlist_delete_confirm", locales.Arg{
			"name":  html.EscapeString(pl.Name),
			"id":    pl.ID,
			"count": len(pl.Tracks),
		}),
		pl.ID, userID, F(chatID, "playlist_btn_cancel"),
		pl.ID, userID, F(chatID, "playlist_btn_confirm_delete"),
	)
}
