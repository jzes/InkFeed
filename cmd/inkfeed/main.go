package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jzes/InkFeed/internal/news"
	"github.com/jzes/InkFeed/internal/paperboy"
	"github.com/jzes/InkFeed/internal/press"
	"github.com/jzes/InkFeed/internal/rss"
)

const (
	defaultSMTPPort     = 587
	defaultArticleLimit = 3
	feedReadTimeout     = 15 * time.Second
	editionPrintTimeout = time.Minute
	editionSendTimeout  = time.Minute
	articlePreviewLimit = 30
)

type input struct {
	output      string
	chrome      string
	feedURLs    []string
	maxArticles int
	send        bool
	smtpConfig  paperboy.Config
}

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

	browser, err := press.NewBrowser(context.Background(), data.chrome)
	if err != nil {
		return err
	}
	defer browser.Close()

	selected, feedError := collectSources(rss.NewReader(), data.feedURLs, data.maxArticles)
	err = printEdition(press.New(browser), selected, data.output)
	if err != nil {
		return errors.Join(feedError, err)
	}
	if data.send {
		err = sendEdition(deliverer, data.output)
		if err != nil {
			return errors.Join(feedError, err)
		}
	}
	return feedError
}

func readInput() (input, error) {
	output := flag.String("output", "inkfeed.pdf", "Caminho do PDF da edição")
	chrome := flag.String("chrome", "", "Caminho opcional do navegador Chrome/Chromium")
	send := flag.Bool("send", false, "Enviar o PDF ao Kindle por e-mail")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "Uso: inkfeed [-output inkfeed.pdf] <URL do feed> [URL do feed...]")
		return input{}, errFeedURLsRequired
	}

	maxArticles, err := articleLimit()
	if err != nil {
		return input{}, err
	}

	data := input{
		output:      *output,
		chrome:      *chrome,
		feedURLs:    flag.Args(),
		maxArticles: maxArticles,
		send:        *send,
	}
	if data.send {
		data.smtpConfig, err = readSMTPConfig()
		if err != nil {
			return input{}, err
		}
	}
	return data, nil
}

func articleLimit() (int, error) {
	value := os.Getenv("MAX_ARTICLES")
	if value == "" {
		return defaultArticleLimit, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errInvalidArticleLimit, err)
	}
	if limit <= 0 {
		return 0, errInvalidArticleLimit
	}
	return limit, nil
}

func readSMTPConfig() (paperboy.Config, error) {
	port := defaultSMTPPort
	if value := os.Getenv("SMTP_PORT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return paperboy.Config{}, fmt.Errorf("%w: %w", errInvalidSMTPPort, err)
		}
		port = parsed
	}
	return paperboy.Config{
		Host: os.Getenv("SMTP_HOST"), Port: port,
		Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD"),
		From: os.Getenv("SMTP_FROM"), To: os.Getenv("KINDLE_EMAIL"),
	}, nil
}

func prepareDeliverer(data input) (*paperboy.Paperboy, error) {
	if !data.send {
		return nil, nil
	}
	return paperboy.New(data.smtpConfig)
}

func collectSources(reader news.NewsReader, feedURLs []string, maxArticles int) ([]news.News, error) {
	var feedErrors []error
	var selected []news.News
	for _, sourceURL := range feedURLs {
		articles, err := processSource(reader, sourceURL, maxArticles-len(selected))
		if err != nil {
			log.Print(err)
			feedErrors = append(feedErrors, err)
			continue
		}

		selected = append(selected, articles...)
		if len(selected) == maxArticles {
			break
		}
	}
	if len(feedErrors) > 0 {
		return selected, fmt.Errorf("%w: %w", errIncompleteFeeds, errors.Join(feedErrors...))
	}
	return selected, nil
}

func processSource(reader news.NewsReader, sourceURL string, limit int) ([]news.News, error) {
	feedContext, cancel := context.WithTimeout(context.Background(), feedReadTimeout)
	articles, err := reader.Read(feedContext, sourceURL, limit)
	cancel()
	if err != nil {
		return nil, err
	}

	for _, article := range articles {
		printArticlePreview(article)
	}
	return articles, nil
}

func printArticlePreview(article news.News) {
	fmt.Printf(
		"Fonte: %s\nTítulo: %s\nLink: %s\n",
		article.Source,
		article.Title,
		article.URL,
	)

	if !article.PublishedAt.IsZero() {
		fmt.Printf("Publicado em: %s\n", article.PublishedAt.Format(time.RFC3339))
	}

	content := article.Content
	if content == "" {
		content = article.Summary
	}
	fmt.Printf("%.*s\n\n", articlePreviewLimit, content)
}

func printEdition(printer *press.Press, selected []news.News, output string) error {
	designer := &press.Designer{}
	document, err := designer.Design(selected)
	if err != nil {
		return err
	}
	printContext, cancel := context.WithTimeout(context.Background(), editionPrintTimeout)
	defer cancel()
	err = printer.Print(printContext, document, output)
	if err != nil {
		return err
	}
	fmt.Printf("PDF gerado: %s\n", output)
	return nil
}

func sendEdition(deliverer *paperboy.Paperboy, output string) error {
	sendContext, cancel := context.WithTimeout(context.Background(), editionSendTimeout)
	defer cancel()
	err := deliverer.Send(sendContext, output)
	if err != nil {
		return err
	}
	fmt.Println("Edição enviada ao servidor de e-mail para entrega ao Kindle.")
	return nil
}
