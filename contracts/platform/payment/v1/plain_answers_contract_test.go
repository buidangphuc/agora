package paymentv1_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestPlainAnswersShape(t *testing.T) {
	fd, _ := monFile(t)
	e := fd.Enums().ByName("ProviderRefundError")
	if e == nil {
		t.Fatal("ProviderRefundError missing")
	}
	want := []string{
		"PROVIDER_REFUND_ERROR_UNSPECIFIED", "PROVIDER_REFUND_ERROR_NO_ANSWER",
		"PROVIDER_REFUND_ERROR_NO_PROVIDER", "PROVIDER_REFUND_ERROR_REFUSED",
	}
	if e.Values().Len() != len(want) {
		t.Errorf("ProviderRefundError has %d values, want %d", e.Values().Len(), len(want))
	}
	for number, name := range want {
		if v := e.Values().ByName(protoreflect.Name(name)); v == nil || int(v.Number()) != number {
			t.Errorf("%s is not value %d", name, number)
		}
	}
	for field, shape := range map[string][2]string{
		"ProviderRefund":             {"last_error", "14 enum:" + monPkg + "ProviderRefundError"},
		"ListProviderRefundsRequest": {"order_id", "4 string"},
	} {
		if got := monFields(monMsg(t, fd, field))[shape[0]]; got != shape[1] {
			t.Errorf("%s.%s = %q, want %q", field, shape[0], got, shape[1])
		}
	}
}

func TestTheOlderWordsAreGone(t *testing.T) {
	fd, _ := monFile(t)
	for message, gone := range map[string]struct {
		number protoreflect.FieldNumber
		name   protoreflect.Name
	}{
		"PaymentRefund": {6, "reason"}, "ProviderRefund": {9, "last_error_code"}, "ProcessMockPaymentResponse": {3, "message"},
	} {
		m := monMsg(t, fd, message)
		if m.Fields().ByNumber(gone.number) != nil || m.Fields().ByName(gone.name) != nil {
			t.Errorf("%s still has %d %s", message, gone.number, gone.name)
		}
		if !m.ReservedRanges().Has(gone.number) || !m.ReservedNames().Has(gone.name) {
			t.Errorf("%s does not reserve %d %s", message, gone.number, gone.name)
		}
	}
	accessor := regexp.MustCompile(`\bGetLastErrorCode\b`)
	jsonName := regexp.MustCompile(`\blastErrorCode\b`)
	skipped := []string{"node_modules", ".next", ".venv", "gen", "generated", "dist", "migrations", "testdata", "__pycache__"}
	for _, top := range []string{"apps", "contexts", "edge", "packages", "e2e", "tools/seed"} {
		err := filepath.WalkDir(filepath.Join("../../../..", top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if slices.Contains(skipped, d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			pattern := jsonName
			switch filepath.Ext(path) {
			case ".go":
				pattern = accessor
			case ".ts", ".tsx", ".py", ".feature":
			default:
				return nil
			}
			code, err := os.ReadFile(path)
			if pattern.Match(code) {
				t.Errorf("%s still names %s", path, pattern.Find(code))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
