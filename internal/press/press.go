package press

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// Press prints a Designer's HTML edition using an installed Chrome or Chromium.
type Press struct {
	browser *Browser
}

// New creates a press using an already initialized browser.
func New(browser *Browser) *Press {
	return &Press{browser: browser}
}

func (p *Press) Print(ctx context.Context, document, outputPath string) error {
	if document == "" {
		return fmt.Errorf("%w: %w", ErrPrint, ErrEmptyDocument)
	}

	if p.browser == nil {
		return fmt.Errorf("%w: %w", ErrPrint, ErrBrowserRequired)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: context already done before rendering: %w", ErrPrint, err)
	}

	pdf, err := p.renderPDF(ctx, document)
	if err != nil {
		return err
	}

	err = os.WriteFile(outputPath, pdf, 0644)
	if err != nil {
		return fmt.Errorf("%w: write PDF %q: %w", ErrPrint, outputPath, err)
	}

	return nil
}

// renderPDF renders the document in an isolated tab, closed before returning.
func (p *Press) renderPDF(ctx context.Context, document string) ([]byte, error) {
	tabCtx, cancel := chromedp.NewContext(p.browser.ctx)
	defer cancel()

	untie := context.AfterFunc(ctx, cancel)
	defer untie()

	err := chromedp.Run(tabCtx,
		chromedp.Navigate("data:text/html;base64,"+base64.StdEncoding.EncodeToString([]byte(document))),
		chromedp.Evaluate(paginateJS, nil),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: load HTML and paginate: %w", ErrPrint, err)
	}

	var pdf []byte
	printPDF := buildPrintPDFFunc(&pdf)
	err = chromedp.Run(tabCtx, chromedp.ActionFunc(printPDF))
	if err != nil {
		return nil, fmt.Errorf("%w: render PDF: %w", ErrPrint, err)
	}

	return pdf, nil
}

func buildPrintPDFFunc(pdf *[]byte) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		var err error
		*pdf, _, err = page.PrintToPDF().
			WithPreferCSSPageSize(true).
			WithPrintBackground(true).
			WithDisplayHeaderFooter(false).
			WithMarginTop(0).
			WithMarginBottom(0).
			WithMarginLeft(0).
			WithMarginRight(0).
			Do(ctx)
		return err
	}
}
