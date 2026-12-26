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
	"errors"
	"fmt"
	"strings"
	"time"

	"KanhaMusic/kanha/logger"

	td "github.com/Kanha/Meow"

	"KanhaMusic/config"
	"KanhaMusic/kanha/core"
	state "KanhaMusic/kanha/core/models"
	"KanhaMusic/kanha/database"
	"KanhaMusic/kanha/locales"
	"KanhaMusic/kanha/utils"
)

func getEffectiveRoom(chatID int64, cplay bool) (*core.RoomState, error) {
	if cplay {
		cplayID, err := database.LinkedChannel(chatID)
		if err != nil || cplayID == 0 {
			return nil, errors.New(F(chatID, "cplay_id_not_set"))
		}
		chatID = cplayID
	}
	ass, err := core.Assistants.ForChat(chatID)
	if err != nil {
		return nil, fmt.Errorf("failed to get assistant for your chat: %w", err)
	}
	return core.CreateRoom(chatID, ass), nil
}

func shouldShowThumb(chatID int64) bool {
	noThumb, err := database.ThumbnailsDisabled(chatID)
	if err != nil {
		// On error, default to showing thumbnails
		return true
	}
	// ThumbnailsDisabled = true means DON'T show thumb
	// So we return the inverse
	return !noThumb
}

// nowPlayingText builds the "now playing" status text for a track.
func nowPlayingText(chatID int64, t *state.Track) string {
	return F(chatID, "stream_now_playing", locales.Arg{
		"url":      t.URL,
		"title":    utils.EscapeHTML(utils.ShortTitle(t.Title, 25)),
		"duration": utils.FormatDuration(t.Duration),
		"by":       t.Requester,
	})
}

// sendNowPlaying sends or edits the "now playing" playback message for the
// given track, honoring the thumbnail/artwork setting, and returns the
// resulting message.
func sendNowPlaying(
	c *td.Client,
	statusMsg *td.Message,
	chatID int64,
	r *core.RoomState,
	t *state.Track,
) *td.Message {
	return showTrackMessage(c, statusMsg, chatID, r, t, nowPlayingText(chatID, t), false)
}

// showTrackMessage sends or edits a track message with optional artwork,
// honoring the thumbnail/artwork setting for the chat, and returns the
// resulting message.
func showTrackMessage(
	c *td.Client,
	statusMsg *td.Message,
	chatID int64,
	r *core.RoomState,
	t *state.Track,
	msgText string,
	queued bool,
) *td.Message {
	markup := core.GetPlayMarkup(chatID, r, queued)

	opts := &td.SendTextMessageOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           markup,
		DisableWebPagePreview: true,
	}

	if !queued && t.Artwork != "" && shouldShowThumb(chatID) {
		if mp4Path, thumbPath, cleanup, err := buildAnimatedNowPlayingCardThemed(t.Artwork, database.CardTheme(chatID)); err == nil && mp4Path != "" {
			defer cleanup()
			var thumb *td.InputThumbnail
			if thumbPath != "" {
				thumb = &td.InputThumbnail{
					Thumbnail: td.InputFileLocal{Path: thumbPath},
					Width:     npThumbWidth,
					Height:    npThumbHeight,
				}
			}
			animContent := &td.InputMessageAnimation{
				Animation: &td.InputAnimation{
					Animation: td.InputFileLocal{Path: mp4Path},
					Thumbnail: thumb,
					Duration:  npLoopSeconds,
					Width:     npCardWidth,
					Height:    npCardHeight,
				},
				HasSpoiler: config.EnableSpoiler,
			}
			if statusMsg != nil {
				if caption, cerr := c.GetFormattedText(msgText, nil, "HTML"); cerr == nil {
					animContent.Caption = caption
					m, eerr := c.EditMessageMedia(
						chatID,
						animContent,
						statusMsg.Id,
						&td.EditMessageMediaOpts{ReplyMarkup: markup},
					)
					if eerr == nil {
						return m
					}
					logger.Debugf("EditMessageMedia (animated track card) failed: %v", eerr)
				}
				_ = statusMsg.Delete(c, true)
			}
			animMsg, aerr := c.SendAnimation(
				chatID,
				td.InputFileLocal{Path: mp4Path},
				&td.SendAnimationOpts{
					Caption:     msgText,
					ParseMode:   "HTML",
					Duration:    npLoopSeconds,
					Width:       npCardWidth,
					Height:      npCardHeight,
					Thumbnail:   thumb,
					ReplyMarkup: markup,
					HasSpoiler:  config.EnableSpoiler,
				},
			)
			if aerr == nil {
				return animMsg
			}
			logger.Errorf("SendAnimation (track card) failed, falling back to photo: %v", aerr)
			statusMsg = nil
		} else if err != nil {
			logger.Debugf("[np_card] falling back to static artwork: %v", err)
		}

		content := &td.InputMessagePhoto{
			Photo: &td.InputPhoto{
				Photo: td.InputFileRemote{Id: utils.CleanURL(t.Artwork)},
			},
			HasSpoiler: config.EnableSpoiler,
		}
		if statusMsg != nil {
			if caption, err := c.GetFormattedText(msgText, nil, "HTML"); err == nil {
				content.Caption = caption
				m, err := c.EditMessageMedia(
					chatID,
					content,
					statusMsg.Id,
					&td.EditMessageMediaOpts{ReplyMarkup: markup},
				)
				if err == nil {
					return m
				}
				logger.Errorf("EditMessageMedia (track message) failed: %v", err)
			}
		}
		if statusMsg != nil {
			_ = statusMsg.Delete(c, true)
		}
		photo, err := c.SendPhoto(
			chatID,
			td.InputFileRemote{Id: utils.CleanURL(t.Artwork)},
			&td.SendPhotoOpts{
				Caption:     msgText,
				ParseMode:   "HTML",
				ReplyMarkup: markup,
				HasSpoiler:  config.EnableSpoiler,
			},
		)
		if err != nil {
			logger.Errorf("SendPhoto (track message) failed: %v", err)
			m, _ := c.SendTextMessage(chatID, msgText, opts)
			return m
		}
		return photo
	}

	if statusMsg != nil {
		m, err := utils.EOR(c, statusMsg, msgText, &td.EditTextMessageOpts{
			ParseMode:             "HTML",
			ReplyMarkup:           markup,
			DisableWebPagePreview: true,
		})
		if err == nil && m != nil {
			return m
		}
		logger.Errorf("edit track message failed, sending a new one: %v", err)
	}
	m, err := c.SendTextMessage(chatID, msgText, opts)
	if err != nil {
		logger.Errorf("SendTextMessage (track message) failed: %v", err)
	}
	return m
}

func F(chatID int64, key string, values ...locales.Arg) string {
	lang, err := database.Language(chatID)
	if err != nil {
		logger.Errorf("failed to get language for %d: %v", chatID, err)
		lang = config.DefaultLang
	}
	var val locales.Arg
	if len(values) > 0 {
		val = values[0]
	}
	return locales.Get(lang, key, val)
}

func isLoggerEnabled() bool {
	l, err := database.IsLoggerEnabled()
	if err != nil {
		logger.Errorf("failed to check if logger is enabled: %v", err)
		return false
	}
	return l
}

func sendPlayLogs(c *td.Client, m *td.Message, track *state.Track, queued bool) {
	if config.LoggerID == 0 || config.LoggerID == m.ChatID() ||
		m.SenderID() == config.OwnerID || !isLoggerEnabled() {
		return
	}

	headerTag := "#PLAYBACK_STARTED"
	headerTitle := "ᴘʟᴧʏʙᴧᴄᴋ sᴛᴧʀᴛєᴅ"
	icon := "🎧"
	if queued {
		headerTag = "#PLAYBACK_QUEUED"
		headerTitle = "ᴘʟᴧʏʙᴧᴄᴋ ǫᴜєᴜєᴅ"
		icon = "📥"
	}

	chat, _ := m.GetChat(c)
	groupName := "N/A"
	groupLink := ""
	if chat != nil {
		groupName = chat.Title
		if l, err := m.GetLink(c); err == nil && l != nil && l.IsPublic {
			groupLink = l.Link
		}
	}

	sender, _ := m.GetUser(c)
	requestedBy := mentionOf(sender, m.SenderID())

	var sb strings.Builder
	if groupLink != "" {
		fmt.Fprintf(&sb, "%s <b><a href=\"%s\">%s</a></b> • <code>%s</code>\n", icon, groupLink, headerTitle, headerTag)
	} else {
		fmt.Fprintf(&sb, "%s <b>%s</b> • <code>%s</code>\n", icon, headerTitle, headerTag)
	}

	sb.WriteString("<blockquote>")
	fmt.Fprintf(&sb, "<b>🎵 ᴛʀᴧᴄᴋ:</b> <a href=\"%s\">%s</a>\n", track.URL, utils.EscapeHTML(utils.ShortTitle(track.Title, 45)))
	fmt.Fprintf(&sb, "<b>⏱️ ᴅᴜʀᴧᴛɪση:</b> %s\n", utils.FormatDuration(track.Duration))
	fmt.Fprintf(&sb, "<b>📡 sσᴜʀᴄє:</b> %s\n", track.Source)
	fmt.Fprintf(&sb, "<b>👥 ɢʀσᴜᴘ:</b> %s (<code>%d</code>)\n", utils.EscapeHTML(groupName), m.ChatID())
	fmt.Fprintf(&sb, "<b>👤 ʀєǫᴜєsᴛєᴅ ʙʏ:</b> %s (<code>%d</code>)\n", requestedBy, m.SenderID())
	fmt.Fprintf(&sb, "<b>📅 ᴛɪᴍє:</b> %s", time.Now().Format("02 Jan 2006 • 15:04"))
	sb.WriteString("</blockquote>")

	_, err := core.Bot.SendTextMessage(
		config.LoggerID,
		sb.String(),
		&td.SendTextMessageOpts{ParseMode: "HTML", DisableWebPagePreview: true},
	)
	if err != nil {
		logger.Error("failed to send logger msg: " + err.Error())
	}
}

// sendAutoplayLogs posts the same "playback started" log as sendPlayLogs, but
// for tracks started by autoplay, where there is no user command message.
// statusMsg is the bot's own message in the chat (used only for a public link).
func sendAutoplayLogs(c *td.Client, chatID int64, track *state.Track, statusMsg *td.Message) {
	if track == nil || config.LoggerID == 0 || config.LoggerID == chatID || !isLoggerEnabled() {
		return
	}

	groupName := "N/A"
	groupLink := ""
	if chat, err := c.GetChat(chatID); err == nil && chat != nil {
		groupName = chat.Title
		if statusMsg != nil {
			if l, lerr := statusMsg.GetLink(c); lerr == nil && l != nil && l.IsPublic {
				groupLink = l.Link
			}
		}
	}

	var sb strings.Builder
	if groupLink != "" {
		fmt.Fprintf(&sb, "🔄 <b><a href=\"%s\">ᴧᴜᴛσᴘʟᴧʏ sᴛᴧʀᴛєᴅ</a></b> • <code>#AUTOPLAY</code>\n", groupLink)
	} else {
		sb.WriteString("🔄 <b>ᴧᴜᴛσᴘʟᴧʏ sᴛᴧʀᴛєᴅ</b> • <code>#AUTOPLAY</code>\n")
	}

	sb.WriteString("<blockquote>")
	fmt.Fprintf(&sb, "<b>🎵 ᴛʀᴧᴄᴋ:</b> <a href=\"%s\">%s</a>\n", track.URL, utils.EscapeHTML(utils.ShortTitle(track.Title, 45)))
	fmt.Fprintf(&sb, "<b>⏱️ ᴅᴜʀᴧᴛɪση:</b> %s\n", utils.FormatDuration(track.Duration))
	fmt.Fprintf(&sb, "<b>📡 sσᴜʀᴄє:</b> %s\n", track.Source)
	fmt.Fprintf(&sb, "<b>👥 ɢʀσᴜᴘ:</b> %s (<code>%d</code>)\n", utils.EscapeHTML(groupName), chatID)
	fmt.Fprintf(&sb, "<b>🤖 ʀєǫᴜєsᴛєᴅ ʙʏ:</b> %s\n", track.Requester)
	fmt.Fprintf(&sb, "<b>📅 ᴛɪᴍє:</b> %s", time.Now().Format("02 Jan 2006 • 15:04"))
	sb.WriteString("</blockquote>")

	if _, err := core.Bot.SendTextMessage(
		config.LoggerID,
		sb.String(),
		&td.SendTextMessageOpts{ParseMode: "HTML", DisableWebPagePreview: true},
	); err != nil {
		logger.Error("failed to send autoplay logger msg: " + err.Error())
	}
}

func WithBlacklistCallback(
	handler func(*td.Client, *td.UpdateNewCallbackQuery) error,
) func(*td.Client, *td.UpdateNewCallbackQuery) error {
	return func(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
		if blocked, _ := database.IsBlacklistedUser(cb.SenderUserId); blocked {
			return nil
		}
		if blockedChat, _ := database.IsBlacklistedChat(cb.ChatId); blockedChat &&
			!isOwnerOrSudo(cb.SenderUserId) {
			return nil
		}

		if !canBypassMaintenance(cb.SenderUserId) {
			cb.Answer(c, 0, true, F(cb.ChatId, "maint", locales.Arg{"reason": ""}), "")
			return td.EndGroups
		}

		return handler(c, cb)
	}
}

func WithBlacklistMessage(
	handler func(*td.Client, *td.Message) error,
) func(*td.Client, *td.Message) error {
	return func(c *td.Client, m *td.Message) error {
		if blockedChat, _ := database.IsBlacklistedChat(m.ChatID()); blockedChat &&
			!isOwnerOrSudo(m.SenderID()) {
			if _, err := m.ReplyText(c, F(m.ChatID(), "blacklist_chat_blocked"), nil); err != nil {
				logger.Error(err)
			}
			leaveChat(c, m.ChatID())
			return nil
		}
		if blocked, _ := database.IsBlacklistedUser(m.SenderID()); blocked {
			if chat, err := m.GetChat(c); err == nil {
				if sg, ok := chat.Type.(*td.ChatTypeSupergroup); ok && sg.IsChannel {
					if chatOwnerID, err := utils.GetChatOwner(c, m.ChatID()); err == nil && chatOwnerID == m.SenderID() {
						if _, rerr := m.ReplyText(c, F(m.ChatID(), "blacklist_owner_blocked_leave"), nil); rerr != nil {
							logger.Error(rerr)
						}
						leaveChat(c, m.ChatID())
						return nil
					}
				}
			}

			if m.IsPrivate() || messageMentionsBot(c, m) {
				if _, rerr := m.ReplyText(c, F(m.ChatID(), "blacklist_user_blocked"), nil); rerr != nil {
					logger.Error(rerr)
				}
			}
			return nil
		}

		if !canBypassMaintenance(m.SenderID()) {
			if m.IsPrivate() || messageMentionsBot(c, m) {
				reason, _ := database.MaintenanceReason()
				msg := F(m.ChatID(), "maint", locales.Arg{
					"reason": F(
						m.ChatID(),
						"maint_reason",
						locales.Arg{"reason": reason},
					),
				})
				if _, rerr := m.ReplyText(c, msg, nil); rerr != nil {
					logger.Error(rerr)
				}
			}
			return td.EndGroups
		}

		if r, ok := core.RoomFor(m.ChatID()); ok && r != nil {
			r.SetBot(c)
		}

		err := handler(c, m)

		if m.IsCommand() {
			if m.IsPrivate() {
				if err := m.Delete(c, true); err != nil {
					logger.Debugf("failed to delete command message: %v", err)
				}
			} else if isEnabled, _ := database.CommandDelete(m.ChatID()); isEnabled {
				if err := m.Delete(c, true); err != nil {
					logger.Debugf("failed to delete command message: %v", err)
				}
			} else {
				cleanMode, _ := database.CleanMode(m.ChatID())
				if cleanMode {
					cleanScheduler.schedule(m.ChatID(), m.Id)
				}
			}
		}

		return err
	}
}

// canBypassMaintenance reports whether the user is allowed to use the bot
// while maintenance mode is active (owner or sudo users).
func canBypassMaintenance(userID int64) bool {
	isMaint, _ := database.IsMaintenanceEnabled()
	if !isMaint {
		return true
	}
	if config.OwnerID != 0 && userID == config.OwnerID {
		return true
	}
	ok, _ := database.IsSudo(userID)
	return ok
}

// messageMentionsBot reports whether the first word of the message mentions
// the bot by username (e.g. "/cmd@BotUsername").
func messageMentionsBot(c *td.Client, m *td.Message) bool {
	fields := strings.Fields(m.Text())
	if len(fields) == 0 {
		return false
	}
	_, mention, ok := strings.Cut(fields[0], "@")
	if !ok || mention == "" {
		return false
	}
	username := ""
	if c.Me != nil && c.Me.Usernames != nil && len(c.Me.Usernames.ActiveUsernames) > 0 {
		username = strings.ToLower(c.Me.Usernames.ActiveUsernames[0])
	}
	return username != "" && strings.EqualFold(mention, username)
}

func leaveChat(c *td.Client, chatID int64) {
	go func() {
		time.Sleep(1 * time.Second)
		if err := c.LeaveChat(chatID); err != nil {
			logger.Errorf("failed to leave blacklisted chatID=%d: %v", chatID, err)
		}
		core.Assistants.WithAssistant(
			chatID,
			func(ass *core.Assistant) { ass.Client.LeaveChannel(chatID) },
		)
	}()
}
