package testkit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func GoldenEvent(t testing.TB, path string, envelope, payload proto.Message) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read golden event: %v", err)
	}
	var file struct{ Envelope, Payload json.RawMessage }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if err := protojson.Unmarshal(file.Envelope, envelope); err != nil {
		t.Fatalf("decode the envelope of %s: %v", path, err)
	}
	if err := protojson.Unmarshal(file.Payload, payload); err != nil {
		t.Fatalf("decode the payload of %s: %v", path, err)
	}
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatalf("encode the payload of %s: %v", path, err)
	}
	fields := envelope.ProtoReflect()
	fields.Set(fields.Descriptor().Fields().ByName("payload"), protoreflect.ValueOfBytes(body))
	value, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatalf("encode the envelope of %s: %v", path, err)
	}
	return value
}

func MatchGoldenEvent(t testing.TB, path string, value []byte, envelope, payload proto.Message) {
	t.Helper()
	GoldenEvent(t, path, envelope, payload)
	gotEnvelope, gotPayload := proto.Clone(envelope), proto.Clone(payload)
	if err := proto.Unmarshal(value, gotEnvelope); err != nil {
		t.Fatalf("decode the produced envelope: %v", err)
	}
	body := gotEnvelope.ProtoReflect().Descriptor().Fields().ByName("payload")
	if err := proto.Unmarshal(gotEnvelope.ProtoReflect().Get(body).Bytes(), gotPayload); err != nil {
		t.Fatalf("decode the produced payload: %v", err)
	}
	if !proto.Equal(gotPayload, payload) {
		t.Errorf("the produced payload differs from %s\n got %v\nwant %v", path, gotPayload, payload)
	}
	envelope.ProtoReflect().Clear(body)
	gotEnvelope.ProtoReflect().Clear(body)
	if !proto.Equal(gotEnvelope, envelope) {
		t.Errorf("the produced envelope differs from %s\n got %v\nwant %v", path, gotEnvelope, envelope)
	}
}
