package upstream

import (
	"context"
	"fmt"
	"maps"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/edge/gateway/internal/unitstest"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

// Task 1.6: Dial takes []Addr (name, address) and builds every service client.
func TestDialBuildsEveryClientFromAddrs(t *testing.T) {
	names := unitstest.Upstreams(t, unitstest.Map(t))
	if unused := unusedUpstreams(t, names); len(unused) != 0 {
		t.Errorf("no client dials the upstreams %v of units.yaml", unused)
	}
}

func TestAnUpstreamWithoutAClientIsNamed(t *testing.T) {
	names := append(unitstest.Upstreams(t, unitstest.Map(t)), "madeup")
	if got := unusedUpstreams(t, names); !slices.Equal(got, []string{"madeup"}) {
		t.Errorf("unused = %v, want [madeup]", got)
	}
}

func unusedUpstreams(t *testing.T, names []string) []string {
	t.Helper()
	addrs := make([]Addr, 0, len(names))
	unused := map[string]string{}
	for i, name := range names {
		address := fmt.Sprintf("127.0.0.1:%d", i+1)
		addrs = append(addrs, Addr{Name: name, Address: address})
		unused[address] = name
	}
	c, err := Dial(time.Second, addrs)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	targets := map[uintptr]string{}
	for _, conn := range c.conns {
		targets[reflect.ValueOf(conn).Pointer()] = conn.Target()
	}
	fields := reflect.ValueOf(*c)
	for i := range fields.NumField() {
		field := fields.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		if fields.Field(i).IsNil() {
			t.Errorf("client %s not built", field.Name)
			continue
		}
		cc := fields.Field(i).Elem().Elem().FieldByName("cc")
		target := targets[cc.Elem().Pointer()]
		if strings.HasSuffix(target, ".unconfigured") {
			t.Errorf("client %s dials %s, which units.yaml does not name", field.Name, target)
		}
		delete(unused, target)
	}
	return slices.Sorted(maps.Values(unused))
}

type shareLinkServer struct {
	sharingv1.UnimplementedSharingServiceServer
}

func (shareLinkServer) ResolveShareLink(context.Context, *sharingv1.ResolveShareLinkRequest) (*sharingv1.ResolveShareLinkResponse, error) {
	return &sharingv1.ResolveShareLinkResponse{TargetId: "l1"}, nil
}

func TestShareLinkCallsUseTheReferralAddress(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	sharingv1.RegisterSharingServiceServer(srv, shareLinkServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	c, err := Dial(time.Second, []Addr{{Name: "referral", Address: lis.Addr().String()}})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := c.Sharing.ResolveShareLink(ctx, &sharingv1.ResolveShareLinkRequest{ShortCode: "abc"})
	if err != nil || got.GetTargetId() != "l1" {
		t.Fatalf("ResolveShareLink over the referral address = %+v, %v", got, err)
	}
}
