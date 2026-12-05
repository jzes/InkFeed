package news

import "time"

// News represents an article collected from a news source.
type News struct {
	Title       string
	URL         string
	Source      string
	Summary     string
	Content     string
	PublishedAt time.Time
}
