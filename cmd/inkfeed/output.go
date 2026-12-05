package main

import (
	"fmt"
	"log"
	"time"

	"github.com/jzes/InkFeed/internal/editor"
	"github.com/jzes/InkFeed/internal/news"
)

const articlePreviewLimit = 30

func printEditionResult(edition editor.Edition) {
	for _, err := range edition.FeedErrors {
		log.Print(err)
	}
	for _, article := range edition.Articles {
		printArticlePreview(article)
	}
	if edition.OutputPath != "" {
		fmt.Printf("PDF gerado: %s\n", edition.OutputPath)
	}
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

func printPublicationResult() {
	fmt.Println("Edição enviada ao servidor de e-mail para entrega ao Kindle.")
}
