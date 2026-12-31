package warehouse_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func contractWords[E enumtext.Enum](values protoreflect.EnumValueDescriptors, unspecified string) []string {
	words := make([]string, 0, values.Len())
	for i := range values.Len() {
		word := enumtext.Of(E(values.Get(i).Number()))
		if word == "" {
			word = unspecified
		}
		words = append(words, word)
	}
	slices.Sort(words)
	return words
}

func sortedWords[S ~string](values ...S) []string {
	words := make([]string, 0, len(values))
	for _, v := range values {
		words = append(words, string(v))
	}
	slices.Sort(words)
	return words
}

func TestEveryEventTypeOfTheContractHasAConstant(t *testing.T) {
	got := sortedWords(
		warehouse.EventUnspecified, warehouse.EventView, warehouse.EventClick, warehouse.EventAddToCart,
		warehouse.EventImpression, warehouse.EventRemoveFromCart, warehouse.EventBeginCheckout,
		warehouse.EventApplyPromotion, warehouse.EventSearchFilter, warehouse.EventFavorite, warehouse.EventShare,
		warehouse.EventViewCart, warehouse.EventAddShippingInfo, warehouse.EventAddPaymentInfo, warehouse.EventPurchase,
		warehouse.EventSignUp, warehouse.EventLogin, warehouse.EventFollowSeller, warehouse.EventReferralRedeem,
		warehouse.EventDailyCheckIn, warehouse.EventAlertSubscribe, warehouse.EventAiInteraction,
		warehouse.EventExperimentExposure,
	)
	want := contractWords[analyticsv1.EventType](analyticsv1.EventType(0).Descriptor().Values(), "unspecified")
	if !slices.Equal(got, want) {
		t.Errorf("constants %v, contract %v", got, want)
	}
}

func TestEveryPrincipalTypeOfTheContractHasAConstant(t *testing.T) {
	got := sortedWords(warehouse.PrincipalUnspecified, warehouse.PrincipalAnonymous, warehouse.PrincipalUser, warehouse.PrincipalService)
	want := contractWords[commonv1.PrincipalType](commonv1.PrincipalType(0).Descriptor().Values(), "unspecified")
	if !slices.Equal(got, want) {
		t.Errorf("constants %v, contract %v", got, want)
	}
}
