package press

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/jzes/InkFeed/internal/news"
)

func TestPressEmptyDocument(t *testing.T) {
	if err := (&Press{}).Print(context.Background(), "", "unused.pdf"); err == nil {
		t.Fatal("expected an error for empty HTML")
	}
}

func TestPaginationAndPDF(t *testing.T) {
	executable := browserPath(t)
	t.Logf("Browser executable: %s", executable)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	articles := []news.News{
		{Title: "Long article", Summary: strings.Repeat("Summary. ", 100), Content: strings.Repeat("A complete sentence with accents: notícias. ", 300)},
		{Title: "Second article", Summary: "Second summary"},
		{Title: "Third article", Summary: "Third summary"},
	}
	document, err := (&Designer{}).Design(articles)
	if err != nil {
		t.Fatal(err)
	}
	allocator, stop := chromedp.NewExecAllocator(ctx,
		append(chromedp.DefaultExecAllocatorOptions[:],
			chromedp.ExecPath(executable), chromedp.CombinedOutput(os.Stderr))...)
	defer stop()
	browser, closeBrowser := chromedp.NewContext(allocator, chromedp.WithDebugf(t.Logf))
	defer closeBrowser()
	t.Log("Starting browser")
	if err := chromedp.Run(browser); err != nil {
		t.Fatalf("start browser: %v", err)
	}
	t.Log("Loading edition HTML")
	if err := chromedp.Run(browser,
		chromedp.Navigate("data:text/html;base64,"+base64.StdEncoding.EncodeToString([]byte(document))),
	); err != nil {
		t.Fatalf("load edition HTML: %v", err)
	}
	t.Log("Paginating articles")
	if err := chromedp.Run(browser, chromedp.Evaluate(paginateJS, nil)); err != nil {
		t.Fatalf("paginate articles: %v", err)
	}
	type layout struct {
		Pages      int
		References []string
		Text       string
		Overflow   bool
	}
	var result layout
	t.Log("Checking page layout")
	err = chromedp.Run(browser, chromedp.Evaluate(`({
  Pages: document.querySelectorAll('.page').length,
  References: Array.from(document.querySelectorAll('[data-reference]'), el => el.textContent),
  Text: Array.from(document.querySelectorAll('.page .body'), el => el.textContent).join(' '),
  Overflow: Array.from(document.querySelectorAll('.space')).some(el => el.scrollHeight > el.clientHeight)
})`, &result))
	if err != nil {
		t.Fatalf("inspect page layout: %v", err)
	}
	if result.Pages <= 4 || result.Overflow {
		t.Fatalf("unexpected pagination: %+v", result)
	}
	if result.References[0] != "Página 2" || result.References[1] == "Página 3" {
		t.Fatalf("unexpected cover references: %v", result.References)
	}
	wantText := articles[0].Content + " " + articles[1].Summary + " " + articles[2].Summary
	if strings.Join(strings.Fields(result.Text), " ") != strings.Join(strings.Fields(wantText), " ") {
		t.Fatal("pagination lost or duplicated content")
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "chromium")
	if err := os.Symlink(executable, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tt := range []struct {
		name string
		path string
	}{
		{name: "explicit symlink", path: link},
		{name: "symlink name from PATH", path: "chromium"},
		{name: "automatic discovery"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			browser, err := NewBrowser(ctx, tt.path)
			if err != nil {
				t.Fatalf("initialize browser: %v", err)
			}
			defer browser.Close()
			printer := New(browser)
			output := filepath.Join(t.TempDir(), "edition.pdf")
			if err := printer.Print(ctx, document, output); err != nil {
				t.Fatalf("print PDF: %v", err)
			}
			pdf, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(pdf), "%PDF-") {
				t.Fatal("output is not a PDF")
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if err := printer.Print(canceled, document, output); !errors.Is(err, ErrPrint) || !errors.Is(err, context.Canceled) {
				t.Fatalf("expected ErrPrint and context.Canceled, got %v", err)
			}
			if err := printer.Print(ctx, document, output); err != nil {
				t.Fatalf("reuse browser for another edition: %v", err)
			}
			missingDir := filepath.Join(t.TempDir(), "missing", "edition.pdf")
			err = printer.Print(ctx, document, missingDir)
			var pathErr *os.PathError
			if !errors.Is(err, ErrPrint) || !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) {
				t.Fatalf("expected ErrPrint and original file error, got %v", err)
			}
			// Missing cover causes pagination to fail inside the browser.
			err = printer.Print(ctx, "<html><body></body></html>", output)
			if !errors.Is(err, ErrPrint) {
				t.Fatalf("expected ErrPrint for pagination failure, got %v", err)
			}
		})
	}
}

func browserPath(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{
		"google-chrome", "chromium", "chromium-browser",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	} {
		if path, err := exec.LookPath(candidate); err == nil {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				t.Fatalf("resolve browser executable %q: %v", path, err)
			}
			return resolved
		}
	}
	t.Skip("Chrome/Chromium not installed")
	return ""
}
