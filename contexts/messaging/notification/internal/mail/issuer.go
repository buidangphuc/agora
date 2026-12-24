package mail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/upstream"
)

const (
	principalID  = "service-notification"
	issueScope   = "identity.mail"
	issueTimeout = 2 * time.Second
)

var ErrNotDeliverable = errors.New("mail not deliverable")

type Issued struct {
	Purpose   identityv1.AccountMailPurpose
	UserID    string
	To        string
	Token     string
	ExpiresAt time.Time
}

type Issuer struct {
	conn   *grpc.ClientConn
	client identityv1.AccountMailServiceClient
}

func NewIssuer(identityAddr string) (*Issuer, error) {
	conn, err := upstream.NewClient(identityAddr, upstream.AsService(principalID, issueScope), upstream.WithTimeout(issueTimeout))
	if err != nil {
		return nil, fmt.Errorf("dial identity: %w", err)
	}
	return &Issuer{conn: conn, client: identityv1.NewAccountMailServiceClient(conn)}, nil
}

func (i *Issuer) Close() error { return i.conn.Close() }

func (i *Issuer) Issue(ctx context.Context, mailID string) (Issued, error) {
	res, err := i.client.IssueAccountMail(ctx, &identityv1.IssueAccountMailRequest{MailId: mailID})
	if status.Code(err) == codes.FailedPrecondition {
		return Issued{}, ErrNotDeliverable
	}
	if err != nil {
		return Issued{}, fmt.Errorf("issue account mail: %w", err)
	}
	return Issued{
		Purpose:   res.GetPurpose(),
		UserID:    res.GetUserId(),
		To:        res.GetToAddress(),
		Token:     res.GetToken(),
		ExpiresAt: res.GetExpiresAt().AsTime(),
	}, nil
}
