package edge_test

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestPrivacyForwarderInvalidTokenRefused(t *testing.T) {
	f := newPrivacyFixture(t)
	valid := f.userBearer(t)
	dot := strings.LastIndex(valid, ".")
	signature := []byte(valid[dot+1:])
	if signature[0] == 'A' {
		signature[0] = 'B'
	} else {
		signature[0] = 'A'
	}
	record := func(bearer string) error {
		_, err := f.client.RecordConsent(t.Context(), privacyReq(&identityv1.RecordConsentRequest{Records: []*identityv1.ConsentRecord{{
			Purpose: identityv1.ConsentPurpose_CONSENT_PURPOSE_ANALYTICS, Granted: true,
		}}}, bearer))
		return err
	}
	if err := record(valid[:dot+1] + string(signature)); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("RecordConsent with a broken signature = %v, want unauthenticated", err)
	}
	if n := f.spy.recordCalls.Load(); n != 0 {
		t.Errorf("identity calls = %d, want 0", n)
	}
	if err := record(valid); err != nil {
		t.Errorf("RecordConsent with the untouched token: %v", err)
	}
}
