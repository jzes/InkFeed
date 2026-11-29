package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jzes/InkFeed/internal/news"
	"github.com/jzes/InkFeed/internal/paperboy"
	"github.com/jzes/InkFeed/internal/press"
	"github.com/jzes/InkFeed/internal/rss"
)

type sourceReaderFunc func(context.Context, string, int) ([]news.News, error)

func (read sourceReaderFunc) Read(ctx context.Context, sourceURL string, limit int) ([]news.News, error) {
	return read(ctx, sourceURL, limit)
}

func TestCollectSources(t *testing.T) {
	sourceFailure := errors.New("source unavailable")
	for _, test := range []struct {
		name    string
		failing bool
		calls   []string
		limits  []int
		titles  []string
	}{
		{"limit across feeds", false, []string{"first", "second"}, []int{3, 1}, []string{"first-0", "first-1", "second-0"}},
		{"continue after failure", true, []string{"first", "second", "third"}, []int{3, 3, 1}, []string{"second-0", "second-1", "third-0"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls []string
			var limits []int
			var contexts []context.Context
			reader := sourceReaderFunc(func(feedContext context.Context, sourceURL string, limit int) ([]news.News, error) {
				calls = append(calls, sourceURL)
				limits = append(limits, limit)
				contexts = append(contexts, feedContext)
				deadline, ok := feedContext.Deadline()
				if !ok || time.Until(deadline) > feedReadTimeout || time.Until(deadline) <= 0 {
					t.Fatal("feed context must have a live read timeout")
				}
				if test.failing && sourceURL == "first" {
					return nil, sourceFailure
				}
				var articles []news.News
				for index := range min(limit, 2) {
					articles = append(articles, news.News{Title: fmt.Sprintf("%s-%d", sourceURL, index)})
				}
				return articles, nil
			})
			var selected []news.News
			var err error
			captureStdout(t, func() {
				selected, err = collectSources(reader, []string{"first", "second", "third", "unused"}, 3)
			})
			if test.failing {
				if !errors.Is(err, errIncompleteFeeds) || !errors.Is(err, sourceFailure) {
					t.Fatalf("feed causes not preserved: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			var titles []string
			for _, article := range selected {
				titles = append(titles, article.Title)
			}
			if !reflect.DeepEqual(calls, test.calls) || !reflect.DeepEqual(limits, test.limits) || !reflect.DeepEqual(titles, test.titles) {
				t.Fatalf("got calls %v, limits %v, titles %v", calls, limits, titles)
			}
			for _, feedContext := range contexts {
				if !errors.Is(feedContext.Err(), context.Canceled) {
					t.Fatal("feed context was not released after reading")
				}
			}
		})
	}
}

func TestPrintArticlePreview(t *testing.T) {
	for _, test := range []struct {
		name    string
		article news.News
		want    string
	}{
		{
			name: "content and date",
			article: news.News{
				Title: "Title", Source: "Source", URL: "https://example.com",
				Content: strings.Repeat("á", 35), Summary: "unused",
				PublishedAt: time.Date(2026, time.November, 29, 8, 0, 0, 0, time.UTC),
			},
			want: "Fonte: Source\nTítulo: Title\nLink: https://example.com\nPublicado em: 2026-11-29T08:00:00Z\n" + strings.Repeat("á", 30) + "\n\n",
		},
		{
			name:    "summary without date",
			article: news.News{Title: "Title", Summary: "Fallback"},
			want:    "Fonte: \nTítulo: Title\nLink: \nFallback\n\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			output := captureStdout(t, func() { printArticlePreview(test.article) })
			if output != test.want {
				t.Fatalf("got %q, want %q", output, test.want)
			}
		})
	}
}

func TestRunEdition(t *testing.T) {
	executable := cliBrowserPath(t)
	for _, test := range []struct {
		name        string
		failedFeed  bool
		successFeed bool
		missingDir  bool
		failedSend  bool
		wantPDF     bool
		wantCauses  []error
	}{
		{name: "local PDF", successFeed: true, wantPDF: true},
		{name: "partial feeds still produce PDF", failedFeed: true, successFeed: true, wantPDF: true,
			wantCauses: []error{errIncompleteFeeds, rss.ErrRead, rss.ErrHTTPStatus}},
		{name: "all feeds fail", failedFeed: true,
			wantCauses: []error{errIncompleteFeeds, rss.ErrHTTPStatus, press.ErrDesign, press.ErrNoArticles}},
		{name: "feed and file errors", failedFeed: true, successFeed: true, missingDir: true,
			wantCauses: []error{errIncompleteFeeds, rss.ErrHTTPStatus, press.ErrPrint, os.ErrNotExist}},
		{name: "feed and sending errors", failedFeed: true, successFeed: true, failedSend: true, wantPDF: true,
			wantCauses: []error{errIncompleteFeeds, rss.ErrHTTPStatus, paperboy.ErrSend}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(serveTestFeed))
			defer server.Close()
			output := filepath.Join(t.TempDir(), "edition.pdf")
			if test.missingDir {
				output = filepath.Join(t.TempDir(), "missing", "edition.pdf")
			}
			args := []string{"-chrome", executable, "-output", output}
			t.Setenv("MAX_ARTICLES", "3")
			if test.failedSend {
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
				go rejectSMTPConnection(listener)
				t.Setenv("SMTP_HOST", "127.0.0.1")
				t.Setenv("SMTP_PORT", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
				t.Setenv("SMTP_USERNAME", "user")
				t.Setenv("SMTP_PASSWORD", "test-password")
				t.Setenv("SMTP_FROM", "sender@example.com")
				t.Setenv("KINDLE_EMAIL", "kindle@example.com")
				args = append(args, "-send")
			}
			if test.failedFeed {
				args = append(args, server.URL+"/failed")
			}
			if test.successFeed {
				args = append(args, server.URL+"/feed")
			}
			setCLIArgs(t, args)
			var runError error
			captureStdout(t, func() { runError = run() })
			if len(test.wantCauses) == 0 && runError != nil {
				t.Fatal(runError)
			}
			for _, cause := range test.wantCauses {
				if !errors.Is(runError, cause) {
					t.Fatalf("got %v, want cause %v", runError, cause)
				}
			}
			if test.missingDir {
				var pathError *os.PathError
				if !errors.As(runError, &pathError) {
					t.Fatalf("original file error lost: %v", runError)
				}
			}
			pdf, err := os.ReadFile(output)
			if test.wantPDF {
				if err != nil || !strings.HasPrefix(string(pdf), "%PDF-") {
					t.Fatalf("expected generated PDF, got %v", err)
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected output file: %v", err)
			}
		})
	}
}

func cliBrowserPath(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{
		"chromium", "google-chrome", "chromium-browser",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	} {
		path, err := exec.LookPath(candidate)
		if err == nil {
			return path
		}
	}
	t.Skip("Chrome/Chromium not installed")
	return ""
}

func serveTestFeed(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/failed" {
		http.Error(w, "feed unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprint(w, `<rss version="2.0"><channel><title>Source</title><item><title>Article</title><description>Notícias com acentos.</description></item></channel></rss>`)
}

func rejectSMTPConnection(listener net.Listener) {
	connection, err := listener.Accept()
	if err != nil {
		return
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprint(connection, "554 Delivery refused for test\r\n")
}

func setCLIArgs(t *testing.T, args []string) {
	t.Helper()
	oldFlags, oldArgs := flag.CommandLine, os.Args
	t.Cleanup(func() { flag.CommandLine, os.Args = oldFlags, oldArgs })
	flag.CommandLine = flag.NewFlagSet("inkfeed", flag.ContinueOnError)
	os.Args = append([]string{"inkfeed"}, args...)
}

func captureStdout(t *testing.T, action func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	original := os.Stdout
	os.Stdout = writer
	defer func() {
		os.Stdout = original
		writer.Close()
	}()
	output := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(reader)
		output <- string(data)
	}()
	action()
	writer.Close()
	return <-output
}
