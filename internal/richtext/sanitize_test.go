package richtext

import (
	"strings"
	"testing"
)

func TestSanitizeLeavesPlainText(t *testing.T) {
	in := "Sub-second search across 2TB — see the [docs](https://www.elastic.co/guide)."
	if got := Sanitize(in); got != in {
		t.Fatalf("plain text must pass through, got %q", got)
	}
}

func TestSanitizeStripsScriptsAndBadHrefs(t *testing.T) {
	in := `<p>ok</p><script>alert(1)</script><a href="javascript:alert(1)">x</a>` +
		`<a href="https://www.elastic.co/guide">docs</a>`
	got := Sanitize(in)
	if !LooksLikeHTML(got) {
		t.Fatalf("expected HTML back, got %q", got)
	}
	if strings.Contains(got, "<script") || strings.Contains(got, "javascript:") {
		t.Fatalf("dangerous markup survived: %q", got)
	}
	if !strings.Contains(got, "https://www.elastic.co/guide") || !strings.Contains(got, "docs") {
		t.Fatalf("safe link was dropped: %q", got)
	}
	if !strings.Contains(got, `target="_blank"`) {
		t.Fatalf("safe links should open in a new tab: %q", got)
	}
}

func TestSanitizeEmptyParagraphs(t *testing.T) {
	if got := Sanitize("<p></p>"); got != "" {
		t.Fatalf("empty HTML should persist as empty, got %q", got)
	}
	if got := Sanitize("<p><br></p>"); got != "" {
		t.Fatalf("blank editor HTML should persist as empty, got %q", got)
	}
}

func TestSafeHref(t *testing.T) {
	if SafeHref("javascript:alert(1)") != "" {
		t.Fatal("javascript: must be rejected")
	}
	if SafeHref("data:text/html,x") != "" {
		t.Fatal("data: must be rejected")
	}
	if SafeHref("https://example.com/a") == "" {
		t.Fatal("https should pass")
	}
}

func TestHTMLToPDF(t *testing.T) {
	basic, ok := HTMLToPDF(`<p>See the <strong>docs</strong> at <a href="https://www.elastic.co/guide">elastic</a>.</p>`)
	if !ok {
		t.Fatal("HTML should convert")
	}
	if !strings.Contains(basic, "<b>docs</b>") {
		t.Fatalf("strong should become b, got %q", basic)
	}
	if !strings.Contains(basic, `href="https://www.elastic.co/guide"`) {
		t.Fatalf("href missing: %q", basic)
	}
	if _, isHTML := HTMLToPDF("plain [docs](https://x.com)"); isHTML {
		t.Fatal("markdown is not HTML")
	}
}
