package paperboy

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	gomail "github.com/wneessen/go-mail"
)

const (
	smtpTimeout     = 30 * time.Second
	implicitTLSPort = 465
	pdfSignature    = "%PDF-"
	editionSubject  = "InkFeed - edição matinal"
	editionBody     = "Sua edição do InkFeed está no PDF em anexo."
)

// Paperboy delivers editions as PDF email attachments.
type Paperboy struct {
	config Config
}

func New(config Config) (*Paperboy, error) {
	err := config.validateHost()
	if err != nil {
		return nil, err
	}

	config.Port, err = config.resolvePort()
	if err != nil {
		return nil, err
	}

	err = config.validateCredentials()
	if err != nil {
		return nil, err
	}

	err = config.validateAddresses()
	if err != nil {
		return nil, err
	}

	return &Paperboy{config: config}, nil
}

// Send delivers a PDF using mandatory STARTTLS, or implicit TLS on port 465.
// SMTP acceptance does not guarantee delivery by Amazon to the device.
func (p *Paperboy) Send(ctx context.Context, pdfPath string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: context already done before preparing email: %w", ErrSend, err)
	}

	message, err := p.message(pdfPath)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSend, err)
	}

	client, err := p.newSMTPClient()
	if err != nil {
		return fmt.Errorf("%w: configure SMTP: %w", ErrSend, err)
	}

	err = client.DialAndSendWithContext(ctx, message)
	if err != nil {
		return fmt.Errorf("%w: SMTP delivery: %w", ErrSend, err)
	}

	return nil
}

func (p *Paperboy) newSMTPClient() (*gomail.Client, error) {
	options := []gomail.Option{
		gomail.WithPort(p.config.Port),
		gomail.WithTimeout(smtpTimeout),
		gomail.WithTLSPolicy(gomail.TLSMandatory),
		gomail.WithSMTPAuth(gomail.SMTPAuthPlain),
		gomail.WithUsername(p.config.Username),
		gomail.WithPassword(p.config.Password),
	}
	if p.config.Port == implicitTLSPort {
		options = append(options, gomail.WithSSL())
	}

	return gomail.NewClient(p.config.Host, options...)
}

func (p *Paperboy) message(pdfPath string) (*gomail.Msg, error) {
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("read edition PDF %q: %w", pdfPath, err)
	}

	if !bytes.HasPrefix(pdf, []byte(pdfSignature)) {
		return nil, ErrInvalidPDF
	}

	message := gomail.NewMsg()
	err = message.From(p.config.From)
	if err != nil {
		return nil, fmt.Errorf("set sender: %w", err)
	}

	err = message.To(p.config.To)
	if err != nil {
		return nil, fmt.Errorf("set recipient: %w", err)
	}

	message.Subject(editionSubject)
	message.SetBodyString(
		gomail.TypeTextPlain,
		editionBody,
	)

	err = message.AttachReader(
		filepath.Base(pdfPath),
		bytes.NewReader(pdf),
	)
	if err != nil {
		return nil, fmt.Errorf("attach edition PDF: %w", err)
	}

	return message, nil
}
