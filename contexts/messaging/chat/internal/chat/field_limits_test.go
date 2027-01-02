package chat_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/chat"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "chat", map[string]testkit.FieldLimit{
		"message": {Max: chat.MaxContentRunes, Unit: "characters"},
	})
}
