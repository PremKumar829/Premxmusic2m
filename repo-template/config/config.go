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

package config

import (
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	"KanhaMusic/kanha/logger"

	_ "github.com/joho/godotenv/autoload"
)

var (
	// Required
	APIID          = int32(getEnvInt64("API_ID"))
	APIHash        = getEnv("API_HASH")
	Token          = getEnv("TOKEN")
	MongoURI       = getEnv("MONGO_DB_URI")
	StringSessions = getEnvStrings("STRING_SESSIONS")

	// Optional
	DBName        = getEnv("DB_NAME", "PrimeXMusic")
	SessionType   = getEnv("SESSION_TYPE", "pyrogram")
	LoggerID      = getEnvInt64("LOGGER_ID", 0)
	OwnerID       = getEnvInt64("OWNER_ID", 0)
	OwnerUsername = getEnv("OWNER_USERNAME", "PREMGUPTA2M")
	DevURL        = getEnv("DEV_URL", getEnv("DEVELOPER_URL", "https://t.me/PREMGUPTA2M"))
	DisableColour = getEnvBool("DISABLE_COLOUR", false)
	EnableSpoiler = getEnvBool("ENABLE_SPOILER", getEnvBool("SPOILER", false))
	RiteshAPIURL  = getEnv("RITESH_API_URL", "https://api.riteshyt.in")
	RiteshAPIKey  = getEnv("RITESH_API_KEY", "")

	DefaultLang    = getEnv("DEFAULT_LANG", "en")
	DurationLimit  = getEnvInt("DURATION_LIMIT", 4200)
	LeaveOnDemoted = getEnvBool("LEAVE_ON_DEMOTED", false)
	QueueLimit     = getEnvInt("QUEUE_LIMIT", 24)

	SupportChat    = getEnv("SUPPORT_CHAT", "https://t.me/PrimeXChat07")
	SupportChannel = getEnv("SUPPORT_CHANNEL", "https://t.me/PrimeXmusicupdates")
	CookiesLink    = getEnv("COOKIES_LINK", "")
	SetCmds        = getEnvBool("SET_CMDS", false)
	MaxAuthUsers   = getEnvInt("MAX_AUTH_USERS", 25)

	StartImages = getEnvStrings("START_IMAGES")

	PingImage = getEnv(
		"PING_IMG_URL",
		"https://raw.githubusercontent.com/PremKumar829/Premxmusic2m/main/src/assets/images/prime_x_music_start_1798006875732.jpg",
	)

	RepoImage = getEnv(
		"REPO_IMG_URL",
		"https://raw.githubusercontent.com/PremKumar829/Premxmusic2m/main/src/assets/images/prime_x_music_start_1798006875732.jpg",
	)

	Port = getEnv("PORT", "8000")

	StartTime = time.Now()

	logr = logger.GetLogger("config")
)

func Load() error {
	// Legacy compatibility
	if Token == "" {
		Token = getEnv("BOT_TOKEN")
	}

	if LoggerID == 0 {
		LoggerID = getEnvInt64("LOG_GROUP_ID")
	}

	if len(StringSessions) == 0 {
		StringSessions = getEnvStrings("STRING_SESSION")
	}

	if len(StartImages) == 0 {
		if img := getEnv("START_IMG_URL"); img != "" {
			StartImages = []string{img}
		}
	}

	RiteshAPIKey = strings.Trim(strings.TrimSpace(RiteshAPIKey), `"'`)
	RiteshAPIURL = strings.TrimRight(strings.Trim(strings.TrimSpace(RiteshAPIURL), `"'`), "/")
	if lower := strings.ToLower(RiteshAPIURL); lower == "" ||
		strings.Contains(lower, "yt.riteshyt.in") ||
		strings.Contains(lower, "www.riteshyt.in") {
		RiteshAPIURL = "https://api.riteshyt.in"
	}
	CookiesLink = strings.Trim(strings.TrimSpace(CookiesLink), `"'`)

	if err := validateConfig(); err != nil {
		return err
	}

	return nil
}

func validateConfig() error {
	checks := []struct {
		ok  bool
		msg string
	}{
		{APIID != 0, "API_ID is required"},
		{APIHash != "", "API_HASH is required"},
		{Token != "", "TOKEN (or BOT_TOKEN) is required"},
		{MongoURI != "", "MONGO_DB_URI is required"},
		{len(StringSessions) > 0, "STRING_SESSIONS (or STRING_SESSION) is required"},
	}

	for _, check := range checks {
		if !check.ok {
			return errors.New(check.msg)
		}
	}

	return nil
}

func StartImage() string {
	if len(StartImages) == 0 {
		return "https://raw.githubusercontent.com/PremKumar829/Premxmusic2m/main/src/assets/images/prime_x_music_start_1798006875732.jpg"
	}

	return StartImages[rand.IntN(len(StartImages))]
}
