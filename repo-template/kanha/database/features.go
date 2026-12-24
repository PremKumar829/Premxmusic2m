/*
 * ● Prime X Music
 * ○ High-performance Telegram voice chat music bot.
 *
 * Copyright (C) 2026 Kanha
 *
 * This program is free software: you can redistribute it and/or modify it under the
 * terms of the GNU General Public License as published by the Free Software Foundation,
 * either version 3 of the License, or (at your option) any later version.
 *
 * Repository: https://github.com/PremKumar829/Premxmusic2m
 */

package database

import (
	"errors"
	"sort"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const maxLikedSongsPerUser = 50

// LikedSong represents a single track saved in a user's personal likes.
type LikedSong struct {
	TrackID  string `bson:"track_id"`
	Title    string `bson:"title"`
	URL      string `bson:"url"`
	Duration int    `bson:"duration"`
	Platform string `bson:"platform"`
}

type userLikesDoc struct {
	UserID int64       `bson:"_id"`
	Songs  []LikedSong `bson:"songs"`
}

// TopSongStat represents play count statistics for a song within a group.
type TopSongStat struct {
	TrackID  string `bson:"track_id"`
	Title    string `bson:"title"`
	URL      string `bson:"url"`
	Duration int    `bson:"duration"`
	Plays    int    `bson:"plays"`
}

// TopDJStat represents request statistics for a user within a group.
type TopDJStat struct {
	UserID   int64  `bson:"user_id"`
	Name     string `bson:"name"`
	Requests int    `bson:"requests"`
}

type groupStatsDoc struct {
	ChatID     int64                  `bson:"_id"`
	TotalPlays int                    `bson:"total_plays"`
	TotalSecs  int                    `bson:"total_secs"`
	Songs      map[string]TopSongStat `bson:"songs"`
	DJs        map[string]TopDJStat   `bson:"djs"`
}

func likesColl() *mongo.Collection {
	if database == nil {
		return nil
	}
	return database.Collection("liked_songs")
}

func groupStatsColl() *mongo.Collection {
	if database == nil {
		return nil
	}
	return database.Collection("group_stats")
}

// GetLikedSongs returns the user's saved favorite songs.
func GetLikedSongs(userID int64) ([]LikedSong, error) {
	col := likesColl()
	if col == nil {
		return nil, errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	var doc userLikesDoc
	err := col.FindOne(dbCtx, bson.M{"_id": userID}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return []LikedSong{}, nil
	}
	if err != nil {
		return nil, err
	}
	return doc.Songs, nil
}

// AddLikedSong adds a song to a user's personal likes.
// Returns added=false if the song was already liked.
func AddLikedSong(userID int64, song LikedSong) (bool, error) {
	col := likesColl()
	if col == nil {
		return false, errors.New("database not initialized")
	}
	existing, err := GetLikedSongs(userID)
	if err != nil {
		return false, err
	}
	for _, s := range existing {
		if s.TrackID == song.TrackID || (song.URL != "" && s.URL == song.URL) {
			return false, nil
		}
	}
	if len(existing) >= maxLikedSongsPerUser {
		return false, errors.New("liked songs limit reached (50 max)")
	}
	updated := append(existing, song)

	dbCtx, cancel := ctx()
	defer cancel()
	_, err = col.UpdateOne(
		dbCtx,
		bson.M{"_id": userID},
		bson.M{"$set": bson.M{"songs": updated}},
		upsertOpt,
	)
	if err != nil {
		return false, err
	}
	return true, nil
}

// RemoveLikedSong removes a song by trackID from a user's personal likes.
func RemoveLikedSong(userID int64, trackID string) (bool, error) {
	col := likesColl()
	if col == nil {
		return false, errors.New("database not initialized")
	}
	existing, err := GetLikedSongs(userID)
	if err != nil {
		return false, err
	}
	out := make([]LikedSong, 0, len(existing))
	removed := false
	for _, s := range existing {
		if s.TrackID == trackID {
			removed = true
			continue
		}
		out = append(out, s)
	}
	if !removed {
		return false, nil
	}

	dbCtx, cancel := ctx()
	defer cancel()
	_, err = col.UpdateOne(
		dbCtx,
		bson.M{"_id": userID},
		bson.M{"$set": bson.M{"songs": out}},
		upsertOpt,
	)
	if err != nil {
		return false, err
	}
	return true, nil
}

// RecordTrackPlay records a played track and requester for group leaderboard stats.
func RecordTrackPlay(chatID, userID int64, userName, trackID, title, url string, duration int) {
	col := groupStatsColl()
	if col == nil || chatID == 0 || trackID == "" {
		return
	}
	dbCtx, cancel := ctx()
	defer cancel()

	var doc groupStatsDoc
	err := col.FindOne(dbCtx, bson.M{"_id": chatID}).Decode(&doc)
	if err != nil && err != mongo.ErrNoDocuments {
		return
	}
	doc.ChatID = chatID
	if doc.Songs == nil {
		doc.Songs = make(map[string]TopSongStat)
	}
	if doc.DJs == nil {
		doc.DJs = make(map[string]TopDJStat)
	}

	doc.TotalPlays++
	if duration > 0 && duration < 3600 {
		doc.TotalSecs += duration
	}

	// Sanitize map keys so MongoDB never rejects dots or dollar signs.
	songKey := sanitizeMongoKey(trackID)
	st := doc.Songs[songKey]
	st.TrackID = trackID
	st.Title = title
	st.URL = url
	st.Duration = duration
	st.Plays++
	doc.Songs[songKey] = st

	// Cap unique stored songs per group at 200 (keep most played).
	if len(doc.Songs) > 200 {
		type kv struct {
			k string
			p int
		}
		items := make([]kv, 0, len(doc.Songs))
		for k, v := range doc.Songs {
			items = append(items, kv{k: k, p: v.Plays})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].p > items[j].p })
		for _, it := range items[200:] {
			delete(doc.Songs, it.k)
		}
	}

	if userID > 0 {
		djKey := int64ToKey(userID)
		dj := doc.DJs[djKey]
		dj.UserID = userID
		if userName != "" {
			dj.Name = userName
		}
		dj.Requests++
		doc.DJs[djKey] = dj
	}

	_, _ = col.UpdateOne(
		dbCtx,
		bson.M{"_id": chatID},
		bson.M{"$set": doc},
		upsertOpt,
	)
}

// GetGroupLeaderboard returns total plays, total seconds, top songs, and top DJs for a chat.
func GetGroupLeaderboard(chatID int64, limit int) (totalPlays, totalSecs int, topSongs []TopSongStat, topDJs []TopDJStat, err error) {
	col := groupStatsColl()
	if col == nil {
		return 0, 0, nil, nil, errors.New("database not initialized")
	}
	if limit <= 0 {
		limit = 5
	}
	dbCtx, cancel := ctx()
	defer cancel()

	var doc groupStatsDoc
	err = col.FindOne(dbCtx, bson.M{"_id": chatID}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return 0, 0, nil, nil, nil
	}
	if err != nil {
		return 0, 0, nil, nil, err
	}

	songs := make([]TopSongStat, 0, len(doc.Songs))
	for _, s := range doc.Songs {
		songs = append(songs, s)
	}
	sort.Slice(songs, func(i, j int) bool { return songs[i].Plays > songs[j].Plays })
	if len(songs) > limit {
		songs = songs[:limit]
	}

	djs := make([]TopDJStat, 0, len(doc.DJs))
	for _, d := range doc.DJs {
		djs = append(djs, d)
	}
	sort.Slice(djs, func(i, j int) bool { return djs[i].Requests > djs[j].Requests })
	if len(djs) > limit {
		djs = djs[:limit]
	}

	return doc.TotalPlays, doc.TotalSecs, songs, djs, nil
}

func sanitizeMongoKey(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '.' || ch == '$' || ch == ' ' || ch == '/' {
			out = append(out, '_')
		} else {
			out = append(out, ch)
		}
	}
	if len(out) == 0 {
		return "unknown"
	}
	return string(out)
}

func int64ToKey(id int64) string {
	if id == 0 {
		return "u_0"
	}
	neg := id < 0
	if neg {
		id = -id
	}
	buf := make([]byte, 0, 22)
	for id > 0 {
		buf = append(buf, byte('0'+id%10))
		id /= 10
	}
	if neg {
		buf = append(buf, '-')
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return "u_" + string(buf)
}
