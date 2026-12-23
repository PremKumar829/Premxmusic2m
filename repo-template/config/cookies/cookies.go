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

package cookies

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"KanhaMusic/kanha/logger"

	"resty.dev/v3"

	"KanhaMusic/config"
)

const cookieDir = "config/cookies"

var (
	cachedFiles []string
	cacheOnce   sync.Once
	client      = resty.New().SetTimeout(30 * time.Second)
)

// Init downloads configured cookie files and refreshes the in-memory cookie cache.
// Call this from main() after logger.SetOutput is configured so status/errors show in logs.
func Init() {
	link := strings.TrimSpace(config.CookiesLink)
	if link == "" {
		logger.Warn("[cookies] COOKIES_LINK is NOT set (YouTube may ask to sign in on server IPs)")
		_ = loadCookieCache()
		return
	}

	logger.Infof("[cookies] Downloading cookies from COOKIES_LINK...")
	loaded := 0
	urls := strings.FieldsSeq(link)
	for url := range urls {
		if err := downloadCookieFile(url); err != nil {
			logger.Warnf("[cookies] Failed to download cookie file: %v", err)
		} else {
			loaded++
		}
	}

	cacheOnce = sync.Once{}
	cachedFiles = nil
	_ = loadCookieCache()
	logger.Infof("[cookies] Ready: %d cookie file(s) available (downloaded=%d)", len(cachedFiles), loaded)
}

func downloadCookieFile(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	if err := os.MkdirAll(cookieDir, 0o755); err != nil {
		return err
	}

	lower := strings.ToLower(rawURL)
	id := filepath.Base(strings.TrimRight(rawURL, "/"))
	fetchURL := rawURL
	if strings.Contains(lower, "batbin.me/") && !strings.Contains(lower, "/raw/") {
		fetchURL = "https://batbin.me/raw/" + id
	} else if strings.Contains(lower, "pastebin.com/") && !strings.Contains(lower, "/raw/") {
		fetchURL = "https://pastebin.com/raw/" + id
	} else if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		fetchURL = "https://batbin.me/raw/" + id
	}

	safeName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, id)
	if safeName == "" {
		safeName = "cookies"
	}
	filePath := filepath.Join(cookieDir, safeName+".txt")

	resp, err := client.R().
		SetResponseSaveFileName(filePath).
		Get(fetchURL)
	if err != nil {
		os.Remove(filePath)
		return err
	}

	if resp.IsStatusFailure() {
		os.Remove(filePath)
		return fmt.Errorf(
			"unexpected status %d from %s",
			resp.StatusCode(),
			fetchURL,
		)
	}

	raw, err := os.ReadFile(filePath)
	if err != nil || len(raw) < 20 {
		os.Remove(filePath)
		return fmt.Errorf("cookie file from %s is empty or invalid", fetchURL)
	}
	trimmed := strings.ToLower(strings.TrimSpace(string(raw)))
	if strings.HasPrefix(trimmed, "<!doctype") || strings.HasPrefix(trimmed, "<html") {
		os.Remove(filePath)
		return fmt.Errorf("cookie url %s returned HTML instead of raw cookies.txt", fetchURL)
	}
	if !strings.Contains(string(raw), "\t") {
		os.Remove(filePath)
		return fmt.Errorf("cookie file from %s is not in Netscape tab-separated format", fetchURL)
	}

	logger.Infof("Loaded cookie file from %s (%d bytes)", fetchURL, len(raw))
	return nil
}

func loadCookieCache() error {
	files, err := filepath.Glob(filepath.Join(cookieDir, "*.txt"))
	if err != nil {
		return err
	}

	var filtered []string

	for _, f := range files {
		if filepath.Base(f) == "example.txt" {
			continue
		}
		filtered = append(filtered, f)
	}

	cachedFiles = filtered
	return nil
}

func GetRandomCookieFile() (string, error) {
	var err error

	cacheOnce.Do(func() {
		err = loadCookieCache()
	})

	if err != nil {
		logger.Warnf("Failed to load cookie cache: %v", err)
		return "", err
	}

	if len(cachedFiles) == 0 {
		logger.Warn("No cookie files available")
		return "", nil
	}

	return cachedFiles[rand.Intn(len(cachedFiles))], nil
}

// HasCookies reports whether at least one valid cookie file is loaded.
func HasCookies() bool {
	var err error
	cacheOnce.Do(func() {
		err = loadCookieCache()
	})
	return err == nil && len(cachedFiles) > 0
}
