/*
 * ● KanhaMusic
 * ○ A high-performance engine for streaming music in Telegram voicechats.
 *
 * Copyright (C) 2026 Kanha
 *
 * This program is free software: you can redistribute it and/or modify it under the
 * terms of the GNU General Public License as published by the Free Software Foundation,
 * either version 3 of the License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful, but WITHOUT ANY
 * WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
 * PARTICULAR PURPOSE. See the GNU General Public License for more details.
 *
 * Repository: https://github.com/Kanha-Team/KanhaMusic
 */

package platforms

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"KanhaMusic/kanha/logger"

	td "github.com/Kanha/Meow"
	"resty.dev/v3"

	"KanhaMusic/config"
	state "KanhaMusic/kanha/core/models"
	"KanhaMusic/kanha/utils"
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
	rc         = resty.New().SetTimeout(20 * time.Second)
	downloadRC = resty.New().SetTimeout(0)
)

func Register(p state.Platform) {
	global.mu.Lock()
	defer global.mu.Unlock()

	global.byName[p.Name()] = p
	global.sorted = append(global.sorted, p)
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
	logger.Debug("GetTracks | video:" + strconv.FormatBool(video))

	if urls, _ := utils.ExtractURLs(c, m); len(urls) > 0 {
		tracks, errs := fetchFromURLs(urls, video)
		if len(tracks) > 0 {
			return tracks, nil
		}
		if !hasPlayableReply(c, m) {
			return nil, combineErrs("no supported platform for given URL(s)", errs)
		}
	}

	if q := m.Args(); q != "" {
		tracks, err := searchQuery(q, video)
		if err == nil && len(tracks) > 0 {
			return tracks, nil
		}
		if err != nil {
			logger.Warnf("[search] query %q (video=%v) failed: %v", q, video, err)
		}
	}

	if m.ReplyToMessageID() > 0 {
		return fromReply(c, m)
	}

	return nil, errors.New("no tracks found")
}

// Download fetches the given track and returns its local file path.
// It tries every registered platform that can download the track's source,
// in priority order, and returns the first successful file path.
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

		logger.Debug("Download attempt: " + string(p.Name()))
		path, err := p.Download(ctx, track, msg)
		if err == nil {
			logger.Info("Download ok via " + string(p.Name()) + " -> " + path)
			return path, nil
		}

		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var tdErr *td.Error
		if errors.As(err, &tdErr) && strings.Contains(strings.ToLower(tdErr.Message), "cancel") {
			return "", err
		}

		errs = append(errs, string(p.Name())+": "+err.Error())
	}

	// Audio fallback chain when all YouTube downloaders fail (e.g. IP bot-check / API timeout)
	if track.Source == PlatformYouTube && !track.Video && ctx.Err() == nil && strings.TrimSpace(track.Title) != "" {
		cleanTitle := cleanTitleForFallback(track.Title)
		if cleanTitle == "" {
			cleanTitle = strings.TrimSpace(track.Title)
		}

		if !shouldSkipJioSaavn(track.Title) {
			if saavnRaw, ok := GetPlatform(PlatformJioSaavn); ok {
				saavn := saavnRaw.(*JioSaavnPlatform)
				if sTracks, sErr := saavn.Search(cleanTitle, 1); sErr == nil && len(sTracks) > 0 {
					logger.Infof("[Download] YouTube failed, falling back to JioSaavn -> %q", sTracks[0].Title)
					if sPath, dlErr := saavn.Download(ctx, sTracks[0], msg); dlErr == nil {
						return sPath, nil
					} else {
						errs = append(errs, "JioSaavn: "+dlErr.Error())
					}
				}
			}
		}

		if ctx.Err() == nil {
			if ytdlpRaw, ok := GetPlatform(PlatformYtDlp); ok {
				ytdlp := ytdlpRaw.(*YtdlpPlatform)
				if scTrack, scErr := ytdlp.SearchSoundCloud(cleanTitle); scErr == nil && scTrack != nil {
					logger.Infof("[Download] YouTube failed, falling back to SoundCloud -> %q", scTrack.Title)
					if scPath, dlErr := ytdlp.Download(ctx, scTrack, msg); dlErr == nil {
						return scPath, nil
					} else {
						errs = append(errs, "SoundCloud: "+dlErr.Error())
					}
				} else if scErr != nil {
					errs = append(errs, "SoundCloudSearch: "+scErr.Error())
				}
			}
		}
	}

	if len(errs) > 0 {
		return "", combineErrs("download failed", errs)
	}
	return "", errors.New("no downloader for source: " + string(track.Source))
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

		logger.Debug("URL matched " + string(p.Name()) + ": " + u)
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

// ResolveQuery resolves a plain URL or search query string to track(s),
// without requiring a Telegram message. Used by features that store a raw
// query/URL (e.g. playlist management) rather than a live message.
func ResolveQuery(query string, video bool) ([]*state.Track, error) {
	if p := findFor(query); p != nil {
		if got, err := p.Get(query, video); err == nil && len(got) > 0 {
			return got, nil
		}
	}
	return searchQuery(query, video)
}

func searchQuery(q string, video bool) ([]*state.Track, error) {
	if p := findFor(q); p != nil && p.Name() != PlatformYouTube {
		if got, err := p.Get(q, video); err == nil && len(got) > 0 {
			return got, nil
		}
	}

	// YouTube FIRST for exact song matches, remixes, lofi, Bhojpuri, official videos & best quality
	yt, ok := GetPlatform(PlatformYouTube)
	if ok {
		if tracks, err := yt.Get(q, video); err == nil && len(tracks) > 0 {
			logger.Infof("[search] YouTube matched %q -> %q", q, tracks[0].Title)
			return []*state.Track{tracks[0]}, nil
		}
	}

	// Secondary search fallback if YouTube search fails
	if !video && !shouldSkipJioSaavn(q) {
		if saavnRaw, ok := GetPlatform(PlatformJioSaavn); ok {
			saavn := saavnRaw.(*JioSaavnPlatform)
			if tracks, err := saavn.Search(q, 1); err == nil && len(tracks) > 0 {
				logger.Infof("[search] JioSaavn fallback matched %q -> %q", q, tracks[0].Title)
				return []*state.Track{tracks[0]}, nil
			}
		}
	}

	// Free no-cookie fallback for audio: SoundCloud via yt-dlp
	if !video {
		if ytdlpRaw, ok := GetPlatform(PlatformYtDlp); ok {
			ytdlp := ytdlpRaw.(*YtdlpPlatform)
			if scTrack, err := ytdlp.SearchSoundCloud(q); err == nil && scTrack != nil {
				logger.Infof("[search] SoundCloud fallback matched %q -> %q", q, scTrack.Title)
				return []*state.Track{scTrack}, nil
			}
		}
	}

	if !ok {
		return nil, errors.New("youtube platform not registered")
	}
	return nil, errors.New("no tracks found")
}

func fromReply(c *td.Client, m *td.Message) ([]*state.Track, error) {
	target, isVideo, _ := playableMedia(c, m)
	if target == nil {
		return nil, errors.New("⚠️ Reply with a valid media (audio/video)")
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

func GetYouTubeMixPlaylist(_ context.Context, playlistID string) ([]*state.Track, error) {
	ytRaw, ok := GetPlatform(PlatformYouTube)
	if !ok {
		return nil, errors.New("youtube platform not registered")
	}
	yt := ytRaw.(*YouTubePlatform)
	limit := config.QueueLimit
	if limit <= 0 {
		limit = 15
	}
	return yt.fetchMixPlaylist(playlistID, limit)
}

func SearchTracks(query string, video bool) ([]*state.Track, error) {
	ytRaw, ok := GetPlatform(PlatformYouTube)
	if !ok {
		return nil, errors.New("youtube platform not registered")
	}
	yt := ytRaw.(*YouTubePlatform)
	return yt.VideoSearch(query)
}
