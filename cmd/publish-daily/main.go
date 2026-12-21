package main

import (
	"context"
	"flag"
	"fmt"

	"github.com/boar-d-white-foundation/drone/alert"
	"github.com/boar-d-white-foundation/drone/boardwhite"
	"github.com/boar-d-white-foundation/drone/cli"
	"github.com/boar-d-white-foundation/drone/config"
	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/leetcode"
	"github.com/boar-d-white-foundation/drone/tg"
)

var daily = flag.String("d", "", "daily to publish: lc, lc-easy or nc")

func publishDaily(ctx context.Context, cfg config.Config, alerts *alert.Manager) error {
	tgService, err := tg.NewServiceFromConfig(cfg, alerts)
	if err != nil {
		return err
	}

	database := db.NewBadgerDBFromConfig(cfg)
	if err := database.Start(ctx); err != nil {
		return fmt.Errorf("failed to start database: %w", err)
	}
	defer database.Stop()

	lcClient := leetcode.NewClientFromConfig(cfg)
	bw, err := boardwhite.NewServiceFromConfig(cfg, tgService, database, alerts, nil, lcClient)
	if err != nil {
		return err
	}

	switch *daily {
	case "lc":
		return bw.PublishLCDaily(ctx)
	case "lc-easy":
		return bw.PublishLCEasyDaily(ctx)
	case "nc":
		return bw.PublishNCDaily(ctx)
	default:
		return fmt.Errorf("unknown daily %q, expected one of: lc, lc-easy, nc", *daily)
	}
}

func main() {
	cli.Run("publish-daily", publishDaily)
}
