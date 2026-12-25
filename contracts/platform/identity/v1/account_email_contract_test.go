package identityv1_test

import (
	"regexp"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

const aePurpose = "enum:platform.identity.v1.AccountMailPurpose"

// Scenario: Account email contract: Fields and calls have fixed names and numbers
func TestAccountEmail_FieldsAndCallsAreFixed(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	auth := fd.Services().ByName("AuthService")
	for _, rpc := range []string{"SetMyEmail", "ResendEmailVerification", "ConfirmEmail"} {
		m := auth.Methods().ByName(protoreflect.Name(rpc))
		if m == nil {
			t.Fatalf("AuthService.%s missing", rpc)
		}
		if string(m.Input().Name()) != rpc+"Request" || string(m.Output().Name()) != rpc+"Response" {
			t.Errorf("AuthService.%s = (%s) returns (%s)", rpc, m.Input().Name(), m.Output().Name())
		}
	}
	tcRPCs(t, fd, "AccountMailService", map[string][2]string{
		"IssueAccountMail": {"IssueAccountMailRequest", "IssueAccountMailResponse"},
	})
	tcShape(t, fd, "GetMyAccountResponse", map[string]string{
		"user_id": "1 string", "created_at": "2 " + idTS,
		"email": "3 string", "email_verified": "4 bool", "pending_email": "5 string",
		"phone": "6 string", "display_name": "7 string",
	})
	tcShape(t, fd, "SetMyEmailRequest", map[string]string{"email": "1 string", "current_password": "2 string"})
	tcShape(t, fd, "SetMyEmailResponse", map[string]string{"pending_email": "1 string"})
	tcShape(t, fd, "ResendEmailVerificationRequest", map[string]string{})
	tcShape(t, fd, "ResendEmailVerificationResponse", map[string]string{})
	tcShape(t, fd, "ConfirmEmailRequest", map[string]string{"token": "1 string"})
	tcShape(t, fd, "ConfirmEmailResponse", map[string]string{})
	tcShape(t, fd, "IssueAccountMailRequest", map[string]string{"mail_id": "1 string"})
	tcShape(t, fd, "IssueAccountMailResponse", map[string]string{
		"purpose": "1 " + aePurpose, "user_id": "2 string", "to_address": "3 string", "token": "4 string", "expires_at": "5 " + idTS,
	})
	tcEnum(t, fd, "AccountMailPurpose", map[string]int{
		"ACCOUNT_MAIL_PURPOSE_UNSPECIFIED": 0, "ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL": 1, "ACCOUNT_MAIL_PURPOSE_RESET_PASSWORD": 2,
	})
}

// Scenario: Account email contract: The mail event has no address and no token
func TestAccountEmail_EventHasNoAddressOrToken(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcShape(t, fd, "AccountMailRequested", map[string]string{"mail_id": "1 string", "purpose": "2 " + aePurpose})
	secret := regexp.MustCompile(`mail_?addr|address|^email|token|link|url|secret|user`)
	fields := tcMsg(t, fd, "AccountMailRequested").Fields()
	for i := range fields.Len() {
		if name := string(fields.Get(i).Name()); secret.MatchString(name) {
			t.Errorf("AccountMailRequested.%s could carry an address or a token", name)
		}
	}
}

// Scenario: Account email contract: Caller rules and secrets are documented
func TestAccountEmail_CallerRulesAreDocumented(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcCheck(t, "SetMyEmail", tcRPCComment(t, fd, "AuthService", "SetMyEmail"),
		"requires a USER principal", "current password", "PERMISSION_DENIED", "INVALID_ARGUMENT", "RESOURCE_EXHAUSTED", "60 s", "3 per hour", "stays in force")
	tcCheck(t, "ResendEmailVerification", tcRPCComment(t, fd, "AuthService", "ResendEmailVerification"),
		"requires a USER principal", "FAILED_PRECONDITION", "RESOURCE_EXHAUSTED")
	tcCheck(t, "ConfirmEmail", tcRPCComment(t, fd, "AuthService", "ConfirmEmail"),
		"Public", "24 hours", "Single use", "INVALID_ARGUMENT", "never logged")
	tcCheck(t, "IssueAccountMail", tcRPCComment(t, fd, "AccountMailService", "IssueAccountMail"),
		"service-notification", "identity.mail", "PERMISSION_DENIED", "FAILED_PRECONDITION", "not exposed at the gateway", "never logged")
	if err := tcKeys("internal call", "never logged"); err == nil {
		t.Error("a missing note is not caught")
	}
}
