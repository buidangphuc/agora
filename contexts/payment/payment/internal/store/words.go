package store

import (
	"strings"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// The states of a received payment; the contract has no enum for them.
const (
	receiptReceived = "RECEIVED"
	receiptDone     = "DONE"
)

var openTransfers = []string{wordOf(ProviderRefundRequested), wordOf(ProviderRefundSent)}

func wordOf[E enumtext.Enum](v E) string { return strings.ToUpper(enumtext.Of(v)) }

func parseWord[E enumtext.Enum](text string) E {
	v, _ := enumtext.Parse[E](strings.ToLower(text))
	return v
}
