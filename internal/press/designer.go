package press

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"strings"

	"github.com/jzes/InkFeed/internal/news"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Designer prepares articles for a Kindle-sized edition.
type Designer struct{}

func (d *Designer) Design(articles []news.News) (string, error) {
	if len(articles) == 0 {
		return "", fmt.Errorf("%w: %w", ErrDesign, ErrNoArticles)
	}

	selected := d.cleanArticles(articles)

	tmpl, err := template.New("edition").Parse(editionHTML)
	if err != nil {
		return "", fmt.Errorf("%w: parse edition template: %w", ErrDesign, err)
	}

	var output bytes.Buffer
	err = tmpl.Execute(&output, selected)
	if err != nil {
		return "", fmt.Errorf("%w: execute edition template: %w", ErrDesign, err)
	}

	return output.String(), nil
}

func (d *Designer) cleanArticles(articles []news.News) []news.News {
	selected := make([]news.News, len(articles))
	for i := range selected {
		selected[i] = articles[i]
		selected[i].Summary = plainText(articles[i].Summary)
		selected[i].Content = plainText(articles[i].Content)
		if selected[i].Content == "" {
			selected[i].Content = selected[i].Summary
		}
	}
	return selected
}

// Feed markup is treated as text, never as trusted HTML.
func plainText(value string) string {
	doc, err := html.Parse(strings.NewReader(value))
	if err != nil {
		return ""
	}
	var text strings.Builder
	extractText(doc, &text)
	return strings.TrimSpace(text.String())
}

func extractText(node *html.Node, text *strings.Builder) {
	if node.Type == html.ElementNode {
		switch node.DataAtom {
		case atom.Script, atom.Style, atom.Iframe:
			return
		case atom.Br, atom.H1, atom.H2, atom.H3:
			text.WriteByte('\n')
		default:
			if needsSurroundingLineBreaks(node.DataAtom) {
				text.WriteByte('\n')
			}
		}
	}
	if node.Type == html.TextNode {
		text.WriteString(node.Data)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		extractText(child, text)
	}
	if node.Type == html.ElementNode && needsSurroundingLineBreaks(node.DataAtom) {
		text.WriteByte('\n')
	}
}

// needsSurroundingLineBreaks identifies tags separated by line breaks before and after their content.
func needsSurroundingLineBreaks(tag atom.Atom) bool {
	switch tag {
	case atom.P, atom.Div, atom.Li:
		return true
	default:
		return false
	}
}

//go:embed assets/paginate.js
var paginateJS string

//go:embed assets/edition.html
var editionHTML string
