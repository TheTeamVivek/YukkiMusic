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
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"
	tg "github.com/xAmarnath/gogram/telegram"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/database"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/platforms"
	"yukkimusic/internal/utils"
	"yukkimusic/ubot"
)

type playOpts struct {
	Force bool
	CPlay bool
	Video bool
}

const playMaxRetries = 3

func init() {
	helpTexts["/play"] = `<aside>Stream songs or playlists in the voice chat from YouTube, Spotify, SoundCloud, Telegram media, or direct URLs.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/play &lt;song or URL&gt;</code></td><td>Search or stream a link</td></tr>
<tr><td><code>/play</code> <i>(reply)</i></td><td>Play replied audio/video/voice/link</td></tr>
<tr><td><code>/play favorites</code></td><td>Play your Favorites playlist (<code>my_favorites</code>, <code>pl_fav</code>)</td></tr>
<tr><td><code>/play pl_4686d9e9</code></td><td>Play any saved playlist by its ID</td></tr>
</table>
<h4>💡 Tips</h4>
<ul>
<li>If a song is already playing, new tracks are queued automatically.</li>
<li>Use <code>/vplay</code> for video, <code>/fplay</code> to force-play immediately, or <code>/cplay</code> for linked channels.</li>
<li>Inline search: type <code>{bot} &lt;song&gt;</code> in chat and tap <b>Play Now</b>.</li>
</ul>`

	helpTexts["/fplay"] = `<aside>Force-play a track immediately, skipping the current song without clearing the rest of the queue.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/fplay &lt;song or URL&gt;</code></td><td>Play immediately</td></tr>
<tr><td><code>/fplay</code> <i>(reply)</i></td><td>Force-play replied media</td></tr>
<tr><td><code>/fplay pl_&lt;id&gt;</code></td><td>Force-play a saved playlist</td></tr>
</table>
<footer>When nothing is playing yet, <code>/fplay</code> works with normal play permissions.</footer>`

	helpTexts["/vplay"] = `<aside>Stream video with audio in the voice chat.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/vplay &lt;query or URL&gt;</code></td><td>Search or play a video</td></tr>
<tr><td><code>/vplay</code> <i>(reply)</i></td><td>Play replied video file</td></tr>
<tr><td><code>/vplay pl_&lt;id&gt;</code></td><td>Play a saved playlist in video mode</td></tr>
</table>
<footer>Use <code>/fvplay</code> to force-play video immediately.</footer>`

	helpTexts["/fvplay"] = `<aside>Force-play a video immediately, skipping the current track.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/fvplay &lt;query or URL&gt;</code></td><td>Force-play video now</td></tr>
<tr><td><code>/fvplay</code> <i>(reply)</i></td><td>Force-play replied video</td></tr>
</table>`

	helpTexts["/cplay"] = `<aside>Play music in your linked channel's voice chat from this group.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/cplay &lt;song or URL&gt;</code></td><td>Stream in linked channel</td></tr>
<tr><td><code>/cfplay</code> / <code>/vcplay</code></td><td>Force-play or video-play in linked channel</td></tr>
</table>
<footer>Link a channel first using <code>/channelplay</code>. Every playback command has a <code>c</code> variant (e.g. <code>/cpause</code>, <code>/cskip</code>).</footer>`

	helpTexts["/channelplay"] = `<aside>Link or unlink a channel so <code>/c*</code> commands control that channel's voice chat.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/channelplay linked</code></td><td>Auto-detect this group's linked channel</td></tr>
<tr><td><code>/channelplay @username</code></td><td>Link by channel username</td></tr>
<tr><td><code>/channelplay -100...</code></td><td>Link by channel ID</td></tr>
<tr><td><code>/channelplay off</code></td><td>Disable channel play</td></tr>
</table>
<footer>Make sure the bot is an admin in the target channel.</footer>`
	helpTexts["/setcplay"] = helpTexts["/channelplay"]

	helpTexts["/playforce"] = helpTexts["/fplay"]
	helpTexts["/cfplay"] = helpTexts["/fplay"]
	helpTexts["/fcplay"] = helpTexts["/fplay"]
	helpTexts["/vcplay"] = helpTexts["/vplay"]
	helpTexts["/cvplay"] = helpTexts["/vplay"]
}

func playCmd(o playOpts) func(*td.Client, *td.Message) error {
	return func(c *td.Client, m *td.Message) error { return handlePlay(c, m, o) }
}

var (
	playHandler   = playCmd(playOpts{})
	fplayHandler  = playCmd(playOpts{Force: true})
	cplayHandler  = playCmd(playOpts{CPlay: true})
	cfplayHandler = playCmd(playOpts{Force: true, CPlay: true})
	vplayHandler  = playCmd(playOpts{Video: true})
	fvplayHandler = playCmd(playOpts{Force: true, Video: true})
	vcplayHandler = playCmd(playOpts{CPlay: true, Video: true})

	fvcplayHandler = playCmd(playOpts{Force: true, CPlay: true, Video: true})
)

// playReq carries one /play request through its steps. A step that cannot
// continue returns an error whose text is shown to the user as is.
type playReq struct {
	playOpts

	c      *td.Client
	m      *td.Message
	chatID int64

	room   *core.Room
	status *td.Message // the "searching" message, later the player message
	tracks []*state.Track
	by     string // mention of the requester
	active bool   // something was already playing
	full   bool   // the queue limit cut the request short

	cause error // failure hidden from the user, returned for the error handler to log
}

func handlePlay(c *td.Client, m *td.Message, o playOpts) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	p := &playReq{playOpts: o, c: c, m: m, chatID: m.ChatID()}
	for _, step := range []func() error{p.allow, p.prepare, p.fetch, p.admit, p.start} {
		if err := step(); err != nil {
			p.fail(err)
			return p.cause
		}
	}
	return nil
}

func (p *playReq) errf(key string, args ...locales.Arg) error {
	return errors.New(F(p.chatID, key, args...))
}

// show edits the status message, or replies if there is none yet.
func (p *playReq) show(text string) {
	if p.status != nil {
		utils.EOR(p.c, p.status, text, nil)
		return
	}
	p.m.ReplyText(p.c, text, nil)
}

func (p *playReq) fail(err error) {
	if !p.active && p.room != nil && p.room.Track() == nil {
		core.Rooms.DeleteIf(p.room.ChatID, p.room)
	}
	if errors.Is(err, core.ErrRoomClosed) {
		if p.status != nil {
			p.status.Delete(p.c, &td.DeleteMessagesOpts{Revoke: true})
		}
		return
	}
	p.show(err.Error())
}

// allow checks that the sender may use /play in this chat.
func canPlayInChat(c *td.Client, chatID, userID int64) bool {
	adminsOnly, _ := database.PlayModeAdminsOnly(chatID)
	if !adminsOnly {
		return true
	}
	if ok, err := utils.IsChatAdmin(c, chatID, userID); err == nil && ok {
		return true
	}
	ok, _ := database.IsAuthorized(chatID, userID)
	return ok
}

func (p *playReq) allow() error {
	if !canPlayInChat(p.c, p.chatID, p.m.SenderID()) {
		return p.errf("playmode_restricted")
	}
	if p.Force {
		if targetChat, err := resolveTargetChat(p.chatID, p.CPlay); err == nil {
			if r, ok := core.Rooms.Get(targetChat); ok && r.Active() && !isAdminOrAuth(p.c, p.chatID, p.m.SenderID()) {
				return p.errf(adminDeniedKey(p.chatID))
			}
		}
	}
	return nil
}

// prepare resolves the room and sends the "searching" message.
func (p *playReq) prepare() (err error) {
	if p.room, err = createRoom(p.chatID, p.CPlay); err != nil {
		return err
	}

	if config.QueueLimit > 0 && p.room.QueueLen() >= config.QueueLimit {
		return p.errf("queue_limit_reached", locales.Arg{"limit": config.QueueLimit})
	}

	query := extractPlayQuery(p.m.Text())
	if query == "" && p.m.ReplyToMessageID() == 0 {
		return p.errf("no_song_query", locales.Arg{"cmd": getCommand(p.m)})
	}

	text := F(p.chatID, "searching")
	if query != "" {
		text = F(p.chatID, "searching_query", locales.Arg{"query": utils.EscapeHTML(query)})
	}
	if p.status != nil {
		if msg, eerr := utils.EOR(p.c, p.status, text, nil); msg != nil {
			p.status = msg
		} else {
			err = eerr
		}
		return err
	}
	p.status, err = p.m.ReplyText(p.c, text, nil)
	return err
}

func isFavoritesAlias(q string) bool {
	s := strings.ToLower(strings.TrimSpace(q))
	s = strings.TrimPrefix(s, "pl_")
	s = strings.TrimPrefix(s, "my_")
	switch s {
	case "fav", "favorite", "favorites", "favourite", "favourites":
		return true
	}
	return false
}

// fetch looks the tracks up and makes sure the assistant can join the call.
func (p *playReq) fetch() (err error) {
	query := extractPlayQuery(p.m.Text())
	switch {
	case isFavoritesAlias(query):
		pl, perr := database.GetDefaultPlaylist(p.m.SenderID())
		if perr != nil || pl == nil || len(pl.Tracks) == 0 {
			return p.errf("playlist_not_found")
		}
		p.tracks = pl.ToStateTracks("", p.Video)
	case strings.HasPrefix(strings.ToLower(query), "pl_"):
		pl, perr := database.GetPlaylist(query)
		if perr != nil || pl == nil || len(pl.Tracks) == 0 {
			return p.errf("playlist_not_found")
		}
		p.tracks = pl.ToStateTracks("", p.Video)
	default:
		p.tracks, err = platforms.GetTracks(p.c, p.m, p.Video)
	}
	switch {
	case errors.Is(err, platforms.ErrNoTracks):
		return p.errf("no_song_found")
	case errors.Is(err, platforms.ErrNotMedia):
		return p.errf("play_reply_not_media", locales.Arg{"cmd": getCommand(p.m)})
	case err != nil:
		p.cause = err
		return p.errf("no_song_found")
	}
	if len(p.tracks) == 0 {
		return p.errf("no_song_found")
	}

	cs, err := core.ChatStateFor(p.room.ChatID)
	if err != nil {
		utils.Log.Errorf("Error getting chat state: %v", err)
		return p.wrap(err)
	}
	if err := p.joinCall(cs); err != nil {
		return err
	}

	p.active = p.room.Active()
	return nil
}

func (p *playReq) joinCall(cs *core.ChatState) error {
	st, err := cs.Status()
	if err != nil {
		utils.Log.Errorf("Error checking voicechat state: %v", err)
		return p.wrap(err)
	}

	// A banned assistant is checked first: the voice chat state is unknown
	// while it is banned.
	switch {
	case st.Presence == core.PresenceBanned:
		self := cs.Assistant().Self
		return p.errf("err_assistant_banned", locales.Arg{
			"user": mentionHTML(self.FirstName+" "+self.LastName, self.ID),
			"id":   utils.IntToStr(self.ID),
		})
	case st.Voice == core.VoiceInactive:
		return p.errf("err_no_active_voicechat")
	case st.Presence == core.PresenceJoined:
		return nil
	}

	if err := cs.Join(); err != nil {
		utils.Log.Errorf("Error joining assistant: %v", err)
		return p.wrap(err)
	}
	time.Sleep(time.Second)
	return nil
}

// wrap turns an internal error into the message shown to the user.
func (p *playReq) wrap(err error) error {
	return errors.New(getErrorMessage(p.chatID, err))
}

// admit applies the duplicate, duration and queue limits to the tracks.
func (p *playReq) admit() error {
	if config.QueueLimit == 0 && p.active && !p.Force {
		return p.errf("play_already_playing")
	}

	var kept []*state.Track
	var tooLong []string
	var dupCount int
	seen := make(map[string]struct{}, len(p.tracks))

	for _, t := range p.tracks {
		if !p.Force {
			if isTrackInQueue(p.room, t) {
				dupCount++
				continue
			}
			key := t.ID
			if key == "" {
				key = t.URL
			}
			if key != "" {
				if _, exists := seen[key]; exists {
					dupCount++
					continue
				}
				seen[key] = struct{}{}
			}
		}
		if t.Duration > config.DurationLimit {
			tooLong = append(tooLong, utils.EscapeHTML(utils.ShortTitle(t.Title, 35)))
			continue
		}
		kept = append(kept, t)
	}

	if len(kept) == 0 && len(tooLong) == 0 && dupCount > 0 {
		return p.errf("play_already_in_queue", locales.Arg{
			"title": utils.EscapeHTML(utils.ShortTitle(p.tracks[0].Title, 35)),
		})
	}

	switch {
	case len(tooLong) == 0:
	case len(kept) == 0 && len(p.tracks) == 1:
		return p.errf("play_single_track_too_long", locales.Arg{
			"limit_mins": utils.FormatDuration(config.DurationLimit),
			"title":      tooLong[0],
		})
	case len(kept) == 0:
		return p.errf("play_all_tracks_skipped")
	default:
		p.show(buildSkippedTracksText(p.chatID, tooLong))
		time.Sleep(time.Second)
	}
	p.tracks = kept

	if config.QueueLimit >= 0 {
		free := max(config.QueueLimit-p.room.QueueLen(), 0)
		if free == 0 && (!p.active || p.Force) {
			free = 1 // the track that starts playing needs no queue slot
		}
		p.full = config.QueueLimit > 0 && free <= len(p.tracks)
		p.tracks = p.tracks[:min(free, len(p.tracks))]
	}
	return nil
}

// start plays or queues the tracks and answers the user.
func (p *playReq) start() error {
	sender, _ := p.m.GetUser(p.c)
	p.by = mention(sender, p.m.SenderID())
	starts := !p.active || p.Force

	for i, t := range p.tracks {
		t.Requester = p.by

		path := ""
		if i == 0 && starts {
			var err error
			if path, err = p.download(t); err != nil {
				return err
			}
		}
		if err := p.playTrack(t, path, p.Force && i == 0); err != nil {
			return err
		}
		sendPlayLogs(p.c, p.m, t, i > 0 || !starts)
	}

	p.reply(starts)
	return nil
}

func (p *playReq) reply(started bool) {
	first, n := p.tracks[0], len(p.tracks)

	switch {
	case started:
		msg := sendNowPlaying(p.c, p.status, p.chatID, p.room, first)
		if msg == nil {
			return
		}
		p.room.SetStatusMsg(msg)
		if n > 1 {
			msg.ReplyRichMessageHTML(p.c, p.addedText(n-1), &td.SendRichTextOpts{
				SendMessageOpts: td.SendMessageOpts{ReplyMarkup: core.GetCloseKeyboard(p.chatID)},
			})
		}
	case n == 1:
		editOrSendRichHTML(
			p.c,
			p.chatID,
			p.status,
			buildSingleQueueReply(p.chatID, p.room, first, p.by),
			core.GetQueuedTrackKeyboard(p.chatID, p.room.ChatID, trackDeleteToken(first)),
		)
	default:
		editOrSendRichHTML(p.c, p.chatID, p.status, p.addedText(n), core.GetCloseKeyboard(p.chatID))
	}
}

func (p *playReq) addedText(count int) string {
	queueHint := ""
	if p.full {
		queueHint = "<aside>\n" + F(p.chatID, "play_queue_limit_hint") + "\n</aside>"
	}
	return F(p.chatID, "play_added_multiple", locales.Arg{
		"count":      count,
		"queue_size": p.room.QueueLen(),
		"user":       p.by,
		"queue_hint": queueHint,
	})
}

// download fetches the track that is about to start, with a cancel button for long ones.
func (p *playReq) download(t *state.Track) (string, error) {
	var opts *td.EditMessageTextOpts
	if t.Duration > 600 {
		opts = &td.EditMessageTextOpts{ReplyMarkup: core.GetCancelKeyboard(p.chatID)}
	}
	title := utils.EscapeHTML(utils.ShortTitle(t.Title, 25))
	if msg, _ := utils.EOR(p.c, p.status, F(p.chatID, "play_downloading_song", locales.Arg{"title": title}), opts); msg != nil {
		p.status = msg
	}

	ctx, cancel := context.WithCancel(context.Background())
	beginDownload(p.chatID, cancel, p.status)
	defer finishDownload(p.chatID)

	path, err := platforms.Download(ctx, t, p.status)
	switch {
	case errors.Is(err, context.Canceled):
		return "", p.errf("play_download_canceled", locales.Arg{"user": p.by})
	case err != nil:
		return "", p.errf("play_download_failed")
	}

	utils.Log.Infof("Downloaded track to %s", path)
	return path, nil
}

// playTrack starts a track, retrying the errors that are worth a retry.
func (p *playReq) playTrack(t *state.Track, path string, force bool) error {
	var err error
	for attempt := 1; attempt <= playMaxRetries; attempt++ {
		if err = p.room.Play(t, path, force); err == nil {
			return nil
		}
		utils.Log.Errorf("play attempt %d/%d failed: %v", attempt, playMaxRetries, err)

		wait, stop := p.onPlayError(err)
		if stop != nil {
			return stop
		}
		time.Sleep(wait)
	}
	return p.errf("play_failed", locales.Arg{"error": err.Error()})
}

// onPlayError sorts a failed Room.Play: either wait and retry, or stop with
// the error to show.
func (p *playReq) onPlayError(err error) (wait time.Duration, stop error) {
	msg := err.Error()
	flood := getFloodWait(err)

	switch {
	case errors.Is(err, core.ErrRoomClosed):
		return 0, err
	case flood > 0:
		return time.Duration(flood) * time.Second, nil
	case strings.Contains(msg, "INTERDC_X_CALL_ERROR"),
		strings.Contains(msg, "GROUPCALL_ADD_PARTICIPANTS_FAILED"):
		return 2 * time.Second, nil
	case strings.Contains(msg, "GROUPCALL_INVALID"):
		return 0, p.closeRoom("play_unable")
	case errors.Is(err, ubot.ErrConnectionTimeout):
		return 0, p.closeRoom("err_connection_timeout")
	case strings.Contains(msg, "Streaming is not supported when using RTMP"):
		return 0, p.closeRoom("rtmp_play_unsupported")
	case strings.Contains(msg, "group call") && strings.Contains(msg, "is closed"):
		markVoiceChatInactive(p.room.ChatID)
		return 0, p.errf("err_no_active_voicechat")
	}
	return 0, nil
}

func (p *playReq) closeRoom(key string) error {
	core.Rooms.Delete(p.room.ChatID)
	return p.errf(key)
}

func extractPlayQuery(text string) string {
	parts := strings.SplitN(text, " ", 2)
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func sameTrack(a, b *state.Track) bool {
	if a == nil || b == nil {
		return false
	}
	return (a.ID != "" && a.ID == b.ID) || (a.URL != "" && a.URL == b.URL)
}

func isTrackInQueue(r *core.Room, t *state.Track) bool {
	for _, qt := range r.Queue() {
		if sameTrack(qt, t) {
			return true
		}
	}
	return false
}

func buildSkippedTracksText(chatID int64, skippedTitles []string) string {
	var b strings.Builder
	b.WriteString(F(chatID, "play_multiple_tracks_too_long_header", locales.Arg{
		"count":      len(skippedTitles),
		"limit_mins": config.DurationLimit / 60,
	}))
	b.WriteString("\n")

	for i, title := range skippedTitles {
		if i < 5 {
			b.WriteString(
				F(
					chatID,
					"play_multiple_tracks_too_long_item",
					locales.Arg{"title": title},
				) + "\n",
			)
			continue
		}

		b.WriteString(
			F(
				chatID,
				"play_multiple_tracks_too_long_more",
				locales.Arg{"remaining": len(skippedTitles) - i},
			) + "\n",
		)
		break
	}

	return b.String()
}

func buildSingleQueueReply(
	chatID int64,
	r *core.Room,
	track *state.Track,
	mention string,
) string {
	title := utils.EscapeHTML(track.Title)

	return F(chatID, "play_added_to_queue_single", locales.Arg{
		"index":    r.QueueLen(),
		"url":      track.URL,
		"title":    title,
		"duration": utils.FormatDuration(track.Duration),
		"by":       mention,
	})
}

// markVoiceChatInactive records that no active voice chat is running in the
// room, as reported by u-bot.play.
func markVoiceChatInactive(roomID int64) {
	cs, err := core.ChatStateFor(roomID)
	if err != nil {
		utils.Log.Errorf("failed to get chat state to mark voice chat inactive: %v", err)
		return
	}
	cs.SetVoice(core.VoiceInactive)
}

// getFloodWait returns the retry-after seconds for a flood-wait error,
// whether surfaced as a TDLib error or an MTProto/ntgcalls error.
func getFloodWait(err error) int {
	if tde, ok := errors.AsType[*td.Error](err); ok {
		if wait := tde.GetRetryAfter(); wait > 0 {
			return wait
		}
	}

	return tg.GetFloodWait(err)
}

func getErrorMessage(chatID int64, err error) string {
	if err == nil {
		return ""
	}

	switch {
	case errors.Is(err, core.ErrAdminPermissionRequired):
		return F(chatID, "err_admin_permission_required")
	case errors.Is(err, core.ErrAssistantNotAvailable):
		return F(chatID, "err_assistant_get_failed", locales.Arg{"error": err.Error()})
	case errors.Is(err, core.ErrInviteRequestSent):
		return F(chatID, "err_assistant_join_request_sent")
	case errors.Is(err, core.ErrAssistantInviteLinkFetch):
		return F(chatID, "err_assistant_invite_link_fetch", locales.Arg{"error": err.Error()})
	case errors.Is(err, core.ErrJoinFailed):
		return F(chatID, "err_assistant_invite_failed", locales.Arg{"error": err.Error()})
	case errors.Is(err, core.ErrStateFetchFailed):
		return F(chatID, "err_fetch_failed", locales.Arg{"error": err.Error()})
	default:
		if fw, ok := errors.AsType[*core.FloodWaitError](err); ok {
			return floodWaitMessage(chatID, fw.Seconds)
		}
		return F(chatID, "err_unknown", locales.Arg{"error": err.Error()})
	}
}

// floodWaitMessage tells the user how long they must wait when the assistant
// is flood-waiting and no other assistant can join in its place.
func floodWaitMessage(chatID int64, wait int) string {
	if wait >= 60 {
		return F(chatID, "flood_minutes", locales.Arg{"duration": utils.FormatDuration(wait)})
	}
	return F(chatID, "flood_seconds", locales.Arg{"duration": wait})
}
