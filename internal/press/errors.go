package press

import "errors"

// Operation errors can be matched alongside their underlying causes with errors.Is.
var (
	ErrPrint        = errors.New("print edition")
	ErrDesign       = errors.New("design edition")
	ErrFindBrowser  = errors.New("find browser")
	ErrStartBrowser = errors.New("start browser")
)

// Validation errors describe inputs that prevent an operation from starting.
var (
	ErrEmptyDocument   = errors.New("empty HTML")
	ErrBrowserRequired = errors.New("browser required")
	ErrNoArticles      = errors.New("no articles")
	ErrBrowserNotFound = errors.New("Chrome/Chromium not found; install it or provide -chrome")
)
