package identityv1_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestAddressMessagesCarryCodes(t *testing.T) {
	const province = "enum:platform.identity.v1.Province"
	fd, _ := tcFile(t, idProto)
	for name, want := range map[string]map[string]string{
		"Address": {
			"id": "1 string", "user_id": "2 string", "recipient_name": "3 string", "phone": "4 string", "street": "5 string",
			"is_default": "9 bool", "province": "10 " + province, "ward_code": "11 string", "province_name": "12 string", "ward_name": "13 string",
		},
		"CreateAddressRequest": {
			"recipient_name": "1 string", "phone": "2 string", "street": "3 string",
			"is_default": "7 bool", "province": "8 " + province, "ward_code": "9 string",
		},
		"UpdateAddressRequest": {
			"id": "1 string", "recipient_name": "2 string", "phone": "3 string", "street": "4 string",
			"is_default": "8 bool", "province": "9 " + province, "ward_code": "10 string",
		},
	} {
		tcShape(t, fd, name, want)
		m := tcMsg(t, fd, name)
		if m.Fields().Len() != len(want) {
			t.Errorf("%s has %d fields, want %d", name, m.Fields().Len(), len(want))
		}
		for _, gone := range []protoreflect.Name{"ward", "district", "city"} {
			if !m.ReservedNames().Has(gone) {
				t.Errorf("%s does not reserve the name %s", name, gone)
			}
		}
		if m.ReservedRanges().Len() != 1 || m.ReservedRanges().Get(0)[1]-m.ReservedRanges().Get(0)[0] != 3 {
			t.Errorf("%s reserves %v, want the three numbers of the removed fields", name, m.ReservedRanges())
		}
	}
	comments := fd.SourceLocations()
	for _, field := range []protoreflect.Name{"province_name", "ward_name"} {
		doc := comments.ByDescriptor(tcMsg(t, fd, "Address").Fields().ByName(field)).LeadingComments
		if !strings.Contains(doc, "Read-only") {
			t.Errorf("Address.%s is not documented as read-only: %q", field, doc)
		}
	}
}
