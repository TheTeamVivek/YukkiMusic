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
	"regexp"
	"strconv"
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"

	"yukkimusic/config"
	"yukkimusic/internal/core"
	state "yukkimusic/internal/core/models"
	"yukkimusic/internal/utils"
	"yukkimusic/ntgcalls"
)

const PlatformTelegram state.PlatformName = "Telegram"

type TelegramPlatform struct{}

var (
	telegramLinkRegex = regexp.MustCompile(
		`^(?:(?:https?://)?t\.me/((c/)?[\w\d_-]+/\d+|[\w\d_-]+)|@[\w\d_-]+)$`,
	)
	telegramExtractRegex = regexp.MustCompile(
		`^(?:https?://)?t\.me/(c/)?([\w\d_-]+)/(\d+)(?:\?.*)?$`,
	)
	telegramProfileRegex = regexp.MustCompile(
		`^(?:(?:https?://)?t\.me/|@)([\w\d_-]{4,})/?$`,
	)
	telegramMsgCache     = utils.NewCache[string, *td.Message](1 * time.Hour)
	telegramFileIDCache  = utils.NewCache[string, int32](1 * time.Hour)
	telegramProfileCache = utils.NewCache[string, []*state.Track](10 * time.Minute)
)

func init() {
	Register(&TelegramPlatform{})
}

func (t *TelegramPlatform) Name() state.PlatformName { return PlatformTelegram }
func (t *TelegramPlatform) Priority() int            { return 100 }

func (t *TelegramPlatform) CanGet(query string) bool {
	return telegramLinkRegex.MatchString(strings.TrimSpace(query))
}

func (t *TelegramPlatform) Get(query string, _ bool) ([]*state.Track, error) {
	query = strings.TrimSpace(query)

	if telegramExtractRegex.MatchString(query) {
		msg, err := fetchTelegramMessage(query)
		if err != nil {
			return nil, err
		}

		_, isVideo, isAudio := playableMedia(core.Bot, msg)
		if !isVideo && !isAudio {
			return nil, errors.New("message does not contain playable media")
		}

		track, err := t.GetTracksByMessage(core.Bot, msg)
		if err != nil {
			return nil, err
		}
		track.Video = isVideo
		return []*state.Track{track}, nil
	}

	if matches := telegramProfileRegex.FindStringSubmatch(query); len(matches) >= 2 {
		return t.getProfileAudios(matches[1])
	}

	return nil, errors.New("invalid Telegram link")
}

func (t *TelegramPlatform) getProfileAudios(username string) ([]*state.Track, error) {
	chat, err := core.Bot.SearchPublicChat(username)
	if err != nil || chat == nil {
		return nil, fmt.Errorf("failed to resolve @%s: %w", username, err)
	}
	pt, ok := chat.Type.(*td.ChatTypePrivate)
	if !ok {
		return nil, errors.New("profile audio is only supported for user profiles")
	}
	return profileAudios(pt.UserId)
}

// profileAudios returns playable audio tracks pinned to a user's Telegram profile,
// respecting config.DurationLimit and config.QueueLimit.
func profileAudios(userID int64) ([]*state.Track, error) {
	key := strconv.FormatInt(userID, 10)
	if cached, ok := telegramProfileCache.Get(key); ok {
		return cached, nil
	}

	var tracks []*state.Track
	seen := make(map[string]struct{})
	var offset int32

	for {
		batch := int32(100)
		if config.QueueLimit > 0 {
			rem := config.QueueLimit - len(tracks)
			if rem <= 0 {
				break
			}
			if rem < int(batch) {
				batch = int32(rem)
			}
		}

		audios, err := core.Bot.GetUserProfileAudios(batch, userID, &td.GetUserProfileAudiosOpts{Offset: offset})
		if err != nil {
			if len(tracks) > 0 {
				break
			}
			return nil, fmt.Errorf("failed to fetch profile audio: %w", err)
		}
		if audios == nil || len(audios.Audios) == 0 {
			break
		}

		for _, a := range audios.Audios {
			if config.QueueLimit > 0 && len(tracks) >= config.QueueLimit {
				break
			}
			if a.Audio == nil || a.Audio.Remote == nil || a.Audio.Remote.Id == "" {
				continue
			}
			if config.DurationLimit > 0 && int(a.Duration) > config.DurationLimit {
				continue
			}
			id := a.Audio.Remote.Id
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}

			title := firstNonEmpty(a.Title, a.FileName, "Telegram Audio")
			if a.Performer != "" && a.Title != "" {
				title = a.Performer + " — " + a.Title
			}
			telegramFileIDCache.Set(id, a.Audio.Id)
			tracks = append(tracks, &state.Track{
				ID:       id,
				Title:    title,
				Duration: int(a.Duration),
				Source:   PlatformTelegram,
			})
		}

		if len(audios.Audios) < int(batch) {
			break
		}
		offset += int32(len(audios.Audios))
	}

	if len(tracks) == 0 {
		return nil, ErrNoTracks
	}
	telegramProfileCache.Set(key, tracks)
	return tracks, nil
}

func fetchTelegramMessage(query string) (*td.Message, error) {
	if !strings.HasPrefix(query, "http://") && !strings.HasPrefix(query, "https://") {
		query = "https://" + query
	}

	info, err := core.Bot.GetMessageLinkInfo(query)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve message link: %w", err)
	}
	if info == nil || info.Message == nil {
		return nil, errors.New("could not fetch message from link")
	}

	return info.Message, nil
}

func (t *TelegramPlatform) CanDownload(source state.PlatformName) bool {
	return source == PlatformTelegram
}

func (t *TelegramPlatform) Download(
	ctx context.Context,
	track *state.Track,
	statusMsg *td.Message,
) (string, error) {
	ext := ".mp3"
	if track.Video {
		ext = ".mp4"
	}
	path := trackPath(track, ext)

	if fileExists(path) {
		t.ensureDuration(track, path)
		return path, nil
	}

	var outPath string
	var err error
	if msg, ok := telegramMsgCache.Get(track.ID); ok {
		outPath, err = downloadTDLibMessage(ctx, msg, path, statusMsg)
	} else if fileID, ok := telegramFileIDCache.Get(track.ID); ok {
		outPath, err = downloadTDLibFileID(ctx, fileID, track.ID, path, statusMsg)
	} else if fetched, fetchErr := fetchTelegramMessage(track.URL); fetchErr == nil {
		outPath, err = downloadTDLibMessage(ctx, fetched, path, statusMsg)
	} else if rf, rfErr := core.Bot.GetRemoteFile(track.ID, nil); rfErr == nil && rf != nil {
		outPath, err = downloadTDLibFileID(ctx, rf.Id, track.ID, path, statusMsg)
	} else {
		return "", errors.New("failed to locate file")
	}
	if err != nil {
		return "", err
	}

	t.ensureDuration(track, outPath)
	return outPath, nil
}

func (t *TelegramPlatform) ensureDuration(track *state.Track, path string) {
	if track.Duration != 0 {
		return
	}
	if info, err := ntgcalls.GetMediaInfo(path, ntgcalls.CaptureStream); err == nil && info.DurationMs > 0 {
		track.Duration = int(info.DurationMs / 1000)
		return
	}
	if dur, err := utils.GetDurationByFFProbe(path); err == nil {
		track.Duration = dur
	} else {
		utils.Log.Errorf("GetDurationByFFProbe failed for %q: %v", path, err)
	}
}

func downloadTDLibMessage(
	ctx context.Context,
	msg *td.Message,
	dstPath string,
	statusMsg *td.Message,
) (string, error) {
	if msg == nil {
		return "", errors.New("nil message")
	}
	fileID := msg.RemoteFileID()
	if OnDownloadStart != nil {
		OnDownloadStart(fileID, statusMsg)
	}
	return finalizeTDLibDownload(ctx, dstPath, func() (*td.File, error) {
		return msg.Download(core.Bot, 1, &td.DownloadFileOpts{Synchronous: true})
	})
}

func downloadTDLibFileID(
	ctx context.Context,
	tdFileID int32,
	remoteID, dstPath string,
	statusMsg *td.Message,
) (string, error) {
	if OnDownloadStart != nil {
		OnDownloadStart(remoteID, statusMsg)
	}
	return finalizeTDLibDownload(ctx, dstPath, func() (*td.File, error) {
		return core.Bot.DownloadFile(tdFileID, 1, &td.DownloadFileOpts{Synchronous: true})
	})
}

func finalizeTDLibDownload(
	ctx context.Context,
	dstPath string,
	fetch func() (*td.File, error),
) (string, error) {
	file, err := fetch()
	if err != nil {
		_ = os.Remove(dstPath)
		if isDownloadCancelled(err) || (ctx != nil && ctx.Err() != nil) {
			return "", context.Canceled
		}
		return "", fmt.Errorf("download failed: %w", err)
	}
	if file == nil || file.Local == nil || file.Local.Path == "" {
		_ = os.Remove(dstPath)
		return "", errors.New("downloaded file missing")
	}

	if err := copyFile(file.Local.Path, dstPath); err != nil {
		_ = os.Remove(dstPath)
		return "", fmt.Errorf("copy failed: %w", err)
	}
	_ = os.Remove(file.Local.Path)
	return dstPath, nil
}

func (t *TelegramPlatform) GetTracksByMessage(c *td.Client, msg *td.Message) (*state.Track, error) {
	if msg == nil {
		return nil, errors.New("nil message")
	}

	if msg.RemoteFileID() == "" && msg.ReplyToMessageID() > 0 {
		r, err := msg.GetRepliedMessage(c)
		if err == nil && r.RemoteFileID() != "" {
			msg = r
		}
	}

	if msg.RemoteFileID() == "" {
		return nil, ErrNotMedia
	}

	title := "Telegram File"
	switch content := msg.Content.(type) {
	case *td.MessageAudio:
		if content.Audio != nil {
			title = firstNonEmpty(content.Audio.Title, content.Audio.FileName, title)
		}
	case *td.MessageVideo:
		if content.Video != nil {
			title = firstNonEmpty(content.Video.FileName, title)
		}
	case *td.MessageVoiceNote:
		title = "Voice Note"
	case *td.MessageDocument:
		if content.Document != nil {
			title = firstNonEmpty(content.Document.FileName, title)
		}
	}

	trackURL := ""
	if link, err := msg.GetLink(c); err == nil && link != nil {
		trackURL = link.Link
	}

	track := &state.Track{
		ID:       msg.RemoteFileID(),
		Title:    title,
		Duration: utils.GetDuration(msg),
		URL:      trackURL,
		Source:   PlatformTelegram,
	}
	telegramMsgCache.Set(track.ID, msg)

	return track, nil
}
