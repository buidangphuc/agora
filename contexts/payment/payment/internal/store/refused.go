package store

// Refused is a refusal with the numbers or the date that explain it.
type Refused struct {
	Cause error
	Facts map[string]string
}

func (r *Refused) Error() string { return r.Cause.Error() }

func (r *Refused) Unwrap() error { return r.Cause }
