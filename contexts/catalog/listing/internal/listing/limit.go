package listing

import (
	"errors"
	"strconv"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

type DetailError struct {
	Err  error
	Meta map[string]string
}

func (e *DetailError) Error() string { return e.Err.Error() }

func (e *DetailError) Unwrap() error { return e.Err }

func limitError(err error, key string, value int64) error {
	return &DetailError{Err: err, Meta: map[string]string{key: strconv.FormatInt(value, 10)}}
}

func capError(err error, limit int64) error {
	if errors.Is(err, store.ErrListingCapReached) {
		return limitError(err, "limit", limit)
	}
	return err
}
