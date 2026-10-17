package twenty

import (
	"context"
	"os"
	"testing"
)

// TestLiveReads exercises the read queries against a real Twenty. It skips
// unless TWENTY_LIVE_URL and TWENTY_LIVE_KEY are set, and it never writes:
// RecordOutcome is deliberately not called here. It logs counts only, never
// transcript text.
func TestLiveReads(t *testing.T) {
	url, key := os.Getenv("TWENTY_LIVE_URL"), os.Getenv("TWENTY_LIVE_KEY")
	if url == "" || key == "" {
		t.Skip("TWENTY_LIVE_URL / TWENTY_LIVE_KEY not set")
	}
	c := New(url, key)
	ctx := context.Background()

	every, err := c.SearchEvaluations(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("empty search lists %d evaluations", len(every))

	hits, err := c.SearchEvaluations(ctx, os.Getenv("TWENTY_LIVE_QUERY"))
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("search returned nothing")
	}
	cx, err := c.Context(ctx, hits[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	withTranscript := []string{}
	attendees := 0
	for _, call := range cx.Calls {
		attendees += len(call.Attendees)
		if call.HasTranscript {
			withTranscript = append(withTranscript, call.ID)
		}
	}
	t.Logf("evaluation %q opp %q stage %s: %d roles, %d calls (%d with transcript, %d attendees), %d claims, %d signals",
		cx.Evaluation.Name, cx.Evaluation.Opportunity.Name, cx.Evaluation.Opportunity.Stage,
		len(cx.Roles), len(cx.Calls), len(withTranscript), attendees, len(cx.Claims), len(cx.Signals))
	if len(withTranscript) > 3 {
		withTranscript = withTranscript[:3]
	}
	tx, err := c.Transcripts(ctx, withTranscript)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("transcripts loaded in Twenty: %d of %d asked", len(tx), len(withTranscript))

	if _, err := c.Context(ctx, "6f1c2a9e-3b7d-4e2f-9a1b-5c8d7e6f4a3b"); err != ErrNotFound {
		t.Fatalf("missing evaluation: want ErrNotFound, got %v", err)
	}
}

func TestMalformedIDIsNotFound(t *testing.T) {
	c := New("http://127.0.0.1:1", "unused")
	if _, err := c.Context(context.Background(), "not-a-uuid"); err != ErrNotFound {
		t.Fatalf("want ErrNotFound without a network call, got %v", err)
	}
}
