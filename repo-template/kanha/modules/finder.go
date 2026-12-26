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
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	td "github.com/Kanha/Meow"

	"KanhaMusic/kanha/core"
	state "KanhaMusic/kanha/core/models"
	"KanhaMusic/kanha/platforms"
	"KanhaMusic/kanha/utils"
)

var findResultsCache = utils.NewCache[string, []*state.Track](5 * time.Minute)

func init() {
	helpTexts["/find"] = `<i>Search top 5 versions of a song and tap the exact one you want to play.</i>

<u>Usage:</u>
<b>/find [song name]</b>`
}

func randomFindToken() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func findHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}
	chatID := m.ChatID()
	if !canUsePlayCommand(c, m, chatID) {
		_, err := m.ReplyText(c, F(chatID, "playmode_restricted"), nil)
		return err
	}

	query := strings.TrimSpace(m.Args())
	if query == "" {
		_, err := m.ReplyText(c, "🔎 <b>Usage:</b> <code>/find Kesariya</code>", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	statusMsg, _ := m.ReplyText(c, fmt.Sprintf("🔎 <i>Searching versions for</i> <b>%s</b>...", utils.EscapeHTML(query)), &td.SendTextMessageOpts{ParseMode: "HTML"})

	tracks, err := platforms.SearchTracks(query, false)
	if err != nil || len(tracks) == 0 {
		if saavnRaw, ok := platforms.GetPlatform(platforms.PlatformJioSaavn); ok {
			saavn := saavnRaw.(*platforms.JioSaavnPlatform)
			tracks, err = saavn.Search(query, 5)
		}
	}
	if err != nil || len(tracks) == 0 {
		msg := "❌ Koi matching song nahi mila."
		if statusMsg != nil {
			_, err = utils.EOR(c, statusMsg, msg, nil)
			return err
		}
		_, err = m.ReplyText(c, msg, nil)
		return err
	}

	if len(tracks) > 5 {
		tracks = tracks[:5]
	}

	token := randomFindToken()
	findResultsCache.Set(token, tracks)

	rows := make([][]td.InlineKeyboardButton, 0, len(tracks)+1)
	var sb strings.Builder
	fmt.Fprintf(&sb, "🔎 <b>Results for:</b> <code>%s</code>\n<i>Exact version tap karke play karo:</i>\n\n", utils.EscapeHTML(query))
	for i, t := range tracks {
		dur := utils.FormatDuration(t.Duration)
		title := utils.ShortTitle(t.Title, 38)
		fmt.Fprintf(&sb, "<b>%d.</b> %s — <code>%s</code>\n", i+1, utils.EscapeHTML(title), dur)
		btnLabel := fmt.Sprintf("%d. %s (%s)", i+1, utils.ShortTitle(t.Title, 26), dur)
		rows = append(rows, []td.InlineKeyboardButton{
			core.DataBtn(btnLabel, fmt.Sprintf("find:%s:%d", token, i)),
		})
	}
	rows = append(rows, []td.InlineKeyboardButton{
		core.DataBtn("Close", "close"),
	})

	markup := &td.ReplyMarkupInlineKeyboard{Rows: rows}
	if statusMsg != nil {
		_, err = utils.EOR(c, statusMsg, sb.String(), &td.EditTextMessageOpts{
			ParseMode:             "HTML",
			ReplyMarkup:           markup,
			DisableWebPagePreview: true,
		})
		return err
	}
	_, err = m.ReplyText(c, sb.String(), &td.SendTextMessageOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           markup,
		DisableWebPagePreview: true,
	})
	return err
}

func findCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId
	parts := strings.SplitN(u.DataString(), ":", 3)
	if len(parts) != 3 {
		u.Answer(c, 0, true, "Invalid selection", "")
		return nil
	}
	token := parts[1]
	idx, err := strconv.Atoi(parts[2])
	if err != nil {
		u.Answer(c, 0, true, "Invalid selection", "")
		return nil
	}

	tracks, ok := findResultsCache.Get(token)
	if !ok || idx < 0 || idx >= len(tracks) {
		u.Answer(c, 0, true, "Search expired, /find dobara likho.", "")
		return nil
	}
	chosen := *tracks[idx]
	u.Answer(c, 0, false, "🎵 Selected: "+utils.ShortTitle(chosen.Title, 24), "")

	statusMsg, _ := u.GetMessage(c)
	mention := mentionOfSender(c, u.SenderUserId)
	userID := u.SenderUserId

	go func() {
		room, err := getEffectiveRoom(chatID, false)
		if err != nil {
			if statusMsg != nil {
				utils.EOR(c, statusMsg, err.Error(), nil)
			}
			return
		}
		room.SetBot(c)
		room.Parse()
		chatState, err := core.ChatStateFor(room.ID)
		if err != nil {
			if statusMsg != nil {
				utils.EOR(c, statusMsg, getErrorMessage(chatID, err), nil)
			}
			return
		}
		if err := ensureVoiceChatReady(c, chatID, statusMsg, chatState); err != nil {
			return
		}

		isActive := room.Active()
		chosen.Requester = mention
		if !isActive {
			path, err := downloadFirstTrack(c, statusMsg, chatID, mention, &chosen)
			if err != nil {
				return
			}
			if err := room.Play(&chosen, path, true); err != nil {
				if statusMsg != nil {
					utils.EOR(c, statusMsg, F(chatID, "stream_play_fail"), nil)
				}
				return
			}
			recordPlayStatsAsync(chatID, userID, plainUserName(c, userID), &chosen)
			statusMsg = sendNowPlaying(c, statusMsg, chatID, room, &chosen)
			if statusMsg != nil {
				room.SetStatusMsg(statusMsg)
			}
			triggerPreloadNext(room)
			return
		}

		room.AddTracks([]*state.Track{&chosen})
		showTrackMessage(c, statusMsg, chatID, room, &chosen, buildSingleQueueReply(chatID, room, &chosen, mention), true)
		triggerPreloadNext(room)
	}()
	return nil
}
