package press

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNewBrowserMissingExecutable(t *testing.T) {
	browser, err := NewBrowser(context.Background(), filepath.Join(t.TempDir(), "missing-browser"))
	if !errors.Is(err, ErrFindBrowser) || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got (%v, %v), want browser discovery error", browser, err)
	}
}

func TestNewBrowserFailsToStart(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "broken-browser")
	if err := os.WriteFile(executable, []byte("not a browser\n"), 0755); err != nil {
		t.Fatal(err)
	}
	browser, err := NewBrowser(context.Background(), executable)
	if !errors.Is(err, ErrStartBrowser) {
		t.Fatalf("got (%v, %v), want browser startup error", browser, err)
	}
}

func TestPressRequiresBrowser(t *testing.T) {
	if err := New(nil).Print(context.Background(), "<html></html>", "unused.pdf"); !errors.Is(err, ErrPrint) || !errors.Is(err, ErrBrowserRequired) {
		t.Fatal("expected an error for missing browser")
	}
}

func TestBrowserLifecycle(t *testing.T) {
	executable := browserPath(t)
	canceledContext, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewBrowser(canceledContext, executable)
	if !errors.Is(err, ErrStartBrowser) || !errors.Is(err, context.Canceled) {
		t.Fatalf("startup lost its cancellation cause: %v", err)
	}

	browser, err := NewBrowser(context.Background(), executable)
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	browser.Close()
	browser.Close()
	if !errors.Is(browser.ctx.Err(), context.Canceled) {
		t.Fatal("Close did not cancel the shared browser context")
	}
	err = New(browser).Print(context.Background(), "<html></html>", filepath.Join(t.TempDir(), "edition.pdf"))
	if !errors.Is(err, ErrPrint) || !errors.Is(err, context.Canceled) {
		t.Fatalf("closed browser accepted another print: %v", err)
	}
}
