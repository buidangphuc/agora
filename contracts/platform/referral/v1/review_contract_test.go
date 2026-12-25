package referralv1_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func enumNames(d protoreflect.EnumDescriptor) (out []string) {
	for i := range d.Values().Len() {
		out = append(out, string(d.Values().Get(i).Name()))
	}
	return out
}

func TestTheReviewContract(t *testing.T) {
	for _, tc := range []struct {
		enum protoreflect.EnumDescriptor
		want []string
	}{
		{referralv1.ReferralRewardStatus(0).Descriptor(), []string{"UNSPECIFIED", "PENDING", "RELEASED", "VOID", "HELD"}},
		{referralv1.ReferralHoldSignal(0).Descriptor(), []string{"UNSPECIFIED", "SELF_SHOP", "SAME_SHOP", "SIGNUP_BURST", "SMALL_ORDER"}},
		{referralv1.ReferralRewardResolution(0).Descriptor(), []string{"UNSPECIFIED", "RELEASE", "VOID"}},
	} {
		names := enumNames(tc.enum)
		prefix := strings.TrimSuffix(names[0], "UNSPECIFIED")
		for i := range names {
			names[i] = strings.TrimPrefix(names[i], prefix)
		}
		if !slices.Equal(names, tc.want) {
			t.Errorf("%s = %v, want %v", tc.enum.Name(), names, tc.want)
		}
	}
	released := (&referralv1.ReferralRewardReleased{}).ProtoReflect().Descriptor().Fields()
	var fields []string
	for i := range released.Len() {
		fields = append(fields, string(released.Get(i).Name()))
	}
	if want := []string{"reward_id", "referrer_id", "referee_id", "amount_xu", "released_at"}; !slices.Equal(fields, want) {
		t.Errorf("ReferralRewardReleased = %v, want %v", fields, want)
	}
	if (&referralv1.ReferralReward{}).ProtoReflect().Descriptor().Fields().ByName("signals") != nil {
		t.Error("ReferralReward shows the signals to the inviter")
	}
	audit, err := os.ReadFile("../../audit/v1/audit.proto")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Action catalogue (35)", "referral.reward_resolve", "referral_reward"} {
		if !strings.Contains(string(audit), want) {
			t.Errorf("audit.proto does not mention %q", want)
		}
	}
}
