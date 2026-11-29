package paperboy

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"os"
	"path/filepath"
	"testing"
)

func testConfig() Config {
	return Config{Host: "smtp.example.com", Username: "reader", Password: "secret", From: "reader@example.com", To: "reader@kindle.com"}
}

func TestNew(t *testing.T) {
	p, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	if p.config.Port != 587 {
		t.Fatal("expected default STARTTLS port 587")
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.Host = "" },
		func(c *Config) { c.Port = -1 },
		func(c *Config) { c.Port = 65536 },
		func(c *Config) { c.Username = "" },
		func(c *Config) { c.Password = "" },
		func(c *Config) { c.From = "invalid" },
		func(c *Config) { c.To = "invalid" },
		func(c *Config) { c.From = "reader@example.com\r\nBcc: other@example.com" },
	} {
		config := testConfig()
		change(&config)
		if _, err := New(config); err == nil {
			t.Error("expected invalid configuration to fail")
		}
	}
}

func TestMessageAttachment(t *testing.T) {
	p, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	pdf := []byte("%PDF-1.7\nexample edition\n")
	path := filepath.Join(t.TempDir(), "edition.pdf")
	if err := os.WriteFile(path, pdf, 0600); err != nil {
		t.Fatal(err)
	}
	message, err := p.message(path)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if _, err := message.WriteTo(&output); err != nil {
		t.Fatal(err)
	}
	parsed, err := mail.ReadMessage(&output)
	if err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"From", "To"} {
		addresses, err := parsed.Header.AddressList(header)
		if err != nil || len(addresses) != 1 {
			t.Fatalf("invalid %s header", header)
		}
	}
	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/mixed" {
		t.Fatalf("expected multipart message, got %q: %v", mediaType, err)
	}
	parts := multipart.NewReader(parsed.Body, params["boundary"])
	for {
		part, err := parts.NextPart()
		if err == io.EOF {
			t.Fatal("PDF attachment missing")
		}
		if err != nil {
			t.Fatal(err)
		}
		if part.FileName() != "edition.pdf" {
			continue
		}
		if part.Header.Get("Content-Transfer-Encoding") != "base64" {
			t.Fatal("expected base64 attachment")
		}
		decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
		if err != nil || !bytes.Equal(decoded, pdf) {
			t.Fatalf("attachment differs from original PDF: %v", err)
		}
		break
	}
}

func TestSendCanceled(t *testing.T) {
	p, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Send(ctx, "unused.pdf"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestMessageInvalidPDF(t *testing.T) {
	p, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "edition.pdf")
	if _, err := p.message(path); err == nil {
		t.Fatal("expected missing file error")
	}
	if err := os.WriteFile(path, []byte("not a PDF"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.message(path); err == nil {
		t.Fatal("expected invalid PDF error")
	}
}
