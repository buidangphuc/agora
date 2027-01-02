package store

const (
	NewUserVerdictNone       = ""
	NewUserVerdictAttributed = "attributed"
	NewUserVerdictRejected   = "rejected"
)

var NewUserVerdicts = []string{NewUserVerdictNone, NewUserVerdictAttributed, NewUserVerdictRejected}
