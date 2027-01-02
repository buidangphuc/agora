package store_test

import (
	"context"
	"maps"
	"testing"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/audit"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/store"
)

func TestErasingAnAccountEmptiesTheNotesInTheAuditTrail(t *testing.T) {
	repo := store.NewPostgres(migratedPool(t))
	ctx := context.Background()
	rows := []struct {
		name, action, targetType, targetID, noteKey string
		metadata                                    map[string]string
	}{
		{"status", "user.set_status", "user", "U", "note", map[string]string{"reason_code": "fraud", "note": "called"}},
		{"listing", "listing.moderate", "listing", "l", "note", map[string]string{"seller_id": "U", "reason_code": "counterfeit", "note": "fake"}},
		{"hide", "review.hide", "review", "r", "reason", map[string]string{"about_user_ids": "U", "reason_code": "spam", "reason": "rude"}},
		{"show", "review.unhide", "review", "r2", "reason", map[string]string{"about_user_ids": "U", "reason_code": "other", "reason": "sorry"}},
		{"dispute", "dispute.resolve", "dispute", "d", "resolution", map[string]string{"about_user_ids": "B,U", "ruling": "x", "resolution": "paid"}},
		{"report", "report.resolve", "report", "rp", "resolution_note", map[string]string{"about_user_ids": "U", "status": "ACTIONED", "resolution_note": "removed"}},
		{"reporter", "report.resolve", "report", "rp2", "resolution_note", map[string]string{"about_user_ids": "S", "erasure_reporter_id": "U", "status": "DISMISSED", "resolution_note": "lied"}},
		{"reporter after seller", "report.resolve", "report", "rp3", "resolution_note", map[string]string{"about_user_ids": "S", "erasure_reporter_id": "U", "resolution_note": ""}},
		{"other reporter", "report.resolve", "report", "rp4", "", map[string]string{"about_user_ids": "S", "erasure_reporter_id": "UU", "resolution_note": "keep"}},
		{"referral", "referral.reward_resolve", "referral_reward", "rw", "note", map[string]string{"about_user_ids": "A,U,C", "resolution": "VOID", "note": "same"}},
		{"other user", "user.set_status", "user", "UU", "", map[string]string{"note": "keep"}},
		{"other ids", "dispute.resolve", "dispute", "d2", "", map[string]string{"about_user_ids": "UU,xU", "resolution": "keep"}},
		{"code named reason", "order.goodwill_refund", "order", "o", "", map[string]string{"about_user_ids": "U", "reason": "price_error"}},
	}
	for _, r := range rows {
		if _, err := repo.Append(ctx, audit.Event{ActorID: "staff", Action: r.action, TargetType: r.targetType, TargetID: r.targetID, Metadata: r.metadata}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := repo.EraseNotes(ctx, "U")
	if err != nil || first != 9 {
		t.Fatalf("EraseNotes = %d, %v, want 9", first, err)
	}
	if again, err := repo.EraseNotes(ctx, "U"); err != nil || again != 0 {
		t.Fatalf("redelivery = %d, %v, want 0", again, err)
	}
	for _, r := range rows {
		got, _, err := repo.Query(ctx, audit.Filter{TargetID: r.targetID, Action: r.action})
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %d events, %v", r.name, len(got), err)
		}
		want := maps.Clone(r.metadata)
		if r.noteKey != "" {
			want[r.noteKey] = ""
		}
		if want["erasure_reporter_id"] == "U" {
			delete(want, "erasure_reporter_id")
		}
		if !maps.Equal(got[0].Metadata, want) || got[0].ActorID != "staff" || got[0].CreatedAt.IsZero() {
			t.Errorf("%s: %+v, want metadata %v", r.name, got[0], want)
		}
	}
}
