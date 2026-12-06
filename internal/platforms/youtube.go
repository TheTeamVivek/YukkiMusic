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

package platforms

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/utils"
)

const (
	PlatformYouTube        state.PlatformName = "YouTube"
	innerTubeKey           string             = "AIzaSyBOti4mM-6x9WDnZIjIeyEU21OpBXqWBgw"
	innerTubeClientVersion string             = "2.20250101.01.00"
	innerTubeClientName    string             = "WEB"
)

type YouTubePlatform struct {
	cache *utils.Cache[string, []*state.Track]
}

var (
	youtubeLinkRe = regexp.MustCompile(
		`(?i)^(?:https?:\/\/)?(?:www\.|m\.|music\.)?(?:youtube\.com|youtu\.be)\/\S+`,
	)
	videoIDRe1 = regexp.MustCompile(
		`(?i)(?:youtube\.com/(?:watch\?v=|embed/|shorts/|live/)|youtu\.be/)([A-Za-z0-9_-]{11})`,
	)
	videoIDRe2    = regexp.MustCompile(`(?:v=|\/)([0-9A-Za-z_-]{11})`)
	playlistIDRe1 = regexp.MustCompile(
		`(?i)(?:youtube\.com|music\.youtube\.com).*(?:\?|&)list=([A-Za-z0-9_-]+)`,
	)
	playlistIDRe2 = regexp.MustCompile(`list=([0-9A-Za-z_-]+)`)
)

func init() {
	Register(&YouTubePlatform{
		cache: utils.NewCache[string, []*state.Track](1 * time.Hour),
	})
}

func (p *YouTubePlatform) Name() state.PlatformName { return PlatformYouTube }
func (p *YouTubePlatform) Priority() int            { return 90 }

func (p *YouTubePlatform) CanGet(query string) bool {
	return youtubeLinkRe.MatchString(query)
}

func (p *YouTubePlatform) Get(input string, video bool) ([]*state.Track, error) {
	query := strings.TrimSpace(input)
	if query == "" {
		return nil, errors.New("empty query")
	}

	var (
		tracks []*state.Track
		err    error
	)

	if !youtubeLinkRe.MatchString(query) {
		tracks, err = p.VideoSearch(query)
	} else {
		playlistID := p.extractPlaylistID(query)
		videoID := p.extractVideoID(query)

		switch {
		case playlistID != "" && videoID != "":
			tracks, err = p.handleCombined(query, videoID)
		case playlistID != "":
			tracks, err = p.handlePlaylist(query)
		default:
			tracks, err = p.handleTrackURL(query)
		}
	}

	if err != nil {
		return nil, err
	}
	if len(tracks) == 0 {
		return nil, ErrNoTracks
	}

	return withVideo(tracks, video), nil
}

func (p *YouTubePlatform) CanDownload(_ state.PlatformName) bool { return false }

func (p *YouTubePlatform) Download(_ context.Context, _ *state.Track, _ *td.Message) (string, error) {
	return "", errors.New("youtube platform does not support downloading")
}

func withVideo(tracks []*state.Track, video bool) []*state.Track {
	out := make([]*state.Track, 0, len(tracks))
	for _, t := range tracks {
		if t == nil {
			continue
		}
		clone := *t
		clone.Video = video
		out = append(out, &clone)
	}
	return out
}

// SearchYouTube resolves a YouTube query or URL into up to limit matching tracks.
func SearchYouTube(query string, limit int) ([]*state.Track, error) {
	ytRaw, ok := GetPlatform(PlatformYouTube)
	if !ok {
		return nil, errors.New("youtube platform not registered")
	}
	yt, ok := ytRaw.(*YouTubePlatform)
	if !ok {
		return nil, errors.New("invalid youtube platform")
	}
	if yt.CanGet(query) {
		return yt.Get(query, false)
	}
	if limit <= 0 {
		return yt.VideoSearch(query)
	}
	cleanQuery := strings.TrimSpace(query)
	if cleanQuery == "" {
		return nil, errors.New("empty search query")
	}
	cacheKey := fmt.Sprintf("search:%d:%s", limit, strings.ToLower(cleanQuery))
	if arr, ok := yt.cache.Get(cacheKey); ok && len(arr) > 0 {
		return arr, nil
	}
	tracks, err := yt.performSearch(cleanQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("ytsearch failed: %w", err)
	}
	if len(tracks) == 0 {
		return nil, ErrNoTracks
	}
	yt.cache.Set(cacheKey, tracks)
	return tracks, nil
}

// ExtractYouTubeID extracts the YouTube video ID from a URL, or returns "".
func ExtractYouTubeID(input string) string {
	ytRaw, ok := GetPlatform(PlatformYouTube)
	if !ok {
		return ""
	}
	yt, ok := ytRaw.(*YouTubePlatform)
	if !ok {
		return ""
	}
	return yt.extractVideoID(input)
}

func (p *YouTubePlatform) VideoSearch(query string) ([]*state.Track, error) {
	cleanQuery := strings.TrimSpace(query)
	if cleanQuery == "" {
		return nil, errors.New("empty search query")
	}

	cacheKey := "search:" + strings.ToLower(cleanQuery)
	if arr, ok := p.cache.Get(cacheKey); ok && len(arr) > 0 {
		return arr, nil
	}

	limit := config.QueueLimit
	if limit <= 0 {
		limit = 10
	}

	tracks, err := p.performSearch(cleanQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("ytsearch failed: %w", err)
	}
	if len(tracks) == 0 {
		return nil, ErrNoTracks
	}

	p.cache.Set(cacheKey, tracks)
	return tracks, nil
}

func (p *YouTubePlatform) handlePlaylist(rawURL string) ([]*state.Track, error) {
	cacheKey := "playlist:" + strings.ToLower(rawURL)
	if cached, ok := p.cache.Get(cacheKey); ok {
		return cached, nil
	}

	playlistID := p.extractPlaylistID(rawURL)
	if playlistID == "" {
		return nil, errors.New("invalid playlist url")
	}

	limit := config.QueueLimit
	if limit <= 0 {
		limit = 24
	}

	var (
		tracks []*state.Track
		err    error
	)

	if strings.HasPrefix(playlistID, "RD") {
		tracks, err = p.fetchMixPlaylist(playlistID, limit)
	} else {
		tracks, err = p.fetchPlaylist(playlistID, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("playlist fetch failed: %w", err)
	}

	if len(tracks) > 0 {
		p.cache.Set(cacheKey, tracks)
	}
	return tracks, nil
}

func (p *YouTubePlatform) handleCombined(rawURL, videoID string) ([]*state.Track, error) {
	vTracks, vErr := p.handleTrackURL(rawURL)
	pTracks, pErr := p.handlePlaylist(rawURL)

	if vErr == nil && pErr == nil && len(vTracks) > 0 {
		vid := vTracks[0].ID
		out := []*state.Track{vTracks[0]}
		for _, t := range pTracks {
			if t.ID != vid {
				out = append(out, t)
			}
		}
		return out, nil
	}
	if vErr == nil {
		return vTracks, nil
	}
	if pErr == nil {
		utils.Log.Warnf("[YouTube] video fetch failed for %s: %v", videoID, vErr)
		return pTracks, nil
	}
	return nil, fmt.Errorf("video (%v) and playlist (%v) both failed", vErr, pErr)
}

func (p *YouTubePlatform) handleTrackURL(rawURL string) ([]*state.Track, error) {
	videoID := p.extractVideoID(rawURL)
	if videoID == "" {
		return nil, errors.New("invalid video url")
	}

	if cached, ok := p.cache.Get("track:" + videoID); ok && len(cached) > 0 {
		return cached, nil
	}

	track, err := p.fetchVideo(videoID)
	if err == nil && track != nil {
		p.cache.Set("track:"+videoID, []*state.Track{track})
		return []*state.Track{track}, nil
	}

	for _, q := range []string{videoID, rawURL} {
		results, err := p.VideoSearch(q)
		if err != nil {
			continue
		}
		for _, t := range results {
			if t.ID == videoID {
				p.cache.Set("track:"+videoID, []*state.Track{t})
				return []*state.Track{t}, nil
			}
		}
	}

	if t, err := p.fetchTrackViaOEmbed(videoID); err == nil && t != nil {
		p.cache.Set("track:"+videoID, []*state.Track{t})
		return []*state.Track{t}, nil
	}

	return nil, errors.New("track not found")
}

func (p *YouTubePlatform) fetchTrackViaOEmbed(videoID string) (*state.Track, error) {
	utils.Log.Debugf("[YouTube] oembed fallback: %s", videoID)
	var result map[string]any

	oembedURL := fmt.Sprintf(
		"https://www.youtube.com/oembed?url=https://www.youtube.com/watch?v=%s&format=json",
		videoID,
	)
	resp, err := rc.R().SetResult(&result).Get(oembedURL)
	if err != nil {
		utils.Log.Errorf("[YouTube] oembed request failed for %s: %v", videoID, err)
		return nil, fmt.Errorf("oembed request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		utils.Log.Errorf("[YouTube] oembed returned status %d for %s", resp.StatusCode(), videoID)
		return nil, fmt.Errorf("oembed error: %d", resp.StatusCode())
	}

	title := safeStr(result["title"])
	if title == "" {
		utils.Log.Warnf("[YouTube] oembed: empty title for %s", videoID)
		return nil, errors.New("oembed: title not found")
	}
	utils.Log.Debugf("[YouTube] oembed title for %s: %q", videoID, title)

	queries := []string{title}
	runes := []rune(title)
	if len(runes) > 35 {
		queries = append(queries, string(runes[:35]))
	}

	for _, q := range queries {
		utils.Log.Debugf("[YouTube] oembed fallback search query: %q", q)
		tracks, err := p.VideoSearch(q)
		if err != nil {
			utils.Log.Warnf("[YouTube] oembed fallback search failed for %q: %v", q, err)
			continue
		}
		for _, t := range tracks {
			if t.ID == videoID {
				utils.Log.Debugf("[YouTube] oembed fallback matched %s via query %q", videoID, q)
				return t, nil
			}
		}
		utils.Log.Debugf("[YouTube] oembed fallback: no id match for %s in query %q results", videoID, q)
	}

	utils.Log.Warnf("[YouTube] oembed fallback exhausted, no match for %s", videoID)
	return nil, errors.New("no track found")
}

func (p *YouTubePlatform) extractPlaylistID(input string) string {
	if m := playlistIDRe1.FindStringSubmatch(input); len(m) > 1 {
		return m[1]
	}
	if m := playlistIDRe2.FindStringSubmatch(input); len(m) > 1 {
		return m[1]
	}
	return ""
}

func (p *YouTubePlatform) extractVideoID(u string) string {
	if m := videoIDRe1.FindStringSubmatch(u); len(m) > 1 {
		return m[1]
	}
	if m := videoIDRe2.FindStringSubmatch(u); len(m) > 1 {
		return m[1]
	}
	return ""
}

func (p *YouTubePlatform) performSearch(query string, limit int) ([]*state.Track, error) {
	utils.Log.Debugf("[YouTube] search: %s", query)
	var result map[string]any

	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    innerTubeClientName,
				"clientVersion": innerTubeClientVersion,
				"hl":            "en-IN",
				"gl":            "IN",
			},
		},
		"query":  query,
		"params": "CAASAhAB",
	}

	if err := p.callInnerTube("search", payload, &result); err != nil {
		return nil, err
	}

	contents, ok := dig(
		result,
		"contents", "twoColumnSearchResultsRenderer",
		"primaryContents", "sectionListRenderer", "contents",
	).([]any)
	if !ok {
		return nil, errors.New("invalid search results structure")
	}

	var tracks []*state.Track
	p.parseNodes(contents, &tracks, limit, "videoRenderer")
	return tracks, nil
}

func (p *YouTubePlatform) fetchVideo(videoID string) (*state.Track, error) {
	utils.Log.Debugf("[YouTube] fetchVideo: %s", videoID)
	var result map[string]any

	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    innerTubeClientName,
				"clientVersion": innerTubeClientVersion,
			},
		},
		"videoId": videoID,
	}

	if err := p.callInnerTube("player", payload, &result); err != nil {
		return nil, err
	}

	details, ok := dig(result, "videoDetails").(map[string]any)
	if !ok {
		return nil, errors.New("videoDetails not found")
	}

	id := safeStr(details["videoId"])
	return &state.Track{
		URL:      "https://www.youtube.com/watch?v=" + id,
		Title:    safeStr(details["title"]),
		ID:       id,
		Artwork:  getThumbnailURL(result),
		Duration: atoi(safeStr(details["lengthSeconds"])),
		Source:   PlatformYouTube,
	}, nil
}

func (p *YouTubePlatform) fetchPlaylist(playlistID string, limit int) ([]*state.Track, error) {
	utils.Log.Debugf("[YouTube] fetchPlaylist: %s", playlistID)
	var result map[string]any

	browseID := playlistID
	if !strings.HasPrefix(playlistID, "VL") {
		browseID = "VL" + playlistID
	}

	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    innerTubeClientName,
				"clientVersion": innerTubeClientVersion,
			},
		},
		"browseId": browseID,
	}

	if err := p.callInnerTube("browse", payload, &result); err != nil {
		return nil, err
	}

	var tracks []*state.Track
	p.parseNodes(result, &tracks, limit, "playlistVideoRenderer")
	return tracks, nil
}

func (p *YouTubePlatform) fetchMixPlaylist(playlistID string, limit int) ([]*state.Track, error) {
	utils.Log.Debugf("[YouTube] fetchMix: %s", playlistID)
	result, err := p.fetchNext(map[string]any{"playlistId": playlistID})
	if err != nil {
		return nil, err
	}

	items, ok := dig(
		result,
		"contents", "twoColumnWatchNextResults",
		"playlist", "playlist", "contents",
	).([]any)
	if !ok {
		return nil, errors.New("mix contents not found")
	}

	return p.parseNextTracks(items, "playlistPanelVideoRenderer", limit), nil
}

func (p *YouTubePlatform) fetchRelatedTracks(videoID string, limit int) ([]*state.Track, error) {
	utils.Log.Debugf("[YouTube] fetchRelated: %s", videoID)
	result, err := p.fetchNext(map[string]any{"videoId": videoID})
	if err != nil {
		return nil, err
	}

	items, ok := dig(
		result,
		"contents", "twoColumnWatchNextResults",
		"secondaryResults", "secondaryResults", "results",
	).([]any)
	if !ok {
		return nil, errors.New("related contents not found")
	}

	return p.parseNextTracks(items, "compactVideoRenderer", limit), nil
}

func (p *YouTubePlatform) fetchNext(extra map[string]any) (map[string]any, error) {
	payload := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    innerTubeClientName,
				"clientVersion": innerTubeClientVersion,
			},
		},
	}
	for k, v := range extra {
		payload[k] = v
	}

	var result map[string]any
	if err := p.callInnerTube("next", payload, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *YouTubePlatform) parseNextTracks(items []any, rendererKey string, limit int) []*state.Track {
	var tracks []*state.Track
	for _, item := range items {
		if limit > 0 && len(tracks) >= limit {
			break
		}
		vid, ok := dig(item, rendererKey).(map[string]any)
		if !ok {
			continue
		}
		id := safeStr(vid["videoId"])
		if id == "" {
			continue
		}
		t := &state.Track{
			URL:      "https://www.youtube.com/watch?v=" + id,
			Title:    extractText(dig(vid, "title")),
			ID:       id,
			Artwork:  getThumbnailURL(vid),
			Duration: parseDuration(extractText(dig(vid, "lengthText"))),
			Source:   PlatformYouTube,
		}
		tracks = append(tracks, t)
		p.cache.Set("track:"+id, []*state.Track{t})
	}
	return tracks
}

func (p *YouTubePlatform) callInnerTube(endpoint string, body, result any) error {
	apiURL := fmt.Sprintf(
		"https://m.youtube.com/youtubei/v1/%s?key=%s",
		endpoint, innerTubeKey,
	)
	resp, err := rc.R().
		SetBody(body).
		SetResult(result).
		SetHeader("Content-Type", "application/json").
		SetHeader("User-Agent", "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Mobile Safari/537.36").
		Post(apiURL)
	if err != nil {
		return fmt.Errorf("innertube request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		return fmt.Errorf("innertube error: %d", resp.StatusCode())
	}
	return nil
}

func (p *YouTubePlatform) parseNodes(node any, tracks *[]*state.Track, limit int, rendererKey string) {
	if limit > 0 && len(*tracks) >= limit {
		return
	}

	switch v := node.(type) {
	case []any:
		for _, item := range v {
			p.parseNodes(item, tracks, limit, rendererKey)
		}
	case map[string]any:
		if vid, ok := v[rendererKey].(map[string]any); ok {
			if rendererKey == "videoRenderer" && isLiveVideo(vid) {
				return
			}
			id := safeStr(vid["videoId"])
			if id == "" {
				return
			}
			durationText := extractText(dig(vid, "lengthText"))
			if durationText == "" {
				return
			}
			title := extractText(dig(vid, "title"))
			if title == "" {
				title = "YouTube Track"
			}
			t := &state.Track{
				URL:      "https://www.youtube.com/watch?v=" + id,
				Title:    title,
				ID:       id,
				Artwork:  getThumbnailURL(vid),
				Duration: parseDuration(durationText),
				Source:   PlatformYouTube,
			}
			*tracks = append(*tracks, t)
			p.cache.Set("track:"+id, []*state.Track{t})
		} else {
			for _, val := range v {
				p.parseNodes(val, tracks, limit, rendererKey)
			}
		}
	}
}

func extractText(node any) string {
	if node == nil {
		return ""
	}
	switch v := node.(type) {
	case string:
		return v
	case map[string]any:
		if st := safeStr(v["simpleText"]); st != "" {
			return st
		}
		if text := safeStr(v["text"]); text != "" {
			return text
		}
		if runs, ok := v["runs"].([]any); ok {
			var sb strings.Builder
			for _, r := range runs {
				if rm, ok := r.(map[string]any); ok {
					sb.WriteString(safeStr(rm["text"]))
				}
			}
			return sb.String()
		}
	}
	return ""
}

func isLiveVideo(vid map[string]any) bool {
	if badges, ok := dig(vid, "badges").([]any); ok {
		for _, b := range badges {
			if safeStr(dig(b, "metadataBadgeRenderer", "style")) == "BADGE_STYLE_TYPE_LIVE_NOW" {
				return true
			}
		}
	}
	viewCount := strings.ToLower(extractText(dig(vid, "viewCountText")))
	return strings.Contains(viewCount, "watching")
}

func getThumbnailURL(vid map[string]any) string {
	thumbs, ok := dig(vid, "thumbnail", "thumbnails").([]any)
	if !ok {
		thumbs, ok = dig(vid, "videoDetails", "thumbnail", "thumbnails").([]any)
	}
	if ok && len(thumbs) > 0 {
		if last, ok := thumbs[len(thumbs)-1].(map[string]any); ok {
			return safeStr(last["url"])
		}
	}
	return ""
}

func dig(m any, path ...any) any {
	curr := m
	for _, key := range path {
		switch k := key.(type) {
		case string:
			mm, ok := curr.(map[string]any)
			if !ok {
				return nil
			}
			curr = mm[k]
		case int:
			arr, ok := curr.([]any)
			if !ok || k >= len(arr) {
				return nil
			}
			curr = arr[k]
		}
	}
	return curr
}

func safeStr(v any) string {
	s, _ := v.(string)
	return s
}

func parseDuration(s string) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	total, mult := 0, 1
	for _, part := range slices.Backward(parts) {
		total += atoi(part) * mult
		mult *= 60
	}
	return total
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n = n*10 + int(r-'0')
		}
	}
	return n
}
