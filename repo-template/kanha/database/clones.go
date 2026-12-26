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

package database

import (
	"errors"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ClonedBot represents a user-cloned bot instance persisted in MongoDB.
// Tokens are stored strictly for auto-restoring clones and must never be
// logged or shown to non-owners.
type ClonedBot struct {
	BotID       int64   `bson:"_id"`
	Token       string  `bson:"token"`
	Username    string  `bson:"username"`
	FirstName   string  `bson:"first_name"`
	OwnerID     int64   `bson:"owner_id"`
	OwnerName   string  `bson:"owner_name"`
	Language    string  `bson:"language"`
	Enabled     bool    `bson:"enabled"`
	CreatedAt   int64   `bson:"created_at"`
	ServedChats []int64 `bson:"served_chats,omitempty"`
	ServedUsers []int64 `bson:"served_users,omitempty"`
}

func clonesColl() *mongo.Collection {
	if database == nil {
		return nil
	}
	return database.Collection("cloned_bots")
}

// SaveClonedBot inserts or updates a cloned bot record.
func SaveClonedBot(doc *ClonedBot) error {
	col := clonesColl()
	if col == nil {
		return errors.New("database not initialized")
	}
	if doc == nil || doc.BotID == 0 {
		return errors.New("invalid clone document")
	}
	if doc.Language == "" {
		doc.Language = "en"
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": doc.BotID},
		bson.M{"$set": bson.M{
			"token":      doc.Token,
			"username":   doc.Username,
			"first_name": doc.FirstName,
			"owner_id":   doc.OwnerID,
			"owner_name": doc.OwnerName,
			"language":   doc.Language,
			"enabled":    doc.Enabled,
			"created_at": doc.CreatedAt,
		}},
		upsertOpt,
	)
	return err
}

// GetClonedBot fetches a single cloned bot by its Telegram bot user ID.
func GetClonedBot(botID int64) (*ClonedBot, error) {
	col := clonesColl()
	if col == nil {
		return nil, errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	var doc ClonedBot
	err := col.FindOne(dbCtx, bson.M{"_id": botID}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// FindClonedBotByQuery looks up a clone by numeric bot ID or exact username (case-insensitive).
func FindClonedBotByQuery(query string) (*ClonedBot, error) {
	q := strings.TrimPrefix(strings.TrimSpace(query), "@")
	if q == "" {
		return nil, nil
	}
	if id, err := strconv.ParseInt(q, 10, 64); err == nil && id > 0 {
		return GetClonedBot(id)
	}
	all, err := ListClonedBots()
	if err != nil {
		return nil, err
	}
	for _, b := range all {
		if strings.EqualFold(b.Username, q) {
			return b, nil
		}
	}
	return nil, nil
}

// ListClonedBots returns all cloned bots ordered newest first.
func ListClonedBots() ([]*ClonedBot, error) {
	col := clonesColl()
	if col == nil {
		return nil, errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := col.Find(dbCtx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(dbCtx)

	var out []*ClonedBot
	if err := cursor.All(dbCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListClonedBotsByOwner returns all cloned bots created by a given Telegram user ID.
func ListClonedBotsByOwner(ownerID int64) ([]*ClonedBot, error) {
	col := clonesColl()
	if col == nil {
		return nil, errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := col.Find(dbCtx, bson.M{"owner_id": ownerID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(dbCtx)

	var out []*ClonedBot
	if err := cursor.All(dbCtx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CountClonedBotsByOwner returns how many cloned bots belong to ownerID.
func CountClonedBotsByOwner(ownerID int64) (int, error) {
	col := clonesColl()
	if col == nil {
		return 0, errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	n, err := col.CountDocuments(dbCtx, bson.M{"owner_id": ownerID})
	return int(n), err
}

// CountAllClonedBots returns total saved cloned bots.
func CountAllClonedBots() (int, error) {
	col := clonesColl()
	if col == nil {
		return 0, errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	n, err := col.CountDocuments(dbCtx, bson.M{})
	return int(n), err
}

// SetClonedBotEnabled updates whether a clone should run and auto-restore on boot.
func SetClonedBotEnabled(botID int64, enabled bool) error {
	col := clonesColl()
	if col == nil {
		return errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": botID},
		bson.M{"$set": bson.M{"enabled": enabled}},
	)
	return err
}

// UpdateClonedBotMeta refreshes a clone's username and first name.
func UpdateClonedBotMeta(botID int64, username, firstName string) error {
	col := clonesColl()
	if col == nil {
		return errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": botID},
		bson.M{"$set": bson.M{
			"username":   username,
			"first_name": firstName,
		}},
	)
	return err
}

// DeleteClonedBot deletes a cloned bot record from MongoDB.
func DeleteClonedBot(botID int64) error {
	col := clonesColl()
	if col == nil {
		return errors.New("database not initialized")
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.DeleteOne(dbCtx, bson.M{"_id": botID})
	return err
}

// AddCloneServedChat records a group chat served by a specific cloned bot.
func AddCloneServedChat(botID, chatID int64) error {
	col := clonesColl()
	if col == nil || botID == 0 || chatID == 0 {
		return nil
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": botID},
		bson.M{"$addToSet": bson.M{"served_chats": chatID}},
	)
	return err
}

// AddCloneServedUser records a private user served by a specific cloned bot.
func AddCloneServedUser(botID, userID int64) error {
	col := clonesColl()
	if col == nil || botID == 0 || userID <= 0 {
		return nil
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": botID},
		bson.M{"$addToSet": bson.M{"served_users": userID}},
	)
	return err
}

// RemoveCloneServedChat removes a group chat from a clone's served list.
func RemoveCloneServedChat(botID, chatID int64) error {
	col := clonesColl()
	if col == nil || botID == 0 || chatID == 0 {
		return nil
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": botID},
		bson.M{"$pull": bson.M{"served_chats": chatID}},
	)
	return err
}

// RemoveCloneServedUser removes a user from a clone's served list.
func RemoveCloneServedUser(botID, userID int64) error {
	col := clonesColl()
	if col == nil || botID == 0 || userID <= 0 {
		return nil
	}
	dbCtx, cancel := ctx()
	defer cancel()

	_, err := col.UpdateOne(
		dbCtx,
		bson.M{"_id": botID},
		bson.M{"$pull": bson.M{"served_users": userID}},
	)
	return err
}
