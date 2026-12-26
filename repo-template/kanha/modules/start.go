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

package modules

import (
	"math/rand"
	"strings"
	"time"

	td "github.com/Kanha/Meow"

	"KanhaMusic/config"
	"KanhaMusic/kanha/core"
	"KanhaMusic/kanha/database"
	"KanhaMusic/kanha/locales"
)

func startHandler(c *td.Client, m *td.Message) error {
	if isChannel(c, m) {
		return nil
	}

	if !m.IsPrivate() {
		trackServedChat(c, m.ChatID())
		_, err := m.ReplyText(c, F(m.ChatID(), "start_group"), nil)
		return err
	}

	trackServedUser(c, m.ChatID())
	sender, _ := m.GetUser(c)

	if m.Args() == "pm_help" {
		if err := helpHandler(c, m); err != nil {
			return err
		}
	} else if err := handlePmStart(c, m, sender); err != nil {
		return err
	}

	logStart(c, m, sender)
	return nil
}

func startCaption(c *td.Client, chatID int64, sender *td.User, fallbackID int64) string {
	botName := ""
	if c.Me != nil {
		botName = td.Mention(c.Me.FirstName, c.Me.Id, true, true)
	}
	return F(chatID, "start_private", locales.Arg{
		"user": mentionOf(sender, fallbackID),
		"bot":  botName,
	})
}

// Official free Telegram message_effect_id values (burst inside the welcome message in PM)
var startEffectIDs = []int64{
	5159385139981059251, // ❤️ Heart
	5046509860389126442, // 🎉 Party / Confetti
	5104841245755180586, // 🔥 Fire
	5107584321108051014, // 👍 Thumbs Up
}

// Standard Telegram reaction emojis allowed for bots
var startReactionEmojis = []string{
	"❤️", "🎉", "🔥", "🥰", "🤩", "😍", "💯", "👍", "👏",
}

func randomStartEffectID() int64 {
	return startEffectIDs[rand.Intn(len(startEffectIDs))]
}

func reactToStartMessage(c *td.Client, chatID, messageID int64) {
	emoji := startReactionEmojis[rand.Intn(len(startReactionEmojis))]
	_ = c.AddMessageReaction(chatID, messageID, &td.ReactionTypeEmoji{
		Emoji: emoji,
	}, &td.AddMessageReactionOpts{
		IsBig: true,
	})
}

func handlePmStart(c *td.Client, m *td.Message, sender *td.User) error {
	reactToStartMessage(c, m.ChatID(), m.Id)

	caption := startCaption(c, m.ChatID(), sender, m.SenderID())
	markup := core.GetStartMarkupFor(m.ChatID(), c)
	effectID := randomStartEffectID()

	if image := config.StartImage(); image != "" {
		if _, err := c.SendPhoto(m.ChatID(), td.InputFileRemote{Id: image}, &td.SendPhotoOpts{
			Caption:     caption,
			ReplyMarkup: markup,
			HasSpoiler:  config.EnableSpoiler,
			EffectId:    effectID,
		}); err == nil {
			return nil
		}
		// Fallback without EffectId if Telegram rejects the effect
		if _, err := c.SendPhoto(m.ChatID(), td.InputFileRemote{Id: image}, &td.SendPhotoOpts{
			Caption:     caption,
			ReplyMarkup: markup,
			HasSpoiler:  config.EnableSpoiler,
		}); err == nil {
			return nil
		}
	}

	if _, err := c.SendTextMessage(m.ChatID(), caption, &td.SendTextMessageOpts{
		ReplyMarkup: markup,
		EffectId:    effectID,
	}); err == nil {
		return nil
	}

	_, err := c.SendTextMessage(m.ChatID(), caption, &td.SendTextMessageOpts{
		ReplyMarkup: markup,
	})
	return err
}

func startCB(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	cb.Answer(c, 0, false, "", "")

	msg, err := cb.GetMessage(c)
	if err != nil {
		return err
	}
	sender, _ := c.GetUser(cb.SenderUserId)

	caption := startCaption(c, cb.ChatId, sender, cb.SenderUserId)
	markup := core.GetStartMarkupFor(cb.ChatId, c)

	if config.StartImage() == "" {
		_, err = cb.EditMessageText(c, caption, &td.EditTextMessageOpts{
			ReplyMarkup: markup,
		})
		return err
	}

	formattedCaption, err := c.GetFormattedText(caption, nil, "HTML")
	if err != nil {
		return err
	}

	content := &td.InputMessagePhoto{
		Photo: &td.InputPhoto{
			Photo: td.InputFileRemote{Id: config.StartImage()},
		},
		Caption:    formattedCaption,
		HasSpoiler: config.EnableSpoiler,
	}

	_, err = c.EditMessageMedia(cb.ChatId, content, msg.Id, &td.EditMessageMediaOpts{
		ReplyMarkup: markup,
	})
	return err
}

func isPhotoMessage(m *td.Message) bool {
	_, ok := m.Content.(*td.MessagePhoto)
	return ok
}

func isAnimationMessage(m *td.Message) bool {
	_, ok := m.Content.(*td.MessageAnimation)
	return ok
}

func isMediaMessage(m *td.Message) bool {
	return isPhotoMessage(m) || isAnimationMessage(m)
}

// isChannelPost reports whether m came from a broadcast channel.
func isChannel(c *td.Client, m *td.Message) bool {
	chat, err := m.GetChat(c)
	if err != nil {
		return false
	}
	sg, ok := chat.Type.(*td.ChatTypeSupergroup)
	return ok && sg.IsChannel
}

// mentionOf builds an HTML mention, falling back to a plain "user" mention
// if sender is nil (e.g. GetUser failed).
func mentionOf(sender *td.User, fallbackId int64) string {
	if sender == nil {
		return mentionOfName("user", fallbackId)
	}
	return mentionOfName(strings.TrimSpace(sender.FirstName+" "+sender.LastName), sender.Id)
}

// mentionOfName builds an HTML mention for a raw name and user ID.
func mentionOfName(name string, id int64) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "user"
	}
	return td.Mention(name, id, true, true)
}

// mentionOfAssistant builds an HTML mention for an assistant account.
func mentionOfAssistant(a *core.Assistant) string {
	if a == nil || a.Self == nil {
		return "Unknown"
	}
	return mentionOfName(strings.TrimSpace(a.Self.FirstName+" "+a.Self.LastName), a.Self.ID)
}

// logStart reports a bot start to the configured logger chat, if enabled.
func logStart(c *td.Client, m *td.Message, sender *td.User) {
	if config.LoggerID == 0 || !isLoggerEnabled() || m.SenderID() == config.OwnerID {
		return
	}

	uName := "N/A"
	if sender != nil && sender.Usernames != nil && len(sender.Usernames.ActiveUsernames) > 0 {
		uName = "@" + sender.Usernames.ActiveUsernames[0]
	}

	totalUsers, _ := database.TotalServedUsers()

	msg := F(config.LoggerID, "logger_bot_started", locales.Arg{
		"mention":       mentionOf(sender, m.SenderID()),
		"user_id":       m.SenderID(),
		"user_username": uName,
		"total_users":   totalUsers,
		"date_time":     time.Now().Format("02 Jan 2006 • 15:04"),
	})

	if _, err := c.SendTextMessage(config.LoggerID, msg, &td.SendTextMessageOpts{
		ParseMode: td.ParseModeHTML,
	}); err != nil {
		c.Logger.Error("Logger send failed", "error", err)
	}
}
