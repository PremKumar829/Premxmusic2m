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

package main

/*
#cgo CFLAGS: -I../../
#cgo linux LDFLAGS: -L ../../ -lntgcalls -lm -lz
#cgo darwin LDFLAGS: -L ../../ -lntgcalls -lc++ -lz -lbz2 -liconv -framework AVFoundation -framework AudioToolbox -framework CoreAudio -framework QuartzCore -framework CoreMedia -framework VideoToolbox -framework AppKit -framework Metal -framework MetalKit -framework OpenGL -framework IOSurface -framework ScreenCaptureKit

// Currently is supported only dynamically linked library on Windows due to
// https://github.com/golang/go/issues/63903
#cgo windows LDFLAGS: -L../../ -lntgcalls
#include "ntgcalls/ntgcalls.h"
#include "glibc_compatibility.h"
*/
import "C"

import (
	"io"
	"net/http"
	"os"

	"KanhaMusic/config"
	"KanhaMusic/config/cookies"
	"KanhaMusic/kanha/core"
	"KanhaMusic/kanha/database"
	"KanhaMusic/kanha/locales"
	"KanhaMusic/kanha/logger"
	"KanhaMusic/kanha/modules"
)

func main() {
	f, err := os.OpenFile("logs.txt", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		logger.Fatalf("failed to open logs.txt: %v", err)
	}
	defer f.Close()

	logger.SetOutput(io.MultiWriter(os.Stderr, f))

	if err := config.Load(); err != nil {
		logger.Fatalf("failed to load config: %v", err)
	}

	cookies.Init()
	if config.RiteshAPIKey != "" {
		logger.Infof("[config] RITESH_API_KEY is set (url=%s)", config.RiteshAPIURL)
	} else {
		logger.Warn("[config] RITESH_API_KEY is NOT set (using yt-dlp + fallbacks only)")
	}

	if err := checkDependencies(); err != nil {
		logger.Fatalf("dependency check failed: %v", err)
	}

	if err := refreshDirs(); err != nil {
		logger.Fatalf("failed to refresh directories: %v", err)
	}

	logger.Debug("Initializing MongoDB...")

	closeDB, err := database.Init(config.MongoURI)
	if err != nil {
		logger.Fatalf("failed to initialize database: %v", err)
	}
	defer closeDB()

	logger.Info("Database connected successfully")

	if err := locales.Load(); err != nil {
		logger.Fatalf("failed to load locales: %v", err)
	}

	logger.Debug("Initializing clients...")

	shutdownCore, err := core.Init()
	if err != nil {
		logger.Fatalf("failed to initialize core: %v", err)
	}
	defer shutdownCore()

	core.F = modules.F

	if err := database.InitAssistantIndexes(core.Assistants.Count()); err != nil {
		logger.Fatalf("failed to init assistants: %v", err)
	}

	modules.Init(core.Bot, core.Assistants)

	startHTTPServer()

	core.Bot.Idle()
}

func startHTTPServer() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("Prime X Music is running\n"))
	})
	healthHandler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","service":"Prime X Music"}`))
	}
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/ping", healthHandler)

	port := config.Port
	if port == "" {
		port = "8000"
	}

	go func() {
		addr := "0.0.0.0:" + port
		logger.Infof("HTTP server listening on %s", addr)

		if err := http.ListenAndServe(addr, mux); err != nil {
			logger.Errorf("HTTP server failed: %v", err)
		}
	}()
}

func refreshDirs() error {
	dirs := []string{
		"./cache",
		"./downloads",
	}

	for _, dir := range dirs {

		if err := os.RemoveAll(dir); err != nil {
			return err
		}

		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	return nil
}
