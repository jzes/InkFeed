package main

import (
	"context"
	"errors"
	"log"

	"github.com/jzes/InkFeed/internal/editor"
	"github.com/jzes/InkFeed/internal/paperboy"
	"github.com/jzes/InkFeed/internal/press"
	"github.com/jzes/InkFeed/internal/rss"
)

func main() {
	err := run()
	if err != nil {
		log.Fatal(err)
	}
}

func run() error {
	data, err := readInput()
	if err != nil {
		return err
	}

	deliverer, err := prepareDeliverer(data)
	if err != nil {
		return err
	}

	executionContext := context.Background()
	browser, err := press.NewBrowser(executionContext, data.chrome)
	if err != nil {
		return err
	}
	defer browser.Close()

	reader := rss.NewReader()
	designer := &press.Designer{}
	printer := press.New(browser)
	editionEditor := editor.New(reader, designer, printer, deliverer)
	edition, err := editionEditor.Produce(
		executionContext,
		editor.Request{
			FeedURLs:    data.feedURLs,
			MaxArticles: data.maxArticles,
			OutputPath:  data.output,
		},
	)
	printEditionResult(edition)
	if err != nil {
		return err
	}

	if data.send {
		err = editionEditor.Publish(executionContext, edition)
		if err != nil {
			return errors.Join(edition.Err(), err)
		}
		printPublicationResult()
	}
	return edition.Err()
}

func prepareDeliverer(data input) (editor.Deliverer, error) {
	if !data.send {
		return nil, nil
	}
	return paperboy.New(data.smtpConfig)
}
