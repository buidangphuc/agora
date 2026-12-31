package store_test

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func storedWords[E enumtext.Enum](zero E) []string {
	values := zero.Descriptor().Values()
	var words []string
	for i := 1; i < values.Len(); i++ {
		words = append(words, strings.ToUpper(enumtext.Of(E(protoreflect.EnumNumber(values.Get(i).Number())))))
	}
	return words
}

func TestStoredStatusesAreTheUpperCaseOfTheContract(t *testing.T) {
	reports := []string{string(store.ReportStatusOpen), string(store.ReportStatusActioned), string(store.ReportStatusDismissed)}
	if got := storedWords(engagementv1.ReportStatus(0)); !slices.Equal(got, reports) {
		t.Errorf("report statuses = %v, stored %v", got, reports)
	}
	disputes := []string{
		string(store.DisputeStatusOpen), string(store.DisputeStatusInvestigating),
		string(store.DisputeStatusResolved), string(store.DisputeStatusRejected),
	}
	if got := storedWords(engagementv1.DisputeStatus(0)); !slices.Equal(got, disputes) {
		t.Errorf("dispute statuses = %v, stored %v", got, disputes)
	}
}
