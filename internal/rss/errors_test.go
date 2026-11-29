package rss

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestReadErrorComposition(t *testing.T) {
	ctx := context.Background()
	_, err := NewReader().Read(ctx, "https://example.com/feed", 0)
	if !errors.Is(err, ErrRead) || !errors.Is(err, ErrInvalidLimit) {
		t.Fatalf("got %v, want ErrRead and ErrInvalidLimit", err)
	}
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte("invalid feed"))
			}))
			defer server.Close()
			_, err := NewReader().Read(ctx, server.URL, 1)
			if !errors.Is(err, ErrRead) {
				t.Fatalf("got %v, want ErrRead", err)
			}
			if status != http.StatusOK && !errors.Is(err, ErrHTTPStatus) {
				t.Fatalf("got %v, want ErrHTTPStatus", err)
			}
		})
	}
}

func TestReadPreservesContextAndTransportErrors(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	for _, tt := range []struct {
		ctx   context.Context
		cause error
	}{{canceled, context.Canceled}, {expired, context.DeadlineExceeded}} {
		_, err := NewReader().Read(tt.ctx, "https://example.com/feed", 1)
		var transport *url.Error
		if !errors.Is(err, ErrRead) || !errors.Is(err, tt.cause) || !errors.As(err, &transport) {
			t.Fatalf("got %v, want ErrRead, %v and *url.Error", err, tt.cause)
		}
	}
}
