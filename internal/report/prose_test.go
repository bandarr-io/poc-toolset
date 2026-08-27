package report

import (
	"reflect"
	"testing"
)

func TestSplitProse(t *testing.T) {
	cases := []struct {
		in   string
		want []prosePart
	}{
		{"plain text", []prosePart{{Text: "plain text"}}},
		{
			"See the [docs](https://www.elastic.co/guide).",
			[]prosePart{
				{Text: "See the "},
				{Text: "docs", URL: "https://www.elastic.co/guide"},
				{Text: "."},
			},
		},
		{
			"Visit https://elastic.co for more.",
			[]prosePart{
				{Text: "Visit "},
				{Text: "https://elastic.co", URL: "https://elastic.co"},
				{Text: " for more."},
			},
		},
		{
			"[x](javascript:alert(1)) stays text",
			[]prosePart{{Text: "[x](javascript:alert(1)) stays text"}},
		},
		{"", nil},
	}
	for _, tc := range cases {
		got := splitProse(tc.in)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitProse(%q)\n got %#v\nwant %#v", tc.in, got, tc.want)
		}
	}
}

func TestSafeURLRejectsSchemes(t *testing.T) {
	if safeURL("javascript:alert(1)") {
		t.Fatal("javascript: must not be a link")
	}
	if safeURL("data:text/html,x") {
		t.Fatal("data: must not be a link")
	}
	if !safeURL("https://example.com/a") {
		t.Fatal("https should pass")
	}
}
