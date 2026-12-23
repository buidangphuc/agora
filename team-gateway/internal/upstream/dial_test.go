package upstream

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"

	sharingv1 "github.com/buidangphuc/team-gateway/generated/platform/sharing/v1"
)

// Task 1.6: Dial takes []Addr (name, address) and builds every service client.
func TestDialBuildsEveryClientFromAddrs(t *testing.T) {
	names := []string{"search", "listing", "identity", "engagement", "order", "payment", "chat", "ai", "recommendation", "promotion", "notification", "analytics", "referral", "verification", "audit"}
	addrs := make([]Addr, 0, len(names))
	for _, n := range names {
		addrs = append(addrs, Addr{Name: n, Address: "127.0.0.1:1"})
	}
	c, err := Dial(time.Second, addrs)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	for name, ok := range map[string]bool{
		"Search": c.Search != nil, "Listing": c.Listing != nil, "Identity": c.Identity != nil,
		"Engagement": c.Engagement != nil, "Order": c.Order != nil, "Payment": c.Payment != nil,
		"Chat": c.Chat != nil, "AI": c.AI != nil, "Recommendation": c.Recommendation != nil,
		"Voucher": c.Voucher != nil, "Notification": c.Notification != nil,
		"AnalyticsQuery": c.AnalyticsQuery != nil, "Referral": c.Referral != nil,
		"Verification": c.Verification != nil, "Sharing": c.Sharing != nil, "Audit": c.Audit != nil,
	} {
		if !ok {
			t.Errorf("client %s not built", name)
		}
	}
}

type shareLinkServer struct {
	sharingv1.UnimplementedSharingServiceServer
}

func (shareLinkServer) ResolveShareLink(context.Context, *sharingv1.ResolveShareLinkRequest) (*sharingv1.ResolveShareLinkResponse, error) {
	return &sharingv1.ResolveShareLinkResponse{TargetId: "l1"}, nil
}

func TestShareLinkCallsUseTheReferralAddress(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	sharingv1.RegisterSharingServiceServer(srv, shareLinkServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	c, err := Dial(time.Second, []Addr{{Name: "referral", Address: lis.Addr().String()}})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := c.Sharing.ResolveShareLink(ctx, &sharingv1.ResolveShareLinkRequest{ShortCode: "abc"})
	if err != nil || got.GetTargetId() != "l1" {
		t.Fatalf("ResolveShareLink over the referral address = %+v, %v", got, err)
	}
}
