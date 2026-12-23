package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
)

func TestInMemoryQARepository(t *testing.T) {
	ctx := context.Background()
	repo := storetest.NewFakeQARepository()

	// 1. Create questions
	q1, err := repo.CreateQuestion(ctx, store.ProductQuestion{
		ListingID:    "listing-1",
		UserID:       "user-1",
		QuestionText: "Sản phẩm có sẵn hàng không?",
	})
	if err != nil {
		t.Fatalf("CreateQuestion 1: %v", err)
	}
	if q1.ID == "" {
		t.Fatal("expected generated question ID")
	}

	_, err = repo.CreateQuestion(ctx, store.ProductQuestion{
		ListingID:    "listing-1",
		UserID:       "user-2",
		QuestionText: "Có freeship không shop?",
	})
	if err != nil {
		t.Fatalf("CreateQuestion 2: %v", err)
	}

	// 2. Get question by ID
	fetched, err := repo.GetQuestionByID(ctx, q1.ID)
	if err != nil {
		t.Fatalf("GetQuestionByID: %v", err)
	}
	if fetched.QuestionText != "Sản phẩm có sẵn hàng không?" {
		t.Fatalf("unexpected question text: %s", fetched.QuestionText)
	}

	// 3. Create answers
	ans1, err := repo.CreateAnswer(ctx, store.ProductAnswer{
		QuestionID:  q1.ID,
		UserID:      "seller-1",
		AnswerText:  "Dạ shop sẵn hàng ạ!",
		IsShopReply: true,
	})
	if err != nil {
		t.Fatalf("CreateAnswer: %v", err)
	}
	if ans1.ID == "" {
		t.Fatal("expected generated answer ID")
	}

	// Create answer for nonexistent question
	_, err = repo.CreateAnswer(ctx, store.ProductAnswer{
		QuestionID: "nonexistent",
		UserID:     "user-x",
		AnswerText: "Test",
	})
	if err == nil {
		t.Fatal("expected error when answering nonexistent question")
	}

	// 4. Get question by ID now has answers
	fetchedWithAns, err := repo.GetQuestionByID(ctx, q1.ID)
	if err != nil {
		t.Fatalf("GetQuestionByID: %v", err)
	}
	if len(fetchedWithAns.Answers) != 1 {
		t.Fatalf("expected 1 answer, got %d", len(fetchedWithAns.Answers))
	}
	if fetchedWithAns.Answers[0].AnswerText != "Dạ shop sẵn hàng ạ!" {
		t.Fatalf("unexpected answer text: %s", fetchedWithAns.Answers[0].AnswerText)
	}

	// 5. List questions by listing
	list, total, err := repo.ListQuestionsByListing(ctx, "listing-1", 0, 10)
	if err != nil {
		t.Fatalf("ListQuestionsByListing: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected total 2, got %d", total)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 questions, got %d", len(list))
	}

	// Nonexistent listing
	emptyList, emptyTotal, err := repo.ListQuestionsByListing(ctx, "listing-none", 0, 10)
	if err != nil {
		t.Fatalf("ListQuestionsByListing nonexistent: %v", err)
	}
	if emptyTotal != 0 || len(emptyList) != 0 {
		t.Fatalf("expected empty list, got total %d, len %d", emptyTotal, len(emptyList))
	}
}

func TestPostgresQuestionsPageThroughEveryRow(t *testing.T) {
	ctx := context.Background()
	repo := store.NewPostgresQARepository(testPool(t))
	base := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	for i := 0; i < 250; i++ {
		if _, err := repo.CreateQuestion(ctx, store.ProductQuestion{
			ListingID: "l1", UserID: "buyer-1", QuestionText: "q", CreatedAt: base.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for offset, want := range map[int]int{0: 100, 100: 100, 200: 50} {
		qs, total, err := repo.ListQuestionsByListing(ctx, "l1", offset, 100)
		if err != nil || total != 250 || len(qs) != want {
			t.Fatalf("offset %d: %d questions total = %d err = %v, want %d of 250", offset, len(qs), total, err, want)
		}
		for _, q := range qs {
			seen[q.ID] = true
		}
	}
	if len(seen) != 250 {
		t.Fatalf("distinct questions over 3 pages = %d, want 250", len(seen))
	}
}
