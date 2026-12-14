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

package core

import (
	"os"
	"path/filepath"
	"time"
)

const (
	downloadsDir = "downloads"
	maxIdle      = 2 * time.Hour
)

func startCleanup() {
	go func() {
		for range time.Tick(10 * time.Minute) {
			entries, _ := os.ReadDir(downloadsDir)
			for _, e := range entries {
				info, err := e.Info()
				if err == nil && time.Since(info.ModTime()) > maxIdle {
					_ = os.Remove(filepath.Join(downloadsDir, e.Name()))
				}
			}
		}
	}()
}

func touch(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}
