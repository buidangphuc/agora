package sharelink

import (
	"context"
	"strconv"

	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

func (s *Service) ListMine(ctx context.Context, userID string, pageSize int, cursor string) ([]*ShareLink, string, error) {
	limit := pagination.Clamp(pageSize, defaultPageSize, maxPageSize)
	offset, err := strconv.Atoi(cursor)
	if err != nil || offset < 0 {
		offset = 0
	}
	links, err := s.repo.ListByCreator(ctx, userID, limit+1, offset)
	if err != nil {
		return nil, "", err
	}
	if len(links) > limit {
		return links[:limit], strconv.Itoa(offset + limit), nil
	}
	return links, "", nil
}

func (s *Service) DeleteMine(ctx context.Context, userID, shortCode string) error {
	if shortCode == "" {
		return ErrEmptyShortCode
	}
	return s.repo.Delete(ctx, userID, shortCode)
}
