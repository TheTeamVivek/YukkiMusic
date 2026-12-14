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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/internal/core"
	models "yukkimusic/internal/core/models"
	"yukkimusic/internal/locales"
	"yukkimusic/internal/utils"
)

func init() {
	helpTexts["/queue"] = `<aside>Inspect the currently playing track and all upcoming tracks waiting in the queue.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/queue</code></td><td>View the group voice chat queue</td></tr>
<tr><td><code>/cqueue</code></td><td>View the linked channel's queue</td></tr>
</table>
<h4>✨ Interactive Controls</h4>
<ul>
<li>Tap <b>Play Now</b> to jump straight to a queued track (admin/auth)</li>
<li>Tap <b>⨯</b> next to a track to remove it from the queue</li>
</ul>`
	helpTexts["/cqueue"] = helpTexts["/queue"]

	helpTexts["/remove"] = `<aside>Remove a specific upcoming track from the queue by its position number.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/remove &lt;index&gt;</code></td><td>Remove the track at that queue position</td></tr>
<tr><td><code>/cremove &lt;index&gt;</code></td><td>Remove a track from the linked channel queue</td></tr>
</table>
<footer>Use <code>/queue</code> first to check track position numbers.</footer>`
	helpTexts["/cremove"] = helpTexts["/remove"]

	helpTexts["/move"] = `<aside>Reorder the queue by moving a track from one position to another.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/move &lt;from&gt; &lt;to&gt;</code></td><td>Move track from position <code>from</code> to <code>to</code></td></tr>
<tr><td><code>/cmove &lt;from&gt; &lt;to&gt;</code></td><td>Reorder tracks in the linked channel queue</td></tr>
</table>`
	helpTexts["/cmove"] = helpTexts["/move"]

	helpTexts["/clear"] = `<aside>Clear all waiting tracks from the queue without stopping the currently playing song.</aside>
<h4>📌 Usage</h4>
<table bordered striped compact>
<tr><td><code>/clear</code></td><td>Empty the group queue</td></tr>
<tr><td><code>/cclear</code></td><td>Empty the linked channel queue</td></tr>
</table>`
	helpTexts["/cclear"] = helpTexts["/clear"]
}

func queueHandler(c *td.Client, m *td.Message) error {
	return handleQueue(c, m, false)
}

func cqueueHandler(c *td.Client, m *td.Message) error {
	return handleQueue(c, m, true)
}

func removeHandler(c *td.Client, m *td.Message) error {
	return handleRemove(c, m, false)
}

func cremoveHandler(c *td.Client, m *td.Message) error {
	return handleRemove(c, m, true)
}

func moveHandler(c *td.Client, m *td.Message) error {
	return handleMove(c, m, false)
}

func cmoveHandler(c *td.Client, m *td.Message) error {
	return handleMove(c, m, true)
}

func clearHandler(c *td.Client, m *td.Message) error {
	return handleClear(c, m, false)
}

func cclearHandler(c *td.Client, m *td.Message) error {
	return handleClear(c, m, true)
}

func handleQueue(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if cplay && !filterAuthUsers(c, m) {
		return nil
	}

	chatID := m.ChatID()

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}

	t := r.Track()
	if !r.Active() || t == nil {
		_, err := m.ReplyText(c, F(chatID, "queue_no_active"), nil)
		return err
	}

	_, rerr := m.ReplyRichMessage(c, queueRich(r, queueFirstPage), nil)
	return rerr
}

// trackDeleteToken returns a safe callback identifier for a track.
// For short, safe IDs (like YouTube video IDs), it returns track.ID as-is.
// For long IDs (e.g. Telegram files) or IDs with special characters, it returns "tok_<hash>".
func trackDeleteToken(t *models.Track) string {
	if t == nil {
		return ""
	}
	id := t.ID
	if id == "" {
		id = t.URL
	}
	if len(id) > 0 && len(id) <= 20 && !strings.Contains(id, ":") {
		return id
	}
	h := sha256.Sum256([]byte(id))
	return "tok_" + hex.EncodeToString(h[:10])
}

// queueFirstPage is how many up-next tracks the first page shows before the
// "show more" button reveals the whole remaining queue.
const queueFirstPage = 15

// queueRich builds the rich "current queue" card. It renders the first `shown`
// up-next tracks, each with a danger delete button. When tracks remain hidden a
// "more" callback button is appended to reveal the rest.
func queueRich(r *core.Room, shown int) *td.InputRichMessage {
	chatID := r.ControlChatID
	t := r.Track()
	queue := r.Queue()
	q := len(queue)

	if shown < 1 {
		shown = queueFirstPage
	}
	if shown > q {
		shown = q
	}

	var b strings.Builder

	fmt.Fprintf(&b, "<h3>%s</h3>\n", F(chatID, "queue_header"))
	fmt.Fprintf(
		&b,
		"<aside><b>%s</b><br><a href=\"%s\">%s</a><br>\u23f1\ufe0f %s  \u2022  \U0001F464 %s</aside>\n",
		F(chatID, "queue_now_playing"),
		t.URL,
		utils.EscapeHTML(utils.ShortTitle(t.Title, 40)),
		utils.FormatDuration(t.Duration),
		t.Requester,
	)

	if q > 0 {
		fmt.Fprintf(&b, "<p><b>%s</b></p>\n", F(chatID, "queue_up_next", locales.Arg{"count": q}))
		b.WriteString("<table bordered striped compact>\n")
		b.WriteString("<tr><th>#</th><th>\U0001F3B5 Track</th><th>\u23f1\ufe0f</th><th>\U0001F464</th><th>\U0001F5D1\ufe0f</th></tr>\n")

		for i := 0; i < shown; i++ {
			track := queue[i]
			delID := trackDeleteToken(track)
			if delID == "" {
				delID = strconv.Itoa(i + 1)
			}
			fmt.Fprintf(
				&b,
				"<tr><td>%d</td><td><a href=\"%s\">%s</a></td><td>%s</td><td>%s</td>"+
					"<td><tg-button type=\"callback_data\" style=\"danger\" data=\"qdel:%d:%s:%d\">\u2a2f</tg-button></td></tr>\n",
				i+1,
				track.URL,
				utils.EscapeHTML(utils.ShortTitle(track.Title, 40)),
				utils.FormatDuration(track.Duration),
				track.Requester,
				r.ChatID,
				delID,
				shown,
			)
		}
		b.WriteString("</table>\n")

		if more := q - shown; more > 0 {
			fmt.Fprintf(
				&b,
				"<tg-button-row align=\"center\">"+
					"<tg-button type=\"callback_data\" data=\"qmore:%d\">%s</tg-button>"+
					"</tg-button-row>\n",
				r.ChatID,
				F(chatID, "queue_more_button", locales.Arg{"count": more}),
			)
		}
	} else {
		fmt.Fprintf(&b, "<footer>%s</footer>\n", F(chatID, "queue_empty_tail"))
	}

	return &td.InputRichMessage{
		Source: &td.RichMessageSourceHtml{Text: b.String()},
	}
}

func handleRemove(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if !filterAuthUsers(c, m) {
		return nil
	}

	chatID := m.ChatID()

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}
	t := r.Track()
	if !r.Active() || t == nil {
		_, err := m.ReplyText(c, F(chatID, "queue_no_active"), nil)
		return err
	}

	if r.QueueLen() == 0 {
		_, err := m.ReplyText(c, F(chatID, "queue_empty"), nil)
		return err
	}

	args := strings.Fields(m.Text())
	if len(args) < 2 {
		_, err := m.ReplyText(c, F(chatID, "remove_usage", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	index, err := strconv.Atoi(args[1])
	if err != nil {
		_, err := m.ReplyText(c, F(chatID, "remove_invalid_index"), nil)
		return err
	}

	if index <= 0 {
		_, err := m.ReplyText(c, F(chatID, "remove_index_too_small"), nil)
		return err
	}

	total := r.QueueLen()
	if index > total {
		_, err := m.ReplyText(c, F(chatID, "remove_index_too_big", locales.Arg{
			"total": total,
		}), nil)
		return err
	}

	r.RemoveTrack(index - 1)

	sender, _ := m.GetUser(c)
	mention := mention(sender, m.SenderID())
	_, rerr := m.ReplyText(c, F(chatID, "remove_success", locales.Arg{
		"index": index,
		"user":  mention,
	}), nil)
	return rerr
}

func handleClear(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if !filterAuthUsers(c, m) {
		return nil
	}

	chatID := m.ChatID()

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}
	t := r.Track()
	if !r.Active() || t == nil {
		_, err := m.ReplyText(c, F(chatID, "clear_no_active"), nil)
		return err
	}

	if r.QueueLen() == 0 {
		_, err := m.ReplyText(c, F(chatID, "queue_empty"), nil)
		return err
	}

	r.ClearQueue()

	sender, _ := m.GetUser(c)
	mention := mention(sender, m.SenderID())
	_, rerr := m.ReplyText(c, F(chatID, "clear_success", locales.Arg{
		"user": mention,
	}), nil)
	return rerr
}

func handleMove(c *td.Client, m *td.Message, cplay bool) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	if !filterAuthUsers(c, m) {
		return nil
	}

	chatID := m.ChatID()

	r, err := getEffectiveRoom(m.ChatID(), cplay)
	if err != nil {
		_, err := m.ReplyText(c, err.Error(), nil)
		return err
	}

	if !r.Active() || r.Track() == nil {
		_, err := m.ReplyText(c, F(chatID, "queue_no_active"), nil)
		return err
	}

	if r.QueueLen() == 0 {
		_, err := m.ReplyText(c, F(chatID, "queue_empty"), nil)
		return err
	}

	args := strings.Fields(m.Text())
	if len(args) < 3 {
		_, err := m.ReplyText(c, F(chatID, "move_usage", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	from, err1 := strconv.Atoi(args[1])
	to, err2 := strconv.Atoi(args[2])
	if err1 != nil || err2 != nil {
		_, err := m.ReplyText(c, F(chatID, "move_invalid_numbers", locales.Arg{
			"cmd": getCommand(m),
		}), nil)
		return err
	}

	if from <= 0 || to <= 0 {
		_, err := m.ReplyText(c, F(chatID, "move_invalid_indexes_min"), nil)
		return err
	}

	queueLen := r.QueueLen()
	if from > queueLen || to > queueLen {
		_, err := m.ReplyText(c, F(chatID, "move_invalid_indexes_max", locales.Arg{
			"queue_len": queueLen,
		}), nil)
		return err
	}

	r.MoveTrack(from-1, to-1)

	sender, _ := m.GetUser(c)
	mention := mention(sender, m.SenderID())
	_, rerr := m.ReplyText(c, F(chatID, "move_success", locales.Arg{
		"from": from,
		"to":   to,
		"user": mention,
	}), nil)
	return rerr
}

var qplayInFlight sync.Map

func findQueuedTrackIndex(queue []*models.Track, token string) int {
	for i, tr := range queue {
		if trackDeleteToken(tr) == token {
			return i
		}
	}
	return -1
}

func queuePlayNowHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	parts := strings.SplitN(u.DataString(), ":", 3)
	if len(parts) != 3 {
		return nil
	}

	roomID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return nil
	}
	token := parts[2]
	chatID := u.ChatId

	if !canUseAdminCallback(c, u) {
		return nil
	}

	r, ok := core.Rooms.Get(roomID)
	if !ok || !r.Active() {
		_ = u.Answer(c, F(chatID, "room_not_active_cb"), &td.CallbackAnswerOpts{ShowAlert: true})
		return nil
	}

	msg, _ := u.GetMessage(c)
	if r.Track() != nil && trackDeleteToken(r.Track()) == token {
		_ = u.Answer(c, F(chatID, "queue_already_playing"), &td.CallbackAnswerOpts{ShowAlert: true})
		if msg != nil {
			_, _ = msg.EditReplyMarkup(c, &td.EditMessageReplyMarkupOpts{ReplyMarkup: core.GetCloseKeyboard(chatID)})
		}
		return nil
	}

	queue := r.Queue()
	idx := findQueuedTrackIndex(queue, token)
	if idx < 0 {
		_ = u.Answer(c, F(chatID, "queue_track_not_found"), &td.CallbackAnswerOpts{ShowAlert: true})
		if msg != nil {
			_, _ = msg.EditReplyMarkup(c, &td.EditMessageReplyMarkupOpts{ReplyMarkup: core.GetCloseKeyboard(chatID)})
		}
		return nil
	}
	target := queue[idx]

	flightKey := fmt.Sprintf("%d:%s", roomID, token)
	if _, loaded := qplayInFlight.LoadOrStore(flightKey, struct{}{}); loaded {
		_ = u.Answer(c, F(chatID, "inline_starting_playback"), nil)
		return nil
	}
	defer qplayInFlight.Delete(flightKey)

	_ = u.Answer(c, F(chatID, "inline_starting_playback"), nil)
	if msg != nil {
		_, _ = msg.EditReplyMarkup(c, &td.EditMessageReplyMarkupOpts{ReplyMarkup: core.GetCloseKeyboard(chatID)})
	}

	sender, _ := c.GetUser(u.SenderUserId)
	p := &playReq{
		c:      c,
		chatID: chatID,
		room:   r,
		status: msg,
		by:     mention(sender, u.SenderUserId),
	}

	path, err := p.download(target)
	if err != nil {
		p.fail(err)
		return nil
	}

	if !r.Active() {
		editOrSendRichHTML(c, chatID, p.status, F(chatID, "room_not_active_cb"), core.GetCloseKeyboard(chatID))
		return nil
	}

	curIdx := findQueuedTrackIndex(r.Queue(), token)
	if curIdx < 0 {
		if r.Track() != nil && trackDeleteToken(r.Track()) == token {
			return nil
		}
		editOrSendRichHTML(c, chatID, p.status, F(chatID, "queue_track_not_found"), core.GetCloseKeyboard(chatID))
		return nil
	}
	r.RemoveTrack(curIdx)

	if err := p.playTrack(target, path, true); err != nil {
		p.fail(err)
		return nil
	}

	if newStatus := sendNowPlaying(c, p.status, chatID, r, target); newStatus != nil {
		r.SetStatusMsg(newStatus)
	}
	return nil
}
