package proto_test

import (
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	_ "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	_ "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
)

var fixedSetName = regexp.MustCompile(`(^|_)(status|state|type|kind|reason|reasons|reason_code|role|roles|decision|source|placement|step|surface|action|carrier)$`)

var textFieldsOfFixedSetNames = map[string]string{}

func contractMessages(t *testing.T) []protoreflect.MessageDescriptor {
	t.Helper()
	var out []protoreflect.MessageDescriptor
	var add func(protoreflect.MessageDescriptors)
	add = func(ms protoreflect.MessageDescriptors) {
		for i := range ms.Len() {
			if m := ms.Get(i); !m.IsMapEntry() {
				out = append(out, m)
				add(m.Messages())
			}
		}
	}
	err := filepath.WalkDir("platform", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".proto") {
			return err
		}
		file, err := protoregistry.GlobalFiles.FindFileByPath(filepath.ToSlash(path))
		if err != nil {
			t.Errorf("%s is not registered in this test binary: %v", path, err)
			return nil
		}
		add(file.Messages())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAFixedSetDoesNotTravelAsText(t *testing.T) {
	found := map[string]bool{}
	for _, m := range contractMessages(t) {
		fields := m.Fields()
		for i := range fields.Len() {
			f := fields.Get(i)
			o, _ := f.Options().(*descriptorpb.FieldOptions)
			if f.Kind() != protoreflect.StringKind || o.GetDeprecated() || !fixedSetName.MatchString(string(f.Name())) {
				continue
			}
			name := strings.TrimPrefix(string(f.FullName()), "platform.")
			found[name] = true
			if textFieldsOfFixedSetNames[name] == "" {
				t.Errorf("%s is text: give it an enum, or list it in textFieldsOfFixedSetNames with a reason", name)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(textFieldsOfFixedSetNames)) {
		if !found[name] {
			t.Errorf("%s is listed but is gone, deprecated or typed: remove it from textFieldsOfFixedSetNames", name)
		}
	}
}
