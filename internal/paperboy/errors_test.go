package paperboy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConfigErrorComposition(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Config)
		cause  error
	}{
		{"host", func(c *Config) { c.Host = "" }, ErrHostRequired},
		{"port", func(c *Config) { c.Port = -1 }, ErrInvalidPort},
		{"credentials", func(c *Config) { c.Password = "" }, ErrCredentialsRequired},
		{"sender", func(c *Config) { c.From = "invalid" }, ErrInvalidAddress},
		{"recipient", func(c *Config) { c.To = "invalid" }, ErrInvalidAddress},
		{"line break", func(c *Config) { c.From += "\r\n" }, ErrInvalidAddress},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := testConfig()
			tt.change(&config)
			_, err := New(config)
			if !errors.Is(err, ErrConfig) || !errors.Is(err, tt.cause) {
				t.Fatalf("got %v, want ErrConfig and %v", err, tt.cause)
			}
		})
	}
}

func TestSendErrorComposition(t *testing.T) {
	p, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "edition.pdf")
	err = p.Send(context.Background(), path)
	var pathErr *os.PathError
	if !errors.Is(err, ErrSend) || !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) {
		t.Fatalf("got %v, want ErrSend, os.ErrNotExist and *os.PathError", err)
	}
	if err := os.WriteFile(path, []byte("not a PDF"), 0600); err != nil {
		t.Fatal(err)
	}
	err = p.Send(context.Background(), path)
	if !errors.Is(err, ErrSend) || !errors.Is(err, ErrInvalidPDF) {
		t.Fatalf("got %v, want ErrSend and ErrInvalidPDF", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	for _, tt := range []struct {
		ctx   context.Context
		cause error
	}{{canceled, context.Canceled}, {expired, context.DeadlineExceeded}} {
		err := p.Send(tt.ctx, path)
		if !errors.Is(err, ErrSend) || !errors.Is(err, tt.cause) {
			t.Fatalf("got %v, want ErrSend and %v", err, tt.cause)
		}
	}
}
