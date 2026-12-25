package rpc

import (
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func principal(id string, t auth.PrincipalType) auth.Principal {
	return auth.Principal{ID: id, Type: t}
}

// Scenario: A draft filter by a stranger keeps its visibility error.
// Table over every scenario in specs/search-query-correctness ("Only a listing's
// owner...") and specs/saved-searches ("Every saved-search operation...").
func TestEffectiveFilters(t *testing.T) {
	user := auth.TypeUser
	anon := auth.TypeAnonymous
	svc := auth.TypeService

	cases := []struct {
		name    string
		p       auth.Principal
		filters map[string]string
		want    codes.Code // codes.OK = accepted
	}{
		{"no filters", principal("a", user), nil, codes.OK},
		{"no status, anonymous", principal("anonymous", anon), map[string]string{"category_id": "c"}, codes.OK},
		{"no principal and no status", auth.Principal{}, map[string]string{"currency": "VND"}, codes.OK},
		{"published explicit, anonymous", principal("anonymous", anon), map[string]string{"status": "published"}, codes.OK},
		{"owner sees own drafts", principal("A", user), map[string]string{"seller_id": "A", "status": "draft"}, codes.OK},
		{"owner view is explicit: seller_id alone is fine (index defaults published)", principal("A", user), map[string]string{"seller_id": "A"}, codes.OK},
		{"another user cannot view someone else's drafts", principal("B", user), map[string]string{"seller_id": "A", "status": "draft"}, codes.PermissionDenied},
		{"draft without seller_id", principal("A", user), map[string]string{"status": "draft"}, codes.PermissionDenied},
		{"draft with empty seller_id", principal("A", user), map[string]string{"status": "draft", "seller_id": ""}, codes.PermissionDenied},
		{"draft by service principal", principal("svc", svc), map[string]string{"seller_id": "svc", "status": "draft"}, codes.PermissionDenied},
		{"draft by anonymous", principal("anonymous", anon), map[string]string{"status": "draft"}, codes.Unauthenticated},
		{"draft by anonymous with matching seller_id", principal("anonymous", anon), map[string]string{"status": "draft", "seller_id": "anonymous"}, codes.Unauthenticated},
		{"draft by user with reserved anonymous id", principal("anonymous", user), map[string]string{"seller_id": "anonymous", "status": "draft"}, codes.Unauthenticated},
		{"draft with no principal", auth.Principal{}, map[string]string{"status": "draft"}, codes.Unauthenticated},
		{"status deleted", principal("A", user), map[string]string{"status": "deleted"}, codes.InvalidArgument},
		{"status rejected", principal("A", user), map[string]string{"status": "rejected"}, codes.InvalidArgument},
		{"status any", principal("A", user), map[string]string{"status": "any"}, codes.InvalidArgument},
		{"status empty", principal("A", user), map[string]string{"status": ""}, codes.InvalidArgument},
		{"in_stock true", principal("anonymous", anon), map[string]string{"in_stock": "true"}, codes.OK},
		{"in_stock maybe", principal("A", user), map[string]string{"in_stock": "maybe"}, codes.InvalidArgument},
		{"in_stock false", principal("A", user), map[string]string{"in_stock": "false"}, codes.InvalidArgument},
		{"in_stock empty", principal("A", user), map[string]string{"in_stock": ""}, codes.InvalidArgument},
		{"tag filter", principal("anonymous", anon), map[string]string{"tag.connectivity": "bluetooth-5-3"}, codes.OK},
		{"sku filters, comma list", principal("anonymous", anon), map[string]string{"sku.color": "xanh-navy,den", "sku.capacity": "512gb"}, codes.OK},
		{"tag group with uppercase", principal("A", user), map[string]string{"tag.Color": "den"}, codes.InvalidArgument},
		{"tag group is a path", principal("A", user), map[string]string{"sku.skus.attrs": "x"}, codes.InvalidArgument},
		{"empty tag group", principal("A", user), map[string]string{"tag.": "x"}, codes.InvalidArgument},
		{"sku value with space", principal("A", user), map[string]string{"sku.color": "xanh navy"}, codes.InvalidArgument},
		{"sku size and shoe size", principal("anonymous", anon), map[string]string{"sku.size": "l,39"}, codes.OK},
		{"sku colour that is not listed", principal("A", user), map[string]string{"sku.color": "do,mau-la"}, codes.InvalidArgument},
		{"sku size that is not listed", principal("A", user), map[string]string{"sku.size": "size-l"}, codes.InvalidArgument},
		{"tag value empty", principal("A", user), map[string]string{"tag.color": ""}, codes.InvalidArgument},
		{"tag value colon injection", principal("A", user), map[string]string{"tag.color": "den:other"}, codes.InvalidArgument},
		{"status deleted beats auth checks (anonymous)", principal("anonymous", anon), map[string]string{"status": "deleted"}, codes.InvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := map[string]string{}
			for k, v := range tc.filters {
				in[k] = v
			}
			out, err := effectiveFilters(tc.p, in)
			if status.Code(err) != tc.want {
				t.Fatalf("code = %v (%v), want %v", status.Code(err), err, tc.want)
			}
			if !reflect.DeepEqual(in, mapOrEmpty(tc.filters)) {
				t.Fatalf("input map was mutated: %v -> %v", tc.filters, in)
			}
			if tc.want == codes.OK {
				if !reflect.DeepEqual(out, mapOrEmpty(tc.filters)) {
					t.Fatalf("accepted filters changed: %v -> %v", tc.filters, out)
				}
				out["__mut"] = "x"
				if _, leaked := in["__mut"]; leaked {
					t.Fatal("result aliases the request map")
				}
			} else if out != nil {
				t.Fatalf("a rejected call must return no filters, got %v", out)
			}
		})
	}
}

func mapOrEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
