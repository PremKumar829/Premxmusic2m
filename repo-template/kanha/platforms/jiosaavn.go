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

package platforms

import (
	"context"
	"crypto/des"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	td "github.com/Kanha/Meow"

	state "KanhaMusic/kanha/core/models"
	"KanhaMusic/kanha/logger"
	"KanhaMusic/kanha/utils"
)

const (
	PlatformJioSaavn state.PlatformName = "JioSaavn"

	jioSaavnAPIBase     = "https://www.jiosaavn.com/api.php"
	jioSaavnDESKey      = "38346591"
	jioSaavnSearchLimit = 5
)

var jioSaavnHTTP = &http.Client{Timeout: 10 * time.Second}

type JioSaavnPlatform struct {
	mediaCache *utils.Cache[string, string]
}

func init() {
	Register(&JioSaavnPlatform{
		mediaCache: utils.NewCache[string, string](6 * time.Hour),
	})
}

var jioSaavnSkipKeywords = []string{
	"slowed", "reverb", "lofi", "lo-fi", "remix", "mashup",
	"8d", "nightcore", "sped up", "speed up", "bass boosted",
	"dj", "status", "ringtone", "bgm", "cover", "karaoke",
	"instrumental", "unplugged", "edit", "phonk", "amv",
	"jukebox", "nonstop", "non-stop", "shorts", "podcast",
	"interview", "reaction", "vlog", "full movie", "full video",
	"bhojpuri", "qawwali", "bhajan", "katha", "live performance",
}

// shouldSkipJioSaavn reports whether a query asks for a YouTube-style edit/version
// that is usually missing or mismatched on JioSaavn.
func shouldSkipJioSaavn(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	var b strings.Builder
	b.Grow(len(q) + 2)
	b.WriteByte(' ')
	for _, r := range q {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	b.WriteByte(' ')
	padded := b.String()
	for _, kw := range jioSaavnSkipKeywords {
		if strings.Contains(padded, " "+kw+" ") {
			return true
		}
	}
	return false
}

func tokenizeMatchWords(s string) []string {
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}

// isGoodTrackMatch checks that meaningful query words match on whole-word boundaries
// in title/subtitle (with at least one meaningful hit in title itself) so unrelated
// songs, covers, or filler-word matches are rejected.
func isGoodTrackMatch(query, title, subtitle string) bool {
	stop := map[string]bool{
		"song": true, "songs": true, "music": true, "official": true, "audio": true,
		"video": true, "hd": true, "4k": true, "new": true, "latest": true,
		"full": true, "lyrical": true, "lyrics": true, "feat": true, "ft": true,
		"the": true, "by": true, "from": true, "in": true, "on": true, "of": true,
		"ka": true, "ki": true, "ke": true, "ko": true, "se": true, "me": true,
		"mein": true, "hai": true, "ho": true, "tu": true, "ek": true, "ye": true,
		"wo": true, "ne": true, "pe": true, "par": true, "ab": true, "hi": true,
		"bhi": true, "to": true, "toh": true, "na": true, "ya": true,
	}

	titleWords := tokenizeMatchWords(title)
	subWords := tokenizeMatchWords(subtitle)
	titleSet := make(map[string]bool, len(titleWords))
	allSet := make(map[string]bool, len(titleWords)+len(subWords))
	for _, w := range titleWords {
		titleSet[w] = true
		allSet[w] = true
	}
	for _, w := range subWords {
		allSet[w] = true
	}

	qWords := tokenizeMatchWords(query)
	total := 0
	matched := 0
	titleMatched := 0
	seen := make(map[string]bool, len(qWords))
	for _, w := range qWords {
		if len(w) < 2 || stop[w] || seen[w] {
			continue
		}
		seen[w] = true
		total++
		if allSet[w] {
			matched++
			if titleSet[w] {
				titleMatched++
			}
		}
	}

	if total == 0 {
		// Query contained only short/stop words: require exact normalized title substring
		qt := strings.TrimSpace(strings.ToLower(query))
		return qt != "" && strings.Contains(strings.ToLower(title), qt)
	}
	if titleMatched == 0 {
		return false
	}
	if float64(matched)/float64(total) < 0.75 {
		return false
	}
	for _, nw := range []string{"slowed", "reverb", "lofi", "remix", "mashup", "8d", "nightcore", "karaoke", "instrumental", "ringtone", "cover"} {
		if !titleSet[nw] || seen[nw] {
			continue
		}
		if nw == "lofi" && seen["lo"] && seen["fi"] {
			continue
		}
		return false
	}
	return true
}

func isGoodJioSaavnMatch(query, title, subtitle string) bool {
	return isGoodTrackMatch(query, title, subtitle)
}

func isDurationClose(targetSec, candidateSec int) bool {
	if targetSec <= 0 || candidateSec <= 0 {
		return true
	}
	diff := targetSec - candidateSec
	if diff < 0 {
		diff = -diff
	}
	return diff <= 15
}

func (j *JioSaavnPlatform) Name() state.PlatformName { return PlatformJioSaavn }
func (j *JioSaavnPlatform) Priority() int            { return 95 }

func (j *JioSaavnPlatform) CanGet(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	return strings.Contains(q, "jiosaavn.com/") || strings.Contains(q, "saavn.com/")
}

func (j *JioSaavnPlatform) CanDownload(source state.PlatformName) bool {
	return source == PlatformJioSaavn
}

func (j *JioSaavnPlatform) Get(query string, video bool) ([]*state.Track, error) {
	if video {
		return nil, errors.New("jiosaavn is audio-only")
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("jiosaavn: empty query")
	}

	// If a JioSaavn song URL was pasted, extract a clean search phrase from the slug
	if j.CanGet(q) {
		if u, err := url.Parse(q); err == nil {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) >= 2 && parts[0] == "song" {
				q = strings.ReplaceAll(parts[1], "-", " ")
			}
		}
	}

	return j.Search(q, 1)
}

func (j *JioSaavnPlatform) Search(query string, limit int) ([]*state.Track, error) {
	return j.searchWithDuration(query, limit, 0)
}

// SearchMatch returns the single JioSaavn track that best matches query AND
// matches targetDuration within ±15 seconds (when targetDuration > 0).
func (j *JioSaavnPlatform) SearchMatch(query string, targetDuration int) (*state.Track, error) {
	tracks, err := j.searchWithDuration(query, 1, targetDuration)
	if err != nil || len(tracks) == 0 {
		return nil, err
	}
	return tracks[0], nil
}

func (j *JioSaavnPlatform) searchWithDuration(query string, limit, targetDuration int) ([]*state.Track, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("jiosaavn: empty search query")
	}
	if limit <= 0 {
		limit = 1
	}
	fetchN := limit
	if fetchN < jioSaavnSearchLimit {
		fetchN = jioSaavnSearchLimit
	}

	reqURL := fmt.Sprintf(
		"%s?__call=search.getResults&_format=json&_marker=0&api_version=4&ctx=web6dot0&q=%s&p=1&n=%d",
		jioSaavnAPIBase, url.QueryEscape(q), fetchN,
	)

	var resp struct {
		Results []struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Subtitle string `json:"subtitle"`
			Type     string `json:"type"`
			PermaURL string `json:"perma_url"`
			Image    string `json:"image"`
			MoreInfo struct {
				Duration          json.RawMessage `json:"duration"`
				EncryptedMediaURL string          `json:"encrypted_media_url"`
				Has320            json.RawMessage `json:"320kbps"`
			} `json:"more_info"`
		} `json:"results"`
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("jiosaavn request build failed: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Referer", "https://www.jiosaavn.com/")

	httpResp, err := jioSaavnHTTP.Do(req)
	if err != nil {
		logger.Warnf("[JioSaavn] search request failed for %q: %v", q, err)
		return nil, fmt.Errorf("jiosaavn search failed: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode >= 400 {
		logger.Warnf("[JioSaavn] search HTTP %d for %q", httpResp.StatusCode, q)
		return nil, fmt.Errorf("jiosaavn search HTTP %d", httpResp.StatusCode)
	}

	rawBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("jiosaavn read body failed: %w", err)
	}
	bodyStr := strings.TrimSpace(string(rawBody))
	if idx := strings.IndexByte(bodyStr, '{'); idx > 0 {
		bodyStr = bodyStr[idx:]
	}
	if err := json.Unmarshal([]byte(bodyStr), &resp); err != nil {
		logger.Warnf("[JioSaavn] JSON decode failed for %q: %v", q, err)
		return nil, fmt.Errorf("jiosaavn json decode failed: %w", err)
	}
	if len(resp.Results) == 0 {
		logger.Warnf("[JioSaavn] no results for %q", q)
		return nil, errors.New("jiosaavn: no results")
	}

	tracks := make([]*state.Track, 0, limit)
	for _, item := range resp.Results {
		if item.ID == "" || item.MoreInfo.EncryptedMediaURL == "" {
			continue
		}
		if item.Type != "" && item.Type != "song" {
			continue
		}

		title := strings.TrimSpace(html.UnescapeString(item.Title))
		if title == "" {
			continue
		}
		subtitle := strings.TrimSpace(html.UnescapeString(item.Subtitle))
		if !isGoodJioSaavnMatch(q, title, subtitle) {
			continue
		}

		durStr := strings.Trim(strings.TrimSpace(string(item.MoreInfo.Duration)), "\"")
		dur, _ := strconv.Atoi(durStr)
		if !isDurationClose(targetDuration, dur) {
			logger.Debugf("[JioSaavn] skip %q (dur=%ds != target=%ds)", title, dur, targetDuration)
			continue
		}

		baseMediaURL, err := decryptJioSaavnURL(item.MoreInfo.EncryptedMediaURL)
		if err != nil || baseMediaURL == "" {
			continue
		}

		// Prefer 160kbps AAC for sub-second downloads + crisp Telegram VC quality
		mediaURL := strings.Replace(baseMediaURL, "_96.mp4", "_160.mp4", 1)

		artwork := strings.Replace(item.Image, "150x150.jpg", "500x500.jpg", 1)
		artwork = strings.Replace(artwork, "50x50.jpg", "500x500.jpg", 1)

		trackID := "saavn_" + item.ID
		j.mediaCache.Set(trackID, mediaURL)

		link := item.PermaURL
		if link == "" {
			link = "https://www.jiosaavn.com/"
		}

		tracks = append(tracks, &state.Track{
			ID:       trackID,
			Title:    title,
			Duration: dur,
			Artwork:  artwork,
			URL:      link,
			Video:    false,
			Source:   PlatformJioSaavn,
		})
		if len(tracks) >= limit {
			break
		}
	}

	if len(tracks) == 0 {
		return nil, errors.New("jiosaavn: no matching tracks found")
	}
	return tracks, nil
}

func (j *JioSaavnPlatform) Download(
	ctx context.Context,
	track *state.Track,
	_ *td.Message,
) (string, error) {
	if p := findFile(track); p != "" {
		if info, err := os.Stat(p); err == nil && info.Size() >= minValidDownloadBytes {
			logger.Debug("JioSaavn: cache hit " + p)
			return p, nil
		}
		os.Remove(p)
	}

	if err := os.MkdirAll("downloads", 0o755); err != nil {
		return "", fmt.Errorf("jiosaavn: failed to create downloads dir: %w", err)
	}

	mediaURL, ok := j.mediaCache.Get(track.ID)
	if !ok || mediaURL == "" {
		tracks, err := j.Search(track.Title, 1)
		if err != nil || len(tracks) == 0 {
			return "", errors.New("jiosaavn: could not resolve media url")
		}
		mediaURL, _ = j.mediaCache.Get(tracks[0].ID)
		if mediaURL == "" {
			return "", errors.New("jiosaavn: empty media url")
		}
	}

	candidates := []string{mediaURL}
	if strings.Contains(mediaURL, "_160.mp4") {
		candidates = append(candidates, strings.Replace(mediaURL, "_160.mp4", "_96.mp4", 1))
	}

	path := getPath(track, ".m4a")
	dctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	var lastErr error
	for _, dlURL := range candidates {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		os.Remove(path)
		rResp, err := downloadRC.R().
			SetContext(dctx).
			SetHeader("User-Agent", "Mozilla/5.0").
			SetResponseSaveFileName(path).
			Get(dlURL)
		if err != nil {
			os.Remove(path)
			lastErr = err
			continue
		}
		if rResp.StatusCode() >= 400 {
			os.Remove(path)
			lastErr = fmt.Errorf("HTTP %d", rResp.StatusCode())
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() < minValidDownloadBytes {
			os.Remove(path)
			lastErr = errors.New("downloaded file too small")
			continue
		}
		return path, nil
	}

	if lastErr == nil {
		lastErr = errors.New("jiosaavn download failed")
	}
	return "", fmt.Errorf("jiosaavn: %w", lastErr)
}

// decryptJioSaavnURL decrypts JioSaavn's base64 DES-ECB encrypted_media_url.
func decryptJioSaavnURL(encrypted string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encrypted))
	if err != nil {
		return "", err
	}
	block, err := des.NewCipher([]byte(jioSaavnDESKey))
	if err != nil {
		return "", err
	}
	bs := block.BlockSize()
	if len(raw) == 0 || len(raw)%bs != 0 {
		return "", errors.New("invalid encrypted media block length")
	}

	out := make([]byte, len(raw))
	for i := 0; i < len(raw); i += bs {
		block.Decrypt(out[i:i+bs], raw[i:i+bs])
	}

	// PKCS#5/PKCS#7 unpadding
	pad := int(out[len(out)-1])
	if pad > 0 && pad <= bs && pad <= len(out) {
		valid := true
		for i := len(out) - pad; i < len(out); i++ {
			if out[i] != byte(pad) {
				valid = false
				break
			}
		}
		if valid {
			out = out[:len(out)-pad]
		}
	}

	dec := strings.TrimSpace(string(out))
	if !strings.HasPrefix(dec, "http://") && !strings.HasPrefix(dec, "https://") {
		return "", errors.New("decrypted url is invalid")
	}
	return dec, nil
}
