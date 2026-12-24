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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	td "github.com/Kanha/Meow"

	"KanhaMusic/kanha/core"
	"KanhaMusic/kanha/utils"
)

var lyricsHTTP = &http.Client{Timeout: 6 * time.Second}

func init() {
	helpTexts["/lyrics"] = `<i>Fetch song lyrics for the currently playing track or any search query.</i>

<u>Usage:</u>
<b>/lyrics</b> — Lyrics for currently playing song
<b>/lyrics [song name]</b> — Search lyrics for any song`
}

func lyricsHandler(c *td.Client, m *td.Message) error {
	chatID := m.ChatID()
	query := strings.TrimSpace(m.Args())
	if query == "" {
		if r, ok := core.RoomFor(chatID); ok && r.Active() && r.Track() != nil {
			query = r.Track().Title
		}
	}
	if query == "" {
		_, err := m.ReplyText(c, "📝 <b>Lyrics use karne ke liye:</b>\n<code>/lyrics Kesariya</code>\nya VC mein song play hote waqt sirf <code>/lyrics</code> likho.", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	statusMsg, _ := m.ReplyText(c, fmt.Sprintf("🔍 <i>Searching lyrics for</i> <b>%s</b>...", utils.EscapeHTML(utils.ShortTitle(query, 40))), &td.SendTextMessageOpts{ParseMode: "HTML"})
	title, artist, text, err := fetchLyricsLRCLib(query)
	if err != nil {
		msg := fmt.Sprintf("❌ <b>Lyrics nahi mile:</b> <code>%s</code>\n<i>Try a shorter song name.</i>", utils.EscapeHTML(utils.ShortTitle(cleanSongTitleForSearch(query), 40)))
		if statusMsg != nil {
			_, err = utils.EOR(c, statusMsg, msg, &td.EditTextMessageOpts{ParseMode: "HTML"})
			return err
		}
		_, err = m.ReplyText(c, msg, &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	reply := formatLyricsHTML(title, artist, text)
	closeMarkup := &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{core.DataBtn(F(chatID, "CLOSE_BTN"), "close")},
		},
	}
	if statusMsg != nil {
		_, err = utils.EOR(c, statusMsg, reply, &td.EditTextMessageOpts{
			ParseMode:             "HTML",
			ReplyMarkup:           closeMarkup,
			DisableWebPagePreview: true,
		})
		return err
	}
	_, err = m.ReplyText(c, reply, &td.SendTextMessageOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           closeMarkup,
		DisableWebPagePreview: true,
	})
	return err
}

func handleLyricsAction(c *td.Client, u *td.UpdateNewCallbackQuery, r *core.RoomState) error {
	chatID := u.ChatId
	track := r.Track()
	if track == nil {
		u.Answer(c, 0, true, "Koi song play nahi ho raha.", "")
		return nil
	}
	u.Answer(c, 0, false, "📝 Lyrics dhundh raha hoon...", "")

	go func() {
		title, artist, text, err := fetchLyricsLRCLib(track.Title)
		if err != nil {
			_, _ = c.SendTextMessage(chatID, fmt.Sprintf("❌ <b>Lyrics nahi mile for:</b> %s", utils.EscapeHTML(utils.ShortTitle(track.Title, 40))), &td.SendTextMessageOpts{ParseMode: "HTML"})
			return
		}
		closeMarkup := &td.ReplyMarkupInlineKeyboard{
			Rows: [][]td.InlineKeyboardButton{
				{core.DataBtn(F(chatID, "CLOSE_BTN"), "close")},
			},
		}
		_, _ = c.SendTextMessage(chatID, formatLyricsHTML(title, artist, text), &td.SendTextMessageOpts{
			ParseMode:             "HTML",
			ReplyMarkup:           closeMarkup,
			DisableWebPagePreview: true,
		})
	}()
	return nil
}

func fetchLyricsLRCLib(rawQuery string) (title, artist, lyrics string, err error) {
	q := cleanSongTitleForSearch(rawQuery)
	if q == "" {
		q = strings.TrimSpace(rawQuery)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	endpoint := "https://lrclib.net/api/search?q=" + url.QueryEscape(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("User-Agent", "PrimeXMusic/1.0 (Telegram Bot)")

	resp, err := lyricsHTTP.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return "", "", "", fmt.Errorf("lrclib HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", "", "", err
	}

	var items []struct {
		TrackName    string `json:"trackName"`
		ArtistName   string `json:"artistName"`
		PlainLyrics  string `json:"plainLyrics"`
		SyncedLyrics string `json:"syncedLyrics"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return "", "", "", err
	}
	for _, it := range items {
		p := strings.TrimSpace(it.PlainLyrics)
		if p == "" {
			continue
		}
		return it.TrackName, it.ArtistName, p, nil
	}
	return "", "", "", fmt.Errorf("no lyrics found")
}

func formatLyricsHTML(title, artist, text string) string {
	runes := []rune(text)
	truncated := false
	if len(runes) > 3600 {
		text = string(runes[:3600])
		truncated = true
	}
	header := fmt.Sprintf("📝 <b>%s</b>", utils.EscapeHTML(title))
	if strings.TrimSpace(artist) != "" {
		header += fmt.Sprintf("\n🎤 <i>%s</i>", utils.EscapeHTML(artist))
	}
	out := header + "\n\n<blockquote expandable>" + utils.EscapeHTML(text) + "</blockquote>"
	if truncated {
		out += "\n<i>... (truncated)</i>"
	}
	return out
}
