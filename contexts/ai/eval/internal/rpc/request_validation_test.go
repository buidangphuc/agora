package rpc_test

import (
	"encoding/base64"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func TestABadPageRequestIsRefusedBeforeTheDatabaseIsRead(t *testing.T) {
	const badToken = "invalid page_token"
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: unreachablePool(t)})
	stats := func(size int32, token string) error {
		_, err := admin.ListLabelerStats(asAdmin(), &evalv1.ListLabelerStatsRequest{PageSize: size, PageToken: token})
		return err
	}
	review := func(size int32, token string) error {
		_, err := admin.ListReviewItems(asAdmin(), &evalv1.ListReviewItemsRequest{PageSize: size, PageToken: token})
		return err
	}
	raw := base64.RawURLEncoding.EncodeToString
	const id = "0b1c2d3e-4f50-4a61-8b72-9c83ad94be05"
	for name, tc := range map[string]struct {
		call  func(int32, string) error
		size  int32
		token string
		want  string
	}{
		"stats token is no number":       {stats, 10, "abc", badToken},
		"stats token is negative":        {stats, 10, "-1", badToken},
		"stats token is a fraction":      {stats, 10, "1.5", badToken},
		"stats token overflows":          {stats, 10, "99999999999999999999", badToken},
		"stats page size is negative":    {stats, -1, "", "page_size must be 0..100"},
		"stats page size is too large":   {stats, 101, "", "page_size must be 0..100"},
		"review token is no base64":      {review, 10, "%%%", badToken},
		"review token has no separator":  {review, 10, raw([]byte("no-separator")), badToken},
		"review token has no time":       {review, 10, raw([]byte("yesterday|" + id)), badToken},
		"review token has no item id":    {review, 10, raw([]byte("2026-12-01T10:00:00Z|not-a-uuid")), badToken},
		"review page size is negative":   {review, -1, "", "page_size must be at most 100"},
		"review page size is too large":  {review, 101, "", "page_size must be at most 100"},
		"a good review token is read on": {review, 10, raw([]byte("2026-12-01T10:00:00Z|" + id)), ""},
	} {
		t.Run(name, func(t *testing.T) {
			err := tc.call(tc.size, tc.token)
			if tc.want == "" {
				if !statusIs(err, codes.Internal, "read review items") {
					t.Errorf("err = %v, want the storage failure", err)
				}
				return
			}
			if !statusIs(err, codes.InvalidArgument, tc.want) {
				t.Errorf("err = %v, want InvalidArgument %q", err, tc.want)
			}
		})
	}
}
