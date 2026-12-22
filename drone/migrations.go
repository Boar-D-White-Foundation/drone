package main

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/boar-d-white-foundation/drone/db"
)

const (
	keyAppliedMigrations = "drone:applied_migrations"
)

//go:embed migrations_data/0002_old_users.json.gz
var oldUsersGz []byte

func migrate(ctx context.Context, database db.DB) error {
	return db.MigrateJson(ctx, database, keyAppliedMigrations, []db.Migration{
		{ID: "0001", Name: "noop", Fn: noop},
		{ID: "0002", Name: "silence_old_users_greetings", Fn: silenceOldUsersGreetings},
	})
}

func noop(tx db.Tx) error {
	return nil
}

func silenceOldUsersGreetings(tx db.Tx) error {
	key := "boardwhite:greetings:last_greeted_at"
	// greetings cooldown of 24h is counted from the last greeting,
	// so the date in the future keeps users from the old chat silent until 2027-01-05
	greetedAt := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)

	reader, err := gzip.NewReader(bytes.NewReader(oldUsersGz))
	if err != nil {
		return fmt.Errorf("open old users: %w", err)
	}

	var userIDs []int64
	if err := json.NewDecoder(reader).Decode(&userIDs); err != nil {
		return fmt.Errorf("decode old users: %w", err)
	}

	lastGreetedAt, err := db.GetJsonDefault(tx, key, make(map[int64]time.Time))
	if err != nil {
		return fmt.Errorf("get %q: %w", key, err)
	}

	for _, userID := range userIDs {
		lastGreetedAt[userID] = greetedAt
	}
	if err := db.SetJson(tx, key, lastGreetedAt); err != nil {
		return fmt.Errorf("set %q: %w", key, err)
	}

	return nil
}
