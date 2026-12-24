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
	"strconv"
	"strings"

	td "github.com/Kanha/Meow"

	"KanhaMusic/kanha/core"
)

func init() {
	helpTexts["/fx"] = `<i>Apply live studio audio effects in voice chat.</i>

<u>Usage:</u>
<b>/fx</b> — Open effect control buttons
<b>/bass</b> — Bass Boost
<b>/8d</b> — 8D Surround Audio
<b>/slowed</b> — Slowed + Reverb
<b>/nightcore</b> — Nightcore Pitch-Up
<b>/vocal</b> — Vocal Reducer (Karaoke)
<b>/normal</b> — Reset to original audio`
}

func fxMenuMarkup(roomID int64, current string) *td.ReplyMarkupInlineKeyboard {
	mark := func(key, label string) string {
		if current == key {
			return "✅ " + label
		}
		return label
	}
	return &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				core.DataBtn(mark("bass", "🔊 Bass Boost"), fmt.Sprintf("fx:%d:bass", roomID)),
				core.DataBtn(mark("8d", "🎧 8D Audio"), fmt.Sprintf("fx:%d:8d", roomID)),
			},
			{
				core.DataBtn(mark("slowed", "🌙 Slowed+Reverb"), fmt.Sprintf("fx:%d:slowed", roomID)),
				core.DataBtn(mark("nightcore", "⚡ Nightcore"), fmt.Sprintf("fx:%d:nightcore", roomID)),
			},
			{
				core.DataBtn(mark("vocal", "🎤 Karaoke"), fmt.Sprintf("fx:%d:vocal", roomID)),
				core.DataBtn(mark("normal", "🔄 Normal"), fmt.Sprintf("fx:%d:normal", roomID)),
			},
			{
				core.DataBtn("Close", "close"),
			},
		},
	}
}

func fxMenuHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	r, ok := core.RoomFor(m.ChatID())
	if !ok || !r.Active() {
		_, err := m.ReplyText(c, F(m.ChatID(), "room_no_active"), nil)
		return err
	}
	cur := r.AudioFX()
	_, err := m.ReplyText(c, fmt.Sprintf("🎛 <b>Prime X Audio FX Rack</b>\nActive: <code>%s</code>\n\n<i>Live effect toggle karo:</i>", strings.ToUpper(cur)), &td.SendTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: fxMenuMarkup(r.ID, cur),
	})
	return err
}

func applyFXCommand(c *td.Client, m *td.Message, mode, label string) error {
	if !isSuperGroup(c, m) || !filterAuthUsers(c, m) {
		return nil
	}
	r, ok := core.RoomFor(m.ChatID())
	if !ok || !r.Active() {
		_, err := m.ReplyText(c, F(m.ChatID(), "room_no_active"), nil)
		return err
	}
	if err := r.SetAudioFX(mode); err != nil {
		_, rerr := m.ReplyText(c, "❌ FX apply nahi ho paaya: "+err.Error(), nil)
		return rerr
	}
	_, err := m.ReplyText(c, fmt.Sprintf("🎛 <b>Audio FX set to:</b> %s", label), &td.SendTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: fxMenuMarkup(r.ID, mode),
	})
	return err
}

func bassFXHandler(c *td.Client, m *td.Message) error      { return applyFXCommand(c, m, "bass", "🔊 Bass Boost") }
func eightDFXHandler(c *td.Client, m *td.Message) error    { return applyFXCommand(c, m, "8d", "🎧 8D Audio") }
func slowedFXHandler(c *td.Client, m *td.Message) error    { return applyFXCommand(c, m, "slowed", "🌙 Slowed + Reverb") }
func nightcoreFXHandler(c *td.Client, m *td.Message) error { return applyFXCommand(c, m, "nightcore", "⚡ Nightcore") }
func vocalFXHandler(c *td.Client, m *td.Message) error     { return applyFXCommand(c, m, "vocal", "🎤 Vocal Reducer") }
func normalFXHandler(c *td.Client, m *td.Message) error    { return applyFXCommand(c, m, "normal", "🔄 Normal") }

func fxCallbackHandler(c *td.Client, u *td.UpdateNewCallbackQuery) error {
	chatID := u.ChatId
	if !checkAdminOrAuth(c, u, chatID) {
		return nil
	}
	parts := strings.SplitN(u.DataString(), ":", 3)
	if len(parts) != 3 {
		u.Answer(c, 0, true, "Invalid FX request", "")
		return nil
	}
	roomID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		u.Answer(c, 0, true, "Invalid room", "")
		return nil
	}
	mode := parts[2]
	r, ok := core.RoomFor(roomID)
	if !ok || !r.Active() {
		u.Answer(c, 0, true, F(chatID, "room_not_active_cb"), "")
		return nil
	}
	if err := r.SetAudioFX(mode); err != nil {
		u.Answer(c, 0, true, "FX failed: "+err.Error(), "")
		return nil
	}
	u.Answer(c, 0, false, "🎛 FX: "+strings.ToUpper(mode), "")
	_, _ = u.EditMessageText(c, fmt.Sprintf("🎛 <b>Prime X Audio FX Rack</b>\nActive: <code>%s</code>\n\n<i>Live effect toggle karo:</i>", strings.ToUpper(mode)), &td.EditTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: fxMenuMarkup(r.ID, mode),
	})
	return nil
}

func handleFXMenuAction(c *td.Client, u *td.UpdateNewCallbackQuery, r *core.RoomState) error {
	chatID := u.ChatId
	cur := r.AudioFX()
	u.Answer(c, 0, false, "🎛 Audio FX", "")
	_, err := c.SendTextMessage(chatID, fmt.Sprintf("🎛 <b>Prime X Audio FX Rack</b>\nActive: <code>%s</code>\n\n<i>Live effect toggle karo:</i>", strings.ToUpper(cur)), &td.SendTextMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: fxMenuMarkup(r.ID, cur),
	})
	return err
}
