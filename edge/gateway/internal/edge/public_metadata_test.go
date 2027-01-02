package edge

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
)

var grpcCodesOfRefusals = map[string]codes.Code{
	"InvalidArgument":    codes.InvalidArgument,
	"AlreadyExists":      codes.AlreadyExists,
	"FailedPrecondition": codes.FailedPrecondition,
	"ResourceExhausted":  codes.ResourceExhausted,
}

type refusalRow struct {
	Domain   string   `json:"domain"`
	Reason   string   `json:"reason"`
	Code     string   `json:"code"`
	Metadata []string `json:"metadata"`
}

func refusalTable(t *testing.T) []refusalRow {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/testdata/refusal-reasons.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []refusalRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestThePublicMetadataIsWhatTheTableNames(t *testing.T) {
	table := map[string][]string{}
	for _, row := range refusalTable(t) {
		if len(row.Metadata) > 0 {
			table[row.Domain+"/"+row.Reason] = slices.Sorted(slices.Values(row.Metadata))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if got := slices.Sorted(slices.Values(publicMetadataKeys[key])); !slices.Equal(got, table[key]) {
			t.Errorf("%s: the gateway lets %q through, the table names %q", key, got, table[key])
		}
	}
	for key := range publicMetadataKeys {
		if table[key] == nil {
			t.Errorf("%s: the gateway lets metadata through that the table does not name", key)
		}
	}
}

func TestTheMetadataOfEveryRowReachesTheClient(t *testing.T) {
	for _, row := range refusalTable(t) {
		if len(row.Metadata) == 0 {
			continue
		}
		sent := map[string]string{"user_id": "u-1"}
		want := map[string]string{}
		for _, k := range row.Metadata {
			sent[k], want[k] = "2", "2"
		}
		got := forwardedInfo(t, grpcCodesOfRefusals[row.Code], &errdetails.ErrorInfo{Domain: row.Domain, Reason: row.Reason, Metadata: sent})
		if !maps.Equal(got.GetMetadata(), want) {
			t.Errorf("%s/%s (%s): metadata = %v, want %v", row.Domain, row.Reason, row.Code, got.GetMetadata(), want)
		}
	}
}
