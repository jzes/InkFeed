package main

import "errors"

// CLI validation errors stay local to the command.
var (
	errFeedURLsRequired    = errors.New("informe ao menos uma URL de feed")
	errInvalidSMTPPort     = errors.New("SMTP_PORT deve ser um número")
	errIncompleteFeeds     = errors.New("não foi possível ler todos os feeds")
	errInvalidArticleLimit = errors.New("MAX_ARTICLES deve ser um número inteiro maior que zero")
)
