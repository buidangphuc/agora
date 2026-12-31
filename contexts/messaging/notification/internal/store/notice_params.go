package store

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func marshalParams(p *notificationv1.NotificationParams) ([]byte, error) {
	if p == nil {
		return []byte("{}"), nil
	}
	raw, err := protojson.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("marshal notice params: %w", err)
	}
	return raw, nil
}

func unmarshalParams(code notificationv1.NotificationCode, raw []byte) (*notificationv1.NotificationParams, error) {
	p := &notificationv1.NotificationParams{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, p); err != nil {
		return nil, fmt.Errorf("unmarshal notice params: %w", err)
	}
	if code == notificationv1.NotificationCode_NOTIFICATION_CODE_UNSPECIFIED && proto.Size(p) == 0 {
		return nil, nil
	}
	return p, nil
}
