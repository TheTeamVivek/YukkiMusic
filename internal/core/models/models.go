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

package models

import (
	"context"

	td "github.com/AshokShau/gotdbot"
)

type (
	PlatformName string

	Track struct {
		ID        string       // track unique id
		Title     string       // title
		Duration  int          // track duration in seconds
		Artwork   string       // thumbnail url of the track
		URL       string       // track url
		Requester string       // html mention or @username who requested this track
		Video     bool         // whether this track will be played as video
		Source    PlatformName // unique PlatformName
	}

	// Resolver resolves a query or URL into playable tracks.
	Resolver interface {
		Name() PlatformName
		Priority() int
		CanGet(query string) bool
		Get(query string, video bool) ([]*Track, error)
	}

	// Downloader downloads a resolved track and returns its local file path.
	Downloader interface {
		Name() PlatformName
		Priority() int
		CanDownload(source PlatformName) bool
		Download(ctx context.Context, track *Track, msg *td.Message) (string, error)
	}
)
