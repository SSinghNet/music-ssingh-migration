package markdown

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

var (
	policy        = newPolicy()
	conv          = newConverter()
	literalEntity = regexp.MustCompile(`&(#[0-9]{1,7};|#[xX][0-9a-fA-F]{1,6};|[A-Za-z][A-Za-z0-9]*;)`)
)

func newPolicy() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowElements("center")
	return p
}

func newConverter() *converter.Converter {
	c := converter.NewConverter(converter.WithPlugins(
		base.NewBasePlugin(),
		commonmark.NewCommonmarkPlugin(commonmark.WithListEndComment(false)),
	))
	for _, tag := range []string{"center", "td", "th"} {
		c.Register.TagType(tag, converter.TagTypeBlock, converter.PriorityStandard)
	}
	c.Register.PreRenderer(func(_ converter.Context, doc *html.Node) { keepEntitiesLiteral(doc) }, converter.PriorityStandard)
	return c
}

func keepEntitiesLiteral(n *html.Node) {
	if n.Type == html.ElementNode && (n.Data == "code" || n.Data == "pre") {
		return
	}
	if n.Type == html.TextNode {
		n.Data = literalEntity.ReplaceAllString(n.Data, "&amp;$1")
	}
	for child := range n.ChildNodes() {
		keepEntitiesLiteral(child)
	}
}

func isBlank(r rune) bool { return unicode.IsSpace(r) || r == '\u200b' || r == '\ufeff' }

func FromHTML(source string) (string, error) {
	md, err := conv.ConvertString(policy.Sanitize(source))
	if err != nil {
		return "", err
	}
	return strings.TrimFunc(md, isBlank), nil
}
