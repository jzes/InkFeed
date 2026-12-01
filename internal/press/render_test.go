package press

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/jzes/InkFeed/internal/news"
)

func TestPrintCanceledDuringRendering(t *testing.T) {
	browserContext, closeBrowser := context.WithTimeout(context.Background(), time.Minute)
	defer closeBrowser()
	browser, err := NewBrowser(browserContext, browserPath(t))
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	printer := New(browser)
	renderStarted := make(chan struct{})
	var once sync.Once
	// An intentional busy script keeps navigation pending until cancellation.
	// Observe its URL through the browser, without depending on timers or HTTP.
	document := `<html><body><script>while (true) {}</script></body></html>`
	documentURL := "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte(document))
	chromedp.ListenBrowser(browser.ctx, func(event any) {
		if changed, ok := event.(*target.EventTargetInfoChanged); ok && changed.TargetInfo.URL == documentURL {
			once.Do(func() { close(renderStarted) })
		}
	})

	printContext, cancelPrint := context.WithCancel(browserContext)
	defer cancelPrint()
	output := filepath.Join(t.TempDir(), "canceled.pdf")
	result := make(chan error, 1)
	go func() { result <- printer.Print(printContext, document, output) }()
	select {
	case <-renderStarted:
		// The isolated tab has started loading the blocking document.
	case err := <-result:
		t.Fatalf("printing ended before the cancellation test: %v", err)
	case <-browserContext.Done():
		t.Fatal("rendering did not start")
	}
	cancelPrint()
	select {
	case err := <-result:
		if !errors.Is(err, ErrPrint) || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected print cancellation, got %v", err)
		}
	case <-browserContext.Done():
		t.Fatal("printing did not stop on cancellation")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled print created an output file: %v", err)
	}
	document, err = (&Designer{}).Design([]news.News{{Title: "Next edition", Content: "Browser is still usable."}})
	if err != nil {
		t.Fatal(err)
	}
	err = printer.Print(browserContext, document, filepath.Join(t.TempDir(), "next.pdf"))
	if err != nil {
		t.Fatalf("cancellation stopped the shared browser: %v", err)
	}
}

func TestPaginationEdgeCases(t *testing.T) {
	browserContext, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	browser, err := NewBrowser(browserContext, browserPath(t))
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	for _, test := range []struct {
		name     string
		articles []news.News
		wantErr  string
	}{
		{
			name: "long title and unbroken Unicode word",
			articles: []news.News{{
				Title: strings.Repeat("Título extenso ", 4), Source: "Fonte",
				Content: strings.Repeat("á😀", 1500),
			}},
		},
		{
			name:     "empty body",
			articles: []news.News{{Title: "Title only"}},
		},
		{
			name:     "heading without room for content",
			articles: []news.News{{Title: strings.Repeat("Título ", 200), Content: "Text"}},
			wantErr:  "Article heading leaves no room for content",
		},
		{
			name:     "cover overflow",
			articles: repeatedArticles(20),
			wantErr:  "Cover does not fit on one page",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			document, err := (&Designer{}).Design(test.articles)
			if err != nil {
				t.Fatal(err)
			}
			tabContext, closeTab := chromedp.NewContext(browser.ctx)
			defer closeTab()
			err = chromedp.Run(tabContext,
				chromedp.Navigate("data:text/html;base64,"+base64.StdEncoding.EncodeToString([]byte(document))),
				chromedp.Evaluate(paginateJS, nil))
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("got %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var layout struct {
				Text       string
				Pages      int
				References []string
				Overflow   bool
			}
			err = chromedp.Run(tabContext, chromedp.Evaluate(`({
				Text: Array.from(document.querySelectorAll('.page .body'), body => body.textContent).join(''),
				Pages: document.querySelectorAll('.page').length,
				References: Array.from(document.querySelectorAll('[data-reference]'), reference => reference.textContent),
				Overflow: Array.from(document.querySelectorAll('.space'), space => space.scrollHeight > space.clientHeight).some(Boolean)
			})`, &layout))
			if err != nil {
				t.Fatal(err)
			}
			if layout.Text != test.articles[0].Content || layout.Overflow || layout.References[0] != "Página 2" {
				t.Fatalf("unexpected layout: pages=%d references=%v overflow=%v text matches=%v",
					layout.Pages, layout.References, layout.Overflow, layout.Text == test.articles[0].Content)
			}
			if test.articles[0].Content != "" && layout.Pages <= 2 {
				t.Fatal("expected the unbroken word to span several pages")
			}
		})
	}
}

func repeatedArticles(count int) []news.News {
	articles := make([]news.News, count)
	for index := range articles {
		articles[index] = news.News{Title: fmt.Sprintf("Article %d", index), Summary: "Summary", Content: "Body"}
	}
	return articles
}
