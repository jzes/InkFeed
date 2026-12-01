package press

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/chromedp/chromedp"
)

// Browser owns a running Chrome/Chromium instance shared by editions.
type Browser struct {
	ctx   context.Context
	close func()
}

// NewBrowser finds and starts Chrome/Chromium. An empty executable enables
// automatic discovery. The caller must close the browser when finished.
func NewBrowser(ctx context.Context, executable string) (*Browser, error) {
	path, err := resolveBrowser(executable)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFindBrowser, err)
	}
	allocator, stop := chromedp.NewExecAllocator(ctx,
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path))...)
	browser, cancel := chromedp.NewContext(allocator)
	closeBrowser := func() {
		cancel()
		stop()
	}
	err = chromedp.Run(browser)
	if err != nil {
		closeBrowser()
		return nil, fmt.Errorf("%w %q: %w", ErrStartBrowser, path, err)
	}
	return &Browser{ctx: browser, close: closeBrowser}, nil
}

// Close stops the browser and releases its resources.
func (b *Browser) Close() {
	b.close()
}

// Chromium on macOS must be started through its real executable path so its
// helper processes can communicate with the browser.
func resolveBrowser(executable string) (string, error) {
	candidates := []string{executable}
	if executable == "" {
		candidates = browserCandidates()
	}

	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			if executable != "" {
				return "", err
			}
			continue
		}

		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", fmt.Errorf("resolve executable %q: %w", path, err)
		}

		return resolved, nil
	}
	return "", ErrBrowserNotFound
}

func browserCandidates() []string {
	return []string{
		"chromium", "chromium-browser", "google-chrome", "google-chrome-stable",
		"chrome", "headless_shell", "headless-shell",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		filepath.Join(
			os.Getenv("LOCALAPPDATA"),
			"Google",
			"Chrome",
			"Application",
			"chrome.exe",
		),
	}
}
