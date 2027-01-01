package identityv1_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	icProtoRoot = "../../.."
	icAuditPath = "../../audit/v1/audit.proto"
)

func icCreateLabelerComment(t *testing.T) string {
	t.Helper()
	fd, _ := tcFile(t, idProto)
	return tcRPCComment(t, fd, "AccountAdminService", "CreateLabeler")
}

func icConsentComment(t *testing.T) string {
	t.Helper()
	fd, _ := tcFile(t, idProto)
	return tcRPCComment(t, fd, "ConsentLookupService", "GetUserConsent")
}

// Scenario: CreateLabeler shape
func TestCreateLabelerShape(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	sd := fd.Services().ByName("AccountAdminService")
	if sd == nil {
		t.Fatal("AccountAdminService missing")
	}
	m := sd.Methods().ByName("CreateLabeler")
	if m == nil {
		t.Fatal("AccountAdminService.CreateLabeler missing")
	}
	if m.Input().Name() != "CreateLabelerRequest" || m.Output().Name() != "CreateLabelerResponse" {
		t.Errorf("CreateLabeler = (%s) returns (%s), want (CreateLabelerRequest) returns (CreateLabelerResponse)", m.Input().Name(), m.Output().Name())
	}
	if m.IsStreamingClient() || m.IsStreamingServer() {
		t.Errorf("CreateLabeler must be unary")
	}
	tcShape(t, fd, "CreateLabelerRequest", map[string]string{"identifier": "2 string"})
	tcShape(t, fd, "CreateLabelerResponse", map[string]string{"user_id": "1 string", "one_time_password": "2 string"})
}

// Scenario: CreateLabeler documentation
func TestCreateLabelerDocumented(t *testing.T) {
	tcCheck(t, "CreateLabeler", icCreateLabelerComment(t),
		"admin only",
		"one-time password",
		"22 base64url characters",
		"first login",
		"audit-first",
		"UNAVAILABLE",
		"ALREADY_EXISTS",
		"INVALID_ARGUMENT",
		"a phone number or an email address",
		"labeler.create",
	)
}

// Scenario: CreateLabeler documents admin-only scope
func TestCreateLabelerScopeDocumented(t *testing.T) {
	tcCheck(t, "CreateLabeler", icCreateLabelerComment(t), "staff permission staff.manage", "PERMISSION_DENIED")
}

// Scenario: CreateLabelerRequest has no password field
func TestCreateLabelerRequestHasNoPassword(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	md := tcMsg(t, fd, "CreateLabelerRequest")
	for i := 0; i < md.Fields().Len(); i++ {
		n := strings.ToLower(string(md.Fields().Get(i).Name()))
		if strings.Contains(n, "pass") || strings.Contains(n, "secret") || strings.Contains(n, "credential") {
			t.Errorf("CreateLabelerRequest carries secret-like field %q", md.Fields().Get(i).Name())
		}
	}
	if md.Fields().Len() != 1 {
		t.Errorf("CreateLabelerRequest has %d fields, want exactly 1 (identifier)", md.Fields().Len())
	}
}

// Scenario: AuthResult carries must_change_password
func TestAuthResultMustChangePassword(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	md := tcMsg(t, fd, "AuthResult")
	f := tcFld(t, md, "must_change_password")
	if f.Kind() != protoreflect.BoolKind {
		t.Errorf("must_change_password kind = %v, want bool", f.Kind())
	}
	if f.Cardinality() == protoreflect.Repeated {
		t.Errorf("must_change_password must be singular")
	}
	if f.Number() <= 5 {
		t.Errorf("must_change_password number = %d, want a new number above the existing 1..5", f.Number())
	}
	existing := map[string]protoreflect.FieldNumber{"token": 1, "principal": 2, "refresh_token": 4, "refresh_expires_at": 5}
	for name, num := range existing {
		g := md.Fields().ByName(protoreflect.Name(name))
		if g == nil || g.Number() != num {
			t.Errorf("existing field %s renumbered or removed", name)
		}
	}
	tcCheck(t, "AuthResult.must_change_password", tcFieldComment(t, fd, "AuthResult", "must_change_password"),
		"empty scope list",
		"ChangePassword",
		"own user_id",
		"Refresh",
		"re-reads",
		"password policy",
		"differ from the one-time password",
	)
}

// Scenario: GetUserConsent shape
func TestConsentLookupShape(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcRPCs(t, fd, "ConsentLookupService", map[string][2]string{
		"GetUserConsent": {"GetUserConsentRequest", "GetUserConsentResponse"},
	})
	tcShape(t, fd, "GetUserConsentRequest", map[string]string{
		"user_id": "1 string",
		"purpose": "2 enum:platform.identity.v1.ConsentPurpose",
	})
	tcShape(t, fd, "GetUserConsentResponse", map[string]string{"granted": "1 bool"})
}

// Scenario: Unspecified purpose is documented as invalid
func TestConsentLookupUnspecifiedDocumented(t *testing.T) {
	tcCheck(t, "GetUserConsent", icConsentComment(t),
		"CONSENT_PURPOSE_UNSPECIFIED",
		"INVALID_ARGUMENT",
		"latest record wins",
		"highest record id",
	)
}

// Scenario: Consent scope documented
func TestConsentLookupScopeDocumented(t *testing.T) {
	c := icConsentComment(t)
	tcCheck(t, "GetUserConsent", c, "consent.read", "service-eval")
	if strings.Contains(c, "identity.read") {
		t.Errorf("GetUserConsent comment must not name identity.read; got:\n%s", c)
	}
}

// Scenario: Audit catalogue gains labeler.create
func TestAuditCatalogueHasLabelerCreate(t *testing.T) {
	b, err := os.ReadFile(icAuditPath)
	if err != nil {
		t.Fatalf("harness: read audit.proto: %v", err)
	}
	s := string(b)
	if !strings.Contains(s, "Action catalogue (48)") {
		t.Errorf("audit.proto lacks heading 'Action catalogue (48)'")
	}
	if strings.Contains(s, "Action catalogue (28)") {
		t.Errorf("audit.proto still has heading 'Action catalogue (28)'")
	}
	if !strings.Contains(s, "labeler.create") {
		t.Errorf("audit.proto catalogue lacks labeler.create")
	}
}

// Scenario: Identity and audit protos pass the gates
func TestIdentityAdditionsAreAdditive(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	if fd.Services().ByName("AccountAdminService").Methods().ByName("CreateLabeler") == nil {
		t.Errorf("CreateLabeler missing")
	}
	if fd.Services().ByName("ConsentLookupService") == nil {
		t.Errorf("ConsentLookupService missing")
	}
	if fd.Messages().ByName("AuthResult").Fields().ByName("must_change_password") == nil {
		t.Errorf("AuthResult.must_change_password missing")
	}
	if out, code := gcbRun(t, icProtoRoot, "buf", "lint"); code != 0 {
		t.Errorf("buf lint exit %d:\n%s", code, out)
	}
	base := gcbBaseline(t)
	if out, code := gcbRun(t, icProtoRoot, "buf", "breaking", "--against", base); code != 0 {
		t.Errorf("buf breaking exit %d:\n%s", code, out)
	}
}

func icCopyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			if rel == "gen" || rel == "node_modules" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if rel != "buf.yaml" && !strings.HasSuffix(rel, ".proto") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatalf("harness: copy tree: %v", err)
	}
	return dst
}

// Scenario: A breaking identity edit is rejected
func TestIdentityBreakingEditRejected(t *testing.T) {
	src, err := filepath.Abs(icProtoRoot)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, file, from, to string
	}{
		{"identity renumber", "platform/identity/v1/identity.proto", "  string refresh_token = 4;", "  string refresh_token = 40;"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cp := icCopyTree(t, src)
			f := filepath.Join(cp, c.file)
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), c.from) {
				t.Fatalf("fixture anchor %q not found", c.from)
			}
			if err := os.WriteFile(f, []byte(strings.Replace(string(b), c.from, c.to, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			out, code := gcbRun(t, cp, "buf", "breaking", "--against", src)
			if code == 0 {
				t.Fatalf("buf breaking accepted a renumbered identity field:\n%s", out)
			}
			if !strings.Contains(out, "refresh_token") {
				t.Errorf("buf breaking failed but does not name the field:\n%s", out)
			}
		})
	}
	orig, err := os.ReadFile(filepath.Join(src, "platform/identity/v1/identity.proto"))
	if err != nil || !strings.Contains(string(orig), "string refresh_token = 4;") {
		t.Errorf("working tree identity.proto was modified")
	}
}
