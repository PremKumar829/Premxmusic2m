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

package modules

import (
	"context"
	"sync"
	"time"

	"KanhaMusic/kanha/core"
	"KanhaMusic/kanha/logger"
	"KanhaMusic/kanha/platforms"
)

var preloadInFlight sync.Map // map[int64]string (roomID -> trackID)

// triggerPreloadNext pre-downloads the first upcoming audio track in the room's
// queue in the background so /skip and track-end transitions play with zero gap.
func triggerPreloadNext(r *core.RoomState) {
	if r == nil || r.Destroyed() {
		return
	}
	q := r.Queue()
	if len(q) == 0 || q[0] == nil || q[0].ID == "" || q[0].Video {
		return
	}
	// Do not preload huge tracks (>15 min) on low-disk Render instances.
	if q[0].Duration > 900 {
		return
	}
	next := q[0]
	roomID := r.ID

	if cur, loaded := preloadInFlight.Load(roomID); loaded && cur.(string) == next.ID {
		return
	}
	preloadInFlight.Store(roomID, next.ID)

	go func() {
		defer func() {
			if cur, ok := preloadInFlight.Load(roomID); ok && cur.(string) == next.ID {
				preloadInFlight.Delete(roomID)
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		p, err := platforms.Download(ctx, next, nil)
		if err != nil {
			logger.Debugf("[preload] skipped %q: %v", next.Title, err)
			return
		}
		logger.Infof("[preload] ready for zero-gap next play: %q -> %s", next.Title, p)
	}()
}
