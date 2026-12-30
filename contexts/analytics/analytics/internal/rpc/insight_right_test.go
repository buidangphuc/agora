package rpc_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestPlatformReportsNeedInsightView(t *testing.T) {
	forSellers := []string{"GetSellerFunnel", "GetRevenueBreakdown", "GetDemandForecast"}
	others := slices.DeleteFunc(staffperm.All(), func(p string) bool { return p == staffperm.InsightView })
	callers := []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"visitor", context.Background(), codes.Unauthenticated},
		{"buyer", asPrincipal("u-1", "user", "listing.read"), codes.PermissionDenied},
		{"old scope", asPrincipal("u-2", "user", "admin"), codes.PermissionDenied},
		{"every other permission", asPrincipal("u-3", "user", strings.Join(others, ",")), codes.PermissionDenied},
		{"service with the name", asPrincipal("svc-1", "service", staffperm.InsightView), codes.PermissionDenied},
		{"insight member", asPrincipal("u-4", "user", staffperm.InsightView), codes.OK},
	}
	service := reflect.TypeFor[analyticsv1.AnalyticsQueryServiceServer]()
	checked := 0
	for i := range service.NumMethod() {
		method := service.Method(i)
		if !method.IsExported() || slices.Contains(forSellers, method.Name) {
			continue
		}
		checked++
		for _, c := range callers {
			repo := &capRepo{}
			call := reflect.ValueOf(mustHandler(repo)).MethodByName(method.Name)
			out := call.Call([]reflect.Value{reflect.ValueOf(c.ctx), reflect.New(method.Type.In(1).Elem())})
			err, _ := out[1].Interface().(error)
			got := status.Code(err)
			refused := got == codes.Unauthenticated || got == codes.PermissionDenied
			if c.want == codes.OK && refused {
				t.Errorf("%s by %s = %v, want an answer", method.Name, c.name, got)
			}
			if c.want != codes.OK && (got != c.want || repo.calls != 0) {
				t.Errorf("%s by %s = %v with %d repository calls, want %v with none", method.Name, c.name, got, repo.calls, c.want)
			}
		}
	}
	if checked < 9 {
		t.Fatalf("checked %d procedures, want the reports and the platform sales", checked)
	}

	for _, c := range callers {
		repo := &spyRepo{}
		_, err := mustHandler(repo).GetSellerFunnel(c.ctx, &analyticsv1.GetSellerFunnelRequest{SellerId: "s9"})
		if status.Code(err) != c.want {
			t.Errorf("GetSellerFunnel of another by %s = %v, want %v", c.name, status.Code(err), c.want)
		}
	}
}
