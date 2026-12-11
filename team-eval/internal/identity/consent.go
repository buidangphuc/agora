package identity

import (
	"context"
	"fmt"

	"google.golang.org/grpc"

	sdkupstream "github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/upstream"

	identityv1 "github.com/buidangphuc/team-eval/generated/platform/identity/v1"
)

const (
	servicePrincipalID = "service-team-eval"
	scopeConsentRead   = "consent.read"
)

type ConsentClient struct {
	conn *grpc.ClientConn
	svc  identityv1.ConsentLookupServiceClient
}

func NewConsentClient(addr string) (*ConsentClient, error) {
	conn, err := sdkupstream.NewClient(addr, sdkupstream.AsService(servicePrincipalID, scopeConsentRead))
	if err != nil {
		return nil, fmt.Errorf("dial team-identity at %s: %w", addr, err)
	}
	return &ConsentClient{conn: conn, svc: identityv1.NewConsentLookupServiceClient(conn)}, nil
}

func (c *ConsentClient) Close() error { return c.conn.Close() }

func (c *ConsentClient) GetUserConsent(ctx context.Context, userID string) (bool, error) {
	resp, err := c.svc.GetUserConsent(ctx, &identityv1.GetUserConsentRequest{
		UserId:  userID,
		Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS,
	})
	if err != nil {
		return false, err
	}
	return resp.GetGranted(), nil
}
