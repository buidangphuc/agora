package listingv1_test

import (
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
)

func TestVariantOptionFields(t *testing.T) {
	fd, _ := tcFile(t, listingProto)
	tcShape(t, fd, "VariantOption", map[string]string{
		"group":       "1 enum:platform.listing.v1.VariantOptionGroup",
		"value":       "2 string",
		"custom_text": "3 string",
	})
	msg := tcMsg(t, fd, "VariantOption")
	for _, field := range []string{"value", "custom_text"} {
		if of := tcFld(t, msg, field).ContainingOneof(); of == nil || of.Name() != "choice" {
			t.Errorf("%s must be in the oneof choice", field)
		}
	}
	options := tcFld(t, tcMsg(t, fd, "Variant"), "options")
	if options.Number() != 8 || !options.IsList() || options.Message().Name() != "VariantOption" {
		t.Errorf("Variant.options = %v, want 8 repeated VariantOption", options)
	}
	tcCheck(t, "Variant.name", tcFieldComment(t, fd, "Variant", "name"), "options", "ignored on writes")
}

func TestVariantOptionsWireCompatible(t *testing.T) {
	fd, files := tcFile(t, listingProto)
	old := tcOld(t, files, fd, func(p *descriptorpb.FileDescriptorProto) {
		tcDropFields(p, "Variant", func(n int32) bool { return n < 8 })
	})
	newMD, oldMD := tcMsg(t, fd, "Variant"), tcMsg(t, old, "Variant")
	m := tcNew(t, newMD, "id", "v-1", "name", "Đỏ")
	list := m.Mutable(tcFld(t, newMD, "options")).List()
	option := list.NewElement()
	option.Message().Set(tcFld(t, tcMsg(t, fd, "VariantOption"), "value"), tcNew(t, newMD, "name", "do").Get(tcFld(t, newMD, "name")))
	list.Append(option)
	got := tcParseWith(t, m, oldMD)
	if got.Get(tcFld(t, oldMD, "name")).String() != "Đỏ" || len(got.GetUnknown()) == 0 {
		t.Errorf("an old reader must keep the name and carry the options as unknown: %v", got)
	}
}
