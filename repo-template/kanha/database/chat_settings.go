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

package database

import (
	"fmt"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var chatSettingsMu sync.RWMutex

type ChatSettings struct {
	ChatID                int64     `bson:"_id"`
	ChannelPlayID         int64     `bson:"cplay_id"`
	AuthUsers             []int64   `bson:"auth_users"`
	AdminMode             AdminMode `bson:"admin_mode,omitempty"`
	Language              string    `bson:"language"`
	AssistantIndex        int       `bson:"ass_index,omitempty"`
	ThumbnailsDisabled    bool      `bson:"no_thumb"`
	PlayModeAdminsOnly    bool      `bson:"play_mode"`
	CommandDelete         bool      `bson:"cmd_delete"`
	CleanMode             bool      `bson:"clean_mode"`
	CleanModeDurationMins int       `bson:"clean_mode_duration_mins"`
	Autoplay              bool      `bson:"autoplay"`
	CardTheme             string    `bson:"card_theme,omitempty"`
	VoteSkipThreshold     int       `bson:"voteskip_threshold,omitempty"`
	MaxDurationMins       int       `bson:"max_duration_mins,omitempty"`
}

func defaultChatSettings(chatID int64) *ChatSettings {
	return &ChatSettings{
		ChatID:                chatID,
		AuthUsers:             []int64{},
		CleanModeDurationMins: 15,
	}
}

func getChatSettings(chatID int64) (*ChatSettings, error) {
	chatSettingsMu.RLock()
	if settings, found := chatSettingsCache.Get(chatID); found {
		snap := cloneChatSettings(settings)
		chatSettingsMu.RUnlock()
		return snap, nil
	}
	chatSettingsMu.RUnlock()

	chatSettingsMu.Lock()
	defer chatSettingsMu.Unlock()

	settings, err := getChatSettingsLocked(chatID)
	if err != nil {
		return nil, err
	}
	return cloneChatSettings(settings), nil
}

func getChatSettingsLocked(chatID int64) (*ChatSettings, error) {
	if settings, found := chatSettingsCache.Get(chatID); found {
		return settings, nil
	}

	ctx, cancel := ctx()
	defer cancel()

	var settings ChatSettings
	err := chatSettingsColl.FindOne(ctx, bson.M{"_id": chatID}).
		Decode(&settings)

	if err == mongo.ErrNoDocuments {
		def := defaultChatSettings(chatID)
		chatSettingsCache.Set(chatID, def)
		return def, nil
	}

	if err != nil {
		return nil, fmt.Errorf(
			"failed to get chat settings for %d: %w",
			chatID,
			err,
		)
	}

	chatSettingsCache.Set(chatID, &settings)
	return &settings, nil
}

func cloneChatSettings(s *ChatSettings) *ChatSettings {
	if s == nil {
		return nil
	}
	cp := *s
	cp.AuthUsers = append([]int64(nil), s.AuthUsers...)
	return &cp
}

func updateChatSettingsLocked(settings *ChatSettings) error {
	ctx, cancel := ctx()
	defer cancel()

	_, err := chatSettingsColl.UpdateOne(
		ctx,
		bson.M{"_id": settings.ChatID},
		bson.M{"$set": settings},
		upsertOpt,
	)
	if err != nil {
		return fmt.Errorf(
			"failed to update chat settings for %d: %w",
			settings.ChatID,
			err,
		)
	}

	chatSettingsCache.Set(settings.ChatID, settings)
	return nil
}

func updateChatSettings(settings *ChatSettings) error {
	chatSettingsMu.Lock()
	defer chatSettingsMu.Unlock()
	return updateChatSettingsLocked(cloneChatSettings(settings))
}

func GetChatSettings(chatID int64) (*ChatSettings, error) {
	return getChatSettings(chatID)
}

func UpdateChatSettings(settings *ChatSettings) error {
	return updateChatSettings(settings)
}

func modifyChatSettings(chatID int64, fn func(*ChatSettings) bool) error {
	chatSettingsMu.Lock()
	defer chatSettingsMu.Unlock()

	settings, err := getChatSettingsLocked(chatID)
	if err != nil {
		return err
	}

	if fn(settings) {
		return updateChatSettingsLocked(settings)
	}

	return nil
}

// Autoplay reports whether autoplay is persistently enabled for the chat.
func Autoplay(chatID int64) (bool, error) {
	s, err := getChatSettings(chatID)
	if err != nil {
		return false, err
	}
	return s.Autoplay, nil
}

// SetAutoplay updates the persistent autoplay setting for the chat.
func SetAutoplay(chatID int64, enabled bool) error {
	return modifyChatSettings(chatID, func(s *ChatSettings) bool {
		if s.Autoplay == enabled {
			return false
		}
		s.Autoplay = enabled
		return true
	})
}

// CardTheme returns the animated Now Playing card theme name for a chat.
func CardTheme(chatID int64) string {
	s, err := getChatSettings(chatID)
	if err != nil || s.CardTheme == "" {
		return "rainbow"
	}
	return s.CardTheme
}

// SetCardTheme persists the selected animated card theme for a chat.
func SetCardTheme(chatID int64, theme string) error {
	return modifyChatSettings(chatID, func(s *ChatSettings) bool {
		if s.CardTheme == theme {
			return false
		}
		s.CardTheme = theme
		return true
	})
}

// VoteSkipThreshold returns the required number of votes to skip a track (default 3).
func VoteSkipThreshold(chatID int64) int {
	s, err := getChatSettings(chatID)
	if err != nil || s.VoteSkipThreshold < 2 {
		return 3
	}
	return s.VoteSkipThreshold
}

// SetVoteSkipThreshold persists the vote-skip threshold for a chat.
func SetVoteSkipThreshold(chatID int64, threshold int) error {
	return modifyChatSettings(chatID, func(s *ChatSettings) bool {
		if s.VoteSkipThreshold == threshold {
			return false
		}
		s.VoteSkipThreshold = threshold
		return true
	})
}

// MaxDurationMins returns the custom max track duration in minutes for a chat (0 = use global default).
func MaxDurationMins(chatID int64) int {
	s, err := getChatSettings(chatID)
	if err != nil || s.MaxDurationMins <= 0 {
		return 0
	}
	return s.MaxDurationMins
}

// SetMaxDurationMins persists the per-chat max track duration limit in minutes (0 = reset to default).
func SetMaxDurationMins(chatID int64, mins int) error {
	return modifyChatSettings(chatID, func(s *ChatSettings) bool {
		if s.MaxDurationMins == mins {
			return false
		}
		s.MaxDurationMins = mins
		return true
	})
}
