package token

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type fakeClock struct{ ns atomic.Int64 }

func newFakeClock() *fakeClock {
	c := &fakeClock{}
	c.ns.Store(time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC).UnixNano())
	return c
}
func (c *fakeClock) Now() time.Time          { return time.Unix(0, c.ns.Load()).UTC() }
func (c *fakeClock) Advance(d time.Duration) { c.ns.Add(int64(d)) }

type stubJWKS struct {
	srv    *httptest.Server
	hits   atomic.Int64
	delay  atomic.Int64
	status atomic.Int64
	mu     sync.Mutex
	keys   map[string]*rsa.PublicKey
}

func newStubJWKS(t *testing.T) *stubJWKS {
	t.Helper()
	s := &stubJWKS{keys: map[string]*rsa.PublicKey{}}
	s.status.Store(http.StatusOK)
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.hits.Add(1)
		if d := s.delay.Load(); d > 0 {
			time.Sleep(time.Duration(d))
		}
		if st := int(s.status.Load()); st != http.StatusOK {
			w.WriteHeader(st)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		var keys []map[string]string
		for kid, pub := range s.keys {
			keys = append(keys, map[string]string{
				"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid,
				"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stubJWKS) publish(kid string, pub *rsa.PublicKey) {
	s.mu.Lock()
	s.keys[kid] = pub
	s.mu.Unlock()
}

func genTestKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func signTestToken(t *testing.T, key *rsa.PrivateKey, kid string) string {
	t.Helper()
	claims := &Claims{
		Type:   "user",
		Scopes: []string{"listing.read"},
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-1",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func primedVerifier(t *testing.T, stub *stubJWKS, clock *fakeClock, key *rsa.PrivateKey) *Verifier {
	t.Helper()
	stub.publish("kid-1", &key.PublicKey)
	v := NewVerifier(stub.srv.URL, time.Minute)
	v.keys.now = clock.Now
	if err := v.Prime(t.Context()); err != nil {
		t.Fatal(err)
	}
	return v
}

func waitFlightDone(t *testing.T, v *Verifier) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v.keys.mu.RLock()
		idle := v.keys.flight == nil
		v.keys.mu.RUnlock()
		if idle {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("refresh still in flight")
}

func TestExpiredCacheRefreshIsSingleFlight(t *testing.T) {
	stub := newStubJWKS(t)
	clock := newFakeClock()
	key := genTestKey(t)
	v := primedVerifier(t, stub, clock, key)
	tok := signTestToken(t, key, "kid-1")
	stub.hits.Store(0)
	stub.delay.Store(int64(100 * time.Millisecond))
	clock.Advance(2 * time.Minute)

	var wg sync.WaitGroup
	start := time.Now()
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := v.Verify(tok); err != nil {
				t.Errorf("verify: %v", err)
			}
		}()
	}
	wg.Wait()
	if d := time.Since(start); d > 80*time.Millisecond {
		t.Fatalf("verification waited %v for the fetch", d)
	}
	waitFlightDone(t, v)
	if n := stub.hits.Load(); n != 1 {
		t.Fatalf("JWKS server received %d requests, want 1", n)
	}
}

func TestStaleKeyServedWhileRefreshIsSlow(t *testing.T) {
	stub := newStubJWKS(t)
	clock := newFakeClock()
	key := genTestKey(t)
	v := primedVerifier(t, stub, clock, key)
	tok := signTestToken(t, key, "kid-1")
	stub.delay.Store(int64(5 * time.Second))
	clock.Advance(2 * time.Minute)
	start := time.Now()
	if _, err := v.Verify(tok); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("Verify took %v, want under 200ms", d)
	}
}

func TestFailedRefreshBacksOff(t *testing.T) {
	stub := newStubJWKS(t)
	clock := newFakeClock()
	key := genTestKey(t)
	v := primedVerifier(t, stub, clock, key)
	tok := signTestToken(t, key, "kid-1")
	stub.hits.Store(0)
	stub.status.Store(http.StatusServiceUnavailable)
	clock.Advance(2 * time.Minute)

	if _, err := v.Verify(tok); err != nil {
		t.Fatal(err)
	}
	waitFlightDone(t, v)
	for range 99 {
		clock.Advance(50 * time.Millisecond)
		if _, err := v.Verify(tok); err != nil {
			t.Fatal(err)
		}
	}
	waitFlightDone(t, v)
	if n := stub.hits.Load(); n != 1 {
		t.Fatalf("JWKS server received %d requests within 10s, want at most 1", n)
	}
	clock.Advance(10 * time.Second)
	if _, err := v.Verify(tok); err != nil {
		t.Fatal(err)
	}
	waitFlightDone(t, v)
	if n := stub.hits.Load(); n != 2 {
		t.Fatalf("JWKS server received %d requests after the backoff, want 2", n)
	}
}

func TestUnknownKidDuringOutageIsRefusedWithOneAttempt(t *testing.T) {
	stub := newStubJWKS(t)
	clock := newFakeClock()
	key := genTestKey(t)
	v := primedVerifier(t, stub, clock, key)
	other := genTestKey(t)
	unknown := signTestToken(t, other, "kid-unknown")
	known := signTestToken(t, key, "kid-1")
	stub.hits.Store(0)
	stub.status.Store(http.StatusServiceUnavailable)
	clock.Advance(2 * time.Minute)

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := v.Verify(unknown); err == nil {
				t.Error("unknown kid verified")
			}
		}()
	}
	wg.Wait()
	if _, err := v.Verify(known); err != nil {
		t.Fatalf("cached kid during outage: %v", err)
	}
	if _, err := v.Verify(unknown); err == nil {
		t.Fatal("unknown kid verified")
	}
	waitFlightDone(t, v)
	if n := stub.hits.Load(); n != 1 {
		t.Fatalf("JWKS server received %d requests, want 1", n)
	}
}
