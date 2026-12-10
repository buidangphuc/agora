package sampling

import (
	"math/rand/v2"

	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type Audience int

const (
	AudienceSynthetic Audience = iota + 1
	AudienceReal
	AudienceBoth
)

type Candidate struct {
	TraceID   string
	Feature   string
	Scenario  string
	Synthetic bool
}

func Draw(pool []Candidate, size int, audience Audience, features []string, rng *rand.Rand) []Candidate {
	return nil
}

func CandidateFromTrace(tr langfuse.Trace) Candidate { return Candidate{} }
