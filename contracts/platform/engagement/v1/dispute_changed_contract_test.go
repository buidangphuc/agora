package engagementv1_test

import (
	"strings"
	"testing"
)

func TestDisputeChangedHasFixedNamesAndNumbers(t *testing.T) {
	fd, _ := tcFile(t, evProto)
	tcShape(t, fd, "DisputeChanged", map[string]string{
		"dispute_id": "1 string", "order_id": "2 string", "return_id": "3 string", "status": "4 " + dspStatus,
		"previous_status": "5 " + dspStatus, "ruling": "6 " + dspRuling, "awarded_value": "7 int64",
		"version": "8 int32", "resolver_id": "9 string", "changed_at": "10 " + engTS, "whole_award": "11 bool",
	})
	md := tcMsg(t, fd, "DisputeChanged")
	for i := range md.Fields().Len() {
		name := string(md.Fields().Get(i).Name())
		if md.Fields().Get(i).Kind().String() == "string" && !strings.HasSuffix(name, "_id") {
			t.Errorf("DisputeChanged has the text field %s", name)
		}
	}
	tcCheck(t, "DisputeChanged", tcComment(fd, md), "engagement.events", "key = order id",
		`"dispute-changed:<dispute_id>:<version>"`, `"platform.engagement.v1.DisputeChanged"`,
		"A new note alone is no change", "No free text")
}

func TestDisputeChangedNamesNoPartyAndNoText(t *testing.T) {
	fd, _ := tcFile(t, evProto)
	md := tcMsg(t, fd, "DisputeChanged")
	for i := range md.Fields().Len() {
		name := string(md.Fields().Get(i).Name())
		for _, banned := range []string{"claimant", "defendant", "buyer", "seller", "reason", "note", "resolution"} {
			if strings.Contains(name, banned) {
				t.Errorf("DisputeChanged has %s", name)
			}
		}
	}
}
