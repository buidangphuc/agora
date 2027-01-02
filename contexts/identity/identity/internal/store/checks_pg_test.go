package store_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var quotedWord = regexp.MustCompile(`'([^']*)'`)

func enumWords(values protoreflect.EnumDescriptor, word func(protoreflect.EnumNumber) string) []string {
	var out []string
	for i := range values.Values().Len() {
		if n := values.Values().Get(i).Number(); n != 0 {
			out = append(out, word(n))
		}
	}
	return out
}

func TestCodeChecksListTheGoCodes(t *testing.T) {
	_, owner := latestPools(t)
	named := func(e protoreflect.EnumDescriptor, prefix string) []string {
		return enumWords(e, func(n protoreflect.EnumNumber) string {
			return strings.TrimPrefix(string(e.Values().ByNumber(n).Name()), prefix)
		})
	}
	reasons := enumWords(identityv1.UserStatusReason(0).Descriptor(), func(n protoreflect.EnumNumber) string {
		return enumtext.Of(identityv1.UserStatusReason(n))
	})
	apps := named(identityv1.HandoffApp(0).Descriptor(), "")
	var grantable []string
	for _, p := range staffperm.All() {
		if staffperm.Grantable(p) {
			grantable = append(grantable, p)
		}
	}
	for constraint, want := range map[string][]string{
		"users_roles_check":                        authz.Roles(),
		"users_status_reason_check":                append(reasons, "suspension_expired"),
		"account_mails_purpose_check":              {store.MailPurposeVerifyEmail, store.MailPurposeResetPassword},
		"consents_purpose_check":                   named(identityv1.ConsentPurpose(0).Descriptor(), "CONSENT_PURPOSE_"),
		"consents_source_check":                    enumWords(identityv1.ConsentSource(0).Descriptor(), func(n protoreflect.EnumNumber) string { return enumtext.Of(identityv1.ConsentSource(n)) }),
		"handoff_codes_target_app_check":           apps,
		"staff_group_permissions_permission_check": grantable,
	} {
		var def string
		if err := owner.QueryRow(context.Background(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1 AND connamespace = current_schema()::regnamespace`, constraint).Scan(&def); err != nil {
			t.Errorf("%s: %v", constraint, err)
			continue
		}
		var got []string
		for _, m := range quotedWord.FindAllStringSubmatch(def, -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", constraint, got, want)
		}
	}
}

func TestACodeOutsideAListIsRefused(t *testing.T) {
	_, owner := latestPools(t)
	execAll(t, owner, `INSERT INTO users (id, phone, password_hash, roles) VALUES ('u', 'u', 'h', '{buyer}')`)
	for name, q := range map[string]string{
		"role":    `UPDATE users SET roles = '{ghost}'`,
		"reason":  `UPDATE users SET status_reason = 'free text'`,
		"consent": `INSERT INTO consents (user_id, purpose, granted, version, source) VALUES ('u', 'GHOST', true, '1', 'banner')`,
		"mail":    `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ('m', 'u', 'GHOST', now(), now())`,
		"handoff": `INSERT INTO handoff_codes (code_hash, user_id, source_sid, target_app, expires_at) VALUES ('\x01', 'u', 's', 'GHOST', now())`,
	} {
		if _, err := owner.Exec(context.Background(), q); err == nil || !strings.Contains(err.Error(), "_check") {
			t.Errorf("%s: err = %v, want a check violation", name, err)
		}
	}
}

func TestTheChecksMigrationCleansOldRows(t *testing.T) {
	_, owner := latestPools(t)
	execAll(t, owner, migrationSQL(t, "0003_checks.down.sql"))
	long := strings.Repeat("a", 300)
	execAll(t, owner, `INSERT INTO users (id, phone, password_hash, roles, status_reason, display_name) VALUES
		('u', 'u', 'h', '{buyer,ghost}', 'free text', $1)`, long)
	execAll(t, owner, `INSERT INTO user_addresses (id, user_id, recipient_name, phone, street, province_code, ward_code, is_default, created_at) VALUES
		('a-ok', 'u', E'An\tBinh ' || $1, '091 234-5678', $1, 1, '00004', false, now() - interval '2 days'),
		('a-country', 'u', 'An', '84912345678', 's', 1, '00004', false, now() - interval '1 day'),
		('a-landline', 'u', 'An', '02412345678', 's', 1, '00004', true, now() - interval '3 days'),
		('a-blank', 'u', '  ', '0912345678', 's', 1, '00004', false, now())`, long)
	execAll(t, owner, `INSERT INTO consents (user_id, purpose, granted, version, source) VALUES ('u', 'GHOST', true, '1', 'banner'), ('u', 'ANALYTICS', true, '1', 'ghost'), ('u', 'ANALYTICS', true, '1', 'banner')`)
	execAll(t, owner, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ('m', 'u', 'GHOST', now(), now())`)
	execAll(t, owner, `INSERT INTO handoff_codes (code_hash, user_id, source_sid, target_app, expires_at) VALUES ('\x01', 'u', 's', 'GHOST', now())`)
	execAll(t, owner, `INSERT INTO staff_groups (id, name, description, created_by, created_at) VALUES ('g', $1, $2, 'u', now())`, long, long+long)
	execAll(t, owner, `INSERT INTO staff_group_permissions (group_id, permission) VALUES ('g', 'ghost.view'), ('g', 'voucher.view')`)

	execAll(t, owner, migrationSQL(t, "0003_checks.up.sql"))

	var got string
	if err := owner.QueryRow(context.Background(), `SELECT concat_ws('|',
		(SELECT concat_ws(',', array_to_string(roles, '+'), status_reason, char_length(display_name)) FROM users WHERE id = 'u'),
		(SELECT string_agg(concat_ws(',', id, phone, char_length(recipient_name), char_length(street), is_default), ';' ORDER BY id) FROM user_addresses),
		(SELECT count(*) FROM consents), (SELECT count(*) FROM account_mails), (SELECT count(*) FROM handoff_codes),
		(SELECT concat_ws(',', char_length(name), char_length(description)) FROM staff_groups),
		(SELECT string_agg(permission, ',') FROM staff_group_permissions))`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	want := "buyer,other,100|a-country,+84912345678,2,1,t;a-ok,+84912345678,80,200,f|1|0|0|60,300|voucher.view"
	if got != want {
		t.Errorf("after the migration:\n got %s\nwant %s", got, want)
	}
	for name, q := range map[string]string{
		"landline":  `UPDATE user_addresses SET phone = '+842412345678'`,
		"long name": `UPDATE user_addresses SET recipient_name = repeat('a', 81)`,
		"newline":   `UPDATE user_addresses SET street = E'a\nb'`,
		"empty":     `UPDATE user_addresses SET street = ''`,
	} {
		if _, err := owner.Exec(context.Background(), q); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
