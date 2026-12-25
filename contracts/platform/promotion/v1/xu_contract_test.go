package promotionv1_test

import (
	"maps"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestXuBelongToPromotionAndNotToEngagement(t *testing.T) {
	got := map[string]bool{}
	methods := promotionv1.File_platform_promotion_v1_xu_proto.Services().ByName("XuService").Methods()
	for i := range methods.Len() {
		got[string(methods.Get(i).Name())] = true
	}
	want := map[string]bool{"CheckIn": true, "GetMyXu": true, "ListMyXuEntries": true, "GetXuLiability": true, "GetXuBalance": true, "HoldXu": true, "BindXu": true, "ReleaseXu": true, "ReturnXu": true}
	if !maps.Equal(got, want) {
		t.Errorf("XuService has %v, want %v", got, want)
	}
	old := engagementv1.File_platform_engagement_v1_engagement_proto
	for _, name := range []string{"CheckIn", "GetLoyalty"} {
		if old.Services().ByName("EngagementService").Methods().ByName(protoreflect.Name(name)) != nil {
			t.Errorf("EngagementService still has %s", name)
		}
	}
	if _, err := protoregistry.GlobalFiles.FindDescriptorByName("platform.engagement.v1.GetLoyaltyResponse"); err == nil {
		t.Error("the loyalty messages of engagement still exist")
	}
}

func TestOnlyTheServiceCallsNameAUser(t *testing.T) {
	messages := promotionv1.File_platform_promotion_v1_xu_proto.Messages()
	for i := range messages.Len() {
		if m := messages.Get(i); m.Fields().ByName("user_id") != nil && m.Name() != "HoldXuRequest" && m.Name() != "GetXuBalanceRequest" {
			t.Errorf("%s has a user_id: the user is the principal", m.Name())
		}
	}
}
