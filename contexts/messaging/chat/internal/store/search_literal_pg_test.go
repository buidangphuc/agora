package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/store"
)

func TestSearchTakesWildcardCharactersLiterally(t *testing.T) {
	repo := store.NewPostgresChatRepository(chatDB(t))
	ctx := context.Background()
	th, err := repo.GetOrCreateThread(ctx, "buyer-1", "seller-1", "listing-1", "Sản phẩm", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"giảm 50%", "giảm 500", "ma_so", `C:\anh`} {
		if _, err := repo.SaveMessage(ctx, store.ChatMessage{ThreadID: th.ID, SenderID: "buyer-1", Content: text}); err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string][]string{
		"%":        {"giảm 50%"},
		"50%":      {"giảm 50%"},
		"_":        {"ma_so"},
		"A_S":      {"ma_so"},
		`\`:        {`C:\anh`},
		`:\a`:      {`C:\anh`},
		"GIẢM":     {"giảm 500", "giảm 50%"},
		"giảm%500": nil,
	} {
		msgs, total, err := repo.SearchMessages(ctx, "buyer-1", query, 0, 10)
		if err != nil {
			t.Errorf("search %q: %v", query, err)
			continue
		}
		var got []string
		for _, m := range msgs {
			got = append(got, m.Content)
		}
		if !slices.Equal(got, want) || total != int64(len(want)) {
			t.Errorf("search %q = %q (total %d), want %q", query, got, total, want)
		}
	}
}
