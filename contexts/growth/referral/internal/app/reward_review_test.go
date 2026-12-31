package app_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

type recordingAudit struct {
	auditv1.UnimplementedAuditServiceServer
	reqs chan *auditv1.WriteAuditEventRequest
}

func (a *recordingAudit) WriteAuditEvent(_ context.Context, req *auditv1.WriteAuditEventRequest) (*auditv1.WriteAuditEventResponse, error) {
	a.reqs <- req
	return &auditv1.WriteAuditEventResponse{}, nil
}

func startRecordingAudit(t *testing.T) (string, *recordingAudit) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	audit := &recordingAudit{reqs: make(chan *auditv1.WriteAuditEventRequest, 10)}
	srv := grpc.NewServer()
	auditv1.RegisterAuditServiceServer(srv, audit)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String(), audit
}

func storeHeldReward(t *testing.T, url string) string {
	t.Helper()
	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := store.NewPostgresReferralRepo(pool)
	at := time.Now().Add(-time.Hour)
	code, err := repo.CreateCode(ctx, "alice", "REFALICE")
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.ApplyUserRegistered(ctx, store.UserRegisteredInput{EventID: "ur-bob", UserID: "bob", ReferralCode: code, RegisteredAt: at, At: at, LifetimeCap: 50}); err != nil {
		t.Fatal(err)
	}
	if err := repo.ApplyOrderCompleted(ctx, store.OrderCompletedInput{
		EventID: "oc-o1", OrderID: "o1", BuyerID: "bob", SellerID: "alice", OrderTotal: 500000,
		CompletedAt: at, ReleaseAt: at, At: at, RewardXU: 10000, LifetimeCap: 50,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.ApplyReturnsClosed(ctx, store.ReturnsClosedInput{EventID: "rc-o1", OrderID: "o1", ClosedAt: at, At: at}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReleaseDue(ctx, store.ReleaseInput{At: time.Now(), DailyCap: 5, LifetimeCap: 50, Hold: store.HoldLimits{SameShopOrders: 3, SignupBurst: 5}}); err != nil {
		t.Fatal(err)
	}
	reward, err := repo.GetRewardByOrder(ctx, "o1")
	if err != nil || reward.Status != store.RewardHeld {
		t.Fatalf("reward = %+v, %v; want it held", reward, err)
	}
	return reward.ID
}

func TestAppAuditsTheVoidOfAHeldReward(t *testing.T) {
	url := testkit.MigratedDB(t).App
	rewardID := storeHeldReward(t, url)
	s := settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url})
	addr, audit := startRecordingAudit(t)
	s.Audit.Addr = addr
	r := startApp(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	admin := metadata.AppendToOutgoingContext(principal(ctx, "admin-1"), "x-principal-scopes", "referral.view,referral.decide")
	res, err := referralv1.NewReferralServiceClient(r.conn).ResolveHeldReward(admin, &referralv1.ResolveHeldRewardRequest{
		RewardId: rewardID, Resolution: referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_VOID, Note: "own shop",
	})
	if err != nil || res.GetReward().GetStatus() != referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_VOID {
		t.Fatalf("void the reward: %v, %v", res, err)
	}
	if n := len(audit.reqs); n != 1 {
		t.Fatalf("audit received %d events, want 1", n)
	}
	if ev := <-audit.reqs; ev.GetAction() != "referral.reward_resolve" || ev.GetActorId() != "admin-1" ||
		ev.GetTargetId() != rewardID || ev.GetMetadata()["resolution"] != "void" {
		t.Fatalf("audit received %v, want the void of %s by admin-1", ev, rewardID)
	}
}
