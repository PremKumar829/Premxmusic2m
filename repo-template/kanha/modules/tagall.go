/*
 * ● Prime X Music
 * ○ High-performance Telegram voice chat music bot & group tagging module.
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
	"strings"
	"sync"
	"time"

	td "github.com/Kanha/Meow"

	"KanhaMusic/kanha/logger"
	"KanhaMusic/kanha/utils"
)

const (
	tagBatchSize      = 5
	tagBatchDelay     = 2500 * time.Millisecond
	tagMaxMembers     = 5000
	tagPageSize int32 = 200
)

var (
	tagAllMu      sync.Mutex
	tagAllCancels = make(map[int64]context.CancelFunc)
)

func canUseTagAll(c *td.Client, chatID, userID int64) bool {
	if isOwnerOrSudo(userID) {
		return true
	}
	isAdmin, err := utils.IsChatAdmin(c, chatID, userID)
	if err != nil {
		logger.Debugf("[tagall] admin check failed for chat=%d user=%d: %v", chatID, userID, err)
		return false
	}
	return isAdmin
}

func startTagSession(chatID int64) (context.Context, bool) {
	tagAllMu.Lock()
	defer tagAllMu.Unlock()
	if _, active := tagAllCancels[chatID]; active {
		return nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	tagAllCancels[chatID] = cancel
	return ctx, true
}

func finishTagSession(chatID int64) {
	tagAllMu.Lock()
	defer tagAllMu.Unlock()
	if cancel, ok := tagAllCancels[chatID]; ok {
		delete(tagAllCancels, chatID)
		cancel()
	}
}

func stopTagSession(chatID int64) bool {
	tagAllMu.Lock()
	defer tagAllMu.Unlock()
	cancel, ok := tagAllCancels[chatID]
	if !ok {
		return false
	}
	delete(tagAllCancels, chatID)
	cancel()
	return true
}

func collectTagMembers(c *td.Client, chatID int64, sgID int64) ([]*td.User, error) {
	seen := make(map[int64]struct{})
	users := make([]*td.User, 0, 64)
	botID := int64(0)
	if c.Me != nil {
		botID = c.Me.Id
	}

	addFromMembers := func(list []td.ChatMember) {
		for _, cm := range list {
			if len(users) >= tagMaxMembers {
				return
			}
			uid := memberID(&cm)
			if uid == 0 || uid == botID {
				continue
			}
			if _, exists := seen[uid]; exists {
				continue
			}
			status := memberStatus(&cm)
			if status == "left" || status == "kicked" {
				continue
			}
			user, err := c.GetUser(uid)
			if err != nil || user == nil {
				continue
			}
			switch user.Type.(type) {
			case *td.UserTypeBot, td.UserTypeBot, *td.UserTypeDeleted, td.UserTypeDeleted:
				continue
			}
			seen[uid] = struct{}{}
			users = append(users, user)
		}
	}

	// Primary: paginate supergroup recent members
	if sgID != 0 {
		var offset int32
		for offset < tagMaxMembers {
			resp, err := c.GetSupergroupMembers(
				tagPageSize,
				offset,
				sgID,
				&td.GetSupergroupMembersOpts{
					Filter: &td.SupergroupMembersFilterRecent{},
				},
			)
			if err != nil {
				logger.Warnf("[tagall] GetSupergroupMembers failed for chat=%d offset=%d: %v", chatID, offset, err)
				break
			}
			if resp == nil || len(resp.Members) == 0 {
				break
			}
			addFromMembers(resp.Members)
			if int32(len(resp.Members)) < tagPageSize {
				break
			}
			offset += int32(len(resp.Members))
		}
	}

	// Fallback: SearchChatMembers if supergroup listing returned no users
	if len(users) == 0 {
		resp, err := c.SearchChatMembers(
			chatID,
			tagPageSize,
			"",
			&td.SearchChatMembersOpts{
				Filter: &td.ChatMembersFilterMembers{},
			},
		)
		if err != nil {
			return nil, err
		}
		if resp != nil {
			addFromMembers(resp.Members)
		}
	}

	return users, nil
}

func tagAllHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	chatID := m.ChatID()
	senderID := m.SenderID()

	if !canUseTagAll(c, chatID, senderID) {
		_, err := m.ReplyText(c, F(chatID, "only_admin"), nil)
		return err
	}

	customText := strings.TrimSpace(m.Args())
	replyTargetID := m.ReplyToMessageID()

	if customText == "" && replyTargetID == 0 {
		_, err := m.ReplyText(
			c,
			"Usage: <code>/tagall &lt;message&gt;</code> or reply to any message with <code>/tagall</code>.\nUse <code>/cancel</code> to stop tagging.",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return err
	}

	ctx, started := startTagSession(chatID)
	if !started {
		_, err := m.ReplyText(
			c,
			"Member tagging is already running in this group. Send <code>/cancel</code> to stop it.",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return err
	}

	chat, err := m.GetChat(c)
	if err != nil {
		finishTagSession(chatID)
		_, rErr := m.ReplyText(c, "Could not fetch group details. Please try again.", nil)
		return rErr
	}

	sg, ok := chat.Type.(*td.ChatTypeSupergroup)
	if !ok || sg.IsChannel {
		finishTagSession(chatID)
		return nil
	}

	statusMsg, _ := m.ReplyText(
		c,
		"Fetching group members and starting mentions... Send <code>/cancel</code> anytime to stop.",
		&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
	)

	go func() {
		defer finishTagSession(chatID)

		users, err := collectTagMembers(c, chatID, sg.SupergroupId)
		if err != nil {
			logger.Errorf("[tagall] member fetch failed for chat=%d: %v", chatID, err)
			_, _ = c.SendTextMessage(chatID, "Failed to fetch group members. Make sure I am an admin.", nil)
			return
		}

		if len(users) == 0 {
			_, _ = c.SendTextMessage(chatID, "No taggable members found in this group.", nil)
			return
		}

		if statusMsg != nil {
			_, _ = utils.EOR(
				c,
				statusMsg,
				fmt.Sprintf("Tagging <b>%d</b> members in batches of %d. Use <code>/cancel</code> to stop.", len(users), tagBatchSize),
				&td.EditTextMessageOpts{ParseMode: td.ParseModeHTML},
			)
		}

		header := ""
		if customText != "" {
			header = utils.EscapeHTML(customText) + "\n\n"
		}

		tagged := 0
		for i := 0; i < len(users); i += tagBatchSize {
			select {
			case <-ctx.Done():
				_, _ = c.SendTextMessage(
					chatID,
					fmt.Sprintf("Tagging stopped after mentioning <b>%d</b> members.", tagged),
					&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
				)
				return
			default:
			}

			end := i + tagBatchSize
			if end > len(users) {
				end = len(users)
			}

			mentions := make([]string, 0, end-i)
			for _, u := range users[i:end] {
				name := strings.TrimSpace(u.FirstName)
				if name == "" {
					name = "Member"
				}
				safeName := utils.EscapeHTML(utils.ShortTitle(name, 20))
				mentions = append(mentions, fmt.Sprintf(`<a href="tg://user?id=%d">%s</a>`, u.Id, safeName))
			}

			text := header + strings.Join(mentions, " ")
			opts := &td.SendTextMessageOpts{
				ParseMode:             td.ParseModeHTML,
				DisableWebPagePreview: true,
			}
			if replyTargetID > 0 {
				opts.ReplyToMessageID = replyTargetID
			}

			if _, sendErr := c.SendTextMessage(chatID, text, opts); sendErr != nil {
				logger.Warnf("[tagall] send batch failed in chat=%d: %v", chatID, sendErr)
				// Back off briefly on rate-limit errors
				select {
				case <-ctx.Done():
					return
				case <-time.After(4 * time.Second):
				}
				continue
			}

			tagged += end - i

			if end < len(users) {
				select {
				case <-ctx.Done():
					_, _ = c.SendTextMessage(
						chatID,
						fmt.Sprintf("Tagging stopped after mentioning <b>%d</b> members.", tagged),
						&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
					)
					return
				case <-time.After(tagBatchDelay):
				}
			}
		}

		_, _ = c.SendTextMessage(
			chatID,
			fmt.Sprintf("Finished tagging <b>%d</b> members.", tagged),
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
	}()

	return nil
}

func cancelTagHandler(c *td.Client, m *td.Message) error {
	if !isSuperGroup(c, m) {
		return nil
	}

	chatID := m.ChatID()
	senderID := m.SenderID()

	if !canUseTagAll(c, chatID, senderID) {
		_, err := m.ReplyText(c, F(chatID, "only_admin"), nil)
		return err
	}

	if !stopTagSession(chatID) {
		_, err := m.ReplyText(c, "No active tagging session to stop.", nil)
		return err
	}

	_, err := m.ReplyText(c, "Stopping member tagging...", nil)
	return err
}
