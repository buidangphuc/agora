package paymentv1_test

import "testing"

func TestPaymentMethodsMessages(t *testing.T) {
	fd, _ := monFile(t)
	monShape(t, fd, "ListPaymentMethodsRequest", map[string]string{})
	monShape(t, fd, "ListPaymentMethodsResponse", map[string]string{"methods": "1 repeated enum:" + monPkg + "PaymentMethod"})
}

func TestPaymentMethodRulesAreDocumented(t *testing.T) {
	fd, _ := monFile(t)
	monHas(t, "ListPaymentMethods", monComment(fd, monMethod(t, fd, "ListPaymentMethods")), "Cash on delivery", "first", "visitors")
	monHas(t, "CreatePayment", monComment(fd, monMethod(t, fd, "CreatePayment")), "PAYMENT_METHOD_DISABLED", "FAILED_PRECONDITION", "from the order")
	monHas(t, "CreatePaymentRequest.method", monFieldComment(t, fd, "CreatePaymentRequest", "method"), "Ignored")
}
