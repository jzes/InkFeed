package press

import (
	"strings"
	"testing"
	"time"

	"github.com/jzes/InkFeed/internal/news"
)

func TestDesignerDesign(t *testing.T) {
	articles := []news.News{
		{Title: "First <headline>", Summary: "<p>Summary &amp; details</p>", Content: "<p>Full article</p><script>alert(1)</script>", PublishedAt: time.Date(2026, time.November, 15, 8, 0, 0, 0, time.UTC)},
		{Title: "Second", Summary: "Fallback text"},
		{Title: "Third"},
		{Title: "Fourth"},
	}
	document, err := (&Designer{}).Design(articles)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"First &lt;headline&gt;", "Summary &amp; details", "Full article", "Fourth", `<div class="body">Fallback text</div>`} {
		if !strings.Contains(document, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	for _, unwanted := range []string{"alert(1)", "<headline>"} {
		if strings.Contains(document, unwanted) {
			t.Errorf("HTML contains %q", unwanted)
		}
	}
	if strings.Count(document, `<template class="article"`) != len(articles) {
		t.Error("expected all supplied articles")
	}
	cover, _, _ := strings.Cut(document, `<template class="article"`)
	if !strings.Contains(cover, `<time datetime="2026-11-15">15/11/2026</time>`) {
		t.Error("cover missing publication date")
	}
	if strings.Count(cover, "<time ") != 1 || strings.Contains(cover, "01/01/0001") {
		t.Error("cover should omit missing publication dates")
	}
	if articles[0].Content != "<p>Full article</p><script>alert(1)</script>" {
		t.Error("original article was modified")
	}
}

func TestDesignerEmptyEdition(t *testing.T) {
	if _, err := (&Designer{}).Design(nil); err == nil {
		t.Fatal("expected an error for an empty edition")
	}
}
