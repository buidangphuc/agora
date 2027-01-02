package rpc

import (
	"strconv"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const refusalDomain = "eval"

func refuse(c codes.Code, reason, message string, metadata map[string]string) error {
	st := status.New(c, message)
	if withInfo, err := st.WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: refusalDomain, Metadata: metadata}); err == nil {
		st = withInfo
	}
	return st.Err()
}

func onField(name string) map[string]string {
	return map[string]string{"field": name}
}

func maxField(name string, limit int) map[string]string {
	return map[string]string{"field": name, "max": strconv.Itoa(limit)}
}
