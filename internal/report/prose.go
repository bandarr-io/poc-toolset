package report

import (
	stdhtml "html"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
)

// prosePart is a run of description/demo-plan text. URL is empty for plain
// text. Legacy rows are markdown links plus bare http(s) URLs — the same
// rules as web/src/prose.ts. New rows are a small HTML allowlist; those go
// through richtext.HTMLToPDF instead of splitProse.
type prosePart struct {
	Text string
	URL  string
}

func splitProse(s string) []prosePart {
	var out []prosePart
	i := 0
	for i < len(s) {
		if p, n := mdLinkAt(s, i); n > 0 {
			out = append(out, p)
			i += n
			continue
		}
		if p, n := bareURLAt(s, i); n > 0 {
			out = append(out, p)
			i += n
			continue
		}
		j := i + 1
		for j < len(s) {
			if s[j] == '[' || strings.HasPrefix(s[j:], "http") {
				break
			}
			j++
		}
		out = append(out, prosePart{Text: s[i:j]})
		i = j
	}
	return mergeProse(out)
}

func mergeProse(parts []prosePart) []prosePart {
	if len(parts) == 0 {
		return parts
	}
	out := []prosePart{parts[0]}
	for _, p := range parts[1:] {
		last := &out[len(out)-1]
		if last.URL == "" && p.URL == "" {
			last.Text += p.Text
			continue
		}
		out = append(out, p)
	}
	return out
}

func mdLinkAt(s string, i int) (prosePart, int) {
	if i >= len(s) || s[i] != '[' {
		return prosePart{}, 0
	}
	rb := strings.IndexByte(s[i+1:], ']')
	if rb < 0 {
		return prosePart{}, 0
	}
	rb += i + 1 // index of ]
	if rb == i+1 || rb+1 >= len(s) || s[rb+1] != '(' {
		return prosePart{}, 0
	}
	re := strings.IndexByte(s[rb+2:], ')')
	if re < 0 {
		return prosePart{}, 0
	}
	re += rb + 2 // index of )
	text := s[i+1 : rb]
	href := s[rb+2 : re]
	if !safeURL(href) {
		return prosePart{}, 0
	}
	return prosePart{Text: text, URL: href}, re + 1 - i
}

func bareURLAt(s string, i int) (prosePart, int) {
	if !canStartURL(s, i) {
		return prosePart{}, 0
	}
	rest := s[i:]
	if !strings.HasPrefix(rest, "https://") && !strings.HasPrefix(rest, "http://") {
		return prosePart{}, 0
	}
	end := i
	for end < len(s) {
		c := s[end]
		if c <= ' ' || c == '<' || c == '>' || c == '[' || c == ']' || c == '(' || c == ')' {
			break
		}
		end++
	}
	url := s[i:end]
	for url != "" {
		last, _ := utf8.DecodeLastRuneInString(url)
		if !strings.ContainsRune(".,;:!?", last) {
			break
		}
		url = strings.TrimSuffix(url, string(last))
	}
	if !safeURL(url) {
		return prosePart{}, 0
	}
	return prosePart{Text: url, URL: url}, len(url)
}

func canStartURL(s string, i int) bool {
	if i == 0 {
		return true
	}
	c := s[i-1]
	return c == ' ' || c == '\t' || c == '\n' || c == '(' || c == '<'
}

func safeURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return u.Opaque != "" || u.Path != ""
	default:
		return false
	}
}

// toPDFHTML is the subset fpdf HTMLBasic can draw: b, i, u, a, br.
// HTML rows convert; markdown/plain text become the same tags so one writer
// handles both.
func toPDFHTML(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if basic, ok := richtext.HTMLToPDF(s); ok {
		return basic
	}
	var b strings.Builder
	for _, p := range splitProse(s) {
		text := stdhtml.EscapeString(p.Text)
		text = strings.ReplaceAll(text, "\n", "<br>")
		if p.URL != "" {
			b.WriteString(`<a href="`)
			b.WriteString(stdhtml.EscapeString(p.URL))
			b.WriteString(`">`)
			b.WriteString(text)
			b.WriteString("</a>")
			continue
		}
		b.WriteString(text)
	}
	return b.String()
}
