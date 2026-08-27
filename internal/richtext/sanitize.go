// Package richtext sanitizes the HTML stored in requirement description,
// demo plan, and internal notes. Plain text and markdown links pass through
// unchanged so existing rows keep working until they are next edited.
package richtext

import (
	"bytes"
	stdhtml "html"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var htmlTagRe = regexp.MustCompile(`(?i)<(p|br|div|strong|em|b|i|u|s|a|ul|ol|li|span|h[1-6])\b`)

var tagRe = regexp.MustCompile(`<[^>]+>`)

func LooksLikeHTML(s string) bool {
	return htmlTagRe.MatchString(s)
}

var allowed = map[string]bool{
	"p": true, "br": true, "strong": true, "b": true, "em": true, "i": true,
	"u": true, "s": true, "a": true, "ul": true, "ol": true, "li": true,
}

var drop = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true, "embed": true,
	"form": true, "input": true, "textarea": true, "button": true, "img": true,
	"svg": true, "video": true, "audio": true, "link": true, "meta": true,
	"base": true, "applet": true, "frame": true, "frameset": true, "noscript": true,
}

// Sanitize keeps a small allowlist of tags so a crafted API write cannot
// smuggle a script into the customer-facing report or the SPA. Non-HTML
// strings (legacy plain text and markdown links) are returned as-is.
func Sanitize(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if !LooksLikeHTML(s) {
		return s
	}
	nodes := fragment(s)
	if nodes == nil {
		return strings.TrimSpace(tagRe.ReplaceAllString(s, ""))
	}
	var b bytes.Buffer
	for _, n := range nodes {
		writeSanitized(&b, n)
	}
	out := strings.TrimSpace(b.String())
	if visibleText(out) == "" {
		return ""
	}
	return out
}

func fragment(s string) []*html.Node {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return nil
	}
	body := findBody(doc)
	if body == nil {
		return nil
	}
	var out []*html.Node
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

func findBody(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "body" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findBody(c); found != nil {
			return found
		}
	}
	return nil
}

func tagName(n *html.Node) string {
	return strings.ToLower(n.Data)
}

func writeSanitized(b *bytes.Buffer, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(stdhtml.EscapeString(n.Data))
	case html.ElementNode:
		tag := tagName(n)
		if drop[tag] {
			return
		}
		if !allowed[tag] {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				writeSanitized(b, c)
			}
			return
		}
		if tag == "br" {
			b.WriteString("<br>")
			return
		}
		if tag == "a" {
			href := SafeHref(attr(n, "href"))
			if href == "" {
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					writeSanitized(b, c)
				}
				return
			}
			b.WriteString(`<a href="`)
			b.WriteString(stdhtml.EscapeString(href))
			b.WriteString(`" target="_blank" rel="noopener noreferrer">`)
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				writeSanitized(b, c)
			}
			b.WriteString("</a>")
			return
		}
		b.WriteByte('<')
		b.WriteString(tag)
		b.WriteByte('>')
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			writeSanitized(b, c)
		}
		b.WriteString("</")
		b.WriteString(tag)
		b.WriteByte('>')
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func visibleText(s string) string {
	t := tagRe.ReplaceAllString(s, "")
	t = strings.ReplaceAll(t, "&nbsp;", " ")
	return strings.TrimSpace(stdhtml.UnescapeString(t))
}

// SafeHref allows http, https, and mailto. javascript: and data: come out empty.
func SafeHref(raw string) string {
	t := strings.TrimSpace(raw)
	u, err := url.Parse(t)
	if err != nil || u.Scheme == "" {
		return ""
	}
	switch u.Scheme {
	case "http", "https":
		if u.Host == "" {
			return ""
		}
		return u.String()
	case "mailto":
		if u.Opaque == "" && u.Path == "" {
			return ""
		}
		return u.String()
	default:
		return ""
	}
}

// HTMLToPDF converts stored HTML into the subset fpdf's HTMLBasic writer
// understands (b, i, u, a, br). ok is false when s is plain text or markdown.
func HTMLToPDF(s string) (string, bool) {
	if !LooksLikeHTML(s) {
		return "", false
	}
	clean := Sanitize(s)
	if clean == "" {
		return "", true
	}
	nodes := fragment(clean)
	if nodes == nil {
		return stdhtml.EscapeString(visibleText(clean)), true
	}
	var b bytes.Buffer
	for _, n := range nodes {
		writePDF(&b, n)
	}
	return strings.TrimSpace(b.String()), true
}

func writePDF(b *bytes.Buffer, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		b.WriteString(stdhtml.EscapeString(n.Data))
	case html.ElementNode:
		tag := tagName(n)
		switch tag {
		case "br":
			b.WriteString("<br>")
		case "strong", "b":
			wrapPDF(b, "b", n)
		case "em", "i":
			wrapPDF(b, "i", n)
		case "u":
			wrapPDF(b, "u", n)
		case "a":
			href := SafeHref(attr(n, "href"))
			if href == "" {
				writePDFChildren(b, n)
				return
			}
			b.WriteString(`<a href="`)
			b.WriteString(stdhtml.EscapeString(href))
			b.WriteString(`">`)
			writePDFChildren(b, n)
			b.WriteString("</a>")
		case "li":
			b.WriteString("<br>• ")
			writePDFChildren(b, n)
		case "p", "div":
			writePDFChildren(b, n)
			b.WriteString("<br>")
		default:
			writePDFChildren(b, n)
		}
	}
}

func wrapPDF(b *bytes.Buffer, tag string, n *html.Node) {
	b.WriteByte('<')
	b.WriteString(tag)
	b.WriteByte('>')
	writePDFChildren(b, n)
	b.WriteString("</")
	b.WriteString(tag)
	b.WriteByte('>')
}

func writePDFChildren(b *bytes.Buffer, n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writePDF(b, c)
	}
}
