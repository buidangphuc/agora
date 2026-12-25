package listingv1_test

import "testing"

func TestGetImageUploadUrlRequestCarriesTheSize(t *testing.T) {
	fd, _ := tcFile(t, listingProto)
	tcShape(t, fd, "GetImageUploadUrlRequest", map[string]string{
		"content_type": "1 string",
		"filename":     "2 string",
		"size_bytes":   "3 int64",
	})
	tcCheck(t, "size_bytes", tcFieldComment(t, fd, "GetImageUploadUrlRequest", "size_bytes"), "10485760", "INVALID_ARGUMENT")
	tcCheck(t, "GetImageUploadUrl", tcRPCComment(t, fd, "ListingService", "GetImageUploadUrl"), "content-length", "another length")
}
