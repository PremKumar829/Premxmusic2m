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

package core

import (
	"sync"

	"KanhaMusic/kanha/logger"

	td "github.com/Kanha/Meow"
)

// CloneEntry holds an active cloned TDLib bot client and its identity metadata.
type CloneEntry struct {
	BotID    int64
	Username string
	Client   *td.Client
}

var (
	cloneMu      sync.RWMutex
	cloneClients = make(map[int64]*CloneEntry)
	cloneByPtr   = make(map[*td.Client]int64)
)

// RegisterCloneClient registers a started clone bot client.
func RegisterCloneClient(botID int64, username string, c *td.Client) {
	if botID == 0 || c == nil {
		return
	}
	cloneMu.Lock()
	defer cloneMu.Unlock()
	if old, ok := cloneClients[botID]; ok && old.Client != nil {
		delete(cloneByPtr, old.Client)
	}
	cloneClients[botID] = &CloneEntry{
		BotID:    botID,
		Username: username,
		Client:   c,
	}
	cloneByPtr[c] = botID
}

// UnregisterCloneClient removes a clone bot client from the active registry and returns it.
func UnregisterCloneClient(botID int64) *td.Client {
	cloneMu.Lock()
	defer cloneMu.Unlock()
	entry, ok := cloneClients[botID]
	if !ok {
		return nil
	}
	delete(cloneClients, botID)
	if entry.Client != nil {
		delete(cloneByPtr, entry.Client)
	}
	return entry.Client
}

// GetCloneClient returns the running clone client for botID, if active.
func GetCloneClient(botID int64) (*td.Client, bool) {
	cloneMu.RLock()
	defer cloneMu.RUnlock()
	entry, ok := cloneClients[botID]
	if !ok || entry.Client == nil {
		return nil, false
	}
	return entry.Client, true
}

// IsCloneRunning reports whether botID currently has a live client.
func IsCloneRunning(botID int64) bool {
	_, ok := GetCloneClient(botID)
	return ok
}

// CloneIDOf returns the clone bot ID for client c, or 0 if c is the main bot.
func CloneIDOf(c *td.Client) int64 {
	if c == nil || c == Bot {
		return 0
	}
	cloneMu.RLock()
	defer cloneMu.RUnlock()
	if id, ok := cloneByPtr[c]; ok {
		return id
	}
	if c.Me != nil && c.Me.Id != 0 && (Bot == nil || Bot.Me == nil || c.Me.Id != Bot.Me.Id) {
		return c.Me.Id
	}
	return 0
}

// ListCloneEntries returns a snapshot of all currently running clone bots.
func ListCloneEntries() []*CloneEntry {
	cloneMu.RLock()
	defer cloneMu.RUnlock()
	out := make([]*CloneEntry, 0, len(cloneClients))
	for _, e := range cloneClients {
		if e != nil && e.Client != nil {
			out = append(out, &CloneEntry{
				BotID:    e.BotID,
				Username: e.Username,
				Client:   e.Client,
			})
		}
	}
	return out
}

// RunningCloneCount returns the number of active clone bot clients.
func RunningCloneCount() int {
	cloneMu.RLock()
	defer cloneMu.RUnlock()
	return len(cloneClients)
}

// GetTdjsonPath returns the resolved libtdjson shared library path for TDLib clients.
func GetTdjsonPath() string {
	return getTdjsonPath()
}

// CloseAllClones gracefully closes all running clone TDLib clients on shutdown.
func CloseAllClones() {
	cloneMu.Lock()
	entries := make([]*CloneEntry, 0, len(cloneClients))
	for id, e := range cloneClients {
		entries = append(entries, e)
		delete(cloneClients, id)
		if e != nil && e.Client != nil {
			delete(cloneByPtr, e.Client)
		}
	}
	cloneMu.Unlock()

	for _, e := range entries {
		if e == nil || e.Client == nil {
			continue
		}
		logger.Infof("[clone] Closing @%s (%d)...", e.Username, e.BotID)
		e.Client.Close()
	}
}
