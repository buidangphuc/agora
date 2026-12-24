package query

import (
	"fmt"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

func vietnamTime(column string) string {
	return fmt.Sprintf("(%s + INTERVAL %d HOUR)", column, vntime.Offset/time.Hour)
}
