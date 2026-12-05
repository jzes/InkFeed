package editor

import (
	"context"
	"errors"
	"time"

	"github.com/jzes/InkFeed/internal/news"
)

const (
	feedReadTimeout     = 15 * time.Second
	editionPrintTimeout = time.Minute
	editionSendTimeout  = time.Minute
)

// Editor coordinates edition production and publication without owning its dependencies.
type Editor struct {
	reader    Reader
	designer  Designer
	printer   Printer
	deliverer Deliverer
}

// New receives a ready reader, designer and printer. A deliverer is only required
// for Publish. Their configuration and lifecycle belong to the caller.
func New(reader Reader, designer Designer, printer Printer, deliverer Deliverer) *Editor {
	return &Editor{reader: reader, designer: designer, printer: printer, deliverer: deliverer}
}

// Produce collects articles and generates a PDF, without sending it.
// Non-fatal feed failures remain available through Edition.Err. On failure,
// the returned error includes both feed failures and the cause that stopped production.
func (editor *Editor) Produce(productionContext context.Context, request Request) (Edition, error) {
	if err := productionContext.Err(); err != nil {
		return Edition{}, err
	}

	edition := editor.collectSources(productionContext, request)
	if err := productionContext.Err(); err != nil {
		return edition, errors.Join(edition.Err(), err)
	}

	document, err := editor.designer.Design(edition.Articles)
	if err != nil {
		return edition, errors.Join(edition.Err(), err)
	}

	err = editor.printEdition(productionContext, document, request.OutputPath)
	if err != nil {
		return edition, errors.Join(edition.Err(), err)
	}
	edition.OutputPath = request.OutputPath
	return edition, nil
}

func (editor *Editor) collectSources(productionContext context.Context, request Request) Edition {
	var edition Edition
	for _, sourceURL := range request.FeedURLs {
		articles, err := editor.processSource(productionContext, sourceURL, request.MaxArticles-len(edition.Articles))
		if err != nil {
			edition.FeedErrors = append(edition.FeedErrors, err)
			if productionContext.Err() != nil {
				break
			}
			continue
		}

		edition.Articles = append(edition.Articles, articles...)
		if len(edition.Articles) == request.MaxArticles {
			break
		}
	}
	return edition
}

func (editor *Editor) processSource(productionContext context.Context, sourceURL string, limit int) ([]news.News, error) {
	feedContext, cancel := context.WithTimeout(productionContext, feedReadTimeout)
	defer cancel()
	return editor.reader.Read(feedContext, sourceURL, limit)
}

func (editor *Editor) printEdition(productionContext context.Context, document, outputPath string) error {
	printContext, cancel := context.WithTimeout(productionContext, editionPrintTimeout)
	defer cancel()
	return editor.printer.Print(printContext, document, outputPath)
}

// Publish sends an existing edition. It does not collect articles or regenerate
// the PDF. A successful return means acceptance by the deliverer, not confirmed
// delivery to the Kindle. Feed failures remain available through Edition.Err.
func (editor *Editor) Publish(publicationContext context.Context, edition Edition) error {
	if err := publicationContext.Err(); err != nil {
		return err
	}
	if edition.OutputPath == "" {
		return ErrEditionRequired
	}
	if editor.deliverer == nil {
		return ErrDelivererRequired
	}

	sendContext, cancel := context.WithTimeout(publicationContext, editionSendTimeout)
	defer cancel()
	return editor.deliverer.Send(sendContext, edition.OutputPath)
}
