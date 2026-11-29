package rss

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReaderRead(t *testing.T) {
	tests := []struct {
		name string
		feed string
	}{
		{
			name: "RSS",
			feed: `<?xml version="1.0"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
  <channel>
    <title>Example</title><link>https://example.com</link><description>News</description>
    <item>
      <title>Article</title><link>https://example.com/article</link>
      <description>Summary</description><content:encoded><![CDATA[<p>Content</p>]]></content:encoded>
      <pubDate>Mon, 02 Jan 2006 15:04:05 GMT</pubDate>
    </item>
  </channel>
</rss>`,
		},
		{
			name: "Atom",
			feed: `<?xml version="1.0"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Example</title><id>https://example.com</id><updated>2006-01-02T15:04:05Z</updated>
  <entry>
    <title>Article</title><id>https://example.com/article</id>
    <link href="https://example.com/article"/>
    <summary>Summary</summary><content type="html">&lt;p&gt;Content&lt;/p&gt;</content>
    <published>2006-01-02T15:04:05Z</published><updated>2006-01-02T15:04:05Z</updated>
  </entry>
</feed>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/xml")
				_, _ = w.Write([]byte(tt.feed))
			}))
			defer server.Close()

			articles, err := NewReader().Read(context.Background(), server.URL, 3)
			if err != nil {
				t.Fatal(err)
			}
			if len(articles) != 1 {
				t.Fatalf("got %d articles, want 1", len(articles))
			}
			article := articles[0]
			if article.Title != "Article" || article.URL != "https://example.com/article" || article.Source != "Example" || article.Summary != "Summary" || article.Content != "<p>Content</p>" {
				t.Fatalf("unexpected article: %+v", article)
			}
			wantDate := time.Date(2006, time.January, 2, 15, 4, 5, 0, time.UTC)
			if !article.PublishedAt.Equal(wantDate) {
				t.Fatalf("got date %v, want %v", article.PublishedAt, wantDate)
			}
		})
	}
}

func TestReaderReadError(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte("invalid feed"))
			}))
			defer server.Close()

			_, err := NewReader().Read(context.Background(), server.URL, 3)
			if err == nil {
				t.Fatal("expected an error")
			}
			if status != http.StatusOK && !strings.Contains(err.Error(), "HTTP 500") {
				t.Fatalf("expected HTTP status error, got %v", err)
			}
		})
	}
}

func TestReaderReadCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := NewReader().Read(ctx, "https://example.com/feed", 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestReaderReadInvalidURL(t *testing.T) {
	if _, err := NewReader().Read(context.Background(), "://invalid", 3); err == nil {
		t.Fatal("expected an error for invalid URL")
	}
}

func TestReaderReadLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<rss version="2.0"><channel><title>Example</title>`)
		for i := range 5 {
			_, _ = fmt.Fprintf(w, "<item><title>Article %d</title></item>", i)
		}
		_, _ = fmt.Fprint(w, "</channel></rss>")
	}))
	defer server.Close()
	for _, limit := range []int{1, 3, 5, 10} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			articles, err := NewReader().Read(context.Background(), server.URL, limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(articles) != min(limit, 5) {
				t.Fatalf("got %d articles, want %d", len(articles), min(limit, 5))
			}
			for i, article := range articles {
				if article.Title != fmt.Sprintf("Article %d", i) {
					t.Fatalf("unexpected article order: %+v", articles)
				}
			}
		})
	}
}

func TestReaderReadInvalidLimit(t *testing.T) {
	for _, limit := range []int{0, -1} {
		if _, err := NewReader().Read(context.Background(), "https://example.com/feed", limit); err == nil {
			t.Fatalf("expected an error for limit %d", limit)
		}
	}
}
