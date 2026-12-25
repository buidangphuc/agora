package app_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

func TestCallsWithTheTokenOfAnErasedUserAreNotFoundAndStoreNothing(t *testing.T) {
	url := migratedSchema(t)
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url})
	s.Erasure.TombstoneSecret = "app-test-secret"
	r := startApp(t, s)
	waitServing(t, r)
	m := hmac.New(sha256.New, []byte("app-test-secret"))
	m.Write([]byte("gone"))
	for query, arg := range map[string]string{
		`INSERT INTO referral_erased_users (user_hmac, erased_at) VALUES ($1, now())`: hex.EncodeToString(m.Sum(nil)),
		`INSERT INTO referral_codes (user_id, code) VALUES ('owner', $1)`:             "REFOWNER",
	} {
		if _, err := pool.Exec(context.Background(), query, arg); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	referrals, sharing := referralv1.NewReferralServiceClient(r.conn), sharingv1.NewSharingServiceClient(r.conn)
	calls := map[string]func(context.Context) error{
		"CreateReferralCode": func(ctx context.Context) error {
			_, err := referrals.CreateReferralCode(ctx, &referralv1.CreateReferralCodeRequest{})
			return err
		},
		"GetMyReferral": func(ctx context.Context) error {
			_, err := referrals.GetMyReferral(ctx, &referralv1.GetMyReferralRequest{})
			return err
		},
		"RedeemReferral": func(ctx context.Context) error {
			_, err := referrals.RedeemReferral(ctx, &referralv1.RedeemReferralRequest{Code: "REFOWNER"})
			return err
		},
		"CreateShareLink": func(ctx context.Context) error {
			_, err := sharing.CreateShareLink(ctx, &sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING, TargetId: "l1"})
			return err
		},
	}
	for name, call := range calls {
		if st := status.Convert(call(principal(ctx, "gone"))); st.Code() != codes.NotFound || st.Message() != "user not found" {
			t.Errorf("%s of the erased user = %v %q, want NotFound %q", name, st.Code(), st.Message(), "user not found")
		}
	}
	for _, name := range []string{"CreateReferralCode", "CreateShareLink"} {
		if err := calls[name](principal(ctx, "here")); err != nil {
			t.Errorf("%s of another user: %v", name, err)
		}
	}
	if hasRow(t, pool, `SELECT (SELECT count(*) FROM referral_codes WHERE user_id = 'gone') + (SELECT count(*) FROM referrals WHERE referee_id = 'gone')
		+ (SELECT count(*) FROM share_links WHERE created_by = 'gone')`) {
		t.Error("a call stored data for the erased user")
	}
}
