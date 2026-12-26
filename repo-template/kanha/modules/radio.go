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
	"fmt"
	"math/rand"
	"strings"
	"time"

	td "github.com/Kanha/Meow"

	"KanhaMusic/config"
	"KanhaMusic/kanha/core"
	state "KanhaMusic/kanha/core/models"
	"KanhaMusic/kanha/platforms"
	"KanhaMusic/kanha/utils"
)

type radioMood struct {
	Label string
	Query string
}

var radioMoods = map[string]radioMood{
	"hindi":    {Label: "Hindi Hits", Query: "latest bollywood hindi hit songs"},
	"bhojpuri": {Label: "Bhojpuri Tadka", Query: "superhit bhojpuri new songs"},
	"haryanvi": {Label: "Haryanvi Bass", Query: "new haryanvi hit songs"},
	"punjabi":  {Label: "Punjabi Vibes", Query: "latest punjabi hit songs"},
	"lofi":     {Label: "Chill Lo-Fi", Query: "hindi lofi chill songs"},
	"bhakti":   {Label: "Bhakti Ras", Query: "hindi bhakti bhajan songs"},
	"party":    {Label: "Party DJ", Query: "bollywood party dance songs"},
	"sad":      {Label: "Sad Melody", Query: "heartbreak sad hindi songs"},
	"90s":      {Label: "90s Evergreen", Query: "90s evergreen bollywood songs"},
	"english":  {Label: "English Pop", Query: "top english pop hit songs"},
}

func init() {
	helpTexts["/radio"] = `<i>Start a nonstop shuffled mood/language radio station in VC.</i>

<u>Usage:</u>
<b>/radio</b> — Open mood picker buttons
<b>/radio [mood]</b> — Start radio directly

<u>Moods:</u>
<code>hindi</code>, <code>bhojpuri</code>, <code>haryanvi</code>, <code>punjabi</code>, <code>lofi</code>, <code>bhakti</code>, <code>party</code>, <code>sad</code>, <code>90s</code>, <code>english</code>`
}

func radioMenuMarkup() *td.ReplyMarkupInlineKeyboard {
	return &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{core.DataBtn("🇮🇳 Hindi", "radio:hindi"), core.DataBtn("🔥 Bhojpuri", "radio:bhojpuri")},
			{core.DataBtn("💥 Haryanvi", "radio:haryanvi"), core.DataBtn("🎵 Punjabi", "radio:punjabi")},
			{core.DataBtn("🌙 Lo-Fi", "radio:lofi"), core.DataBtn("🙏 Bhakti", "radio:bhakti")},
			{core.DataBtn("🎉 Party", "radio:party"), core.DataBtn("💔 Sad", "radio:sad")},
			{core.DataBtn("📻 90s", "radio:90s"), core.DataBtn("🌍 English", "radio:english")},
			{core.DataBtn("Close", "close")},
		},
	}
}

func radioHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}
	chatID := m.ChatID()
	if !canUsePlayCommand(c, m, chatID) {
		_, err := m.ReplyText(c, F(chatID, "playmode_restricted"), nil)
		return err
	}

	moodKey := strings.ToLower(strings.TrimSpace(m.Args()))
	if moodKey == "" {
		_, err := m.ReplyText(c, "📻 <b>Prime X Radio</b>\n<i>Apna mood/language choose karo — nonstop shuffled songs bajenge!</i>", &td.SendTextMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: radioMenuMarkup(),
		})
		return err
	}

	mood, ok := radioMoods[moodKey]
	if !ok {
		_, err := m.ReplyText(c, "⚠️ Unknown mood! Neeche se choose karo:", &td.SendTextMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: radioMenuMarkup(),
		})
		return err
	}

	sender, _ := m.GetUser(c)
	mention := mentionOf(sender, m.SenderID())
	statusMsg, err := m.ReplyText(c, fmt.Sprintf("📻 <i>Tuning into</i> <b>%s Radio</b>...", utils.EscapeHTML(mood.Label)), &td.SendTextMessageOpts{ParseMode: "HTML"})
	if err != nil {
		return err
	}
	return startRadioStation(c, chatID, m.SenderID(), mention, statusMsg, mood)
}

func radioCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId
	parts := strings.SplitN(u.DataString(), ":", 2)
	if len(parts) != 2 {
		u.Answer(c, 0, true, "Invalid radio mood", "")
		return nil
	}
	mood, ok := radioMoods[parts[1]]
	if !ok {
		u.Answer(c, 0, true, "Unknown mood", "")
		return nil
	}
	u.Answer(c, 0, false, "📻 Starting "+mood.Label+"...", "")

	statusMsg, err := u.GetMessage(c)
	if err == nil && statusMsg != nil {
		statusMsg, _ = utils.EOR(c, statusMsg, fmt.Sprintf("📻 <i>Tuning into</i> <b>%s Radio</b>...", utils.EscapeHTML(mood.Label)), &td.EditTextMessageOpts{ParseMode: "HTML"})
	}
	if statusMsg == nil {
		statusMsg, _ = c.SendTextMessage(chatID, fmt.Sprintf("📻 <i>Tuning into</i> <b>%s Radio</b>...", utils.EscapeHTML(mood.Label)), &td.SendTextMessageOpts{ParseMode: "HTML"})
	}

	go func() {
		_ = startRadioStation(c, chatID, u.SenderUserId, mentionOfSender(c, u.SenderUserId), statusMsg, mood)
	}()
	return nil
}

func startRadioStation(c *td.Client, chatID, userID int64, mention string, statusMsg *td.Message, mood radioMood) error {
	room, err := getEffectiveRoom(chatID, false)
	if err != nil {
		if statusMsg != nil {
			utils.EOR(c, statusMsg, err.Error(), nil)
		}
		return err
	}
	room.SetBot(c)
	room.Parse()

	chatState, err := core.ChatStateFor(room.ID)
	if err != nil {
		if statusMsg != nil {
			utils.EOR(c, statusMsg, getErrorMessage(chatID, err), nil)
		}
		return err
	}
	if err := ensureVoiceChatReady(c, chatID, statusMsg, chatState); err != nil {
		return err
	}

	tracks, err := platforms.SearchTracks(mood.Query, false)
	if err != nil || len(tracks) == 0 {
		// Fallback to JioSaavn batch search
		if saavnRaw, ok := platforms.GetPlatform(platforms.PlatformJioSaavn); ok {
			saavn := saavnRaw.(*platforms.JioSaavnPlatform)
			tracks, err = saavn.Search(mood.Query, 10)
		}
	}
	if err != nil || len(tracks) == 0 {
		if statusMsg != nil {
			utils.EOR(c, statusMsg, "❌ <b>Radio load nahi ho paaya.</b> Thodi der baad try karo.", &td.EditTextMessageOpts{ParseMode: "HTML"})
		}
		return err
	}

	// Filter overly long tracks & shuffle
	limitSec := effectiveMaxDurationSecs(chatID)
	filtered := make([]*state.Track, 0, len(tracks))
	for _, t := range tracks {
		if t == nil || t.ID == "" {
			continue
		}
		if t.Duration > limitSec {
			continue
		}
		t.Requester = fmt.Sprintf("📻 %s • %s", mood.Label, mention)
		filtered = append(filtered, t)
	}
	if len(filtered) == 0 {
		if statusMsg != nil {
			utils.EOR(c, statusMsg, "❌ <b>Radio tracks nahi mile.</b>", &td.EditTextMessageOpts{ParseMode: "HTML"})
		}
		return nil
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	rng.Shuffle(len(filtered), func(i, j int) {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	})

	maxRadio := 10
	if config.QueueLimit > 0 && config.QueueLimit < maxRadio {
		maxRadio = config.QueueLimit
	}
	if len(filtered) > maxRadio {
		filtered = filtered[:maxRadio]
	}

	first := filtered[0]
	path, dlErr := downloadFirstTrack(c, statusMsg, chatID, mention, first)
	if dlErr != nil {
		return dlErr
	}

	room.SetAutoplay(true)
	room.SetLoop(0)
	if err := room.Play(first, path, true); err != nil {
		if statusMsg != nil {
			utils.EOR(c, statusMsg, F(chatID, "stream_play_fail"), nil)
		}
		return err
	}
	if len(filtered) > 1 {
		room.AddTracks(filtered[1:])
	}

	recordPlayStatsAsync(chatID, userID, plainUserName(c, userID), first)
	statusMsg = sendNowPlaying(c, statusMsg, chatID, room, first)
	if statusMsg != nil {
		room.SetStatusMsg(statusMsg)
	}
	triggerPreloadNext(room)
	return nil
}
