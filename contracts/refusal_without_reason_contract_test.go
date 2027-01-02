package proto_test

import (
	"go/ast"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var stateOrLimitCodes = []string{"Aborted", "AlreadyExists", "FailedPrecondition", "ResourceExhausted"}

const (
	onlyOrder    = "only the order service calls this; it answers the buyer with its own reason"
	onlyServices = "only another service calls this, never a person"
)

var refusalsAllowedWithoutReason = map[string]string{
	"catalog/listing/internal/rpc store.ErrListingNotReservable":                                   onlyOrder,
	"catalog/listing/internal/rpc store.ErrReservationReleased":                                    onlyOrder,
	"catalog/listing/internal/rpc store.ErrReservationMismatch":                                    onlyOrder,
	"catalog/listing/internal/rpc store.ErrReturnKeyTaken":                                         onlyOrder,
	"catalog/listing/internal/rpc store.ErrReturnAboveReservation":                                 onlyOrder,
	"catalog/listing/internal/rpc store.ErrReservationNotCommitted":                                onlyOrder,
	"catalog/listing/internal/rpc reservation already released; reserve with a new reservation_id": onlyOrder,
	"growth/promotion/internal/rpc reservation cannot be bound":                                    onlyServices,
	"growth/promotion/internal/rpc checkout or order already holds other xu":                       onlyOrder,
	"identity/identity/internal/rpc blocked.Error()":                                               "the details carry the reason of each blocker",
	"growth/promotion/internal/upstream insufficient withdrawable balance":                         "an upstream error that the handler maps to its own rule before it leaves the service",
}

func refusalsWithoutReason(t *testing.T, root string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, pkg := range productionPackages(t, root) {
		dir := strings.TrimPrefix(pkg.dir, root+"/")
		for _, file := range pkg.files {
			for _, decl := range file.Decls {
				explained := false
				ast.Inspect(decl, func(n ast.Node) bool {
					if lit, ok := n.(*ast.CompositeLit); ok {
						f := fieldsOf(lit)
						explained = explained || f["Reason"] != nil && f["Domain"] != nil
					}
					return true
				})
				ast.Inspect(decl, func(n ast.Node) bool {
					switch node := n.(type) {
					case *ast.CompositeLit:
						f := fieldsOf(node)
						if f["Target"] != nil && f["Reason"] == nil && slices.Contains(stateOrLimitCodes, grpcCode(f["Code"])) {
							out[dir+" "+types.ExprString(f["Target"])] = true
						}
					case *ast.CallExpr:
						name := calledName(file, node)
						if explained || name != "status.Error" && name != "status.Errorf" && name != "status.New" ||
							!slices.Contains(stateOrLimitCodes, grpcCode(node.Args[0])) {
							return true
						}
						what, ok := pkg.text(node.Args[1])
						if !ok {
							what = types.ExprString(node.Args[1])
						}
						out[dir+" "+what] = true
					}
					return true
				})
			}
		}
	}
	return out
}

func TestEveryStateOrLimitRefusalHasAReason(t *testing.T) {
	found := refusalsWithoutReason(t, "../contexts")
	for _, where := range slices.Sorted(maps.Keys(found)) {
		if refusalsAllowedWithoutReason[where] == "" {
			t.Errorf("%s: a state or limit refusal without a reason", where)
		}
	}
	for where := range refusalsAllowedWithoutReason {
		if !found[where] {
			t.Errorf("%s is listed, but no such refusal exists", where)
		}
	}
}

const refusalShapes = `package rpc

func bareBesideExplained(err error) error {
	if err == errFirst {
		st, _ := status.New(codes.FailedPrecondition, "explained").WithDetails(&errdetails.ErrorInfo{Reason: "A", Domain: "d"})
		return st.Err()
	}
	if err == errSecond {
		st := status.New(codes.ResourceExhausted, "explained by a nested block")
		if with, derr := st.WithDetails(&errdetails.ErrorInfo{Reason: "B", Domain: "d"}); derr == nil {
			st = with
		}
		return st.Err()
	}
	if err == errThird {
		return status.New(codes.Aborted, "bare new beside explained").Err()
	}
	return status.Error(codes.FailedPrecondition, "bare error beside explained")
}

func variableCode() error {
	c := codes.FailedPrecondition
	return status.Error(c, "variable code")
}

func fallback() error {
	st, err := status.New(codes.Aborted, "explained").WithDetails(&errdetails.ErrorInfo{Reason: "C", Domain: "d"})
	if err != nil {
		return status.Errorf(codes.Aborted, "bare fallback")
	}
	return st.Err()
}

func helper(code codes.Code, message string) error {
	st := status.New(code, message)
	with, _ := st.WithDetails(&errdetails.ErrorInfo{Reason: "D", Domain: "d"})
	return with.Err()
}

func other() error {
	return status.Error(codes.InvalidArgument, "not a state refusal")
}

var table = []grpcx.Rule{
	{Target: errBare, Code: codes.AlreadyExists},
	{Target: errComputed, Code: computed},
	{Target: errReasoned, Code: codes.AlreadyExists, Reason: "E"},
	{Target: errMissing, Code: codes.NotFound},
}
`

func TestTheScanFindsEveryShapeOfABareRefusal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "shapes.go"), []byte(refusalShapes), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	for where := range refusalsWithoutReason(t, root) {
		got = append(got, strings.TrimPrefix(where, root+" "))
	}
	slices.Sort(got)
	want := []string{"bare error beside explained", "bare fallback", "bare new beside explained", "errBare", "errComputed", "variable code"}
	if !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}
