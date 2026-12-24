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
	"KanhaMusic/config/cookies"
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
	rc              = resty.New().SetTimeout(20 * time.Second)
	downloadRC      = resty.New().SetTimeout(0)
	trackQueryCache = utils.NewCache[string, string](30 * time.Minute)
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

func hasYouTubeFastAuth() bool {
	return cookies.HasCookies() || strings.TrimSpace(config.RiteshAPIKey) != ""
}

func tryAudioFallbacks(
	ctx context.Context,
	track *state.Track,
	msg *td.Message,
	errs *[]string,
) (string, bool) {
	if ctx.Err() != nil || strings.TrimSpace(track.Title) == "" {
		return "", false
	}

	origQuery, _ := trackQueryCache.Get(track.ID)
	cleanTitle := cleanTitleForFallback(track.Title)
	fallbackQueries := make([]string, 0, 2)
	if q := strings.TrimSpace(origQuery); q != "" {
		fallbackQueries = append(fallbackQueries, q)
	}
	if cleanTitle != "" && !strings.EqualFold(cleanTitle, strings.TrimSpace(origQuery)) {
		fallbackQueries = append(fallbackQueries, cleanTitle)
	}
	if len(fallbackQueries) == 0 {
		fallbackQueries = append(fallbackQueries, strings.TrimSpace(track.Title))
	}

	checkText := origQuery
	if strings.TrimSpace(checkText) == "" {
		checkText = track.Title
	}

	if !shouldSkipJioSaavn(checkText) {
		if saavnRaw, ok := GetPlatform(PlatformJioSaavn); ok {
			saavn := saavnRaw.(*JioSaavnPlatform)
			for _, fq := range fallbackQueries {
				if ctx.Err() != nil {
					return "", false
				}
				if sTrack, sErr := saavn.SearchMatch(fq, track.Duration); sErr == nil && sTrack != nil {
					logger.Infof("[Download] JioSaavn matched (%q) -> %q (%ds)", fq, sTrack.Title, sTrack.Duration)
					if sPath, dlErr := saavn.Download(ctx, sTrack, msg); dlErr == nil {
						return sPath, true
					} else {
						*errs = append(*errs, "JioSaavn: "+dlErr.Error())
					}
					break
				}
			}
		}
	}

	if ctx.Err() == nil {
		if ytdlpRaw, ok := GetPlatform(PlatformYtDlp); ok {
			ytdlp := ytdlpRaw.(*YtdlpPlatform)
			for _, fq := range fallbackQueries {
				if ctx.Err() != nil {
					return "", false
				}
				if scTrack, scErr := ytdlp.SearchSoundCloud(fq); scErr == nil && scTrack != nil {
					if !isDurationClose(track.Duration, scTrack.Duration) {
						continue
					}
					logger.Infof("[Download] SoundCloud matched (%q) -> %q (%ds)", fq, scTrack.Title, scTrack.Duration)
					if scPath, dlErr := ytdlp.Download(ctx, scTrack, msg); dlErr == nil {
						return scPath, true
					} else {
						*errs = append(*errs, "SoundCloud: "+dlErr.Error())
					}
					break
				} else if scErr != nil {
					*errs = append(*errs, "SoundCloudSearch: "+scErr.Error())
				}
			}
		}
	}

	return "", false
}

// Download fetches the given track and returns its local file path.
// For YouTube audio tracks, it races fast JioSaavn (0.5–1.5s) in parallel with
// RiteshApi so the first valid audio file wins immediately without waiting for slow timeouts.
func Download(
	ctx context.Context,
	track *state.Track,
	msg *td.Message,
) (string, error) {
	logger.Infof("[Download] Starting %q (id=%s, source=%s, video=%v)", track.Title, track.ID, track.Source, track.Video)
	var errs []string

	// Fast parallel race for YouTube audio tracks: JioSaavn vs RiteshApi (when API key is set)
	if track.Source == PlatformYouTube && !track.Video {
		riteshPlat, hasRitesh := GetPlatform(PlatformRiteshApi)
		useRitesh := hasRitesh && riteshPlat.CanDownload(track.Source)

		origQuery, _ := trackQueryCache.Get(track.ID)
		cleanTitle := cleanTitleForFallback(track.Title)
		checkText := origQuery
		if strings.TrimSpace(checkText) == "" {
			checkText = track.Title
		}
		saavnPlat, hasSaavn := GetPlatform(PlatformJioSaavn)
		useSaavn := hasSaavn && !shouldSkipJioSaavn(checkText)

		if useSaavn && useRitesh {
			type raceResult struct {
				source string
				path   string
				err    error
			}
			raceCtx, raceCancel := context.WithCancel(ctx)
			defer raceCancel()
			ch := make(chan raceResult, 2)

			fallbackQueries := make([]string, 0, 2)
			if q := strings.TrimSpace(origQuery); q != "" {
				fallbackQueries = append(fallbackQueries, q)
			}
			if cleanTitle != "" && !strings.EqualFold(cleanTitle, strings.TrimSpace(origQuery)) {
				fallbackQueries = append(fallbackQueries, cleanTitle)
			}
			if len(fallbackQueries) == 0 {
				fallbackQueries = append(fallbackQueries, strings.TrimSpace(track.Title))
			}

			go func() {
				saavn := saavnPlat.(*JioSaavnPlatform)
				var lastErr error
				for _, fq := range fallbackQueries {
					if raceCtx.Err() != nil {
						ch <- raceResult{source: "JioSaavn", err: raceCtx.Err()}
						return
					}
					sTrack, sErr := saavn.SearchMatch(fq, track.Duration)
					if sErr != nil || sTrack == nil {
						lastErr = sErr
						continue
					}
					logger.Infof("[Race] JioSaavn matched (%q) -> %q (%ds)", fq, sTrack.Title, sTrack.Duration)
					p, dlErr := saavn.Download(raceCtx, sTrack, msg)
					if dlErr == nil {
						ch <- raceResult{source: "JioSaavn", path: p}
						return
					}
					lastErr = dlErr
					break
				}
				if lastErr == nil {
					lastErr = errors.New("no match")
				}
				ch <- raceResult{source: "JioSaavn", err: lastErr}
			}()

			go func() {
				p, dlErr := riteshPlat.Download(raceCtx, track, msg)
				ch <- raceResult{source: "RiteshApi", path: p, err: dlErr}
			}()

			for i := 0; i < 2; i++ {
				res := <-ch
				if res.err == nil && res.path != "" {
					raceCancel()
					logger.Infof("[Race] Winner=%s -> %s", res.source, res.path)
					return res.path, nil
				}
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				if res.err != nil && !errors.Is(res.err, context.Canceled) {
					errs = append(errs, res.source+": "+res.err.Error())
				}
			}
			raceCancel()

			// Both JioSaavn & RiteshApi missed/failed -> try SoundCloud (fast, no cookies) then yt-dlp
			if ytdlpRaw, ok := GetPlatform(PlatformYtDlp); ok && ctx.Err() == nil {
				ytdlp := ytdlpRaw.(*YtdlpPlatform)
				for _, fq := range fallbackQueries {
					if ctx.Err() != nil {
						return "", ctx.Err()
					}
					if scTrack, scErr := ytdlp.SearchSoundCloud(fq); scErr == nil && scTrack != nil {
						if !isDurationClose(track.Duration, scTrack.Duration) {
							continue
						}
						logger.Infof("[Download] SoundCloud matched (%q) -> %q (%ds)", fq, scTrack.Title, scTrack.Duration)
						if scPath, dlErr := ytdlp.Download(ctx, scTrack, msg); dlErr == nil {
							return scPath, nil
						} else {
							errs = append(errs, "SoundCloud: "+dlErr.Error())
						}
						break
					} else if scErr != nil {
						errs = append(errs, "SoundCloudSearch: "+scErr.Error())
					}
				}
				if ctx.Err() == nil {
					if ytPath, ytErr := ytdlp.Download(ctx, track, msg); ytErr == nil {
						return ytPath, nil
					} else {
						errs = append(errs, "YtDlp: "+ytErr.Error())
					}
				}
			}
			if len(errs) > 0 {
				return "", combineErrs("download failed", errs)
			}
			return "", errors.New("download failed")
		}
	}

	triedFallbacks := false

	// Fast no-cookie mode: for YouTube audio tracks when no Ritesh key/cookies are set,
	// try instant JioSaavn 160k / SoundCloud BEFORE hitting blocked YouTube yt-dlp.
	if track.Source == PlatformYouTube && !track.Video && !hasYouTubeFastAuth() {
		triedFallbacks = true
		if p, ok := tryAudioFallbacks(ctx, track, msg, &errs); ok {
			return p, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}

	for _, p := range ordered() {
		if !p.CanDownload(track.Source) {
			continue
		}

		// If RiteshApi already failed and we have no YouTube cookies, try instant
		// JioSaavn / SoundCloud BEFORE wasting time on cookie-less yt-dlp.
		if !triedFallbacks && p.Name() == PlatformYtDlp && track.Source == PlatformYouTube && !track.Video && !cookies.HasCookies() {
			triedFallbacks = true
			if fp, ok := tryAudioFallbacks(ctx, track, msg, &errs); ok {
				return fp, nil
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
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

	// Audio fallback chain when all YouTube downloaders fail (only if we didn't already run it)
	if !triedFallbacks && track.Source == PlatformYouTube && !track.Video && hasYouTubeFastAuth() && ctx.Err() == nil {
		if p, ok := tryAudioFallbacks(ctx, track, msg, &errs); ok {
			return p, nil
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

	// Fast zero-cookie mode: when neither COOKIES_LINK nor RITESH_API_KEY is set,
	// audio queries play instantly via JioSaavn 320k (0.5s) or SoundCloud (2s) without YouTube bot-blocks.
	if !video && !hasYouTubeFastAuth() {
		if !shouldSkipJioSaavn(q) {
			if saavnRaw, ok := GetPlatform(PlatformJioSaavn); ok {
				saavn := saavnRaw.(*JioSaavnPlatform)
				if tracks, err := saavn.Search(q, 1); err == nil && len(tracks) > 0 {
					logger.Infof("[search] Fast JioSaavn matched %q -> %q", q, tracks[0].Title)
					return []*state.Track{tracks[0]}, nil
				}
			}
		}
		if ytdlpRaw, ok := GetPlatform(PlatformYtDlp); ok {
			ytdlp := ytdlpRaw.(*YtdlpPlatform)
			if scTrack, err := ytdlp.SearchSoundCloud(q); err == nil && scTrack != nil {
				logger.Infof("[search] Fast SoundCloud matched %q -> %q", q, scTrack.Title)
				return []*state.Track{scTrack}, nil
			}
		}
	}

	// YouTube search (primary when COOKIES_LINK / RITESH_API_KEY is configured, and always for /vplay video)
	yt, ok := GetPlatform(PlatformYouTube)
	if ok {
		if tracks, err := yt.Get(q, video); err == nil && len(tracks) > 0 {
			trackQueryCache.Set(tracks[0].ID, strings.TrimSpace(q))
			logger.Infof("[search] YouTube matched %q -> %q", q, tracks[0].Title)
			return []*state.Track{tracks[0]}, nil
		}
	}

	// Secondary search fallback when YouTube search fails in auth mode
	if !video && hasYouTubeFastAuth() {
		if !shouldSkipJioSaavn(q) {
			if saavnRaw, ok := GetPlatform(PlatformJioSaavn); ok {
				saavn := saavnRaw.(*JioSaavnPlatform)
				if tracks, err := saavn.Search(q, 1); err == nil && len(tracks) > 0 {
					logger.Infof("[search] JioSaavn fallback matched %q -> %q", q, tracks[0].Title)
					return []*state.Track{tracks[0]}, nil
				}
			}
		}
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
