package markdown

import (
	"bytes"
	"html"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	nethtml "golang.org/x/net/html"
)

func convert(t *testing.T, in string) string {
	t.Helper()
	got, err := FromHTML(in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFromHTML(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain text", "Just a great record.", "Just a great record."},
		{"paragraphs", "<p>One</p><p>Two</p>", "One\n\nTwo"},
		{"line break", "One<br>Two<br/>Three", "One  \nTwo  \nThree"},
		{"double line break", "One<br><br>Two", "One\n\nTwo"},
		{"bold and italic", "<b>a</b> <strong>b</strong> <i>c</i> <em>d</em>", "**a** **b** *c* *d*"},
		{"nested emphasis", "<p><strong>very <em>good</em></strong></p>", "**very *good***"},
		{"link", `<a href="https://example.com/a?b=1&amp;c=2">site</a>`, "[site](https://example.com/a?b=1&c=2)"},
		{"unordered list", "<ul><li>a</li><li>b</li></ul>", "- a\n- b"},
		{"ordered list", "<ol><li>a</li><li>b</li></ol>", "1. a\n2. b"},
		{"nested list", "<ul><li>a<ul><li>b</li></ul></li></ul>", "- a\n  \n  - b"},
		{"heading", "<h2>Title</h2><p>Text</p>", "## Title\n\nText"},
		{"blockquote", "<blockquote><p>a</p><p>b</p></blockquote>", "> a\n> \n> b"},
		{"entities", "Simon &amp; Garfunkel &eacute; &#8217; &quot;x&quot;", "Simon & Garfunkel é ’ \"x\""},
		{"unicode", "<p>日本語 Björk 🎸</p>", "日本語 Björk 🎸"},
		{"nested unknown tags", `<div><span style="color:red"><font>a <b>b</b></font></span></div>`, "a **b**"},
		{"unclosed tags", "<p>a <b>b", "a **b**"},
		{"script", "a<script>alert(1)</script>b", "ab"},
		{"style", "<style>p{color:red}</style>a", "a"},
		{"event handler", `<p onclick="alert(1)">a</p>`, "a"},
		{"javascript link", `<a href="javascript:alert(1)">a</a>`, "a"},
		{"comment", "a<!-- hidden -->", "a"},
		{"whitespace collapses as in a browser", "a\n\n  b\tc", "a b c"},
		{"entity in code", "<code>&amp;amp; *a*</code>", "`&amp; *a*`"},
		{"centered blocks", "<center>a</center><center>b</center>", "a\n\nb"},
		{"table cells", "<table><tr><td>a</td><td>b</td></tr></table>", "a\n\nb"},
		{"adjacent lists", "<ul><li>a</li></ul><ol><li>b</li></ol>", "- a\n\n1. b"},
		{"image", `<img src="https://example.com/a.png" alt="pic">`, "![pic](https://example.com/a.png)"},
		{"empty", "", ""},
		{"zero-width characters", "<p>\u200b\ufeff</p>", ""},
		{"whitespace", " \n\t ", ""},
		{"empty tags", "<p><br></p><p>&nbsp;</p><div></div>", ""},
		{"only a script", "<script>alert(1)</script>", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := convert(t, tt.in); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func renderedText(t *testing.T, md string) (text string, tags []string) {
	t.Helper()
	var buf bytes.Buffer
	if err := goldmark.Convert([]byte(md), &buf); err != nil {
		t.Fatal(err)
	}
	doc, err := nethtml.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for n := range doc.Descendants() {
		switch n.Type {
		case nethtml.TextNode:
			sb.WriteString(n.Data)
		case nethtml.ElementNode:
			if n.Data != "html" && n.Data != "head" && n.Data != "body" {
				tags = append(tags, n.Data)
			}
		}
	}
	return strings.TrimSpace(sb.String()), tags
}

func TestMarkdownSyntaxInTextStaysLiteral(t *testing.T) {
	for _, text := range []string{
		"*not italic* and **not bold**",
		"*a* b* c* *d*",
		"a *b* c **d* e**",
		"_a_ b_ _c__ d_",
		"[a] (b) [c](d) [e",
		"_not italic_ and __not bold__",
		"snake_case_name",
		"5 * 3 * 2",
		"# not a heading",
		"#1 album",
		"- not a list",
		"+ not a list",
		"* not a list",
		"1. not a list",
		"1) not a list",
		"1999. What a year",
		"> not a quote",
		"`not code`",
		"```",
		"~~~",
		"---",
		"***",
		"___",
		"[not](a-link)",
		"![not](an-image)",
		"[not]: https://example.com",
		`back\slash \* and \\`,
		"<b>not a tag</b>",
		"<https://example.com>",
		"&amp; is an entity",
		"&copy; 2020",
		"&#42;",
		"a < b > c",
		"100% !",
		"~~x~~ | y |",
		"ends with a backslash \\",
	} {
		for _, wrap := range []string{"%", "<p>%</p>", "<div><b></b>%</div>"} {
			in := strings.Replace(wrap, "%", html.EscapeString(text), 1)
			md := convert(t, in)
			got, tags := renderedText(t, md)
			if got != text || strings.Join(tags, " ") != "p" {
				t.Errorf("%q became %q, which renders as %q with tags %v", in, md, got, tags)
			}
		}
	}
}

func TestMarkdownSyntaxAfterLineBreakStaysLiteral(t *testing.T) {
	for _, text := range []string{"# a", "- a", "+ a", "* a", "1. a", "1) a", "> a", "---", "===", "-", "=", "```", "~~~"} {
		md := convert(t, "<p>first<br>"+html.EscapeString(text)+"</p>")
		got, tags := renderedText(t, md)
		if got != "first\n"+text || strings.Join(tags, " ") != "p br" {
			t.Errorf("%q became %q, which renders as %q with tags %v", text, md, got, tags)
		}
	}
}
