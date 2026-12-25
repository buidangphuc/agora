package referral

import (
	"strconv"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

func decodePage(p *commonv1.PageRequest) (limit, offset int) {
	return pagination.Clamp(int(p.GetPageSize()), defaultPageSize, maxPageSize), decodeCursor(p.GetCursor())
}

func encodeCursor(offset int) string {
	return strconv.Itoa(offset)
}

func decodeCursor(cursor string) int {
	if cursor == "" {
		return 0
	}
	n, err := strconv.Atoi(cursor)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
