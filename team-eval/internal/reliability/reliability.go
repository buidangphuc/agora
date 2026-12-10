package reliability

type Thresholds struct {
	MinGoldAccuracy    float64
	MinSelfConsistency float64
	MinKappa           float64
	MinControlSamples  int
}

func DefaultThresholds() Thresholds { return Thresholds{} }

type Metrics struct {
	GoldAnswers   int
	GoldCorrect   int
	RepeatPairs   int
	RepeatEqual   int
	SharedDoubles int
	Kappa         *float64
}

func (m Metrics) GoldAccuracy() (float64, bool)    { return 0, false }
func (m Metrics) SelfConsistency() (float64, bool) { return 0, false }
func (m Metrics) ControlSamples() int              { return 0 }

func Weight(m Metrics, th Thresholds) float64 { return 0 }

func CohenKappa(a, b []string) (float64, bool) { return 0, false }

type WeightedVerdict struct {
	Verdict string
	Weight  float64
}

func Consensus(ls []WeightedVerdict) (string, bool) { return "", false }
