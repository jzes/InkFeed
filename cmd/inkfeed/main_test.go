package main

import (
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCLIRejectsBrowserBeforeReadingFeeds(t *testing.T) {
	if os.Getenv("INKFEED_TEST_CLI") == "1" {
		flag.CommandLine = flag.NewFlagSet("inkfeed", flag.ExitOnError)
		os.Args = []string{"inkfeed", "-chrome", os.Getenv("INKFEED_TEST_BROWSER"), os.Getenv("INKFEED_TEST_FEED")}
		main()
		os.Exit(0)
	}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "feed must not be requested", http.StatusInternalServerError)
	}))
	defer server.Close()
	broken := filepath.Join(t.TempDir(), "broken-browser")
	if err := os.WriteFile(broken, []byte("not a browser\n"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		path string
		want string
	}{
		{"missing executable", filepath.Join(t.TempDir(), "missing-browser"), "find browser"},
		{"startup failure", broken, "start browser"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestCLIRejectsBrowserBeforeReadingFeeds$")
			cmd.Env = append(os.Environ(), "INKFEED_TEST_CLI=1", "INKFEED_TEST_BROWSER="+tt.path,
				"INKFEED_TEST_FEED="+server.URL, "MAX_ARTICLES=3")
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tt.want) {
				t.Fatalf("got error %v and output %q, want %q", err, output, tt.want)
			}
			if requests.Load() != 0 {
				t.Fatal("CLI requested a feed before validating the browser")
			}
		})
	}
}

func TestArticleLimit(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  int
	}{
		{value: "", want: 3},
		{value: "1", want: 1},
		{value: "10", want: 10},
		{value: "0"},
		{value: "-1"},
		{value: "invalid"},
	} {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("MAX_ARTICLES", tt.value)
			got, err := articleLimit()
			if tt.want == 0 {
				if !errors.Is(err, errInvalidArticleLimit) {
					t.Fatalf("expected invalid limit error, got %v", err)
				}
				if tt.value == "invalid" {
					var numberErr *strconv.NumError
					if !errors.As(err, &numberErr) {
						t.Fatalf("expected original numeric parsing error, got %v", err)
					}
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got (%d, %v), want (%d, nil)", got, err, tt.want)
			}
		})
	}
}

func TestReadInput(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		port string
		want error
	}{
		{name: "defaults", args: []string{"https://example.com/feed"}},
		{name: "custom flags", args: []string{"-output", "edition.pdf", "-chrome", "/browser", "https://example.com/feed"}},
		{name: "SMTP", args: []string{"-send", "https://example.com/feed"}, port: "465"},
		{name: "default SMTP port", args: []string{"-send", "https://example.com/feed"}},
		{name: "SMTP ignored without send", args: []string{"https://example.com/feed"}, port: "invalid"},
		{name: "missing feeds", want: errFeedURLsRequired},
		{name: "invalid SMTP port", args: []string{"-send", "https://example.com/feed"}, port: "invalid", want: errInvalidSMTPPort},
	} {
		t.Run(tt.name, func(t *testing.T) {
			oldFlags, oldArgs := flag.CommandLine, os.Args
			t.Cleanup(func() {
				flag.CommandLine, os.Args = oldFlags, oldArgs
			})
			flag.CommandLine = flag.NewFlagSet("inkfeed", flag.ContinueOnError)
			os.Args = append([]string{"inkfeed"}, tt.args...)
			t.Setenv("MAX_ARTICLES", "2")
			t.Setenv("SMTP_PORT", tt.port)
			t.Setenv("SMTP_HOST", "smtp.example.com")
			t.Setenv("SMTP_USERNAME", "user")
			t.Setenv("SMTP_PASSWORD", "password")
			t.Setenv("SMTP_FROM", "sender@example.com")
			t.Setenv("KINDLE_EMAIL", "kindle@example.com")

			got, err := readInput()
			if tt.want != nil {
				if !errors.Is(err, tt.want) {
					t.Fatalf("got %v, want %v", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.maxArticles != 2 || len(got.feedURLs) != 1 || got.feedURLs[0] != "https://example.com/feed" {
				t.Fatalf("unexpected input: %+v", got)
			}
			if tt.name == "custom flags" {
				if got.output != "edition.pdf" || got.chrome != "/browser" {
					t.Fatalf("unexpected flags: %+v", got)
				}
			} else if got.output != "inkfeed.pdf" || got.chrome != "" {
				t.Fatalf("unexpected default flags: %+v", got)
			}
			if tt.name == "SMTP" || tt.name == "default SMTP port" {
				port := 587
				if tt.port != "" {
					port = 465
				}
				if !got.send || got.smtpConfig.Port != port ||
					got.smtpConfig.Host != "smtp.example.com" ||
					got.smtpConfig.Username != "user" || got.smtpConfig.Password != "password" ||
					got.smtpConfig.From != "sender@example.com" || got.smtpConfig.To != "kindle@example.com" {
					t.Fatal("unexpected SMTP config")
				}
			} else if got.send {
				t.Fatal("send enabled without -send")
			}
		})
	}
}
