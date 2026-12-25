package sharelink_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
)

func TestDifferentLinksHaveDifferentKeys(t *testing.T) {
	type link struct {
		creator, kind, target string
		utm                   map[string]string
	}
	key := func(l link) string { return sharelink.DedupeKey(l.creator, l.kind, l.target, l.utm) }
	different := []link{
		{"u1", "listing", "l1", nil},
		{"", "listing", "l1", nil},
		{"u1", "shop", "l1", nil},
		{"u1", "listing", "l2", nil},
		{"u1l", "isting", "l1", nil},
		{"u1", "listing", "l1", map[string]string{"utm_source": "zalo"}},
		{"u1", "listing", "l1", map[string]string{"utm_sourcez": "alo"}},
		{"u1", "listing", "l1", map[string]string{"utm_source": "", "zalo": ""}},
		{"u1", "listing", "l1", map[string]string{"a": "1", "b": "2"}},
		{"u1", "listing", "l1", map[string]string{"a": "1b2"}},
		{"u1", "listing", "l1", map[string]string{"a": "2", "b": "1"}},
		{"u1", "listing", "l1:", nil},
	}
	seen := map[string]link{}
	for _, l := range different {
		k := key(l)
		if other, dup := seen[k]; dup {
			t.Errorf("%v and %v have one key", other, l)
		}
		if len(k) != 64 {
			t.Errorf("key of %v is %q, want 64 hex characters", l, k)
		}
		seen[k] = l
	}
	for range 20 {
		a := link{"u1", "listing", "l1", map[string]string{"a": "1", "b": "2", "c": "3", "d": "4"}}
		b := link{"u1", "listing", "l1", map[string]string{"d": "4", "c": "3", "b": "2", "a": "1"}}
		if key(a) != key(b) {
			t.Fatal("the order of the utm pairs changes the key")
		}
	}
	if key(link{"u1", "listing", "l1", nil}) != key(link{"u1", "listing", "l1", map[string]string{}}) {
		t.Error("no utm and an empty utm have different keys")
	}
}
