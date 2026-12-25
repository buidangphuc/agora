package upstream

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc"

	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	profilePrincipal = "service-engagement"
	profileScope     = "identity.read"
	profileTimeout   = 300 * time.Millisecond
)

type ProfileClient struct {
	conn   *grpc.ClientConn
	svc    identityv1.PublicProfileServiceClient
	logger *slog.Logger
}

func NewProfileClient(addr string, logger *slog.Logger, opts ...sdkupstream.Option) (*ProfileClient, error) {
	opts = append([]sdkupstream.Option{sdkupstream.AsService(profilePrincipal, profileScope), sdkupstream.WithTimeout(profileTimeout)}, opts...)
	conn, err := sdkupstream.NewClient(addr, opts...)
	if err != nil {
		return nil, fmt.Errorf("dial identity at %s: %w", addr, err)
	}
	return &ProfileClient{conn: conn, svc: identityv1.NewPublicProfileServiceClient(conn), logger: logger}, nil
}

func (c *ProfileClient) Close() error { return c.conn.Close() }

func (c *ProfileClient) DisplayName(ctx context.Context, userID string) string {
	res, err := c.svc.GetPublicProfiles(ctx, &identityv1.GetPublicProfilesRequest{UserIds: []string{userID}})
	if err != nil {
		c.logger.WarnContext(ctx, "display name lookup failed", "err", err)
		return ""
	}
	for _, p := range res.GetProfiles() {
		if p.GetUserId() == userID {
			return p.GetDisplayName()
		}
	}
	return ""
}
