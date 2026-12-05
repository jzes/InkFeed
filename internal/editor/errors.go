package editor

import "errors"

var (
	ErrIncompleteFeeds   = errors.New("não foi possível ler todos os feeds")
	ErrDelivererRequired = errors.New("deliverer required to publish an edition")
	ErrEditionRequired   = errors.New("produced edition required to publish")
)
