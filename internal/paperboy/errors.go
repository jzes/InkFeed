package paperboy

import "errors"

// Operation errors belong to the delivery package, not to the PDF generator.
var (
	ErrConfig = errors.New("configure delivery")
	ErrSend   = errors.New("send edition")
)

var (
	ErrHostRequired        = errors.New("SMTP host is required")
	ErrInvalidPort         = errors.New("invalid SMTP port")
	ErrCredentialsRequired = errors.New("SMTP username and password are required")
	ErrInvalidAddress      = errors.New("invalid email address")
	ErrInvalidPDF          = errors.New("edition is not a PDF")
)
