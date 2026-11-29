package press

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPrintErrorComposition(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	for _, tt := range []struct {
		name     string
		ctx      context.Context
		document string
		cause    error
	}{
		{"empty document", context.Background(), "", ErrEmptyDocument},
		{"canceled", canceled, "<html></html>", context.Canceled},
		{"deadline exceeded", expired, "<html></html>", context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// These failures occur before a browser context is needed.
			err := New(&Browser{}).Print(tt.ctx, tt.document, "unused.pdf")
			if !errors.Is(err, ErrPrint) || !errors.Is(err, tt.cause) {
				t.Fatalf("got %v, want ErrPrint and %v", err, tt.cause)
			}
		})
	}
}

func TestDesignErrorComposition(t *testing.T) {
	_, err := (&Designer{}).Design(nil)
	if !errors.Is(err, ErrDesign) || !errors.Is(err, ErrNoArticles) {
		t.Fatalf("got %v, want ErrDesign and ErrNoArticles", err)
	}
}
