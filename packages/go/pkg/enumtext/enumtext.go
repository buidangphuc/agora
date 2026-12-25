// Package enumtext gives the values of a contract enum one text form for tables, events and audit
// entries: the value name in lower case without the prefix of the enum.
package enumtext

import (
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Enum is a generated contract enum.
type Enum interface {
	~int32
	protoreflect.Enum
}

func prefix(d protoreflect.EnumDescriptor) string {
	return strings.TrimSuffix(string(d.Values().ByNumber(0).Name()), "UNSPECIFIED")
}

// Of returns the text of e, or "" when e is unspecified or not in the contract.
func Of[E Enum](e E) string {
	d := e.Descriptor()
	value := d.Values().ByNumber(protoreflect.EnumNumber(e))
	if e == 0 || value == nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(string(value.Name()), prefix(d)))
}

// Parse returns the value whose text is exactly text; ok is false for any other text.
func Parse[E Enum](text string) (value E, ok bool) {
	if text == "" || text != strings.ToLower(text) {
		return 0, false
	}
	d := value.Descriptor()
	found := d.Values().ByName(protoreflect.Name(prefix(d) + strings.ToUpper(text)))
	if found == nil || found.Number() == 0 {
		return 0, false
	}
	return E(found.Number()), true
}
