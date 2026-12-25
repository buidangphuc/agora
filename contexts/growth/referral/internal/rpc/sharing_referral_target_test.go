package rpc_test

import (
	"maps"
	"testing"

	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

func TestSharingHandlerReferralTargetRoundTrip_OverGRPC(t *testing.T) {
	client := dialSharing(t, newSharingHandler(t, newFakeShareLinks()))
	utm := map[string]string{"utm_source": "referral", "utm_medium": "invite"}

	created, err := client.CreateShareLink(t.Context(), &sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_REFERRAL, TargetId: "ABC123", Utm: utm})
	if err != nil {
		t.Fatal(err)
	}
	if created.GetShortCode() == "" {
		t.Fatal("no short code for a referral target")
	}

	got, err := client.ResolveShareLink(t.Context(), &sharingv1.ResolveShareLinkRequest{ShortCode: created.GetShortCode()})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetTargetKind() != sharingv1.ShareTargetType_SHARE_TARGET_TYPE_REFERRAL || got.GetTargetId() != "ABC123" || !maps.Equal(got.GetUtm(), utm) {
		t.Fatalf("resolved = %v, want referral/ABC123 with %v", got, utm)
	}
}
