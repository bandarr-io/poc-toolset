package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// A question is not a requirement, and the scorecard is the reason the
// distinction matters: open questions must not dilute the totals the
// engagement is judged on.
func TestQuestionsStayOutOfTheScorecard(t *testing.T) {
	s, ctx, _, op, _, poc := setupPOC(t)
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	if _, err := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search"); err != nil {
		t.Fatal(err)
	}
	before, err := s.Scorecard(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{"What is the retention policy?", "Who owns the firewall change?"} {
		if _, err := s.CreateQuestion(ctx, op, poc.ID, q); err != nil {
			t.Fatal(err)
		}
	}

	after, err := s.Scorecard(ctx, op, poc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Total != before.Total {
		t.Fatalf("questions changed the requirement total: %d -> %d", before.Total, after.Total)
	}
}

// Both sides work this surface: the customer usually owes the answer, so they
// must be able to give one without being able to rewrite the question.
func TestCustomerAnswersButCannotEdit(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)
	q, err := s.CreateQuestion(ctx, op, poc.ID, "What is the log retention requirement?")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("customer cannot create", func(t *testing.T) {
		if _, err := s.CreateQuestion(ctx, cust, poc.ID, "Sneaky"); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("customer cannot rewrite the question", func(t *testing.T) {
		_, err := s.UpdateQuestion(ctx, cust, poc.ID, q.ID, store.QuestionInput{
			Question: str("Something else entirely"),
		})
		if !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("customer may answer", func(t *testing.T) {
		got, err := s.AnswerQuestion(ctx, cust, poc.ID, q.ID, "Ninety days, hot.", "answered")
		if err != nil {
			t.Fatal(err)
		}
		if got.Answer != "Ninety days, hot." {
			t.Fatalf("answer not recorded, got %q", got.Answer)
		}
		if got.Status != "answered" {
			t.Fatalf("status should be answered, got %q", got.Status)
		}
		if !got.AnsweredAt.Valid || got.AnsweredByName == "" {
			t.Fatal("an answered question must record who answered it and when")
		}
		if got.Question != "What is the log retention requirement?" {
			t.Fatal("answering changed the question text")
		}
	})

	t.Run("reopening clears the attribution", func(t *testing.T) {
		got, err := s.AnswerQuestion(ctx, op, poc.ID, q.ID, "", "open")
		if err != nil {
			t.Fatal(err)
		}
		if got.AnsweredAt.Valid || got.AnsweredByName != "" {
			t.Fatal("an open question must not still name an answerer")
		}
	})
}

// Questions are POC-scoped like everything else, and an out-of-scope read
// reports ErrNotFound rather than confirming the row exists.
func TestQuestionScoping(t *testing.T) {
	s, ctx, admin, _, _, poc := setupPOC(t)
	q, _ := s.CreateQuestion(ctx, admin, poc.ID, "Scoped question")

	other, err := s.CreatePOC(ctx, admin, "Other Corp", "other-q")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetQuestion(ctx, admin, other.ID, q.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-engagement read: want ErrNotFound, got %v", err)
	}

	invite(t, s, ctx, admin, "outsider-q@elastic.co", store.RoleOperator, "")
	outsider := register(t, s, ctx, "outsider-q@elastic.co")
	if _, err := s.ListQuestions(ctx, outsider, poc.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("non-member list: want ErrNotFound, got %v", err)
	}
}

// Promotion to the shared library carries the reusable half only. A recycled
// answer is worse than no answer: it looks researched and is not.
func TestPromotingAQuestionLeavesTheAnswerBehind(t *testing.T) {
	s, ctx, admin, _, cust, poc := setupPOC(t)
	q, _ := s.CreateQuestion(ctx, admin, poc.ID, "What is the retention policy?")
	if _, err := s.UpdateQuestion(ctx, admin, poc.ID, q.ID, store.QuestionInput{
		Context:          str("Sizing depends on it"),
		ElasticOnlyNotes: str("They have no idea yet"),
		OwnerSide:        str("customer"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AnswerQuestion(ctx, admin, poc.ID, q.ID, "Ninety days", "answered"); err != nil {
		t.Fatal(err)
	}

	entry, err := s.AddQuestionToCatalog(ctx, admin, poc.ID, q.ID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Kind != "question" || entry.Title != "What is the retention policy?" {
		t.Fatalf("wrong entry: %+v", entry)
	}
	if entry.Description != "Sizing depends on it" {
		t.Fatalf("context should travel, got %q", entry.Description)
	}
	for _, leaked := range []string{entry.Description, entry.Title, entry.DemoPlan} {
		if strings.Contains(leaked, "Ninety days") || strings.Contains(leaked, "no idea yet") {
			t.Fatalf("the answer or the internal notes reached the library: %q", leaked)
		}
	}

	t.Run("the library is Elastic-only", func(t *testing.T) {
		if _, err := s.AddQuestionToCatalog(ctx, cust, poc.ID, q.ID); !errors.Is(err, store.ErrNotAllowed) {
			t.Fatalf("want ErrNotAllowed, got %v", err)
		}
	})

	t.Run("inserting starts a fresh open question", func(t *testing.T) {
		other, err := s.CreatePOC(ctx, admin, "Next Corp", "next-corp")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.InsertFromCatalog(ctx, admin, other.ID, entry.ID, ""); err != nil {
			t.Fatal(err)
		}
		qs, err := s.ListQuestions(ctx, admin, other.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(qs) != 1 {
			t.Fatalf("want 1 inserted question, got %d", len(qs))
		}
		if qs[0].Answer != "" || qs[0].Status != "open" {
			t.Fatalf("inserted question carried an answer: %+v", qs[0])
		}
		if qs[0].OwnerSide != "customer" {
			t.Fatalf("owning side should travel, got %q", qs[0].OwnerSide)
		}
	})
}

// A question's thread is the same shared record a requirement's is: both sides
// read it, and a customer may post to it.
func TestQuestionCommentThread(t *testing.T) {
	s, ctx, _, op, cust, poc := setupPOC(t)
	q, _ := s.CreateQuestion(ctx, op, poc.ID, "What is the retention policy?")
	sec, _ := s.CreateSection(ctx, op, poc.ID, store.Section{Name: "Search"})
	req, _ := s.CreateRequirement(ctx, op, poc.ID, sec.ID, "Fast search")

	if _, err := s.AddComment(ctx, cust, poc.ID, "", q.ID, "Do you mean hot or total?"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddComment(ctx, op, poc.ID, req.ID, "", "Unrelated requirement note"); err != nil {
		t.Fatal(err)
	}

	onQuestion, err := s.ListComments(ctx, op, poc.ID, "", q.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(onQuestion) != 1 || onQuestion[0].Body != "Do you mean hot or total?" {
		t.Fatalf("question thread is wrong: %+v", onQuestion)
	}

	onRequirement, _ := s.ListComments(ctx, op, poc.ID, req.ID, "")
	if len(onRequirement) != 1 {
		t.Fatalf("threads bled into each other: %+v", onRequirement)
	}

	if _, err := s.AddComment(ctx, op, poc.ID, req.ID, q.ID, "Both at once"); err == nil {
		t.Fatal("a comment was accepted on a requirement and a question at once")
	}
}

// The question is reusable shape; the answer is one customer's situation.
func TestCloneCarriesQuestionsWithoutAnswers(t *testing.T) {
	s, ctx, admin, _, _, poc := setupPOC(t)
	q, _ := s.CreateQuestion(ctx, admin, poc.ID, "What is the retention policy?")
	if _, err := s.UpdateQuestion(ctx, admin, poc.ID, q.ID, store.QuestionInput{
		Context:          str("Sizing depends on it"),
		ElasticOnlyNotes: str("They have no idea yet"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AnswerQuestion(ctx, admin, poc.ID, q.ID, "Ninety days", "answered"); err != nil {
		t.Fatal(err)
	}

	clone, err := s.ClonePOC(ctx, admin, poc.ID, "Cloned Corp", "cloned-q")
	if err != nil {
		t.Fatal(err)
	}
	qs, err := s.ListQuestions(ctx, admin, clone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 1 {
		t.Fatalf("clone should carry 1 question, got %d", len(qs))
	}
	got := qs[0]
	if got.Question != "What is the retention policy?" || got.Context != "Sizing depends on it" {
		t.Fatalf("clone lost the question's shape: %+v", got)
	}
	if got.Answer != "" || got.Status != "open" || got.AnsweredAt.Valid {
		t.Fatalf("clone carried engagement state: %+v", got)
	}
	if got.ElasticOnlyNotes != "" {
		t.Fatal("clone copied elastic_only_notes, which concern one customer's situation")
	}
}
