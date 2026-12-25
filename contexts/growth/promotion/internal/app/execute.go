package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/config"
)

func Execute(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		s, err := config.Load()
		if err != nil {
			return err
		}
		return Run(ctx, s)
	case len(args) == 1 && args[0] == "backfill-campaign-sellers":
		return runBackfillCampaignSellers(ctx)
	default:
		return fmt.Errorf("unknown subcommand %q", strings.Join(args, " "))
	}
}
