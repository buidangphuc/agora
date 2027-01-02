package refusal

import (
	"errors"
	"strconv"
)

type detailed struct {
	err      error
	metadata map[string]string
}

func (d detailed) Error() string { return d.err.Error() }

func (d detailed) Unwrap() error { return d.err }

func With(err error, metadata map[string]string) error {
	return detailed{err: err, metadata: metadata}
}

func Number(n int64) string { return strconv.FormatInt(n, 10) }

func Metadata(err error) map[string]string {
	var d detailed
	if errors.As(err, &d) {
		return d.metadata
	}
	return nil
}
