package editor

import (
	"context"

	"github.com/jzes/InkFeed/internal/news"
)

// Reader collects articles from a source URL.
type Reader interface {
	Read(context.Context, string, int) ([]news.News, error)
}

// Designer prepares the document that will be printed.
type Designer interface {
	Design([]news.News) (string, error)
}

// Printer renders a document into a PDF at the requested path.
type Printer interface {
	Print(context.Context, string, string) error
}

// Deliverer sends an edition that has already been produced.
type Deliverer interface {
	Send(context.Context, string) error
}
