package rss

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jzes/InkFeed/internal/news"
	"github.com/mmcdole/gofeed"
)

const feedDownloadTimeout = 15 * time.Second

// Reader reads RSS and Atom feeds.
type Reader struct {
	client *http.Client
}

var _ news.NewsReader = (*Reader)(nil)

func NewReader() *Reader {
	return &Reader{client: &http.Client{Timeout: feedDownloadTimeout}}
}

func (r *Reader) Read(ctx context.Context, sourceURL string, limit int) ([]news.News, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("%w %q: %w", ErrRead, sourceURL, ErrInvalidLimit)
	}
	var body io.ReadCloser
	body, err := r.download(ctx, sourceURL)
	if err != nil {
		return nil, fmt.Errorf("%w %q: %w", ErrRead, sourceURL, err)
	}
	defer body.Close()

	articles, err := r.parse(body, limit)
	if err != nil {
		return nil, fmt.Errorf("%w %q: parse feed: %w", ErrRead, sourceURL, err)
	}
	return articles, nil
}

// download returns the response body; the caller is responsible for closing it.
func (r *Reader) download(ctx context.Context, sourceURL string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create feed request %q: %w", sourceURL, err)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch feed %q: %w", sourceURL, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("fetch feed %q: %w: HTTP %s", sourceURL, ErrHTTPStatus, resp.Status)
	}
	return resp.Body, nil
}

func (r *Reader) parse(body io.Reader, limit int) ([]news.News, error) {
	feed, err := gofeed.NewParser().Parse(body)
	if err != nil {
		return nil, err
	}

	articles := make([]news.News, 0, min(limit, len(feed.Items)))
	for _, item := range feed.Items {
		if len(articles) == limit {
			break
		}
		article := news.News{
			Title:   item.Title,
			URL:     item.Link,
			Source:  feed.Title,
			Summary: item.Description,
			Content: item.Content,
		}
		if item.PublishedParsed != nil {
			article.PublishedAt = *item.PublishedParsed
		}
		articles = append(articles, article)
	}

	return articles, nil
}
