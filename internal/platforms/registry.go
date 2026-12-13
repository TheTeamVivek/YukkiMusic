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
	"strings"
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

var (
	resolvers   []state.Resolver
	downloaders []state.Downloader
	tgMsg       interface {
		GetTracksByMessage(c *td.Client, msg *td.Message) (*state.Track, error)
	}

	rc = resty.New().SetTimeout(20 * time.Second)
)

// Register registers a plugin as a Resolver, Downloader, or both (called from init).
func Register(p any) {
	if r, ok := p.(state.Resolver); ok {
		resolvers = append(resolvers, r)
		sort.Slice(resolvers, func(i, j int) bool {
			return resolvers[i].Priority() > resolvers[j].Priority()
		})
	}
	if d, ok := p.(state.Downloader); ok {
		downloaders = append(downloaders, d)
		sort.Slice(downloaders, func(i, j int) bool {
			return downloaders[i].Priority() > downloaders[j].Priority()
		})
	}
	if m, ok := p.(interface {
		GetTracksByMessage(c *td.Client, msg *td.Message) (*state.Track, error)
	}); ok {
		tgMsg = m
	}
}

func findResolver(query string) state.Resolver {
	for _, r := range resolvers {
		if r.CanGet(query) {
			return r
		}
	}
	return nil
}

func IsSupportedURL(rawURL string) bool {
	return findResolver(rawURL) != nil
}

func ResolveURL(rawURL string) ([]*state.Track, error) {
	tracks, errs := fetchFromURLs([]string{rawURL}, false)
	if len(tracks) > 0 {
		return tracks, nil
	}
	return nil, joinErrs("no supported platform for given URL", errs)
}

func GetTracks(c *td.Client, m *td.Message, video bool) ([]*state.Track, error) {
	if urls, _ := utils.ExtractURLs(c, m); len(urls) > 0 {
		tracks, errs := fetchFromURLs(urls, video)
		if len(tracks) > 0 {
			return tracks, nil
		}
		if msg, _, _ := playableMedia(c, m); msg == nil {
			return nil, joinErrs("no supported platform for given URL(s)", errs)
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

func Download(ctx context.Context, track *state.Track, msg *td.Message) (string, error) {
	var errs []string
	for _, d := range downloaders {
		if !d.CanDownload(track.Source) {
			continue
		}
		path, err := d.Download(ctx, track, msg)
		if err == nil {
			utils.Log.Info("Download ok via " + string(d.Name()) + " -> " + path)
			now := time.Now()
			_ = os.Chtimes(path, now, now)
			return path, nil
		}
		if isDownloadCancelled(err) {
			return "", err
		}
		errs = append(errs, string(d.Name())+": "+err.Error())
	}
	if len(errs) > 0 {
		return "", joinErrs("download failed", errs)
	}
	return "", errors.New("no downloader for source: " + string(track.Source))
}

func AutoplayTracks(last *state.Track, limit int) ([]*state.Track, error) {
	if last == nil {
		return nil, errors.New("autoplay requires a track")
	}

	seedID := ""
	if last.Source == PlatformYouTube && last.ID != "" {
		seedID = last.ID
	} else if last.Title != "" {
		if found, err := ytPlatform.Get(last.Title, last.Video); err == nil && len(found) > 0 {
			seedID = found[0].ID
		}
	}
	if seedID == "" {
		return nil, errors.New("autoplay could not resolve a YouTube seed")
	}

	tracks, err := ytPlatform.fetchMixPlaylist("RD"+seedID, limit)
	if err != nil || len(tracks) == 0 {
		tracks, err = ytPlatform.fetchRelatedTracks(seedID, limit)
		if err != nil {
			return nil, err
		}
	}
	return withVideo(tracks, last.Video), nil
}

func fetchFromURLs(urls []string, video bool) ([]*state.Track, []string) {
	var tracks []*state.Track
	var errs []string
	for _, u := range urls {
		r := findResolver(u)
		if r == nil {
			errs = append(errs, "no platform for: "+u)
			continue
		}
		got, err := r.Get(u, video)
		if err != nil {
			if !strings.Contains(err.Error(), "failed to extract metadata") {
				errs = append(errs, string(r.Name())+": "+err.Error())
			}
			continue
		}
		tracks = append(tracks, got...)
	}
	return tracks, errs
}

func searchQuery(q string, video bool) ([]*state.Track, error) {
	if r := findResolver(q); r != nil && r.Name() != PlatformYouTube {
		if got, err := r.Get(q, video); err == nil && len(got) > 0 {
			return got, nil
		}
	}
	tracks, err := ytPlatform.Get(q, video)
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
	if tgMsg == nil {
		return nil, errors.New("telegram platform not registered")
	}
	track, err := tgMsg.GetTracksByMessage(c, target)
	if err != nil {
		return nil, err
	}
	track.Video = isVideo
	return []*state.Track{track}, nil
}

func joinErrs(prefix string, errs []string) error {
	if len(errs) == 0 {
		return errors.New(prefix)
	}
	return errors.New(prefix + "\n• " + strings.Join(errs, "\n• "))
}
