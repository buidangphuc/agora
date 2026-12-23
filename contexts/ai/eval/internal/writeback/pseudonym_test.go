package writeback_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/writeback"
)

var hex16 = regexp.MustCompile(`^[0-9a-f]{16}$`)

func TestPseudonymStable_EJ10(t *testing.T) {
	a := writeback.Pseudonym("key-1", "user-42")
	b := writeback.Pseudonym("key-1", "user-42")
	if a != b {
		t.Fatalf("unstable: %q vs %q", a, b)
	}
	if !hex16.MatchString(a) {
		t.Fatalf("pseudonym %q is not 16 hex chars", a)
	}
	if a == "user-42" {
		t.Fatal("pseudonym equals the user id")
	}
}

func TestPseudonymIsHMACSHA256Prefix_EJ10(t *testing.T) {
	m := hmac.New(sha256.New, []byte("key-1"))
	m.Write([]byte("user-42"))
	want := hex.EncodeToString(m.Sum(nil))[:16]
	if got := writeback.Pseudonym("key-1", "user-42"); got != want {
		t.Fatalf("pseudonym = %q, want %q", got, want)
	}
}

func TestPseudonymDependsOnKeyAndLabeler_EJ10(t *testing.T) {
	base := writeback.Pseudonym("key-1", "user-42")
	if base == writeback.Pseudonym("key-2", "user-42") {
		t.Fatal("different keys gave the same pseudonym")
	}
	if base == writeback.Pseudonym("key-1", "user-43") {
		t.Fatal("different labellers gave the same pseudonym")
	}
}
