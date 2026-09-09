package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// Open questions: things that need an answer rather than a demonstration.
//
// Both sides work this surface. Elastic staff author and edit the question;
// whichever side owes the answer supplies it. Because a customer never passes
// canWrite, answering has its own narrow path (AnswerQuestion) that can touch
// the answer and nothing else -- the same shape as a customer confirming a
// requirement.

const questionSelect = `
    SELECT q.id, q.poc_id, q.question, q.context, q.answer, q.elastic_only_notes,
           q.owner_side, q.status, q.due_on,
           coalesce(u.display_name, u.email, ''), q.answered_at,
           q.requirement_id, q.position, q.created_at, q.updated_at
      FROM open_questions q
      LEFT JOIN users u ON u.id = q.answered_by`

func scanQuestion(sc interface{ Scan(...any) error }) (Question, error) {
	var q Question
	err := sc.Scan(&q.ID, &q.POCID, &q.Question, &q.Context, &q.Answer, &q.ElasticOnlyNotes,
		&q.OwnerSide, &q.Status, &q.DueOn, &q.AnsweredByName, &q.AnsweredAt,
		&q.RequirementID, &q.Position, &q.CreatedAt, &q.UpdatedAt)
	return q, err
}

func (s *Store) ListQuestions(ctx context.Context, u User, pocID string) ([]Question, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, questionSelect+`
		 WHERE q.poc_id = $1
		 ORDER BY q.status <> 'open', q.due_on NULLS LAST, q.position, q.created_at`, pocID)
	if err != nil {
		return nil, fmt.Errorf("list questions: %w", err)
	}
	defer rows.Close()

	out := []Question{}
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) GetQuestion(ctx context.Context, u User, pocID, questionID string) (Question, error) {
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Question{}, err
	}
	q, err := scanQuestion(s.db.QueryRowContext(ctx, questionSelect+
		` WHERE q.poc_id = $1 AND q.id = $2`, pocID, questionID))
	if err == sql.ErrNoRows {
		return Question{}, ErrNotFound
	}
	if err != nil {
		return Question{}, fmt.Errorf("get question: %w", err)
	}
	return q, nil
}

func (s *Store) CreateQuestion(ctx context.Context, u User, pocID, question string) (Question, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Question{}, err
	}
	if strings.TrimSpace(question) == "" {
		return Question{}, fmt.Errorf("a question needs text")
	}
	var id string
	if err := s.db.QueryRowContext(ctx,
		`INSERT INTO open_questions (poc_id, question, position, created_by)
		 VALUES ($1, $2, coalesce((SELECT max(position) + 1 FROM open_questions
		                            WHERE poc_id = $1), 0), $3)
		 RETURNING id`, pocID, strings.TrimSpace(question), u.ID).Scan(&id); err != nil {
		return Question{}, fmt.Errorf("create question: %w", err)
	}
	return s.GetQuestion(ctx, u, pocID, id)
}

// QuestionInput carries writable fields; a nil pointer leaves the field alone.
type QuestionInput struct {
	Question         *string
	Context          *string
	Answer           *string
	ElasticOnlyNotes *string
	OwnerSide        *string
	Status           *string
	DueOn            *string // YYYY-MM-DD, or "" to clear
	RequirementID    *string // "" to clear
	Position         *int
}

// UpdateQuestion is the staff path: every field, including the internal notes.
func (s *Store) UpdateQuestion(ctx context.Context, u User, pocID, questionID string, in QuestionInput) (Question, error) {
	if err := s.canEdit(ctx, u, pocID); err != nil {
		return Question{}, err
	}

	set := []string{}
	args := []any{pocID, questionID}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	if in.Question != nil {
		if strings.TrimSpace(*in.Question) == "" {
			return Question{}, fmt.Errorf("a question needs text")
		}
		add("question", strings.TrimSpace(*in.Question))
	}
	if in.Context != nil {
		add("context", richtext.Sanitize(*in.Context))
	}
	if in.ElasticOnlyNotes != nil {
		add("elastic_only_notes", richtext.Sanitize(*in.ElasticOnlyNotes))
	}
	if in.OwnerSide != nil {
		if !OneOf(*in.OwnerSide, ValidOwnerSide) {
			return Question{}, fmt.Errorf("owner_side must be elastic or customer")
		}
		add("owner_side", *in.OwnerSide)
	}
	if in.DueOn != nil {
		if *in.DueOn == "" {
			add("due_on", nil)
		} else {
			d, err := time.Parse("2006-01-02", *in.DueOn)
			if err != nil {
				return Question{}, fmt.Errorf("due_on must be YYYY-MM-DD")
			}
			add("due_on", d)
		}
	}
	if in.RequirementID != nil {
		if *in.RequirementID == "" {
			add("requirement_id", nil)
		} else {
			add("requirement_id", *in.RequirementID)
		}
	}
	if in.Position != nil {
		add("position", *in.Position)
	}
	if in.Answer != nil || in.Status != nil {
		answerSet, err := answerColumns(in, u)
		if err != nil {
			return Question{}, err
		}
		for _, c := range answerSet {
			add(c.col, c.val)
		}
	}
	if len(set) == 0 {
		return Question{}, fmt.Errorf("nothing to update")
	}

	res, err := s.db.ExecContext(ctx,
		`UPDATE open_questions SET `+strings.Join(set, ", ")+
			` WHERE poc_id = $1 AND id = $2`, args...)
	if err != nil {
		return Question{}, fmt.Errorf("update question: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Question{}, ErrNotFound
	}
	return s.GetQuestion(ctx, u, pocID, questionID)
}

// AnswerQuestion is the path a customer may take. It reaches only the answer,
// the status, and the answering attribution -- a customer can record what the
// answer is without being able to rewrite the question that was asked.
//
// Staff use it too, so answering is one code path with one set of rules.
func (s *Store) AnswerQuestion(ctx context.Context, u User, pocID, questionID, answer, status string) (Question, error) {
	// Visibility, not authorship: a customer with a membership may answer.
	if err := s.canRead(ctx, u, pocID); err != nil {
		return Question{}, err
	}
	if err := s.requireActive(ctx, pocID); err != nil {
		return Question{}, err
	}
	if status == "" {
		status = "answered"
	}
	if !OneOf(status, ValidQuestionStatus) {
		return Question{}, fmt.Errorf("status must be one of %s", strings.Join(ValidQuestionStatus, ", "))
	}

	answered := any(nil)
	answeredBy := any(nil)
	if status == "answered" {
		answered = time.Now()
		answeredBy = u.ID
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE open_questions
		    SET answer = $3, status = $4, answered_at = $5, answered_by = $6
		  WHERE poc_id = $1 AND id = $2`,
		pocID, questionID, richtext.Sanitize(answer), status, answered, answeredBy)
	if err != nil {
		return Question{}, fmt.Errorf("answer question: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Question{}, ErrNotFound
	}
	return s.GetQuestion(ctx, u, pocID, questionID)
}

type colVal struct {
	col string
	val any
}

// answerColumns keeps answer, status, and the answering attribution consistent
// with each other: a question is never left marked answered with nobody
// recorded as having answered it.
func answerColumns(in QuestionInput, u User) ([]colVal, error) {
	out := []colVal{}
	status := ""
	if in.Status != nil {
		if !OneOf(*in.Status, ValidQuestionStatus) {
			return nil, fmt.Errorf("status must be one of %s", strings.Join(ValidQuestionStatus, ", "))
		}
		status = *in.Status
		out = append(out, colVal{"status", status})
	}
	if in.Answer != nil {
		out = append(out, colVal{"answer", richtext.Sanitize(*in.Answer)})
	}
	switch status {
	case "answered":
		out = append(out, colVal{"answered_at", time.Now()}, colVal{"answered_by", u.ID})
	case "open", "deferred":
		out = append(out, colVal{"answered_at", nil}, colVal{"answered_by", nil})
	}
	return out, nil
}

func (s *Store) DeleteQuestion(ctx context.Context, u User, pocID, questionID string) error {
	return s.deleteScoped(ctx, u, pocID, "open_questions", questionID)
}
