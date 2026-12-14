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
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"yukkimusic/config"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/utils"
)

const (
	PlatformYouTube        state.PlatformName = "YouTube"
	innerTubeKey                              = "AIzaSyBOti4mM-6x9WDnZIjIeyEU21OpBXqWBgw"
	innerTubeClientVersion                    = "2.20250101.01.00"
	innerTubeClientName                       = "WEB"
	innerTubeUserAgent                        = "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Mobile Safari/537.36"
)

type YouTubePlatform struct {
	cache *utils.Cache[string, []*state.Track]
}

var (
	ytPlatform = &YouTubePlatform{
		cache: utils.NewCache[string, []*state.Track](1 * time.Hour),
	}

	youtubeLinkRe = regexp.MustCompile(`(?i)^(?:https?:\/\/)?(?:www\.|m\.|music\.)?(?:youtube\.com|youtu\.be)\/\S+`)
	videoIDRe1    = regexp.MustCompile(`(?i)(?:youtube\.com/(?:watch\?v=|embed/|shorts/|live/)|youtu\.be/)([A-Za-z0-9_-]{11})`)
	videoIDRe2    = regexp.MustCompile(`(?:v=|\/)([0-9A-Za-z_-]{11})`)
	playlistIDRe1 = regexp.MustCompile(`(?i)(?:youtube\.com|music\.youtube\.com).*(?:\?|&)list=([A-Za-z0-9_-]+)`)
	playlistIDRe2 = regexp.MustCompile(`list=([0-9A-Za-z_-]+)`)
)

func init() {
	Register(ytPlatform)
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
		tracks, err = p.search(query, 0)
	} else {
		playlistID := extractFirstMatch(query, playlistIDRe1, playlistIDRe2)
		videoID := ExtractYouTubeID(query)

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

// SearchYouTube resolves a YouTube query or URL into up to limit matching tracks.
func SearchYouTube(query string, limit int) ([]*state.Track, error) {
	if ytPlatform.CanGet(query) {
		return ytPlatform.Get(query, false)
	}
	return ytPlatform.search(query, limit)
}

// ExtractYouTubeID extracts the YouTube video ID from a URL, or returns "".
func ExtractYouTubeID(input string) string {
	return extractFirstMatch(input, videoIDRe1, videoIDRe2)
}

func extractFirstMatch(input string, res ...*regexp.Regexp) string {
	for _, re := range res {
		if m := re.FindStringSubmatch(input); len(m) > 1 {
			return m[1]
		}
	}
	return ""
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

func (p *YouTubePlatform) search(query string, limit int) ([]*state.Track, error) {
	clean := strings.TrimSpace(query)
	if clean == "" {
		return nil, errors.New("empty search query")
	}
	if limit <= 0 {
		limit = cmp.Or(config.QueueLimit, 10)
	}

	cacheKey := fmt.Sprintf("search:%d:%s", limit, strings.ToLower(clean))
	if cached, ok := p.cache.Get(cacheKey); ok && len(cached) > 0 {
		return cached, nil
	}

	utils.Log.Debugf("[YouTube] search: %s", clean)
	var result map[string]any
	err := p.innerTubePost("search", map[string]any{
		"query":  clean,
		"params": "CAASAhAB",
		"hl":     "en-IN",
		"gl":     "IN",
	}, &result)
	if err != nil {
		return nil, fmt.Errorf("ytsearch failed: %w", err)
	}

	var tracks []*state.Track
	p.walkRenderers(result, "videoRenderer", limit, &tracks)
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

	playlistID := extractFirstMatch(rawURL, playlistIDRe1, playlistIDRe2)
	if playlistID == "" {
		return nil, errors.New("invalid playlist url")
	}
	limit := cmp.Or(config.QueueLimit, 24)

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
	videoID := ExtractYouTubeID(rawURL)
	if videoID == "" {
		return nil, errors.New("invalid video url")
	}

	if cached, ok := p.cache.Get("track:" + videoID); ok && len(cached) > 0 {
		return cached, nil
	}

	if track, err := p.fetchVideo(videoID); err == nil && track != nil {
		p.cache.Set("track:"+videoID, []*state.Track{track})
		return []*state.Track{track}, nil
	}

	for _, q := range []string{videoID, rawURL} {
		if t := p.searchExactID(q, videoID); t != nil {
			p.cache.Set("track:"+videoID, []*state.Track{t})
			return []*state.Track{t}, nil
		}
	}

	if t, err := p.fetchTrackViaOEmbed(videoID); err == nil && t != nil {
		p.cache.Set("track:"+videoID, []*state.Track{t})
		return []*state.Track{t}, nil
	}

	return nil, errors.New("track not found")
}

func (p *YouTubePlatform) searchExactID(query, videoID string) *state.Track {
	tracks, err := p.search(query, 0)
	if err != nil {
		return nil
	}
	for _, t := range tracks {
		if t.ID == videoID {
			return t
		}
	}
	return nil
}

func (p *YouTubePlatform) fetchTrackViaOEmbed(videoID string) (*state.Track, error) {
	var res struct {
		Title string `json:"title"`
	}
	oembedURL := fmt.Sprintf("https://www.youtube.com/oembed?url=https://www.youtube.com/watch?v=%s&format=json", videoID)
	resp, err := rc.R().SetResult(&res).Get(oembedURL)
	if err != nil {
		return nil, fmt.Errorf("oembed request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		return nil, fmt.Errorf("oembed error: %d", resp.StatusCode())
	}
	if res.Title == "" {
		return nil, errors.New("oembed: title not found")
	}

	queries := []string{res.Title}
	if runes := []rune(res.Title); len(runes) > 35 {
		queries = append(queries, string(runes[:35]))
	}
	for _, q := range queries {
		if t := p.searchExactID(q, videoID); t != nil {
			return t, nil
		}
	}
	return nil, errors.New("no track found")
}

type ytThumbs struct {
	Thumbnails []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

func (t ytThumbs) best() string {
	if len(t.Thumbnails) == 0 {
		return ""
	}
	return t.Thumbnails[len(t.Thumbnails)-1].URL
}

type ytText struct {
	SimpleText string `json:"simpleText"`
	Text       string `json:"text"`
	Runs       []struct {
		Text string `json:"text"`
	} `json:"runs"`
}

func (t ytText) String() string {
	if t.SimpleText != "" {
		return t.SimpleText
	}
	if t.Text != "" {
		return t.Text
	}
	var sb strings.Builder
	for _, r := range t.Runs {
		sb.WriteString(r.Text)
	}
	return sb.String()
}

type ytRenderer struct {
	VideoID       string   `json:"videoId"`
	Title         ytText   `json:"title"`
	LengthText    ytText   `json:"lengthText"`
	Thumbnail     ytThumbs `json:"thumbnail"`
	ViewCountText ytText   `json:"viewCountText"`
	Badges        []struct {
		MetadataBadgeRenderer struct {
			Style string `json:"style"`
		} `json:"metadataBadgeRenderer"`
	} `json:"badges"`
}

func (p *YouTubePlatform) fetchVideo(videoID string) (*state.Track, error) {
	utils.Log.Debugf("[YouTube] fetchVideo: %s", videoID)
	var res struct {
		VideoDetails struct {
			VideoID       string   `json:"videoId"`
			Title         string   `json:"title"`
			LengthSeconds string   `json:"lengthSeconds"`
			Thumbnail     ytThumbs `json:"thumbnail"`
		} `json:"videoDetails"`
	}
	if err := p.innerTubePost("player", map[string]any{"videoId": videoID}, &res); err != nil {
		return nil, err
	}
	d := res.VideoDetails
	if d.VideoID == "" {
		return nil, errors.New("videoDetails not found")
	}
	dur, _ := strconv.Atoi(d.LengthSeconds)
	return &state.Track{
		URL:      "https://www.youtube.com/watch?v=" + d.VideoID,
		Title:    d.Title,
		ID:       d.VideoID,
		Artwork:  d.Thumbnail.best(),
		Duration: dur,
		Source:   PlatformYouTube,
	}, nil
}

func (p *YouTubePlatform) fetchPlaylist(playlistID string, limit int) ([]*state.Track, error) {
	browseID := playlistID
	if !strings.HasPrefix(playlistID, "VL") {
		browseID = "VL" + playlistID
	}
	var result map[string]any
	if err := p.innerTubePost("browse", map[string]any{"browseId": browseID}, &result); err != nil {
		return nil, err
	}
	var tracks []*state.Track
	p.walkRenderers(result, "playlistVideoRenderer", limit, &tracks)
	return tracks, nil
}

func (p *YouTubePlatform) fetchMixPlaylist(playlistID string, limit int) ([]*state.Track, error) {
	var result map[string]any
	if err := p.innerTubePost("next", map[string]any{"playlistId": playlistID}, &result); err != nil {
		return nil, err
	}
	var tracks []*state.Track
	p.walkRenderers(result, "playlistPanelVideoRenderer", limit, &tracks)
	if len(tracks) == 0 {
		return nil, errors.New("mix contents not found")
	}
	return tracks, nil
}

func (p *YouTubePlatform) fetchRelatedTracks(videoID string, limit int) ([]*state.Track, error) {
	var result map[string]any
	if err := p.innerTubePost("next", map[string]any{"videoId": videoID}, &result); err != nil {
		return nil, err
	}
	var tracks []*state.Track
	p.walkRenderers(result, "compactVideoRenderer", limit, &tracks)
	if len(tracks) == 0 {
		return nil, errors.New("related contents not found")
	}
	return tracks, nil
}

func (p *YouTubePlatform) innerTubePost(endpoint string, extra map[string]any, result any) error {
	hl, _ := extra["hl"].(string)
	gl, _ := extra["gl"].(string)
	client := map[string]any{
		"clientName":    innerTubeClientName,
		"clientVersion": innerTubeClientVersion,
	}
	if hl != "" {
		client["hl"] = hl
	}
	if gl != "" {
		client["gl"] = gl
	}

	payload := map[string]any{
		"context": map[string]any{"client": client},
	}
	for k, v := range extra {
		if k != "hl" && k != "gl" {
			payload[k] = v
		}
	}

	apiURL := fmt.Sprintf("https://m.youtube.com/youtubei/v1/%s?key=%s", endpoint, innerTubeKey)
	resp, err := rc.R().
		SetBody(payload).
		SetResult(result).
		SetHeader("Content-Type", "application/json").
		SetHeader("User-Agent", innerTubeUserAgent).
		Post(apiURL)
	if err != nil {
		return fmt.Errorf("innertube request failed: %w", err)
	}
	if resp.IsStatusFailure() {
		return fmt.Errorf("innertube error: %d", resp.StatusCode())
	}
	return nil
}

func (p *YouTubePlatform) walkRenderers(node any, rendererKey string, limit int, tracks *[]*state.Track) {
	if limit > 0 && len(*tracks) >= limit {
		return
	}

	switch v := node.(type) {
	case []any:
		for _, item := range v {
			p.walkRenderers(item, rendererKey, limit, tracks)
		}
	case map[string]any:
		raw, ok := v[rendererKey]
		if !ok {
			for _, val := range v {
				p.walkRenderers(val, rendererKey, limit, tracks)
			}
			return
		}

		b, err := json.Marshal(raw)
		if err != nil {
			return
		}
		var r ytRenderer
		if err := json.Unmarshal(b, &r); err != nil || r.VideoID == "" {
			return
		}
		if rendererKey == "videoRenderer" && isLiveRenderer(&r) {
			return
		}
		durText := r.LengthText.String()
		if durText == "" && (rendererKey == "videoRenderer" || rendererKey == "playlistVideoRenderer") {
			return
		}
		title := cmp.Or(r.Title.String(), "YouTube Track")
		t := &state.Track{
			URL:      "https://www.youtube.com/watch?v=" + r.VideoID,
			Title:    title,
			ID:       r.VideoID,
			Artwork:  r.Thumbnail.best(),
			Duration: parseDuration(durText),
			Source:   PlatformYouTube,
		}
		*tracks = append(*tracks, t)
		p.cache.Set("track:"+r.VideoID, []*state.Track{t})
	}
}

func isLiveRenderer(r *ytRenderer) bool {
	for _, b := range r.Badges {
		if b.MetadataBadgeRenderer.Style == "BADGE_STYLE_TYPE_LIVE_NOW" {
			return true
		}
	}
	return strings.Contains(strings.ToLower(r.ViewCountText.String()), "watching")
}

func parseDuration(s string) int {
	parts := strings.Split(strings.TrimSpace(s), ":")
	total, mult := 0, 1
	for _, part := range slices.Backward(parts) {
		n, _ := strconv.Atoi(strings.TrimSpace(part))
		total += n * mult
		mult *= 60
	}
	return total
}
