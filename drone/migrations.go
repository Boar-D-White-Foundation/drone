package main

import (
	"context"

	"github.com/boar-d-white-foundation/drone/db"
)

const (
	keyAppliedMigrations = "drone:applied_migrations"
)

func migrate(ctx context.Context, database db.DB) error {
	return db.MigrateJson(ctx, database, keyAppliedMigrations, []db.Migration{
		{ID: "0001", Name: "noop", Fn: noop},
	})
}

func noop(tx db.Tx) error {
	return nil
}
