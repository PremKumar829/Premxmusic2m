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
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	td "github.com/Kanha/Meow"
	gotdlogger "github.com/Kanha/Meow/logger"

	"KanhaMusic/config"
	"KanhaMusic/kanha/core"
	"KanhaMusic/kanha/database"
	"KanhaMusic/kanha/logger"
	"KanhaMusic/kanha/utils"
)

const (
	defaultMaxClones       = 5
	maxClonesHardLimit     = 15
	maxClonesPerNormalUser = 1
)

var (
	cloneTokenRegex = regexp.MustCompile(`^\d{5,}:[A-Za-z0-9_-]{30,}$`)
	cloneOpMu       sync.Mutex
	cbManager       cloneBroadcastManager
)

type cloneBroadcastManager struct {
	mu       sync.Mutex
	cancelFn context.CancelFunc
	active   bool
}

func (m *cloneBroadcastManager) start() (context.Context, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active {
		return nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelFn = cancel
	m.active = true
	return ctx, true
}

func (m *cloneBroadcastManager) stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active {
		return
	}
	if m.cancelFn != nil {
		m.cancelFn()
	}
	m.cancelFn = nil
	m.active = false
}

func (m *cloneBroadcastManager) isActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

func init() {
	helpTexts["clone"] = `<i>Clone Prime X Music using your own BotFather bot token.</i>

<u>Usage (Private Chat Only):</u>
<b>/clone &lt;bot_token&gt;</b> — Create and start your own cloned music bot.
<b>/myclones</b> — View your cloned bot(s) and their live status.
<b>/delclone &lt;bot_id or @username&gt;</b> — Stop and permanently remove your cloned bot.

<u>How to get a bot token:</u>
1. Open @BotFather on Telegram.
2. Send <code>/newbot</code> and follow the steps.
3. Copy the token and send <code>/clone YOUR_TOKEN</code> to me in DM.

<b>Security Notes:</b>
• Your message containing the token is deleted automatically for safety.
• Tokens are never displayed publicly or logged.
• Default language for cloned bots is <b>English</b>.`

	helpTexts["myclones"] = helpTexts["clone"]
	helpTexts["delclone"] = helpTexts["clone"]
	helpTexts["rmclone"] = helpTexts["clone"]
	helpTexts["stopclone"] = helpTexts["clone"]

	helpTexts["clones"] = `<i>Owner panel to manage all cloned bots and broadcast across them.</i>

<u>Owner Commands:</u>
<b>/clones</b> — List all cloned bots, creators, stats, and status.
<b>/cloneinfo &lt;id or @username&gt;</b> — View full details and quick control buttons.
<b>/clonestart &lt;id or @username&gt;</b> — Start a stopped clone.
<b>/clonestop &lt;id or @username&gt;</b> — Pause/stop a running clone.
<b>/clonetoken &lt;id or @username&gt;</b> — Retrieve a clone token (PM only).
<b>/clonebroadcast [flags] [text]</b> — Broadcast across all active cloned bots.
<b>/bcastall [flags] [text]</b> — Broadcast across the main bot + all active clones.

<u>Broadcast Flags:</u>
• <code>-bot &lt;@username or id&gt;</code> — Target a single clone bot
• <code>-main</code> — Include the main bot in the broadcast
• <code>-user</code> / <code>-group</code> / <code>-all</code> — Filter target type
• <code>-copy</code> / <code>-pin</code> / <code>-pinloud</code> / <code>-limit N</code> / <code>-delay S</code> / <code>-cancel</code>`

	helpTexts["clonebroadcast"] = helpTexts["clones"]
	helpTexts["cbcast"] = helpTexts["clones"]
	helpTexts["cgcast"] = helpTexts["clones"]
	helpTexts["bcastall"] = helpTexts["clones"]
	helpTexts["broadcastall"] = helpTexts["clones"]
}

func maxClonesAllowed() int {
	raw := strings.TrimSpace(os.Getenv("MAX_CLONES"))
	if raw == "" {
		return defaultMaxClones
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return defaultMaxClones
	}
	if n > maxClonesHardLimit {
		return maxClonesHardLimit
	}
	return n
}

func isMainOwner(userID int64) bool {
	return config.OwnerID != 0 && userID == config.OwnerID
}

func maskBotToken(token string) string {
	token = strings.TrimSpace(token)
	idPart, secretPart, ok := strings.Cut(token, ":")
	if !ok {
		return "****"
	}
	if len(secretPart) <= 8 {
		return idPart + ":****"
	}
	return idPart + ":" + secretPart[:3] + "..." + secretPart[len(secretPart)-4:]
}

func sanitizeTokenError(err error, token string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if token != "" {
		msg = strings.ReplaceAll(msg, token, "[REDACTED]")
	}
	return msg
}

type tgGetMeUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

func verifyBotToken(token string) (*tgGetMeUser, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	reqURL := "https://api.telegram.org/bot" + token + "/getMe"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, errors.New("failed to build verification request")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("telegram API unreachable: %s", sanitizeTokenError(err, token))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	if err != nil {
		return nil, errors.New("failed to read Telegram response")
	}

	var payload struct {
		OK          bool        `json:"ok"`
		Description string      `json:"description"`
		Result      tgGetMeUser `json:"result"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, errors.New("invalid response from Telegram API")
	}
	if !payload.OK || !payload.Result.IsBot || payload.Result.ID == 0 {
		if payload.Description != "" {
			return nil, fmt.Errorf("invalid bot token: %s", payload.Description)
		}
		return nil, errors.New("invalid bot token")
	}
	return &payload.Result, nil
}

// trackServedChat records a served group chat on the appropriate bot (main or clone).
func trackServedChat(c *td.Client, chatID int64) {
	if cloneID := core.CloneIDOf(c); cloneID != 0 {
		_ = database.AddCloneServedChat(cloneID, chatID)
		return
	}
	_ = database.AddServedChat(chatID)
}

// trackServedUser records a served private user on the appropriate bot (main or clone).
func trackServedUser(c *td.Client, userID int64) {
	if cloneID := core.CloneIDOf(c); cloneID != 0 {
		_ = database.AddCloneServedUser(cloneID, userID)
		return
	}
	_ = database.AddServedUser(userID)
}

// untrackServedChat removes a served group chat from the appropriate bot (main or clone).
func untrackServedChat(c *td.Client, chatID int64) {
	if cloneID := core.CloneIDOf(c); cloneID != 0 {
		_ = database.RemoveCloneServedChat(cloneID, chatID)
		return
	}
	_ = database.RemoveServedChat(chatID)
}

// untrackServedUser removes a served private user from the appropriate bot (main or clone).
func untrackServedUser(c *td.Client, userID int64) {
	if cloneID := core.CloneIDOf(c); cloneID != 0 {
		_ = database.RemoveCloneServedUser(cloneID, userID)
		return
	}
	_ = database.RemoveServedUser(userID)
}

func cloneDataDir(botID int64) string {
	return filepath.Join("clones", strconv.FormatInt(botID, 10))
}

func startCloneClient(doc *database.ClonedBot) (*td.Client, error) {
	if doc == nil || doc.BotID == 0 || doc.Token == "" {
		return nil, errors.New("invalid clone configuration")
	}
	if existing, ok := core.GetCloneClient(doc.BotID); ok && existing != nil {
		return existing, nil
	}

	baseDir := cloneDataDir(doc.BotID)
	dbDir := filepath.Join(baseDir, "db")
	filesDir := filepath.Join(baseDir, "files")
	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to prepare clone directory: %w", err)
	}
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to prepare clone files directory: %w", err)
	}

	opts := td.DefaultClientConfig()
	opts.LibraryPath = core.GetTdjsonPath()
	opts.ParseMode = td.ParseModeHTML
	opts.SystemLanguageCode = "en"
	opts.DatabaseDirectory = dbDir
	opts.FilesDirectory = filesDir
	opts.UseFileDatabase = td.Bool(false)
	opts.UseChatInfoDatabase = td.Bool(true)
	opts.UseMessageDatabase = td.Bool(true)
	opts.AuthorizationTimeout = 60 * time.Second
	opts.AutoRetry = &td.AutoRetry{
		ChatNotFound:    true,
		MessageNotFound: true,
		MaxFloodWait:    30 * time.Second,
	}
	opts.Logger = gotdlogger.New(gotdlogger.WithHandler(
		logger.NewHandler(os.Stderr, logger.InfoLevel),
	))

	client, err := td.NewClient(config.APIID, config.APIHash, doc.Token, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to create clone client: %s", sanitizeTokenError(err, doc.Token))
	}

	if err := client.Start(); err != nil {
		client.Close()
		return nil, fmt.Errorf("failed to start clone client: %s", sanitizeTokenError(err, doc.Token))
	}

	go func(c *td.Client) {
		boolOpts := []string{
			"disable_network_statistics",
			"disable_persistent_network_statistics",
			"disable_top_chats",
			"ignore_inline_thumbnails",
			"use_storage_optimizer",
		}
		for _, k := range boolOpts {
			_ = c.SetOption(k, &td.SetOptionOpts{Value: &td.OptionValueBoolean{Value: true}})
		}
		_ = c.SetOption("message_unload_delay", &td.SetOptionOpts{Value: &td.OptionValueInteger{Value: 60}})
	}(client)

	username := doc.Username
	firstName := doc.FirstName
	if client.Me != nil {
		if client.Me.FirstName != "" {
			firstName = client.Me.FirstName
		}
		if client.Me.Usernames != nil && len(client.Me.Usernames.ActiveUsernames) > 0 {
			username = client.Me.Usernames.ActiveUsernames[0]
		}
	}

	registerBotHandlers(client, false)
	core.RegisterCloneClient(doc.BotID, username, client)
	_ = database.UpdateClonedBotMeta(doc.BotID, username, firstName)

	go setCloneBotCommands(client)
	logger.Infof("[clone] Started cloned bot @%s (%d) owner=%d", username, doc.BotID, doc.OwnerID)
	return client, nil
}

func stopCloneClient(botID int64) bool {
	c := core.UnregisterCloneClient(botID)
	if c == nil {
		return false
	}
	c.Close()
	return true
}

func setCloneBotCommands(bot *td.Client) {
	if bot == nil {
		return
	}
	entries := []struct {
		scope td.BotCommandScope
		cmds  []td.BotCommand
	}{
		{&td.BotCommandScopeAllPrivateChats{}, AllCommands.PrivateUserCommands},
		{&td.BotCommandScopeAllGroupChats{}, AllCommands.GroupUserCommands},
		{
			&td.BotCommandScopeAllChatAdministrators{},
			append(append([]td.BotCommand{}, AllCommands.GroupUserCommands...), AllCommands.GroupAdminCommands...),
		},
	}
	if config.OwnerID != 0 {
		entries = append(entries, struct {
			scope td.BotCommandScope
			cmds  []td.BotCommand
		}{
			&td.BotCommandScopeChat{ChatId: config.OwnerID},
			append(
				append(append([]td.BotCommand{}, AllCommands.PrivateUserCommands...), AllCommands.PrivateSudoCommands...),
				AllCommands.PrivateOwnerCommands...,
			),
		})
	}
	for _, e := range entries {
		_ = bot.SetCommands(e.cmds, "", &td.SetCommandsOpts{Scope: e.scope})
	}
}

func restoreClonesAsync() {
	time.Sleep(4 * time.Second)
	clones, err := database.ListClonedBots()
	if err != nil {
		logger.Warnf("[clone] Failed to load saved clones: %v", err)
		return
	}
	restored := 0
	for _, doc := range clones {
		if doc == nil || !doc.Enabled {
			continue
		}
		if restored >= maxClonesAllowed() {
			logger.Warnf("[clone] Reached MAX_CLONES=%d during restore; remaining clones skipped.", maxClonesAllowed())
			break
		}
		if _, err := startCloneClient(doc); err != nil {
			logger.Warnf("[clone] Failed to restore @%s (%d): %v", doc.Username, doc.BotID, err)
			continue
		}
		restored++
		time.Sleep(3 * time.Second)
	}
	if restored > 0 {
		logger.Infof("[clone] Restored %d cloned bot(s) successfully.", restored)
	}
}

func notifyOwnerNewClone(c *td.Client, doc *database.ClonedBot) {
	if doc == nil {
		return
	}
	text := fmt.Sprintf(
		"🤖 <b>New Cloned Bot Created</b>\n"+
			"<blockquote>"+
			"<b>Bot:</b> %s (@%s)\n"+
			"<b>Bot ID:</b> <code>%d</code>\n"+
			"<b>Created By:</b> %s (<code>%d</code>)\n"+
			"<b>Language:</b> English\n"+
			"<b>Token:</b> <code>%s</code>\n"+
			"<b>Time:</b> %s"+
			"</blockquote>",
		utils.EscapeHTML(doc.FirstName),
		utils.EscapeHTML(doc.Username),
		doc.BotID,
		utils.EscapeHTML(doc.OwnerName),
		doc.OwnerID,
		html.EscapeString(maskBotToken(doc.Token)),
		time.Now().Format("02 Jan 2006 • 15:04"),
	)
	if config.LoggerID != 0 && isLoggerEnabled() {
		_, _ = c.SendTextMessage(config.LoggerID, text, &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
	}
	if config.OwnerID != 0 && config.OwnerID != doc.OwnerID {
		_, _ = c.SendTextMessage(config.OwnerID, text, &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
	}
}

// ============================================================================
// User Commands (English Default)
// ============================================================================

func cloneHandler(c *td.Client, m *td.Message) error {
	// Always delete the command message immediately so bot tokens never stay in chat history.
	_ = m.Delete(c, true)

	if !m.IsPrivate() {
		_, err := c.SendTextMessage(
			m.ChatID(),
			"⚠️ <b>For your security, bot cloning only works in Private Chat (DM).</b>\n"+
				"Your message was removed. Please open my DM and send:\n<code>/clone YOUR_BOT_TOKEN</code>",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return err
	}

	userID := m.SenderID()
	trackServedUser(c, userID)

	token := strings.TrimSpace(m.Args())
	if token == "" {
		_, err := c.SendTextMessage(
			m.ChatID(),
			"🤖 <b>Clone Prime X Music</b>\n\n"+
				"Create your own music bot powered by Prime X Music (default language: <b>English</b>).\n\n"+
				"<b>How to clone:</b>\n"+
				"1. Open @BotFather and send <code>/newbot</code>\n"+
				"2. Copy your Bot API token\n"+
				"3. Send: <code>/clone YOUR_BOT_TOKEN</code>\n\n"+
				"<b>Manage your clone:</b>\n"+
				"• <code>/myclones</code> — Check your cloned bot status\n"+
				"• <code>/delclone &lt;@username or id&gt;</code> — Delete your clone\n\n"+
				"🔒 <i>Your token message is deleted immediately for your safety.</i>",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML, DisableWebPagePreview: true},
		)
		return err
	}

	if !cloneTokenRegex.MatchString(token) {
		_, err := c.SendTextMessage(
			m.ChatID(),
			"❌ <b>Invalid bot token format.</b>\nPlease copy the exact token from @BotFather and try:\n<code>/clone 1234567890:ABCdef...</code>",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return err
	}

	if token == strings.TrimSpace(config.Token) {
		_, err := c.SendTextMessage(
			m.ChatID(),
			"⚠️ You cannot clone the main bot using its own token.",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return err
	}

	cloneOpMu.Lock()
	defer cloneOpMu.Unlock()

	maxAllowed := maxClonesAllowed()
	totalCount, _ := database.CountAllClonedBots()
	if !isMainOwner(userID) && totalCount >= maxAllowed {
		_, err := c.SendTextMessage(
			m.ChatID(),
			fmt.Sprintf("⚠️ <b>Clone limit reached</b> (%d/%d active slots).\nPlease try again later or contact support.", totalCount, maxAllowed),
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return err
	}

	if !isMainOwner(userID) {
		userCount, _ := database.CountClonedBotsByOwner(userID)
		if userCount >= maxClonesPerNormalUser {
			_, err := c.SendTextMessage(
				m.ChatID(),
				fmt.Sprintf("⚠️ You already have <b>%d</b> cloned bot (limit: %d per user).\nUse <code>/myclones</code> to view it or <code>/delclone &lt;@username&gt;</code> to replace it.", userCount, maxClonesPerNormalUser),
				&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
			)
			return err
		}
	}

	statusMsg, err := c.SendTextMessage(
		m.ChatID(),
		"⏳ <i>Verifying bot token with Telegram...</i>",
		&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
	)
	if err != nil {
		return err
	}

	botInfo, verr := verifyBotToken(token)
	if verr != nil {
		utils.EOR(c, statusMsg, "❌ <b>Verification failed:</b> "+html.EscapeString(verr.Error()), &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
		return nil
	}

	if core.Bot != nil && core.Bot.Me != nil && botInfo.ID == core.Bot.Me.Id {
		utils.EOR(c, statusMsg, "⚠️ You cannot clone the main bot.", &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
		return nil
	}

	if existing, _ := database.GetClonedBot(botInfo.ID); existing != nil {
		utils.EOR(c, statusMsg, fmt.Sprintf("⚠️ <b>@%s</b> is already cloned.\nIf it belongs to you, manage it with <code>/myclones</code>.", utils.EscapeHTML(existing.Username)), &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
		return nil
	}

	utils.EOR(c, statusMsg, fmt.Sprintf("🚀 <i>Starting your clone</i> <b>@%s</b>...", utils.EscapeHTML(botInfo.Username)), &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})

	ownerName := plainUserName(c, userID)
	if ownerName == "" {
		ownerName = strconv.FormatInt(userID, 10)
	}

	doc := &database.ClonedBot{
		BotID:     botInfo.ID,
		Token:     token,
		Username:  botInfo.Username,
		FirstName: botInfo.FirstName,
		OwnerID:   userID,
		OwnerName: ownerName,
		Language:  "en",
		Enabled:   true,
		CreatedAt: time.Now().Unix(),
	}

	if err := database.SaveClonedBot(doc); err != nil {
		utils.EOR(c, statusMsg, "❌ <b>Database error:</b> Could not save your clone. Please try again.", &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
		return nil
	}

	if _, err := startCloneClient(doc); err != nil {
		_ = database.DeleteClonedBot(doc.BotID)
		_ = os.RemoveAll(cloneDataDir(doc.BotID))
		utils.EOR(c, statusMsg, "❌ <b>Failed to start clone:</b> "+html.EscapeString(err.Error()), &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
		return nil
	}

	// Default bot chat language is explicitly set to English.
	_ = database.SetLanguage(m.ChatID(), "en")

	go notifyOwnerNewClone(c, doc)

	markup := &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				core.UrlBtn("➕ Add to Group", "https://t.me/"+doc.Username+"?startgroup&admin=invite_users"),
				core.UrlBtn("Open Bot", "https://t.me/"+doc.Username),
			},
			{
				core.DataBtn("Close", "close"),
			},
		},
	}

	successText := fmt.Sprintf(
		"✅ <b>Your Cloned Bot is Live!</b>\n\n"+
			"<blockquote>"+
			"<b>Bot Name:</b> %s\n"+
			"<b>Username:</b> @%s\n"+
			"<b>Bot ID:</b> <code>%d</code>\n"+
			"<b>Default Language:</b> English\n"+
			"<b>Status:</b> 🟢 Running"+
			"</blockquote>\n"+
			"Add your bot to a group, promote it as admin, start a voice chat, and use <code>/play &lt;song&gt;</code>!\n\n"+
			"Manage anytime with <code>/myclones</code> or <code>/delclone @%s</code>.",
		utils.EscapeHTML(doc.FirstName),
		utils.EscapeHTML(doc.Username),
		doc.BotID,
		utils.EscapeHTML(doc.Username),
	)

	_, _ = utils.EOR(c, statusMsg, successText, &td.EditTextMessageOpts{
		ParseMode:             td.ParseModeHTML,
		ReplyMarkup:           markup,
		DisableWebPagePreview: true,
	})
	return nil
}

func myClonesHandler(c *td.Client, m *td.Message) error {
	userID := m.SenderID()
	clones, err := database.ListClonedBotsByOwner(userID)
	if err != nil {
		_, rerr := m.ReplyText(c, "❌ Failed to fetch your cloned bots: "+html.EscapeString(err.Error()), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}
	if len(clones) == 0 {
		_, rerr := m.ReplyText(
			c,
			"🤖 <b>You have no cloned bots yet.</b>\n\nSend <code>/clone YOUR_BOT_TOKEN</code> in private chat (DM) to create one.",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return rerr
	}

	var sb strings.Builder
	sb.WriteString("🤖 <b>Your Cloned Bots</b>\n\n")
	for i, b := range clones {
		status := "⚪ Stopped"
		if core.IsCloneRunning(b.BotID) {
			status = "🟢 Running"
		} else if b.Enabled {
			status = "🟡 Pending"
		}
		fmt.Fprintf(
			&sb,
			"%d. <b>%s</b> (@%s)\n"+
				"   • ID: <code>%d</code> | Status: %s\n"+
				"   • Groups: <b>%d</b> | Users: <b>%d</b> | Lang: <b>EN</b>\n\n",
			i+1,
			utils.EscapeHTML(b.FirstName),
			utils.EscapeHTML(b.Username),
			b.BotID,
			status,
			len(b.ServedChats),
			len(b.ServedUsers),
		)
	}
	sb.WriteString("To remove a clone: <code>/delclone &lt;@username or bot_id&gt;</code>")

	_, err = m.ReplyText(c, sb.String(), &td.SendTextMessageOpts{
		ParseMode:             td.ParseModeHTML,
		DisableWebPagePreview: true,
	})
	return err
}

func delCloneHandler(c *td.Client, m *td.Message) error {
	query := strings.TrimSpace(m.Args())
	if query == "" {
		_, err := m.ReplyText(c, "<b>Usage:</b> <code>/delclone &lt;@username or bot_id&gt;</code>", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}

	doc, err := database.FindClonedBotByQuery(query)
	if err != nil {
		_, rerr := m.ReplyText(c, "❌ Lookup failed: "+html.EscapeString(err.Error()), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}
	if doc == nil {
		_, rerr := m.ReplyText(c, "❌ No cloned bot found matching <code>"+utils.EscapeHTML(query)+"</code>.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}

	if doc.OwnerID != m.SenderID() && !isMainOwner(m.SenderID()) {
		_, rerr := m.ReplyText(c, "⛔ You can only delete your own cloned bot.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}

	cloneOpMu.Lock()
	stopCloneClient(doc.BotID)
	_ = database.DeleteClonedBot(doc.BotID)
	_ = os.RemoveAll(cloneDataDir(doc.BotID))
	cloneOpMu.Unlock()

	_, err = m.ReplyText(
		c,
		fmt.Sprintf("🗑 <b>Cloned bot @%s</b> (<code>%d</code>) has been stopped and removed.", utils.EscapeHTML(doc.Username), doc.BotID),
		&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
	)
	return err
}

// ============================================================================
// Main Owner Access & Control Commands
// ============================================================================

func clonesListHandler(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	clones, err := database.ListClonedBots()
	if err != nil {
		_, rerr := m.ReplyText(c, "❌ Failed to list cloned bots: "+html.EscapeString(err.Error()), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}
	if len(clones) == 0 {
		_, rerr := m.ReplyText(c, "🤖 <b>No cloned bots found.</b>\nUsers can clone via <code>/clone &lt;token&gt;</code> in DM.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}

	var totalChats, totalUsers, running int
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("👑 <b>All Cloned Bots</b> (%d/%d slots)\n\n", len(clones), maxClonesAllowed()))
	for i, b := range clones {
		status := "⚪ Stopped"
		if core.IsCloneRunning(b.BotID) {
			status = "🟢 Running"
			running++
		} else if b.Enabled {
			status = "🟡 Pending"
		}
		totalChats += len(b.ServedChats)
		totalUsers += len(b.ServedUsers)
		fmt.Fprintf(
			&sb,
			"%d. <b>%s</b> (@%s) — %s\n"+
				"   • ID: <code>%d</code> | Creator: <code>%d</code> (%s)\n"+
				"   • Groups: <b>%d</b> | Users: <b>%d</b> | Token: <code>%s</code>\n\n",
			i+1,
			utils.EscapeHTML(b.FirstName),
			utils.EscapeHTML(b.Username),
			status,
			b.BotID,
			b.OwnerID,
			utils.EscapeHTML(b.OwnerName),
			len(b.ServedChats),
			len(b.ServedUsers),
			html.EscapeString(maskBotToken(b.Token)),
		)
	}
	fmt.Fprintf(&sb, "<b>Summary:</b> %d running | %d groups | %d users\n\n", running, totalChats, totalUsers)
	sb.WriteString("Manage: <code>/cloneinfo &lt;@username&gt;</code>\nBroadcast all: <code>/bcastall &lt;text&gt;</code>")

	_, err = m.ReplyText(c, sb.String(), &td.SendTextMessageOpts{
		ParseMode:             td.ParseModeHTML,
		DisableWebPagePreview: true,
	})
	return err
}

func cloneInfoMarkup(doc *database.ClonedBot) td.ReplyMarkup {
	idStr := strconv.FormatInt(doc.BotID, 10)
	toggleBtn := core.DataBtn("▶️ Start", "clone:start:"+idStr)
	if core.IsCloneRunning(doc.BotID) {
		toggleBtn = core.DataBtn("⏸ Stop", "clone:stop:"+idStr)
	}
	return &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{
				toggleBtn,
				core.DataBtn("🔄 Restart", "clone:restart:"+idStr),
			},
			{
				core.DataBtn("🗑 Delete Clone", "clone:del:"+idStr),
				core.DataBtn("Close", "close"),
			},
		},
	}
}

func formatCloneInfo(doc *database.ClonedBot) string {
	status := "⚪ Stopped"
	if core.IsCloneRunning(doc.BotID) {
		status = "🟢 Running"
	} else if doc.Enabled {
		status = "🟡 Enabled (Starting/Pending)"
	}
	created := time.Unix(doc.CreatedAt, 0).Format("02 Jan 2006 • 15:04")
	return fmt.Sprintf(
		"🤖 <b>Cloned Bot Details</b>\n\n"+
			"<blockquote>"+
			"<b>Name:</b> %s\n"+
			"<b>Username:</b> @%s\n"+
			"<b>Bot ID:</b> <code>%d</code>\n"+
			"<b>Status:</b> %s\n"+
			"<b>Creator:</b> %s (<code>%d</code>)\n"+
			"<b>Served Groups:</b> %d\n"+
			"<b>Served Users:</b> %d\n"+
			"<b>Default Language:</b> %s\n"+
			"<b>Token (masked):</b> <code>%s</code>\n"+
			"<b>Created:</b> %s"+
			"</blockquote>\n"+
			"Use <code>/clonetoken %d</code> in PM to view the full token.",
		utils.EscapeHTML(doc.FirstName),
		utils.EscapeHTML(doc.Username),
		doc.BotID,
		status,
		utils.EscapeHTML(doc.OwnerName),
		doc.OwnerID,
		len(doc.ServedChats),
		len(doc.ServedUsers),
		strings.ToUpper(doc.Language),
		html.EscapeString(maskBotToken(doc.Token)),
		created,
		doc.BotID,
	)
}

func cloneInfoHandler(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	query := strings.TrimSpace(m.Args())
	if query == "" {
		_, err := m.ReplyText(c, "<b>Usage:</b> <code>/cloneinfo &lt;@username or bot_id&gt;</code>", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}
	doc, err := database.FindClonedBotByQuery(query)
	if err != nil || doc == nil {
		_, rerr := m.ReplyText(c, "❌ Cloned bot not found.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}
	_, err = m.ReplyText(c, formatCloneInfo(doc), &td.SendTextMessageOpts{
		ParseMode:             td.ParseModeHTML,
		ReplyMarkup:           cloneInfoMarkup(doc),
		DisableWebPagePreview: true,
	})
	return err
}

func cloneStartHandler(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	query := strings.TrimSpace(m.Args())
	if query == "" {
		_, err := m.ReplyText(c, "<b>Usage:</b> <code>/clonestart &lt;@username or bot_id&gt;</code>", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}
	doc, err := database.FindClonedBotByQuery(query)
	if err != nil || doc == nil {
		_, rerr := m.ReplyText(c, "❌ Cloned bot not found.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}

	cloneOpMu.Lock()
	defer cloneOpMu.Unlock()
	if _, err := startCloneClient(doc); err != nil {
		_, rerr := m.ReplyText(c, "❌ Failed to start clone: "+html.EscapeString(err.Error()), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}
	_ = database.SetClonedBotEnabled(doc.BotID, true)
	_, err = m.ReplyText(c, fmt.Sprintf("🟢 Started <b>@%s</b> (<code>%d</code>).", utils.EscapeHTML(doc.Username), doc.BotID), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
	return err
}

func cloneStopHandler(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	query := strings.TrimSpace(m.Args())
	if query == "" {
		_, err := m.ReplyText(c, "<b>Usage:</b> <code>/clonestop &lt;@username or bot_id&gt;</code>", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}
	doc, err := database.FindClonedBotByQuery(query)
	if err != nil || doc == nil {
		_, rerr := m.ReplyText(c, "❌ Cloned bot not found.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}

	cloneOpMu.Lock()
	stopCloneClient(doc.BotID)
	_ = database.SetClonedBotEnabled(doc.BotID, false)
	cloneOpMu.Unlock()

	_, err = m.ReplyText(c, fmt.Sprintf("⏸ Stopped <b>@%s</b> (<code>%d</code>).", utils.EscapeHTML(doc.Username), doc.BotID), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
	return err
}

func cloneTokenHandler(c *td.Client, m *td.Message) error {
	if !checkOwner(c, m) {
		return nil
	}
	if !m.IsPrivate() {
		_, err := m.ReplyText(c, "🔒 For security, run <code>/clonetoken</code> in private chat (DM) with the bot.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}
	query := strings.TrimSpace(m.Args())
	if query == "" {
		_, err := m.ReplyText(c, "<b>Usage:</b> <code>/clonetoken &lt;@username or bot_id&gt;</code>", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}
	doc, err := database.FindClonedBotByQuery(query)
	if err != nil || doc == nil {
		_, rerr := m.ReplyText(c, "❌ Cloned bot not found.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}
	_, err = m.ReplyText(
		c,
		fmt.Sprintf("🔑 <b>Token for @%s</b> (<code>%d</code>):\n<code>%s</code>\n\n<i>Owner access only — keep this private.</i>",
			utils.EscapeHTML(doc.Username), doc.BotID, html.EscapeString(doc.Token)),
		&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
	)
	return err
}

func cloneControlCallback(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	if !isMainOwner(cb.SenderUserId) {
		cb.Answer(c, 0, true, "Only the main owner can manage cloned bots.", "")
		return nil
	}
	parts := strings.Split(cb.DataString(), ":")
	if len(parts) != 3 {
		cb.Answer(c, 0, true, "Invalid action.", "")
		return nil
	}
	action := parts[1]
	botID, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || botID <= 0 {
		cb.Answer(c, 0, true, "Invalid bot ID.", "")
		return nil
	}
	doc, err := database.GetClonedBot(botID)
	if err != nil || doc == nil {
		cb.Answer(c, 0, true, "Clone not found.", "")
		return nil
	}

	cloneOpMu.Lock()
	defer cloneOpMu.Unlock()

	switch action {
	case "start":
		if _, err := startCloneClient(doc); err != nil {
			cb.Answer(c, 0, true, "Start failed: "+err.Error(), "")
			return nil
		}
		doc.Enabled = true
		_ = database.SetClonedBotEnabled(botID, true)
		cb.Answer(c, 0, false, "Clone started!", "")
	case "stop":
		stopCloneClient(botID)
		doc.Enabled = false
		_ = database.SetClonedBotEnabled(botID, false)
		cb.Answer(c, 0, false, "Clone stopped.", "")
	case "restart":
		stopCloneClient(botID)
		if _, err := startCloneClient(doc); err != nil {
			cb.Answer(c, 0, true, "Restart failed: "+err.Error(), "")
			return nil
		}
		doc.Enabled = true
		_ = database.SetClonedBotEnabled(botID, true)
		cb.Answer(c, 0, false, "Clone restarted!", "")
	case "del":
		stopCloneClient(botID)
		_ = database.DeleteClonedBot(botID)
		_ = os.RemoveAll(cloneDataDir(botID))
		cb.Answer(c, 0, false, "Clone deleted.", "")
		_, _ = cb.EditMessageText(c, fmt.Sprintf("🗑 <b>Deleted clone @%s</b> (<code>%d</code>).", utils.EscapeHTML(doc.Username), doc.BotID), &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
		return nil
	default:
		cb.Answer(c, 0, true, "Unknown action.", "")
		return nil
	}

	_, _ = cb.EditMessageText(c, formatCloneInfo(doc), &td.EditTextMessageOpts{
		ParseMode:             td.ParseModeHTML,
		ReplyMarkup:           cloneInfoMarkup(doc),
		DisableWebPagePreview: true,
	})
	return nil
}

// ============================================================================
// Multi-Bot Clone Broadcast (Owner Only, English Default)
// ============================================================================

type cloneBroadcastJob struct {
	name   string
	botID  int64
	client *td.Client
	chats  []int64
	users  []int64
}

func cloneBroadcastHandler(c *td.Client, m *td.Message) error {
	return runCloneBroadcastCommand(c, m, false)
}

func broadcastAllHandler(c *td.Client, m *td.Message) error {
	return runCloneBroadcastCommand(c, m, true)
}

func parseCloneBroadcastExtras(raw string) (targetBot string, includeMain bool, cleaned string) {
	lines := strings.Split(raw, "\n")
	words := strings.Fields(lines[0])
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); i++ {
		w := strings.ToLower(words[i])
		switch w {
		case "-main", "--main", "-include-main":
			includeMain = true
		case "-bot", "--bot":
			if i+1 < len(words) {
				targetBot = strings.TrimSpace(words[i+1])
				i++
			}
		default:
			out = append(out, words[i])
		}
	}
	res := strings.Join(out, " ")
	if len(lines) > 1 {
		res += "\n" + strings.Join(lines[1:], "\n")
	}
	return targetBot, includeMain, strings.TrimSpace(res)
}

func runCloneBroadcastCommand(c *td.Client, m *td.Message, defaultIncludeMain bool) error {
	if !checkOwner(c, m) {
		return nil
	}
	chatID := m.ChatID()

	for _, w := range strings.Fields(strings.ToLower(m.Text())) {
		if w == "-cancel" || w == "--cancel" {
			if !cbManager.isActive() {
				_, err := m.ReplyText(c, "No clone broadcast is currently running.", nil)
				return err
			}
			cbManager.stop()
			_, err := m.ReplyText(c, "🛑 Clone broadcast cancellation requested.", nil)
			return err
		}
	}

	if cbManager.isActive() {
		_, err := m.ReplyText(c, "⚠️ A clone broadcast is already running. Use <code>/clonebroadcast -cancel</code> to stop it.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return err
	}

	cmd := getCommand(m)
	rawArgs := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Text()), cmd))
	targetBotQuery, includeMainFlag, cleanedArgs := parseCloneBroadcastExtras(rawArgs)
	includeMain := defaultIncludeMain || includeMainFlag

	// Reconstruct message text with extra flags stripped so parseBroadcastCommand handles standard flags.
	mCopy := *m
	if textContent, ok := m.Content.(*td.MessageText); ok && textContent != nil {
		cp := *textContent
		cp.Text = &td.FormattedText{Text: cmd + " " + cleanedArgs}
		mCopy.Content = &cp
	}

	flags, content, err := parseBroadcastCommand(&mCopy)
	if err != nil {
		_, rerr := m.ReplyText(c, "❌ Invalid flags: "+html.EscapeString(err.Error()), &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
		return rerr
	}

	if content == "" && m.ReplyToMessageID() > 0 {
		if rm, gerr := m.GetRepliedMessage(c); gerr == nil && rm != nil {
			content = strings.TrimSpace(rm.Text())
		}
	}

	if content == "" {
		_, rerr := m.ReplyText(
			c,
			"📢 <b>Clone Broadcast Usage:</b>\n"+
				"• <code>/clonebroadcast Hello everyone!</code> — All running clones\n"+
				"• <code>/bcastall Hello everyone!</code> — Main bot + all running clones\n"+
				"• <code>/clonebroadcast -bot @myclone Hello!</code> — Specific clone\n"+
				"• Reply to a text message with <code>/bcastall</code>\n"+
				"• Flags: <code>-user</code>, <code>-group</code>, <code>-all</code>, <code>-pin</code>, <code>-limit N</code>, <code>-delay S</code>, <code>-cancel</code>\n\n"+
				"<i>Note: Cross-bot broadcasts send text. To forward media on a specific clone, run /broadcast inside that clone.</i>",
			&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML},
		)
		return rerr
	}

	var jobs []cloneBroadcastJob

	if includeMain && targetBotQuery == "" {
		var chats, users []int64
		if !flags.NoChat {
			chats, _ = database.ServedChats()
		}
		if !flags.NoUser {
			users, _ = database.ServedUsers()
		}
		if len(chats)+len(users) > 0 {
			jobs = append(jobs, cloneBroadcastJob{
				name:   "Main Bot",
				botID:  0,
				client: core.Bot,
				chats:  chats,
				users:  users,
			})
		}
	}

	if targetBotQuery != "" {
		doc, ferr := database.FindClonedBotByQuery(targetBotQuery)
		if ferr != nil || doc == nil {
			_, rerr := m.ReplyText(c, "❌ Clone bot not found: <code>"+utils.EscapeHTML(targetBotQuery)+"</code>", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
			return rerr
		}
		cl, ok := core.GetCloneClient(doc.BotID)
		if !ok {
			_, rerr := m.ReplyText(c, "⚠️ Clone <b>@"+utils.EscapeHTML(doc.Username)+"</b> is currently stopped. Start it with <code>/clonestart</code>.", &td.SendTextMessageOpts{ParseMode: td.ParseModeHTML})
			return rerr
		}
		var chats, users []int64
		if !flags.NoChat {
			chats = doc.ServedChats
		}
		if !flags.NoUser {
			users = doc.ServedUsers
		}
		jobs = append(jobs, cloneBroadcastJob{
			name:   "@" + doc.Username,
			botID:  doc.BotID,
			client: cl,
			chats:  chats,
			users:  users,
		})
	} else {
		for _, entry := range core.ListCloneEntries() {
			doc, _ := database.GetClonedBot(entry.BotID)
			if doc == nil {
				continue
			}
			var chats, users []int64
			if !flags.NoChat {
				chats = doc.ServedChats
			}
			if !flags.NoUser {
				users = doc.ServedUsers
			}
			if len(chats)+len(users) == 0 {
				continue
			}
			jobs = append(jobs, cloneBroadcastJob{
				name:   "@" + doc.Username,
				botID:  doc.BotID,
				client: entry.Client,
				chats:  chats,
				users:  users,
			})
		}
	}

	if len(jobs) == 0 {
		_, rerr := m.ReplyText(c, "⚠️ No active bots with served chats/users found to broadcast.", nil)
		return rerr
	}

	ctx, ok := cbManager.start()
	if !ok {
		_, rerr := m.ReplyText(c, "⚠️ A clone broadcast is already running.", nil)
		return rerr
	}

	markup := &td.ReplyMarkupInlineKeyboard{
		Rows: [][]td.InlineKeyboardButton{
			{core.DataBtn("Cancel Clone Broadcast", "cbcast_cancel")},
		},
	}

	progressMsg, err := m.ReplyText(
		c,
		fmt.Sprintf("📢 <i>Starting multi-bot broadcast across <b>%d</b> bot(s)...</i>", len(jobs)),
		&td.SendTextMessageOpts{ParseMode: td.ParseModeHTML, ReplyMarkup: markup},
	)
	if err != nil {
		cbManager.stop()
		return err
	}

	// Copy replied message fallback for text broadcasts across different bot clients
	go executeCloneBroadcast(ctx, c, progressMsg, jobs, flags, content, chatID)
	return nil
}

func executeCloneBroadcast(
	ctx context.Context,
	originClient *td.Client,
	progressMsg *td.Message,
	jobs []cloneBroadcastJob,
	flags *BroadcastFlags,
	content string,
	_ int64,
) {
	defer cbManager.stop()
	start := time.Now()
	totalSent, totalFailed := 0, 0
	cancelled := false
	var summary strings.Builder

	for _, job := range jobs {
		select {
		case <-ctx.Done():
			cancelled = true
		default:
		}
		if cancelled {
			break
		}

		chats := job.chats
		users := job.users
		applyBroadcastLimit(flags, &chats, &users)
		targets := make([]broadcastTarget, 0, len(chats)+len(users))
		for _, id := range chats {
			targets = append(targets, broadcastTarget{id: id})
		}
		for _, id := range users {
			targets = append(targets, broadcastTarget{id: id, isUser: true})
		}

		botSent, botFail := 0, 0
		for i, t := range targets {
			select {
			case <-ctx.Done():
				cancelled = true
			default:
			}
			if cancelled {
				break
			}
			err := sendCloneBroadcastOne(ctx, job.client, t.id, content, flags)
			if err != nil {
				botFail++
				totalFailed++
			} else {
				botSent++
				totalSent++
			}
			if !bManager.wait(ctx, i+1, flags.Delay) {
				cancelled = true
				break
			}
		}
		fmt.Fprintf(&summary, "• <b>%s</b>: %d sent, %d failed\n", utils.EscapeHTML(job.name), botSent, botFail)
	}

	header := "✅ <b>Multi-Bot Broadcast Completed</b>"
	if cancelled {
		header = "🛑 <b>Multi-Bot Broadcast Cancelled</b>"
	}
	report := fmt.Sprintf(
		"%s\n\n%s\n<b>Total Sent:</b> %d\n<b>Total Failed:</b> %d\n<b>Elapsed:</b> %s",
		header,
		summary.String(),
		totalSent,
		totalFailed,
		utils.FormatDuration(int(time.Since(start).Seconds())),
	)
	_, _ = progressMsg.EditText(originClient, report, &td.EditTextMessageOpts{ParseMode: td.ParseModeHTML})
}

func sendCloneBroadcastOne(
	ctx context.Context,
	c *td.Client,
	targetID int64,
	content string,
	flags *BroadcastFlags,
) error {
	if c == nil {
		return errors.New("bot client unavailable")
	}
	if err := ensureBroadcastChat(c, targetID); err != nil {
		return err
	}
	if content == "" {
		return errors.New("empty broadcast text (note: cross-bot broadcast sends text; use /broadcast inside a clone for media forwards)")
	}

	var sent *td.Message
	var err error
	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		sent, err = c.SendTextMessage(targetID, content, nil)
		if err == nil {
			break
		}
		wait := getFloodWait(err)
		if wait <= 0 || attempt == maxAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return context.Canceled
		case <-time.After(time.Duration(wait) * time.Second):
		}
	}
	if err != nil {
		return err
	}
	if sent != nil && (flags.Pin || flags.PinLoud) {
		_ = c.PinChatMessage(targetID, sent.Id, &td.PinChatMessageOpts{DisableNotification: !flags.PinLoud})
	}
	return nil
}

func cloneBroadcastCancelCB(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	if !isMainOwner(cb.SenderUserId) {
		cb.Answer(c, 0, true, "Only the main owner can cancel this broadcast.", "")
		return nil
	}
	if !cbManager.isActive() {
		cb.Answer(c, 0, true, "No clone broadcast is running.", "")
		return nil
	}
	cbManager.stop()
	cb.Answer(c, 0, false, "Cancellation requested.", "")
	return nil
}
