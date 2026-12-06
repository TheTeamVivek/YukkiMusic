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

package database

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	state "yukkimusic/internal/core/models"
)

const (
	MaxPlaylistsPerUser  = 5
	MaxTracksPerPlaylist = 35
	DefaultPlaylistName  = "Favorites"
)

var (
	ErrPlaylistLimit      = errors.New("playlist limit reached")
	ErrPlaylistTrackLimit = errors.New("playlist track limit reached")
	ErrPlaylistNotFound   = errors.New("playlist not found")
	ErrPlaylistExists     = errors.New("playlist already exists")
	ErrPlaylistNotOwner   = errors.New("not playlist owner")
)

type PlaylistTrack struct {
	ID       string `bson:"id"`
	Title    string `bson:"title"`
	Artwork  string `bson:"artwork"`
	URL      string `bson:"url"`
	Duration int    `bson:"duration"`
	Source   string `bson:"source"`
}

type Playlist struct {
	ID        string          `bson:"_id"`
	UserID    int64           `bson:"user_id"`
	Name      string          `bson:"name"`
	Tracks    []PlaylistTrack `bson:"tracks"`
	CreatedAt time.Time       `bson:"created_at"`
	UpdatedAt time.Time       `bson:"updated_at"`
}

func (p *Playlist) ToStateTracks(requester string, video bool) []*state.Track {
	if p == nil || len(p.Tracks) == 0 {
		return nil
	}
	out := make([]*state.Track, 0, len(p.Tracks))
	for _, t := range p.Tracks {
		out = append(out, &state.Track{
			ID:        t.ID,
			Title:     t.Title,
			Artwork:   t.Artwork,
			URL:       t.URL,
			Duration:  t.Duration,
			Source:    state.PlatformName(t.Source),
			Requester: requester,
			Video:     video,
		})
	}
	return out
}

func ensurePlaylistIndexes() {
	if playlistsColl == nil {
		return
	}
	c, cancel := ctx()
	defer cancel()
	_, err := playlistsColl.Indexes().CreateOne(c, mongo.IndexModel{
		Keys: bson.D{{Key: "user_id", Value: 1}},
	})
	if err != nil {
		logr.Warnf("failed to create playlists index: %v", err)
	}
}

func newPlaylistID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "pl_" + hex.EncodeToString(b[:])
}

func cachePlaylist(pl *Playlist) {
	if pl == nil {
		return
	}
	playlistCache.Set(pl.ID, pl)
	if list, found := userPlaylistsCache.Get(pl.UserID); found {
		updated := make([]*Playlist, 0, len(list)+1)
		replaced := false
		for _, item := range list {
			if item.ID == pl.ID {
				updated = append(updated, pl)
				replaced = true
			} else {
				updated = append(updated, item)
			}
		}
		if !replaced {
			updated = append(updated, pl)
		}
		userPlaylistsCache.Set(pl.UserID, updated)
	}
}

func CreatePlaylist(userID int64, name string) (*Playlist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("empty playlist name")
	}
	if runes := []rune(name); len(runes) > 32 {
		name = string(runes[:32])
	}

	existing, err := GetUserPlaylists(userID)
	if err != nil {
		return nil, err
	}
	if len(existing) >= MaxPlaylistsPerUser {
		return nil, ErrPlaylistLimit
	}
	for _, p := range existing {
		if strings.EqualFold(p.Name, name) {
			return nil, ErrPlaylistExists
		}
	}

	now := time.Now().UTC()
	pl := &Playlist{
		ID:        newPlaylistID(),
		UserID:    userID,
		Name:      name,
		Tracks:    []PlaylistTrack{},
		CreatedAt: now,
		UpdatedAt: now,
	}

	c, cancel := ctx()
	defer cancel()
	if _, err := playlistsColl.InsertOne(c, pl); err != nil {
		return nil, err
	}
	cachePlaylist(pl)
	return pl, nil
}

func GetPlaylist(id string) (*Playlist, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrPlaylistNotFound
	}
	if pl, found := playlistCache.Get(id); found {
		return pl, nil
	}

	c, cancel := ctx()
	defer cancel()
	var pl Playlist
	err := playlistsColl.FindOne(c, bson.M{"_id": id}).Decode(&pl)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrPlaylistNotFound
	}
	if err != nil {
		return nil, err
	}
	playlistCache.Set(id, &pl)
	return &pl, nil
}

func GetUserPlaylists(userID int64) ([]*Playlist, error) {
	if list, found := userPlaylistsCache.Get(userID); found {
		return list, nil
	}

	c, cancel := ctx()
	defer cancel()
	cur, err := playlistsColl.Find(c, bson.M{"user_id": userID})
	if err != nil {
		return nil, err
	}
	defer cur.Close(c)

	var out []*Playlist
	for cur.Next(c) {
		var pl Playlist
		if err := cur.Decode(&pl); err != nil {
			return nil, err
		}
		p := &pl
		playlistCache.Set(p.ID, p)
		out = append(out, p)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	userPlaylistsCache.Set(userID, out)
	return out, nil
}

func GetPlaylistByNameOrID(userID int64, query string) (*Playlist, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, ErrPlaylistNotFound
	}
	if strings.HasPrefix(q, "pl_") {
		return GetPlaylist(q)
	}
	list, err := GetUserPlaylists(userID)
	if err != nil {
		return nil, err
	}
	for _, pl := range list {
		if strings.EqualFold(pl.Name, q) {
			return pl, nil
		}
	}
	return nil, ErrPlaylistNotFound
}

func GetOrCreateDefaultPlaylist(userID int64) (*Playlist, error) {
	list, err := GetUserPlaylists(userID)
	if err != nil {
		return nil, err
	}
	if len(list) > 0 {
		for _, pl := range list {
			if strings.EqualFold(pl.Name, DefaultPlaylistName) {
				return pl, nil
			}
		}
		return list[0], nil
	}
	return CreatePlaylist(userID, DefaultPlaylistName)
}

func DeletePlaylist(id string, userID int64) error {
	c, cancel := ctx()
	defer cancel()
	res, err := playlistsColl.DeleteOne(c, bson.M{"_id": id, "user_id": userID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrPlaylistNotFound
	}
	playlistCache.Delete(id)
	if list, found := userPlaylistsCache.Get(userID); found {
		filtered := make([]*Playlist, 0, len(list))
		for _, item := range list {
			if item.ID != id {
				filtered = append(filtered, item)
			}
		}
		userPlaylistsCache.Set(userID, filtered)
	}
	return nil
}

func AddTrackToPlaylist(id string, userID int64, track PlaylistTrack) (bool, error) {
	pl, err := GetPlaylist(id)
	if err != nil {
		return false, err
	}
	if pl.UserID != userID {
		return false, ErrPlaylistNotOwner
	}
	for _, t := range pl.Tracks {
		if (track.ID != "" && t.ID == track.ID) || (track.URL != "" && t.URL == track.URL) {
			return false, nil
		}
	}
	if len(pl.Tracks) >= MaxTracksPerPlaylist {
		return false, ErrPlaylistTrackLimit
	}

	now := time.Now().UTC()
	c, cancel := ctx()
	defer cancel()
	_, err = playlistsColl.UpdateOne(
		c,
		bson.M{"_id": id, "user_id": userID},
		bson.M{
			"$push": bson.M{"tracks": track},
			"$set":  bson.M{"updated_at": now},
		},
	)
	if err != nil {
		return false, err
	}

	newTracks := make([]PlaylistTrack, len(pl.Tracks)+1)
	copy(newTracks, pl.Tracks)
	newTracks[len(pl.Tracks)] = track
	updated := *pl
	updated.Tracks = newTracks
	updated.UpdatedAt = now
	cachePlaylist(&updated)
	return true, nil
}

func RemoveTrackFromPlaylist(id string, userID int64, indexOrID string) (*PlaylistTrack, error) {
	pl, err := GetPlaylist(id)
	if err != nil {
		return nil, err
	}
	if pl.UserID != userID {
		return nil, ErrPlaylistNotOwner
	}

	removeIdx := -1
	for i := range pl.Tracks {
		if pl.Tracks[i].ID == indexOrID || pl.Tracks[i].URL == indexOrID {
			removeIdx = i
			break
		}
	}
	if removeIdx == -1 {
		return nil, ErrPlaylistNotFound
	}
	removed := pl.Tracks[removeIdx]

	now := time.Now().UTC()
	c, cancel := ctx()
	defer cancel()
	_, err = playlistsColl.UpdateOne(
		c,
		bson.M{"_id": id, "user_id": userID},
		bson.M{
			"$pull": bson.M{"tracks": bson.M{"id": removed.ID, "url": removed.URL}},
			"$set":  bson.M{"updated_at": now},
		},
	)
	if err != nil {
		return nil, err
	}

	newTracks := make([]PlaylistTrack, 0, len(pl.Tracks)-1)
	newTracks = append(newTracks, pl.Tracks[:removeIdx]...)
	newTracks = append(newTracks, pl.Tracks[removeIdx+1:]...)
	updated := *pl
	updated.Tracks = newTracks
	updated.UpdatedAt = now
	cachePlaylist(&updated)
	return &removed, nil
}
