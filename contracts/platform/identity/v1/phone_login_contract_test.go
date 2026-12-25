package identityv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestPhoneLogin_NoMessageCarriesAUsername(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	for i := range fd.Messages().Len() {
		md := fd.Messages().Get(i)
		if md.Fields().ByName("username") != nil {
			t.Errorf("%s still has a username", md.Name())
		}
	}
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"RegisterRequest": 1, "LoginRequest": 1, "RequestPasswordResetRequest": 1, "PeekHandoffCodeResponse": 1,
		"CreateLabelerRequest": 1, "AdminUser": 2, "AuthResult": 3,
	} {
		md := tcMsg(t, fd, string(name))
		if !md.ReservedNames().Has("username") || !md.ReservedRanges().Has(number) {
			t.Errorf("%s: username = %d is not reserved", name, number)
		}
	}
}

func TestPhoneLogin_FieldsAndCallAreFixed(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcShape(t, fd, "LoginRequest", map[string]string{"password": "2 string", "identifier": "3 string"})
	tcShape(t, fd, "UpdateMyProfileRequest", map[string]string{"display_name": "1 string"})
	tcShape(t, fd, "UpdateMyProfileResponse", map[string]string{"display_name": "1 string"})
	m := fd.Services().ByName("AuthService").Methods().ByName("UpdateMyProfile")
	if m == nil || m.Input().Name() != "UpdateMyProfileRequest" || m.Output().Name() != "UpdateMyProfileResponse" {
		t.Fatalf("AuthService.UpdateMyProfile = %v", m)
	}
}

func TestPhoneLogin_RulesAreDocumented(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcCheck(t, "Login", tcRPCComment(t, fd, "AuthService", "Login"),
		"phone number or a confirmed email address", "RESOURCE_EXHAUSTED", "LOGIN_BACKOFF", "does not tell whether the account exists")
	tcCheck(t, "Register", tcRPCComment(t, fd, "AuthService", "Register"),
		"PHONE_INVALID", "PHONE_TAKEN", "72 bytes")
	tcCheck(t, "UpdateMyProfile", tcRPCComment(t, fd, "AuthService", "UpdateMyProfile"),
		"requires a USER principal", "1 to 40 characters", "DISPLAY_NAME_INVALID", "empty")
	tcCheck(t, "ConfirmEmail", tcRPCComment(t, fd, "AuthService", "ConfirmEmail"), "ALREADY_EXISTS", "EMAIL_TAKEN")
	tcCheck(t, "PublicProfile", tcComment(fd, tcMsg(t, fd, "PublicProfile")), "empty", "never a phone number")
}
