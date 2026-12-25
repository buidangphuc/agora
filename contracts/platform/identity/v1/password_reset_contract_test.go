package identityv1_test

import "testing"

// Scenario: Password reset contract: The answer to a request has no field
func TestPasswordReset_AnswerIsEmpty(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcShape(t, fd, "RequestPasswordResetRequest", map[string]string{"identifier": "2 string"})
	tcShape(t, fd, "RequestPasswordResetResponse", map[string]string{})
	res := tcMsg(t, fd, "RequestPasswordResetResponse")
	if !res.ReservedRanges().Has(1) || !res.ReservedRanges().Has(2) || !res.ReservedNames().Has("reset_token") || !res.ReservedNames().Has("expires_at") {
		t.Error("the numbers and names of the removed fields are not reserved")
	}
	tcShape(t, fd, "ResetPasswordRequest", map[string]string{"token": "1 string", "new_password": "2 string"})
	tcShape(t, fd, "ResetPasswordResponse", map[string]string{"success": "1 bool"})
}

// Scenario: Password reset contract: Caller rules and secrets are documented
func TestPasswordReset_CallerRulesAreDocumented(t *testing.T) {
	fd, _ := tcFile(t, idProto)
	tcCheck(t, "RequestPasswordReset", tcRPCComment(t, fd, "AuthService", "RequestPasswordReset"),
		"Public", "before any lookup", "256 bytes", "INVALID_ARGUMENT", "RESOURCE_EXHAUSTED", "confirmed address", "3 per hour", "never logged")
	tcCheck(t, "ResetPassword", tcRPCComment(t, fd, "AuthService", "ResetPassword"),
		"Public", "15 minutes", "Single use", "every session", "INVALID_ARGUMENT", "never logged")
}
