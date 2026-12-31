package events_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const rewardReleasedType = "platform.referral.v1.ReferralRewardReleased"

func rewardReleased() *referralv1.ReferralRewardReleased {
	return &referralv1.ReferralRewardReleased{
		RewardId: "rwd-1", ReferrerId: "alice", RefereeId: "bob-id", AmountXu: 10000, ReleasedAt: timestamppb.Now(),
	}
}

func TestAReleasedRewardNotifiesTheInviterOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewReferralHandler(pool, nil)
	for range 2 {
		mustDeliver(t, h, envelopeOf(t, "evt-1", rewardReleasedType, rewardReleased()))
	}
	n := one(t, pool, "alice")
	if n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_PROMOTION || n.GetIsRead() ||
		n.GetLinkUrl() != "/account/referral" ||
		n.GetCode() != notificationv1.NotificationCode_NOTIFICATION_CODE_REFERRAL_REWARD_RELEASED_REFERRER ||
		!proto.Equal(n.GetParams(), &notificationv1.NotificationParams{Xu: proto.Int64(10000)}) {
		t.Errorf("notification = %v, want an unread one about 10000 xu with a link to /account/referral", n)
	}
	if strings.Contains(n.String(), "bob-id") {
		t.Errorf("notification %v names the invited account", n)
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("notifications = %d, want 1", got)
	}
}

func TestVerdictsOfReferralsAreIgnored(t *testing.T) {
	pool := newDB(t)
	h := events.NewReferralHandler(pool, nil)
	mustDeliver(t, h, envelopeOf(t, "evt-1", "platform.referral.v1.ReferralAttributed", &referralv1.ReferralAttributed{RefereeId: "bob", ReferrerId: "alice"}))
	mustDeliver(t, h, envelopeOf(t, "evt-2", "platform.referral.v1.ReferralRejected", &referralv1.ReferralRejected{RefereeId: "bob"}))
	if got := totalNotifications(t, pool); got != 0 {
		t.Errorf("notifications = %d, want 0", got)
	}
}

func TestAMalformedRewardEventIsPermanent(t *testing.T) {
	pool := newDB(t)
	h := events.NewReferralHandler(pool, nil)
	noInviter, noAmount := rewardReleased(), rewardReleased()
	noInviter.ReferrerId, noAmount.AmountXu = "", 0
	for name, raw := range map[string][]byte{
		"no envelope":         {0xff},
		"undecodable payload": envelope(t, "evt-1", rewardReleasedType, []byte{0xff}),
		"no event id":         envelopeOf(t, "", rewardReleasedType, rewardReleased()),
		"no inviter":          envelopeOf(t, "evt-2", rewardReleasedType, noInviter),
		"no amount":           envelopeOf(t, "evt-3", rewardReleasedType, noAmount),
	} {
		t.Run(name, func(t *testing.T) { requirePermanent(t, deliver(h, raw)) })
	}
	if got := totalNotifications(t, pool); got != 0 {
		t.Errorf("notifications = %d, want 0", got)
	}
}

func TestARewardRespectsThePreferences(t *testing.T) {
	pool := newDB(t)
	disable(t, pool, "alice", notificationv1.NotificationType_NOTIFICATION_TYPE_PROMOTION)
	mustDeliver(t, events.NewReferralHandler(pool, nil), envelopeOf(t, "evt-1", rewardReleasedType, rewardReleased()))
	if got := totalNotifications(t, pool); got != 0 {
		t.Errorf("notifications = %d, want 0", got)
	}
}
