package editor

import (
	"errors"
	"fmt"

	"github.com/jzes/InkFeed/internal/news"
)

// Request describes the edition to produce, independently of its delivery.
type Request struct {
	FeedURLs    []string
	MaxArticles int
	OutputPath  string
}

// Edition contains the selected articles, the produced PDF and any feed failures.
// OutputPath is set only after the PDF has been successfully printed.
type Edition struct {
	Articles   []news.News
	OutputPath string
	FeedErrors []error
}

// Err reports feed failures, even when enough articles remained to produce a PDF.
func (edition Edition) Err() error {
	if len(edition.FeedErrors) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrIncompleteFeeds, errors.Join(edition.FeedErrors...))
}
