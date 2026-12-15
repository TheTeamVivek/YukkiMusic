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
	"net/url"
	"os"
	"regexp"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/utils"
)

const PlatformFallenApi state.PlatformName = "FallenApi"

type FallenApiPlatform struct{}

var (
	telegramDLRegex = regexp.MustCompile(`https:\/\/t\.me\/([a-zA-Z0-9_]{5,})\/(\d+)`)

	fallenAPIURLRe = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^https?:\/\/music\.apple\.com\/[a-zA-Z-]+\/(?:song\/(?:[^\/]+\/)?\d+|album\/[^\/]+\/\d+(?:\?i=\d+)?|playlist\/[^\/]+\/pl\.[\w.-]+|artist\/[^\/]+\/\d+)(?:\?.*)?$`),
		regexp.MustCompile(`(?i)^(https?://)?([a-z0-9-]+\.)*spotify\.com/(track|playlist|album|artist)/[a-zA-Z0-9]+(\?.*)?$`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.)?(?:jiosaavn|saavn)\.com\/(?:s\/)?(song|album|playlist|featured)(?:\/[^\/]+)*\/([A-Za-z0-9_,-]+)(?:\/)?(?:\?.*)?$`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.)?deezer\.com\/(?:[a-z]{2}\/)?(track|album|playlist)\/(\d+)`),
		regexp.MustCompile(`(?i)^(https?://)?(www\.)?soundcloud\.com/[a-zA-Z0-9_-]+/(sets/)?[a-zA-Z0-9._-]+(\?.*)?$`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.)?gaana\.com\/(song|album|playlist|artist)\/([A-Za-z0-9\-]+)`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.|listen\.)?tidal\.com\/(?:browse\/)?(track|album|playlist)\/([a-zA-Z0-9-]+)(?:[\/?].*)?`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.)?mxplayer\.in\/(?:show|movie)\/.*`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.|m\.)?twitch\.tv\/(?:videos|[\w._-]+\/video)\/\d+`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.|m\.)?(?:twitch\.tv\/clip\/[\w-]+|clips\.twitch\.tv\/[\w-]+|twitch\.tv\/[\w-]+\/clip\/[\w-]+)`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.)?kick\.com\/[\w._-]+\/videos\/[a-fA-F0-9-]+`),
		regexp.MustCompile(`(?i)https?:\/\/(?:www\.)?kick\.com\/[\w._-]+\/clips\/[\w-]+`),
	}
)

type fallenAPITrack struct {
	Title     string `json:"title"`
	ID        string `json:"id"`
	URL       string `json:"url"`
	Thumbnail string `json:"thumbnail"`
	Duration  int    `json:"duration"`
}

type fallenAPIResults struct {
	Results []fallenAPITrack `json:"results"`
}

type fallenAPIResponse struct {
	CdnUrl string `json:"cdnurl"`
}

func init() {
	Register(&FallenApiPlatform{})
}

func (f *FallenApiPlatform) Name() state.PlatformName { return PlatformFallenApi }
func (f *FallenApiPlatform) Priority() int            { return 80 }

func fallenConfigured() bool {
	return config.FallenAPIURL != "" && config.FallenAPIKey != ""
}

func fallenGet(ctx context.Context, endpoint, rawURL string, out any) (string, error) {
	if !fallenConfigured() {
		return "", errors.New("FALLEN_API_KEY not configured")
	}

	apiURL := fmt.Sprintf("%s%s?url=%s", config.FallenAPIURL, endpoint, url.QueryEscape(rawURL))

	req := rc.R().SetHeader("X-API-Key", config.FallenAPIKey).SetResult(out)
	if ctx != nil {
		req.SetContext(ctx)
	}

	r, err := req.Get(apiURL)
	if err != nil {
		if isDownloadCancelled(err) || (ctx != nil && ctx.Err() != nil) {
			return "", context.Canceled
		}
		return "", sanitizeAPIError(fmt.Errorf("API request failed: %w", err), config.FallenAPIKey)
	}
	if r.IsStatusFailure() {
		return "", sanitizeAPIError(fmt.Errorf("API returned %d: %s", r.StatusCode(), r.String()), config.FallenAPIKey)
	}
	return r.String(), nil
}

func (f *FallenApiPlatform) CanGet(query string) bool {
	if !fallenConfigured() {
		return false
	}
	for _, re := range fallenAPIURLRe {
		if re.MatchString(query) {
			return true
		}
	}
	return false
}

func (f *FallenApiPlatform) Get(query string, _ bool) ([]*state.Track, error) {
	var resp fallenAPIResults
	if _, err := fallenGet(context.Background(), "/api/get_url", query, &resp); err != nil {
		return nil, err
	}

	tracks := make([]*state.Track, 0, len(resp.Results))
	for _, mt := range resp.Results {
		if mt.Title == "" || mt.URL == "" {
			continue
		}
		tracks = append(tracks, &state.Track{
			ID:       mt.ID,
			Title:    mt.Title,
			Duration: mt.Duration,
			Artwork:  mt.Thumbnail,
			URL:      mt.URL,
			Source:   PlatformFallenApi,
		})
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("no results for: %s", query)
	}
	return tracks, nil
}

func (f *FallenApiPlatform) CanDownload(source state.PlatformName) bool {
	return fallenConfigured() && (source == PlatformFallenApi || source == PlatformYouTube)
}

func (f *FallenApiPlatform) Download(ctx context.Context, track *state.Track, statusMsg *td.Message) (string, error) {
	track.Video = false

	path := trackPath(track, ".mp3")
	if fileExists(path) {
		utils.Log.Debug("FallenApi: cache hit " + path)
		return path, nil
	}

	var resp fallenAPIResponse
	raw, err := fallenGet(ctx, "/api/track", track.URL, &resp)
	if err != nil {
		return "", err
	}
	if resp.CdnUrl == "" {
		return "", sanitizeAPIError(fmt.Errorf("empty cdnurl in response: %s", raw), config.FallenAPIKey)
	}

	if telegramDLRegex.MatchString(resp.CdnUrl) {
		info, err := core.Bot.GetMessageLinkInfo(resp.CdnUrl)
		if err != nil || info == nil || info.Message == nil {
			return "", errors.New("failed to fetch Telegram message")
		}
		return downloadTDLibMessage(ctx, info.Message, path, statusMsg)
	}

	if err := downloadURLToFile(ctx, resp.CdnUrl, path); err != nil {
		return "", err
	}
	if !fileExists(path) {
		return "", errors.New("API returned empty file")
	}
	return path, nil
}

func downloadURLToFile(ctx context.Context, dlURL, path string) error {
	r, err := rc.R().SetContext(ctx).SetResponseSaveFileName(path).Get(dlURL)
	if err != nil {
		_ = os.Remove(path)
		if isDownloadCancelled(err) || (ctx != nil && ctx.Err() != nil) {
			return context.Canceled
		}
		return fmt.Errorf("http download failed: %w", err)
	}
	if r.IsStatusFailure() {
		_ = os.Remove(path)
		return fmt.Errorf("download returned %d", r.StatusCode())
	}
	return nil
}
