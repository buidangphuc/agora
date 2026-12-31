package rpc

import (
	"strings"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func storedStatus[E enumtext.Enum](status E) string { return strings.ToUpper(enumtext.Of(status)) }

func wireStatus[E enumtext.Enum](stored string) E {
	if stored != strings.ToUpper(stored) {
		return 0
	}
	status, _ := enumtext.Parse[E](strings.ToLower(stored))
	return status
}
