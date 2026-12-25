package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

func TestShareLinkAccessPerForwardedPrincipal(t *testing.T) {
	url := migratedSchema(t)
	r := startApp(t, settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close(context.Background()) }()
	client := sharingv1.NewSharingServiceClient(r.conn)

	for _, c := range []struct {
		name    string
		md      []string
		creator string
	}{
		{"no metadata", nil, ""},
		{"anonymous id and type", []string{"x-principal-id", "anonymous", "x-principal-type", "anonymous"}, ""},
		{"anonymous id without a type", []string{"x-principal-id", "anonymous"}, ""},
		{"anonymous id with a user type", []string{"x-principal-id", "anonymous", "x-principal-type", "user"}, ""},
		{"anonymous type with an id", []string{"x-principal-id", "u-1", "x-principal-type", "anonymous"}, ""},
		{"anonymous with scopes", []string{"x-principal-id", "anonymous", "x-principal-type", "anonymous", "x-principal-scopes", "listing.read"}, ""},
		{"empty id", []string{"x-principal-id", "", "x-principal-type", "user"}, ""},
		{"legacy header only", []string{"x-user-id", "u-1"}, ""},
		{"user without scopes", []string{"x-principal-id", "u-1", "x-principal-type", "user"}, "u-1"},
		{"user with unrelated scopes", []string{"x-principal-id", "u-2", "x-principal-type", "user", "x-principal-scopes", "a, b"}, "u-2"},
		{"service principal", []string{"x-principal-id", "svc-1", "x-principal-type", "service"}, "svc-1"},
		{"user without a type", []string{"x-principal-id", "u-3"}, "u-3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			call := metadata.AppendToOutgoingContext(ctx, c.md...)
			created, err := client.CreateShareLink(call, &sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING, TargetId: "l-" + c.name}, grpc.WaitForReady(true))
			if err != nil {
				t.Fatalf("CreateShareLink: %v", err)
			}
			var creator string
			if err := db.QueryRow(ctx, `SELECT created_by FROM share_links WHERE short_code = $1`, created.GetShortCode()).Scan(&creator); err != nil {
				t.Fatal(err)
			}
			if creator != c.creator {
				t.Errorf("created_by = %q, want %q", creator, c.creator)
			}
			resolved, err := client.ResolveShareLink(call, &sharingv1.ResolveShareLinkRequest{ShortCode: created.GetShortCode()})
			if err != nil || resolved.GetTargetId() != "l-"+c.name || resolved.GetClickCount() != 1 {
				t.Errorf("ResolveShareLink = %+v, %v", resolved, err)
			}
		})
	}
}
