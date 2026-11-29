package news

import (
	"context"
	"time"
)

// News represents an article collected from a news source.
type News struct {
	Title       string
	URL         string
	Source      string
	Summary     string
	Content     string
	PublishedAt time.Time
}

// NewsReader reads articles from a source URL.
type NewsReader interface {
	Read(ctx context.Context, sourceURL string, limit int) ([]News, error)
}
