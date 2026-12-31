package code_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func TestStoredAudiencesAreTheWordsOfTheContract(t *testing.T) {
	values := evalv1.Audience(0).Descriptor().Values()
	var words []code.Audience
	for i := 1; i < values.Len(); i++ {
		words = append(words, code.Audience(enumtext.Of(evalv1.Audience(protoreflect.EnumNumber(values.Get(i).Number())))))
	}
	if want := []code.Audience{code.AudienceSynthetic, code.AudienceReal, code.AudienceBoth}; !slices.Equal(words, want) {
		t.Errorf("contract = %v, stored = %v", words, want)
	}
}
