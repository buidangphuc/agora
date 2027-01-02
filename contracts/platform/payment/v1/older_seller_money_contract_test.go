package paymentv1_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTheOlderWaysOfTheSellersMoneyAreGone(t *testing.T) {
	file := paymentv1.File_platform_payment_v1_payment_proto
	if file.Services().ByName("PaymentService").Methods().ByName("GetOrderSettlement") != nil {
		t.Error("PaymentService still has GetOrderSettlement")
	}
	for _, message := range []protoreflect.Name{"GetOrderSettlementRequest", "GetOrderSettlementResponse"} {
		if file.Messages().ByName(message) != nil {
			t.Errorf("%s is still in the contract", message)
		}
	}
	for message, gone := range map[protoreflect.Name]struct {
		number protoreflect.FieldNumber
		name   protoreflect.Name
	}{
		"PayoutRequest": {9, "resolution_reason"}, "ResolvePayoutRequest": {3, "reason"}, "PayoutQueueRow": {3, "can_complete"},
	} {
		m := file.Messages().ByName(message)
		if m.Fields().ByNumber(gone.number) != nil || m.Fields().ByName(gone.name) != nil {
			t.Errorf("%s still has %d %s", message, gone.number, gone.name)
		}
		if !m.ReservedRanges().Has(gone.number) || !m.ReservedNames().Has(gone.name) {
			t.Errorf("%s does not reserve %d %s", message, gone.number, gone.name)
		}
	}
	inGo := regexp.MustCompile(`\b(GetOrderSettlement\w*|GetCanComplete|GetResolutionReason|PAYOUT_NOT_PENDING)\b`)
	elsewhere := regexp.MustCompile(`\b([gG]etOrderSettlement\w*|canComplete|resolutionReason|PAYOUT_NOT_PENDING)\b`)
	skipped := []string{"node_modules", ".next", ".venv", "gen", "generated", "dist", "migrations", "testdata", "__pycache__"}
	var hits []string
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
			pattern := elsewhere
			switch filepath.Ext(path) {
			case ".go":
				pattern = inGo
			case ".ts", ".tsx", ".py", ".feature":
			default:
				return nil
			}
			if strings.Contains(path, "_pb.") {
				return nil
			}
			code, err := os.ReadFile(path)
			for _, name := range pattern.FindAllString(string(code), -1) {
				hits = append(hits, path+" "+name)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(hits) > 0 {
		t.Errorf("code still names what is gone:\n%s", strings.Join(slices.Compact(hits), "\n"))
	}
}
