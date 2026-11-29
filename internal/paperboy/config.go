package paperboy

import (
	"fmt"
	"net/mail"
	"strings"
)

const (
	defaultSMTPPort   = 587
	minSMTPPort       = 1
	maxSMTPPort       = 65535
	senderAddress     = "sender"
	recipientAddress  = "recipient"
	addressLineBreaks = "\r\n"
)

// Config defines the SMTP account and the Kindle's Send-to-Kindle address.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	To       string
}

func (c Config) validateHost() error {
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("%w: %w", ErrConfig, ErrHostRequired)
	}
	return nil
}

func (c Config) resolvePort() (int, error) {
	if c.Port == 0 {
		return defaultSMTPPort, nil
	}
	if c.Port < minSMTPPort || c.Port > maxSMTPPort {
		return 0, fmt.Errorf("%w: %w: %d", ErrConfig, ErrInvalidPort, c.Port)
	}
	return c.Port, nil
}

func (c Config) validateCredentials() error {
	if c.Username == "" || c.Password == "" {
		return fmt.Errorf("%w: %w", ErrConfig, ErrCredentialsRequired)
	}
	return nil
}

func (c Config) validateAddresses() error {
	addresses := map[string]string{
		senderAddress:    c.From,
		recipientAddress: c.To,
	}

	for key, value := range addresses {
		if strings.ContainsAny(value, addressLineBreaks) {
			return fmt.Errorf(
				"%w: %w (%s): contains a line break",
				ErrConfig,
				ErrInvalidAddress,
				key,
			)
		}

		if _, err := mail.ParseAddress(value); err != nil {
			return fmt.Errorf(
				"%w: %w (%s): %w",
				ErrConfig,
				ErrInvalidAddress,
				key,
				err)
		}
	}

	return nil
}
