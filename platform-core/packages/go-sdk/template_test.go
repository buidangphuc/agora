package gosdk

import (
	"regexp"
	"testing"
)

func TestTemplateShutdownBudgetLeavesTimeForClosers(t *testing.T) {
	src := readFile(t, platformCore(t, "templates", "_service-go", "internal", "app", "app.go"))
	for name, pattern := range map[string]string{
		"closeGrace constant": `(?m)^\s*closeGrace\s*=\s*2 \* time\.Second\s*$`,
		"shutdown budget":     `ShutdownGrace:\s*s\.ShutdownGrace \+ 2\*closeGrace,`,
		"close grace option":  `CloseGrace:\s*closeGrace,`,
	} {
		if !regexp.MustCompile(pattern).MatchString(src) {
			t.Errorf("template app.go is missing the %s (%s)", name, pattern)
		}
	}
}
