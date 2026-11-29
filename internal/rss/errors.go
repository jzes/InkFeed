package rss

import "errors"

// ErrRead identifies a feed-reading failure without discarding its cause.
var ErrRead = errors.New("read feed")

var (
	ErrInvalidLimit = errors.New("article limit must be greater than zero")
	ErrHTTPStatus   = errors.New("unexpected HTTP status")
)
