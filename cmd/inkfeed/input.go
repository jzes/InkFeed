package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/jzes/InkFeed/internal/paperboy"
)

const (
	defaultSMTPPort     = 587
	defaultArticleLimit = 3
)

type input struct {
	output      string
	chrome      string
	feedURLs    []string
	maxArticles int
	send        bool
	smtpConfig  paperboy.Config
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
