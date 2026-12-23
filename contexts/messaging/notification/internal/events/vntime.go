package events

import (
	"time"
	_ "time/tzdata" //nolint:revive // the image has no time zone database

	"google.golang.org/protobuf/types/known/timestamppb"
)

var vietnam = mustLocation("Asia/Ho_Chi_Minh")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func formatVN(ts *timestamppb.Timestamp, layout string) string {
	return ts.AsTime().In(vietnam).Format(layout)
}
