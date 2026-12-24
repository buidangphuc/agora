package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
)

func eachQARepository(t *testing.T, rule func(t *testing.T, repo store.QARepository)) {
	t.Helper()
	t.Run("memory", func(t *testing.T) { rule(t, storetest.NewFakeQARepository()) })
	t.Run("postgres", func(t *testing.T) { rule(t, store.NewPostgresQARepository(testPool(t))) })
}

func TestAnsweringAnUnknownQuestionIsQuestionNotFound(t *testing.T) {
	eachQARepository(t, func(t *testing.T, repo store.QARepository) {
		_, err := repo.CreateAnswer(context.Background(), store.ProductAnswer{QuestionID: "missing", UserID: "buyer-1", AnswerText: "Còn hàng"})
		if !errors.Is(err, store.ErrQuestionNotFound) {
			t.Fatalf("CreateAnswer = %v, want ErrQuestionNotFound", err)
		}
	})
}

func TestAnAnswerIsReadBackWithItsQuestionOnly(t *testing.T) {
	eachQARepository(t, func(t *testing.T, repo store.QARepository) {
		ctx := context.Background()
		var ids []string
		for _, text := range []string{"Còn hàng không?", "Có bảo hành không?"} {
			q, err := repo.CreateQuestion(ctx, store.ProductQuestion{ListingID: "l1", UserID: "buyer-1", QuestionText: text})
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, q.ID)
		}
		for _, a := range []store.ProductAnswer{
			{QuestionID: ids[0], UserID: "seller-1", AnswerText: "Còn hàng", IsShopReply: true},
			{QuestionID: ids[0], UserID: "buyer-2", AnswerText: "Mình vừa mua"},
		} {
			if _, err := repo.CreateAnswer(ctx, a); err != nil {
				t.Fatal(err)
			}
		}

		check := func(q store.ProductQuestion) {
			t.Helper()
			if q.ID == ids[1] {
				if len(q.Answers) != 0 {
					t.Errorf("the unanswered question has %d answers", len(q.Answers))
				}
				return
			}
			if len(q.Answers) != 2 {
				t.Fatalf("answers = %+v, want 2", q.Answers)
			}
			shop, buyer := q.Answers[0], q.Answers[1]
			if shop.UserID != "seller-1" || shop.AnswerText != "Còn hàng" || !shop.IsShopReply || shop.QuestionID != ids[0] {
				t.Errorf("first answer = %+v, want the shop reply of seller-1", shop)
			}
			if buyer.UserID != "buyer-2" || buyer.AnswerText != "Mình vừa mua" || buyer.IsShopReply {
				t.Errorf("second answer = %+v, want the plain reply of buyer-2", buyer)
			}
		}
		for _, id := range ids {
			q, err := repo.GetQuestionByID(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			check(q)
		}
		listed, total, err := repo.ListQuestionsByListing(ctx, "l1", 0, 10)
		if err != nil || total != 2 || len(listed) != 2 {
			t.Fatalf("list = %d of %d err %v, want 2 of 2", len(listed), total, err)
		}
		for _, q := range listed {
			check(q)
		}
	})
}
