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
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	td "github.com/AshokShau/gotdbot"
	"resty.dev/v3"

	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/utils"
)

var (
	// ErrNoTracks means the search ran fine but found nothing playable.
	ErrNoTracks = errors.New("no tracks found")
	// ErrNotMedia means the replied message holds no audio or video.
	ErrNotMedia = errors.New("replied message is not playable media")
)

type reg struct {
	mu     sync.RWMutex
	sorted []state.Platform
	byName map[state.PlatformName]state.Platform
}

var (
	global = &reg{
		byName: make(map[state.PlatformName]state.Platform),
	}
	rc = resty.New().SetTimeout(20 * time.Second)
)

func Register(p state.Platform) {
	global.mu.Lock()
	defer global.mu.Unlock()

	if _, ok := global.byName[p.Name()]; ok {
		for i, existing := range global.sorted {
			if existing.Name() == p.Name() {
				global.sorted[i] = p
				break
			}
		}
	} else {
		global.sorted = append(global.sorted, p)
	}

	global.byName[p.Name()] = p
	sort.Slice(global.sorted, func(i, j int) bool {
		return global.sorted[i].Priority() > global.sorted[j].Priority()
	})
}

func GetPlatform(name state.PlatformName) (state.Platform, bool) {
	global.mu.RLock()
	defer global.mu.RUnlock()
	p, ok := global.byName[name]
	return p, ok
}

func ordered() []state.Platform {
	global.mu.RLock()
	defer global.mu.RUnlock()
	out := make([]state.Platform, len(global.sorted))
	copy(out, global.sorted)
	return out
}

func findFor(query string) state.Platform {
	for _, p := range ordered() {
		if p.CanGet(query) {
			return p
		}
	}
	return nil
}

func GetTracks(c *td.Client, m *td.Message, video bool) ([]*state.Track, error) {
	utils.Log.Debug("GetTracks | video:" + strconv.FormatBool(video))

	if urls, _ := utils.ExtractURLs(c, m); len(urls) > 0 {
		tracks, errs := fetchFromURLs(urls, video)
		if len(tracks) > 0 {
			return tracks, nil
		}
		if !hasPlayableReply(c, m) {
			return nil, combineErrs("no supported platform for given URL(s)", errs)
		}
	}

	var searchErr error
	if q := m.Args(); q != "" {
		tracks, err := searchQuery(q, video)
		if err == nil && len(tracks) > 0 {
			return tracks, nil
		}
		if !errors.Is(err, ErrNoTracks) {
			searchErr = err
		}
	}

	if m.ReplyToMessageID() > 0 {
		return fromReply(c, m)
	}

	if searchErr != nil {
		return nil, fmt.Errorf("search failed: %w", searchErr)
	}
	return nil, ErrNoTracks
}

func Download(
	ctx context.Context,
	track *state.Track,
	msg *td.Message,
) (string, error) {
	var errs []string

	for _, p := range ordered() {
		if !p.CanDownload(track.Source) {
			continue
		}

		utils.Log.Debug("Download attempt: " + string(p.Name()))
		path, err := p.Download(ctx, track, msg)
		if err == nil {
			utils.Log.Info("Download ok via " + string(p.Name()) + " -> " + path)
			now := time.Now()
			_ = os.Chtimes(path, now, now)
			return path, nil
		}

		if isDownloadCancelled(err) {
			return "", err
		}

		errs = append(errs, string(p.Name())+": "+err.Error())
	}

	if len(errs) > 0 {
		return "", combineErrs("download failed", errs)
	}
	return "", errors.New("no downloader for source: " + string(track.Source))
}

// IsSupportedURL reports whether any registered platform can handle rawURL.
func IsSupportedURL(rawURL string) bool {
	return findFor(rawURL) != nil
}

// ResolveURL resolves a supported platform URL (track or playlist) into tracks.
func ResolveURL(rawURL string) ([]*state.Track, error) {
	tracks, errs := fetchFromURLs([]string{rawURL}, false)
	if len(tracks) > 0 {
		return tracks, nil
	}
	return nil, combineErrs("no supported platform for given URL", errs)
}

func fetchFromURLs(urls []string, video bool) ([]*state.Track, []string) {
	var tracks []*state.Track
	var errs []string

	for _, u := range urls {
		p := findFor(u)
		if p == nil {
			errs = append(errs, "no platform for: "+u)
			continue
		}

		utils.Log.Debug("URL matched " + string(p.Name()) + ": " + u)
		got, err := p.Get(u, video)
		if err != nil {
			if strings.Contains(err.Error(), "failed to extract metadata") {
				continue
			}
			errs = append(errs, string(p.Name())+": "+err.Error())
			continue
		}
		tracks = append(tracks, got...)
	}

	return tracks, errs
}

func AutoplayTracks(last *state.Track, limit int) ([]*state.Track, error) {
	if last == nil {
		return nil, errors.New("autoplay requires a track")
	}

	ytRaw, ok := GetPlatform(PlatformYouTube)
	if !ok {
		return nil, errors.New("youtube platform not registered")
	}
	yt := ytRaw.(*YouTubePlatform)

	seedID := ""
	if last.Source == PlatformYouTube && last.ID != "" {
		seedID = last.ID
	} else if last.Title != "" {
		if found, err := yt.Get(last.Title, last.Video); err == nil && len(found) > 0 {
			seedID = found[0].ID
		}
	}
	if seedID == "" {
		return nil, errors.New("autoplay could not resolve a YouTube seed")
	}

	tracks, err := yt.fetchMixPlaylist("RD"+seedID, limit)
	if err != nil || len(tracks) == 0 {
		tracks, err = yt.fetchRelatedTracks(seedID, limit)
		if err != nil {
			return nil, err
		}
	}
	return withVideo(tracks, last.Video), nil
}

func searchQuery(q string, video bool) ([]*state.Track, error) {
	if p := findFor(q); p != nil && p.Name() != PlatformYouTube {
		if got, err := p.Get(q, video); err == nil && len(got) > 0 {
			return got, nil
		}
	}

	yt, ok := GetPlatform(PlatformYouTube)
	if !ok {
		return nil, errors.New("youtube platform not registered")
	}

	tracks, err := yt.Get(q, video)
	if err != nil {
		return nil, err
	}
	if len(tracks) == 0 {
		return nil, nil
	}
	return []*state.Track{tracks[0]}, nil
}

func fromReply(c *td.Client, m *td.Message) ([]*state.Track, error) {
	target, isVideo, _ := playableMedia(c, m)
	if target == nil {
		return nil, ErrNotMedia
	}

	tgp, ok := GetPlatform(PlatformTelegram)
	if !ok {
		return nil, errors.New("telegram platform not registered")
	}

	track, err := tgp.(*TelegramPlatform).GetTracksByMessage(c, target)
	if err != nil {
		return nil, err
	}
	track.Video = isVideo
	return []*state.Track{track}, nil
}

func hasPlayableReply(c *td.Client, m *td.Message) bool {
	if m.ReplyToMessageID() <= 0 {
		return false
	}
	msg, _, _ := playableMedia(c, m)
	return msg != nil
}

func combineErrs(prefix string, errs []string) error {
	if len(errs) == 0 {
		return errors.New(prefix)
	}
	return errors.New(prefix + "\n• " + strings.Join(errs, "\n• "))
}
