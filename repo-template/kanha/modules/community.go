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
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	td "github.com/Kanha/Meow"

	"KanhaMusic/config"
	"KanhaMusic/config/cookies"
	"KanhaMusic/kanha/core"
	state "KanhaMusic/kanha/core/models"
	"KanhaMusic/kanha/database"
	"KanhaMusic/kanha/platforms"
	"KanhaMusic/kanha/utils"
)

func init() {
	helpTexts["/sleep"] = `<i>Set a sleep timer to automatically stop playback and leave VC.</i>

<u>Usage:</u>
<b>/sleep 30</b> — Stop after 30 minutes
<b>/sleep 1h</b> — Stop after 1 hour
<b>/sleep off</b> — Cancel active sleep timer`

	helpTexts["/voteskip"] = `<i>Vote to skip the current track (no admin rights needed).</i>

<u>Usage:</u>
<b>/voteskip</b> — Cast your vote to skip
<b>/setvoteskip [2-10]</b> — Admin sets required votes`

	helpTexts["/like"] = `<i>Save the currently playing song to your personal favorites.</i>

<u>Usage:</u>
<b>/like</b> — Like current song
<b>/mylikes</b> — View your liked songs
<b>/playlikes</b> — Play all your liked songs
<b>/unlike [number]</b> — Remove a liked song`

	helpTexts["/top"] = `<i>Show this group's top played songs and top DJs leaderboard.</i>

<u>Usage:</u>
<b>/top</b> — Full leaderboard`

	helpTexts["/theme"] = `<i>Choose an animated neon border theme for Now Playing cards.</i>

<u>Usage:</u>
<b>/theme</b> — Pick from Rainbow, Cyber Blue, Gold, Crimson, or Galaxy`

	helpTexts["/dedicate"] = `<i>Dedicate a song to a friend or group member.</i>

<u>Usage:</u>
<b>/dedicate [song name]</b> (reply to someone's message)
<b>/dedicate @username [song name]</b>`

	helpTexts["/maxdur"] = `<i>Set a custom maximum song duration limit for this group.</i>

<u>Usage:</u>
<b>/maxdur [minutes]</b> — Set limit (e.g. <code>/maxdur 10</code>)
<b>/maxdur 0</b> — Reset to bot default`

	helpTexts["/panel"] = `<i>Owner tablet control panel for live status, API speed test, and active VCs.</i>`
}

// ============================================================================
// Shared Helpers (Stats + Max Duration Guard)
// ============================================================================

func plainUserName(c *td.Client, userID int64) string {
	if c == nil || userID <= 0 {
		return "User"
	}
	u, err := c.GetUser(userID)
	if err != nil || u == nil {
		return fmt.Sprintf("User %d", userID)
	}
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		return fmt.Sprintf("User %d", userID)
	}
	return name
}

func recordPlayStatsAsync(chatID, userID int64, userName string, track *state.Track) {
	if track == nil || chatID == 0 || track.ID == "" {
		return
	}
	tCopy := *track
	go func() {
		database.RecordTrackPlay(chatID, userID, userName, tCopy.ID, tCopy.Title, tCopy.URL, tCopy.Duration)
	}()
}

func effectiveMaxDurationSecs(chatID int64) int {
	if mins := database.MaxDurationMins(chatID); mins > 0 {
		return mins * 60
	}
	return config.DurationLimit
}

func maxDurHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	chatID := m.ChatID()
	arg := strings.TrimSpace(m.Args())
	if arg == "" {
		cur := database.MaxDurationMins(chatID)
		if cur == 0 {
			_, err := m.ReplyText(c, fmt.Sprintf("⏱ <b>Max Duration:</b> Default (<code>%s</code>)\n<i>Change:</i> <code>/maxdur 10</code>", utils.FormatDuration(config.DurationLimit)), &td.SendTextMessageOpts{ParseMode: "HTML"})
			return err
		}
		_, err := m.ReplyText(c, fmt.Sprintf("⏱ <b>Max Duration:</b> <code>%d min</code>\n<i>Reset:</i> <code>/maxdur 0</code>", cur), &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	mins, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(arg), "m"))
	if err != nil || mins < 0 || mins > 180 {
		_, rerr := m.ReplyText(c, "⚠️ 0 se 180 ke beech minutes daalo (e.g. <code>/maxdur 10</code>).", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}
	if err := database.SetMaxDurationMins(chatID, mins); err != nil {
		_, rerr := m.ReplyText(c, "❌ Save failed: "+err.Error(), nil)
		return rerr
	}
	if mins == 0 {
		_, err = m.ReplyText(c, fmt.Sprintf("✅ Max duration reset to default (<code>%s</code>).", utils.FormatDuration(config.DurationLimit)), &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}
	_, err = m.ReplyText(c, fmt.Sprintf("✅ Group max song duration set to <b>%d minutes</b>!", mins), &td.SendTextMessageOpts{ParseMode: "HTML"})
	return err
}

// ============================================================================
// Sleep Timer (/sleep)
// ============================================================================

type sleepEntry struct {
	timer *time.Timer
	endAt time.Time
}

var sleepTimers sync.Map // map[int64]*sleepEntry

func parseSleepDuration(raw string) (time.Duration, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "h") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "h"))
		if err != nil || n < 1 || n > 12 {
			return 0, false
		}
		return time.Duration(n) * time.Hour, true
	}
	if strings.HasSuffix(s, "m") {
		s = strings.TrimSuffix(s, "m")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 720 {
		return 0, false
	}
	return time.Duration(n) * time.Minute, true
}

func sleepHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	chatID := m.ChatID()
	arg := strings.ToLower(strings.TrimSpace(m.Args()))

	if arg == "off" || arg == "cancel" || arg == "stop" {
		if old, ok := sleepTimers.LoadAndDelete(chatID); ok {
			old.(*sleepEntry).timer.Stop()
			_, err := m.ReplyText(c, "⏰ <b>Sleep timer cancelled!</b>", &td.SendTextMessageOpts{ParseMode: "HTML"})
			return err
		}
		_, err := m.ReplyText(c, "ℹ️ Koi sleep timer active nahi hai.", nil)
		return err
	}

	if arg == "" {
		if val, ok := sleepTimers.Load(chatID); ok {
			rem := time.Until(val.(*sleepEntry).endAt).Round(time.Second)
			if rem > 0 {
				_, err := m.ReplyText(c, fmt.Sprintf("😴 <b>Sleep timer active:</b> <code>%s</code> bacha hai.\nCancel: <code>/sleep off</code>", rem), &td.SendTextMessageOpts{ParseMode: "HTML"})
				return err
			}
		}
		_, err := m.ReplyText(c, "😴 <b>Sleep Timer Usage:</b>\n<code>/sleep 30</code> — 30 min baad stop\n<code>/sleep 1h</code> — 1 hour baad stop\n<code>/sleep off</code> — Cancel timer", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	dur, ok := parseSleepDuration(arg)
	if !ok {
		_, err := m.ReplyText(c, "⚠️ Valid time daalo: <code>1–720</code> min ya <code>1h–12h</code>.", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	if old, loaded := sleepTimers.LoadAndDelete(chatID); loaded {
		old.(*sleepEntry).timer.Stop()
	}

	entry := &sleepEntry{endAt: time.Now().Add(dur)}
	entry.timer = time.AfterFunc(dur, func() {
		sleepTimers.Delete(chatID)
		if r, exists := core.RoomFor(chatID); exists {
			scheduleOldPlayingMessage(r)
			core.DropRoom(r.ID)
			_, _ = c.SendTextMessage(chatID, "😴 <b>Goodnight!</b> Sleep timer poora hua, playback stop kar diya gaya hai.", &td.SendTextMessageOpts{ParseMode: "HTML"})
		}
	})
	sleepTimers.Store(chatID, entry)

	_, err := m.ReplyText(c, fmt.Sprintf("😴 <b>Sleep timer set:</b> <code>%s</code>\n<i>Time poora hote hi music stop ho jayega.</i>", dur), &td.SendTextMessageOpts{ParseMode: "HTML"})
	return err
}

// ============================================================================
// Vote Skip (/voteskip, /vskip, /setvoteskip)
// ============================================================================

type voteState struct {
	mu      sync.Mutex
	trackID string
	voters  map[int64]bool
}

var voteSkipStates sync.Map // map[int64]*voteState

func voteSkipHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}
	chatID := m.ChatID()
	r, ok := core.RoomFor(chatID)
	if !ok || !r.Active() || r.Track() == nil {
		_, err := m.ReplyText(c, F(chatID, "room_no_active"), nil)
		return err
	}

	threshold := database.VoteSkipThreshold(chatID)
	trackID := r.Track().ID
	userID := m.SenderID()

	raw, _ := voteSkipStates.LoadOrStore(chatID, &voteState{voters: make(map[int64]bool)})
	vs := raw.(*voteState)
	vs.mu.Lock()
	if vs.trackID != trackID {
		vs.trackID = trackID
		vs.voters = make(map[int64]bool)
	}
	if vs.voters[userID] {
		count := len(vs.voters)
		vs.mu.Unlock()
		_, err := m.ReplyText(c, fmt.Sprintf("🗳 Tum already vote kar chuke ho! (<b>%d/%d</b>)", count, threshold), &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}
	vs.voters[userID] = true
	count := len(vs.voters)
	vs.mu.Unlock()

	if count < threshold {
		_, err := m.ReplyText(c, fmt.Sprintf("🗳 <b>Skip Vote:</b> <code>%d/%d</code>\n<i>Skip karne ke liye %d aur vote chahiye!</i>", count, threshold, threshold-count), &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	vs.mu.Lock()
	vs.trackID = ""
	vs.voters = make(map[int64]bool)
	vs.mu.Unlock()

	_, _ = m.ReplyText(c, fmt.Sprintf("✅ <b>Votes passed (%d/%d)!</b> Skipping track...", count, threshold), &td.SendTextMessageOpts{ParseMode: "HTML"})
	return handleSkip(c, m, false)
}

func setVoteSkipHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	chatID := m.ChatID()
	arg := strings.TrimSpace(m.Args())
	if arg == "" {
		_, err := m.ReplyText(c, fmt.Sprintf("🗳 Current vote-skip threshold: <b>%d votes</b>\nChange: <code>/setvoteskip 3</code>", database.VoteSkipThreshold(chatID)), &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 2 || n > 10 {
		_, rerr := m.ReplyText(c, "⚠️ 2 se 10 ke beech number daalo (e.g. <code>/setvoteskip 3</code>).", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}
	if err := database.SetVoteSkipThreshold(chatID, n); err != nil {
		_, rerr := m.ReplyText(c, "❌ Save failed: "+err.Error(), nil)
		return rerr
	}
	_, err = m.ReplyText(c, fmt.Sprintf("✅ Vote-skip threshold set to <b>%d votes</b>.", n), &td.SendTextMessageOpts{ParseMode: "HTML"})
	return err
}

// ============================================================================
// Personal Liked Songs (/like, /unlike, /mylikes, /playlikes)
// ============================================================================

func likeCurrentHandler(c *td.Client, m *td.Message) error {
	chatID := m.ChatID()
	r, ok := core.RoomFor(chatID)
	if !ok || !r.Active() || r.Track() == nil {
		_, err := m.ReplyText(c, F(chatID, "room_no_active"), nil)
		return err
	}
	t := r.Track()
	added, err := database.AddLikedSong(m.SenderID(), database.LikedSong{
		TrackID:  t.ID,
		Title:    t.Title,
		URL:      t.URL,
		Duration: t.Duration,
		Platform: string(t.Source),
	})
	if err != nil {
		_, rerr := m.ReplyText(c, "⚠️ "+err.Error(), nil)
		return rerr
	}
	if !added {
		_, rerr := m.ReplyText(c, fmt.Sprintf("❤️ <b>%s</b> pehle se tumhari likes list mein hai!", utils.EscapeHTML(utils.ShortTitle(t.Title, 35))), &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}
	_, rerr := m.ReplyText(c, fmt.Sprintf("❤️ Saved to your likes: <b>%s</b>\n<i>View:</i> <code>/mylikes</code> • <i>Play:</i> <code>/playlikes</code>", utils.EscapeHTML(utils.ShortTitle(t.Title, 35))), &td.SendTextMessageOpts{ParseMode: "HTML"})
	return rerr
}

func handleLikeAction(c *td.Client, u *td.UpdateNewCallbackQuery, r *core.RoomState) error {
	t := r.Track()
	if t == nil {
		u.Answer(c, 0, true, "Koi song play nahi ho raha.", "")
		return nil
	}
	added, err := database.AddLikedSong(u.SenderUserId, database.LikedSong{
		TrackID:  t.ID,
		Title:    t.Title,
		URL:      t.URL,
		Duration: t.Duration,
		Platform: string(t.Source),
	})
	if err != nil {
		u.Answer(c, 0, true, err.Error(), "")
		return nil
	}
	if !added {
		u.Answer(c, 0, true, "Already in your /mylikes ❤️", "")
		return nil
	}
	u.Answer(c, 0, true, "❤️ Added to your Liked Songs! (/mylikes)", "")
	return nil
}

func myLikesHandler(c *td.Client, m *td.Message) error {
	songs, err := database.GetLikedSongs(m.SenderID())
	if err != nil {
		_, rerr := m.ReplyText(c, "❌ Likes load nahi ho paye: "+err.Error(), nil)
		return rerr
	}
	if len(songs) == 0 {
		_, rerr := m.ReplyText(c, "💔 Tumhari liked list khali hai!\n<i>Song chalte waqt ❤️ button dabao ya <code>/like</code> likho.</i>", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "❤️ <b>Your Liked Songs (%d/50)</b>\n\n", len(songs))
	for i, s := range songs {
		if i >= 25 {
			fmt.Fprintf(&sb, "\n<i>... aur %d songs</i>", len(songs)-i)
			break
		}
		fmt.Fprintf(&sb, "<b>%d.</b> %s <code>%s</code>\n", i+1, utils.EscapeHTML(utils.ShortTitle(s.Title, 38)), utils.FormatDuration(s.Duration))
	}
	sb.WriteString("\n<i>Play all:</i> <code>/playlikes</code> • <i>Remove:</i> <code>/unlike 1</code>")
	_, rerr := m.ReplyText(c, sb.String(), &td.SendTextMessageOpts{ParseMode: "HTML", DisableWebPagePreview: true})
	return rerr
}

func unlikeHandler(c *td.Client, m *td.Message) error {
	arg := strings.TrimSpace(m.Args())
	idx, err := strconv.Atoi(arg)
	if err != nil || idx < 1 {
		_, rerr := m.ReplyText(c, "⚠️ Usage: <code>/unlike 1</code> (number from <code>/mylikes</code>)", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}
	songs, err := database.GetLikedSongs(m.SenderID())
	if err != nil || idx > len(songs) {
		_, rerr := m.ReplyText(c, "⚠️ Invalid song number.", nil)
		return rerr
	}
	target := songs[idx-1]
	_, _ = database.RemoveLikedSong(m.SenderID(), target.TrackID)
	_, rerr := m.ReplyText(c, fmt.Sprintf("🗑 Removed from likes: <b>%s</b>", utils.EscapeHTML(utils.ShortTitle(target.Title, 35))), &td.SendTextMessageOpts{ParseMode: "HTML"})
	return rerr
}

func playLikesHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}
	chatID := m.ChatID()
	if !canUsePlayCommand(c, m, chatID) {
		_, err := m.ReplyText(c, F(chatID, "playmode_restricted"), nil)
		return err
	}
	songs, err := database.GetLikedSongs(m.SenderID())
	if err != nil || len(songs) == 0 {
		_, rerr := m.ReplyText(c, "💔 Tumhari liked list khali hai! Pehle <code>/like</code> se songs save karo.", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}

	room, err := getEffectiveRoom(chatID, false)
	if err != nil {
		_, rerr := m.ReplyText(c, err.Error(), nil)
		return rerr
	}
	room.SetBot(c)
	room.Parse()
	statusMsg, _ := m.ReplyText(c, fmt.Sprintf("❤️ <i>Loading %d liked songs...</i>", len(songs)), &td.SendTextMessageOpts{ParseMode: "HTML"})

	chatState, err := core.ChatStateFor(room.ID)
	if err != nil {
		utils.EOR(c, statusMsg, getErrorMessage(chatID, err), nil)
		return nil
	}
	if err := ensureVoiceChatReady(c, chatID, statusMsg, chatState); err != nil {
		return nil
	}

	tracks := make([]*state.Track, 0, len(songs))
	for _, s := range songs {
		src := state.PlatformName(s.Platform)
		if src == "" {
			src = platforms.PlatformYouTube
		}
		tracks = append(tracks, &state.Track{
			ID:       s.TrackID,
			Title:    s.Title,
			Duration: s.Duration,
			URL:      s.URL,
			Source:   src,
		})
	}
	sender, _ := m.GetUser(c)
	mention := mentionOf(sender, m.SenderID())
	isActive := room.Active()
	availableSlots := len(tracks)
	if config.QueueLimit > 0 {
		availableSlots = config.QueueLimit - len(room.Queue())
		if availableSlots < 0 {
			availableSlots = 0
		}
		if availableSlots == 0 && !isActive {
			availableSlots = 1
		}
		if len(tracks) > availableSlots {
			tracks = tracks[:availableSlots]
		}
	}
	return playTracksAndRespond(c, m, statusMsg, room, tracks, mention, isActive, false, availableSlots)
}

// ============================================================================
// Group Leaderboard (/top, /topsongs, /topdjs)
// ============================================================================

func topLeaderboardHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}
	chatID := m.ChatID()
	totalPlays, totalSecs, songs, djs, err := database.GetGroupLeaderboard(chatID, 5)
	if err != nil {
		_, rerr := m.ReplyText(c, "❌ Stats load nahi ho paye: "+err.Error(), nil)
		return rerr
	}
	if totalPlays == 0 {
		_, rerr := m.ReplyText(c, "📊 Abhi is group mein koi songs play record nahi hue!\n<i>Play some songs with <code>/play</code> first.</i>", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return rerr
	}

	hrs := totalSecs / 3600
	mins := (totalSecs % 3600) / 60
	var sb strings.Builder
	fmt.Fprintf(&sb, "🏆 <b>Prime X Group Leaderboard</b>\n")
	fmt.Fprintf(&sb, "🎵 Total Plays: <b>%d</b> • ⏱ <b>%dh %dm</b>\n\n", totalPlays, hrs, mins)

	if len(songs) > 0 {
		sb.WriteString("<b>🔥 Top Songs:</b>\n")
		for i, s := range songs {
			fmt.Fprintf(&sb, "<b>%d.</b> %s — <code>%d×</code>\n", i+1, utils.EscapeHTML(utils.ShortTitle(s.Title, 34)), s.Plays)
		}
		sb.WriteString("\n")
	}

	if len(djs) > 0 {
		sb.WriteString("<b>🎧 Top DJs:</b>\n")
		for i, d := range djs {
			name := d.Name
			if name == "" {
				name = fmt.Sprintf("User %d", d.UserID)
			}
			fmt.Fprintf(&sb, "<b>%d.</b> %s — <code>%d songs</code>\n", i+1, utils.EscapeHTML(name), d.Requests)
		}
	}

	_, err = m.ReplyText(c, sb.String(), &td.SendTextMessageOpts{ParseMode: "HTML", DisableWebPagePreview: true})
	return err
}

// ============================================================================
// Neon Card Themes (/theme)
// ============================================================================

var themeOptions = []struct {
	Key   string
	Label string
}{
	{"rainbow", "🌈 Rainbow"},
	{"cyber", "💠 Cyber Blue"},
	{"gold", "👑 Gold Luxury"},
	{"crimson", "🔥 Crimson Fire"},
	{"galaxy", "🌌 Galaxy Purple"},
}

func themeMenuMarkup(current string) *td.ReplyMarkupInlineKeyboard {
	label := func(k, l string) string {
		if current == k {
			return "✅ " + l
		}
		return l
	}
	return &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				core.DataBtn(label("rainbow", "🌈 Rainbow"), "theme:rainbow"),
				core.DataBtn(label("cyber", "💠 Cyber"), "theme:cyber"),
			},
			{
				core.DataBtn(label("gold", "👑 Gold"), "theme:gold"),
				core.DataBtn(label("crimson", "🔥 Crimson"), "theme:crimson"),
			},
			{
				core.DataBtn(label("galaxy", "🌌 Galaxy"), "theme:galaxy"),
			},
			{
				core.DataBtn("Close", "close"),
			},
		},
	}
}

func themeHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	cur := database.CardTheme(m.ChatID())
	_, err := m.ReplyText(c, fmt.Sprintf("🎨 <b>Now Playing Neon Theme</b>\nActive: <code>%s</code>\n\n<i>Agle song se naya animated border aayega:</i>", strings.ToUpper(cur)), &td.SendTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: themeMenuMarkup(cur),
	})
	return err
}

func themeCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId
	if !checkAdminOrAuth(c, u, chatID) {
		return nil
	}
	parts := strings.SplitN(u.DataString(), ":", 2)
	if len(parts) != 2 {
		u.Answer(c, 0, true, "Invalid theme", "")
		return nil
	}
	theme := normalizeCardTheme(parts[1])
	_ = database.SetCardTheme(chatID, theme)
	u.Answer(c, 0, false, "🎨 Theme set: "+strings.ToUpper(theme), "")
	_, _ = u.EditMessageText(c, fmt.Sprintf("🎨 <b>Now Playing Neon Theme</b>\nActive: <code>%s</code>\n\n<i>Agle song se naya animated border aayega:</i>", strings.ToUpper(theme)), &td.EditTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: themeMenuMarkup(theme),
	})
	return nil
}

// ============================================================================
// Song Dedication (/dedicate)
// ============================================================================

func dedicateHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}
	chatID := m.ChatID()
	if !canUsePlayCommand(c, m, chatID) {
		_, err := m.ReplyText(c, F(chatID, "playmode_restricted"), nil)
		return err
	}

	rawArgs := strings.TrimSpace(m.Args())
	targetLabel := ""
	songQuery := rawArgs

	if strings.HasPrefix(rawArgs, "@") {
		parts := strings.SplitN(rawArgs, " ", 2)
		if len(parts) < 2 || strings.TrimSpace(parts[1]) == "" {
			_, err := m.ReplyText(c, "💝 <b>Usage:</b>\n<code>/dedicate @username Kesariya</code>\nya kisi ke message pe reply karke <code>/dedicate Kesariya</code>", &td.SendTextMessageOpts{ParseMode: "HTML"})
			return err
		}
		targetLabel = parts[0]
		songQuery = strings.TrimSpace(parts[1])
	} else if m.ReplyToMessageID() > 0 {
		if rep, err := m.GetRepliedMessage(c); err == nil && rep != nil {
			u, _ := rep.GetUser(c)
			targetLabel = mentionOf(u, rep.SenderID())
		}
	}

	if targetLabel == "" || songQuery == "" {
		_, err := m.ReplyText(c, "💝 <b>Usage:</b>\n<code>/dedicate @username Kesariya</code>\nya kisi ke message pe reply karke <code>/dedicate Kesariya</code>", &td.SendTextMessageOpts{ParseMode: "HTML"})
		return err
	}

	room, err := getEffectiveRoom(chatID, false)
	if err != nil {
		_, rerr := m.ReplyText(c, err.Error(), nil)
		return rerr
	}
	room.SetBot(c)
	room.Parse()
	statusMsg, err := m.ReplyText(c, fmt.Sprintf("💝 <i>Dedicating</i> <b>%s</b> to %s...", utils.EscapeHTML(songQuery), targetLabel), &td.SendTextMessageOpts{ParseMode: "HTML"})
	if err != nil {
		return err
	}

	tracks, err := platforms.ResolveQuery(songQuery, false)
	if err != nil || len(tracks) == 0 {
		utils.EOR(c, statusMsg, F(chatID, "no_song_found"), nil)
		return nil
	}
	track := tracks[0]

	chatState, err := core.ChatStateFor(room.ID)
	if err != nil {
		utils.EOR(c, statusMsg, getErrorMessage(chatID, err), nil)
		return nil
	}
	if err := ensureVoiceChatReady(c, chatID, statusMsg, chatState); err != nil {
		return nil
	}

	sender, _ := m.GetUser(c)
	mention := fmt.Sprintf("💝 %s → %s", mentionOf(sender, m.SenderID()), targetLabel)
	isActive := room.Active()
	return playTracksAndRespond(c, m, statusMsg, room, []*state.Track{track}, mention, isActive, false, 1)
}

// ============================================================================
// Audio <-> Video One-Tap Switch Button
// ============================================================================

func handleToggleVideoAction(c *td.Client, u *td.UpdateNewCallbackQuery, r *core.RoomState) error {
	chatID := u.ChatId
	cur := r.Track()
	if cur == nil {
		u.Answer(c, 0, true, "Koi song play nahi ho raha.", "")
		return nil
	}
	if cur.Source != platforms.PlatformYouTube || len(cur.ID) != 11 {
		u.Answer(c, 0, true, "Ye switch sirf YouTube songs ke liye hai.", "")
		return nil
	}

	wantVideo := !cur.Video
	modeLabel := "🎵 Audio"
	if wantVideo {
		modeLabel = "🎬 Video"
	}
	u.Answer(c, 0, false, "Switching to "+modeLabel+"...", "")

	go func() {
		swapped := *cur
		swapped.Video = wantVideo
		dlCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		p, err := platforms.Download(dlCtx, &swapped, nil)
		if err != nil {
			_, _ = c.SendTextMessage(chatID, fmt.Sprintf("⚠️ %s switch fail hua: <code>%s</code>", modeLabel, utils.EscapeHTML(err.Error())), &td.SendTextMessageOpts{ParseMode: "HTML"})
			return
		}
		if err := r.Play(&swapped, p, true); err != nil {
			_, _ = c.SendTextMessage(chatID, F(chatID, "stream_play_fail"), nil)
			return
		}
		msg := sendNowPlaying(c, nil, chatID, r, &swapped)
		if msg != nil {
			r.SetStatusMsg(msg)
		}
	}()
	return nil
}

// ============================================================================
// Owner Tablet Control Panel (/panel)
// ============================================================================

func panelMarkup() *td.ReplyMarkupInlineKeyboard {
	return &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				core.DataBtn("🔄 Refresh", "panel:refresh"),
				core.DataBtn("⚡ API Speed Test", "panel:speedtest"),
			},
			{
				core.DataBtn("🛑 Stop All VCs", "panel:stopall"),
				core.DataBtn("Close", "close"),
			},
		},
	}
}

func buildPanelText() string {
	rooms := core.AllRooms()
	activeCount := 0
	var roomLines []string
	for id, r := range rooms {
		if r == nil || !r.Active() {
			continue
		}
		activeCount++
		if len(roomLines) < 8 {
			title := "Unknown"
			if t := r.Track(); t != nil {
				title = utils.ShortTitle(t.Title, 28)
			}
			roomLines = append(roomLines, fmt.Sprintf("• <code>%d</code> — %s (FX: %s)", id, utils.EscapeHTML(title), r.AudioFX()))
		}
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	riteshStatus := "❌ Not Set"
	if strings.TrimSpace(config.RiteshAPIKey) != "" {
		riteshStatus = "✅ Active"
	}
	cookieStatus := "⚠️ Not Set"
	if cookies.HasCookies() {
		cookieStatus = "✅ Loaded"
	}

	var sb strings.Builder
	sb.WriteString("👑 <b>Prime X Owner Tablet Panel</b>\n\n")
	fmt.Fprintf(&sb, "🎧 <b>Active VCs:</b> <code>%d</code>\n", activeCount)
	fmt.Fprintf(&sb, "🧠 <b>RAM Used:</b> <code>%.1f MB</code> • <b>Goroutines:</b> <code>%d</code>\n", float64(ms.Alloc)/(1024*1024), runtime.NumGoroutine())
	fmt.Fprintf(&sb, "🔑 <b>Ritesh API:</b> %s\n", riteshStatus)
	fmt.Fprintf(&sb, "🍪 <b>Cookies:</b> %s\n", cookieStatus)
	if len(roomLines) > 0 {
		sb.WriteString("\n<b>Live Rooms:</b>\n" + strings.Join(roomLines, "\n"))
	}
	return sb.String()
}

func panelHandler(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	_, err := m.ReplyText(c, buildPanelText(), &td.SendTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: panelMarkup(),
	})
	return err
}

func panelCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	if config.OwnerID == 0 || u.SenderUserId != config.OwnerID {
		u.Answer(c, 0, true, "Owner only!", "")
		return nil
	}
	action := strings.TrimPrefix(u.DataString(), "panel:")
	switch action {
	case "refresh":
		u.Answer(c, 0, false, "Refreshed!", "")
		_, _ = u.EditMessageText(c, buildPanelText(), &td.EditTextMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: panelMarkup(),
		})
	case "stopall":
		rooms := core.AllRooms()
		stopped := 0
		for id := range rooms {
			if core.DropRoom(id) {
				stopped++
			}
		}
		u.Answer(c, 0, true, fmt.Sprintf("Stopped %d active VCs!", stopped), "")
		_, _ = u.EditMessageText(c, buildPanelText(), &td.EditTextMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: panelMarkup(),
		})
	case "speedtest":
		u.Answer(c, 0, false, "⚡ Testing JioSaavn & Ritesh API...", "")
		go func() {
			t0 := time.Now()
			saavnRes := "❌"
			if saavnRaw, ok := platforms.GetPlatform(platforms.PlatformJioSaavn); ok {
				saavn := saavnRaw.(*platforms.JioSaavnPlatform)
				if tracks, err := saavn.Search("kesariya", 1); err == nil && len(tracks) > 0 {
					saavnRes = fmt.Sprintf("✅ %dms", time.Since(t0).Milliseconds())
				} else if err != nil {
					saavnRes = "❌ " + err.Error()
				}
			}
			t1 := time.Now()
			riteshRes := "⚠️ Key Not Set"
			if strings.TrimSpace(config.RiteshAPIKey) != "" {
				if tracks, err := platforms.RiteshSearch("kesariya", 1); err == nil && len(tracks) > 0 {
					riteshRes = fmt.Sprintf("✅ %dms", time.Since(t1).Milliseconds())
				} else if err != nil {
					riteshRes = "❌ " + err.Error()
				}
			}
			text := buildPanelText() + fmt.Sprintf("\n\n⚡ <b>Speed Test:</b>\n• JioSaavn: <code>%s</code>\n• Ritesh API: <code>%s</code>", utils.EscapeHTML(saavnRes), utils.EscapeHTML(riteshRes))
			_, _ = u.EditMessageText(c, text, &td.EditTextMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: panelMarkup(),
			})
		}()
	default:
		u.Answer(c, 0, false, "", "")
	}
	return nil
}
