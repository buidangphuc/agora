package fake

import (
	"strconv"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func refused(cause error, key string, amount int64) error {
	return &store.Refused{Cause: cause, Facts: map[string]string{key: strconv.FormatInt(amount, 10)}}
}
