package paperboy

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	gomail "github.com/wneessen/go-mail"
)

func TestSendWithLocalSMTP(t *testing.T) {
	if os.Getenv("INKFEED_TEST_SMTP_SEND") == "1" {
		certificatePEM, err := os.ReadFile(os.Getenv("INKFEED_TEST_SMTP_CERT"))
		if err != nil {
			t.Fatal(err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(certificatePEM) {
			t.Fatal("invalid test certificate")
		}
		// A fresh process isolates the test trust store from every other test.
		// Certificate and hostname verification remain enabled.
		x509.SetFallbackRoots(roots)
		config := testConfig()
		config.Host = "127.0.0.1"
		config.Port, err = strconv.Atoi(os.Getenv("INKFEED_TEST_SMTP_PORT"))
		if err != nil {
			t.Fatal(err)
		}
		deliverer, err := New(config)
		if err != nil {
			t.Fatal(err)
		}
		sendContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = deliverer.Send(sendContext, os.Getenv("INKFEED_TEST_SMTP_PDF"))
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	certificate, _ := smtpTestCertificate(t)
	server := startTestSMTPServer(t, certificate, false, true)
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "smtp.pem")
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate[0]})
	err := os.WriteFile(certificatePath, certificatePEM, 0600)
	if err != nil {
		t.Fatal(err)
	}
	pdfPath := filepath.Join(directory, "edition.pdf")
	pdf := []byte("%PDF-1.7\npublic Send test\n")
	err = os.WriteFile(pdfPath, pdf, 0600)
	if err != nil {
		t.Fatal(err)
	}
	testContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(testContext, os.Args[0], "-test.run=^TestSendWithLocalSMTP$")
	command.Env = append(os.Environ(),
		"INKFEED_TEST_SMTP_SEND=1",
		"INKFEED_TEST_SMTP_CERT="+certificatePath,
		"INKFEED_TEST_SMTP_PORT="+strconv.Itoa(server.port()),
		"INKFEED_TEST_SMTP_PDF="+pdfPath,
		"GODEBUG=x509usefallbackroots=1",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Send failed against local SMTP: %v\n%s", err, output)
	}
	result := <-server.result
	if result.err != nil || !result.encrypted || !result.startTLS || !result.authenticated {
		t.Fatalf("unexpected SMTP result: TLS=%v STARTTLS=%v auth=%v error=%v",
			result.encrypted, result.startTLS, result.authenticated, result.err)
	}
	if !bytes.Contains(result.message, []byte(base64.StdEncoding.EncodeToString(pdf))) {
		t.Fatal("public Send did not deliver the PDF")
	}
}

func TestSMTPDelivery(t *testing.T) {
	certificate, roots := smtpTestCertificate(t)
	for _, implicitTLS := range []bool{false, true} {
		name := "STARTTLS"
		if implicitTLS {
			name = "implicit TLS"
		}
		t.Run(name, func(t *testing.T) {
			server := startTestSMTPServer(t, certificate, implicitTLS, true)
			config := testConfig()
			config.Host = "127.0.0.1"
			config.Port = server.port()
			if implicitTLS {
				config.Port = 465
			}
			deliverer, err := New(config)
			if err != nil {
				t.Fatal(err)
			}
			client, err := deliverer.newSMTPClient()
			if err != nil {
				t.Fatal(err)
			}
			// Keep production TLS/auth options; only redirect the port and trust
			// this test certificate. No fixed port or disabled verification.
			err = gomail.WithPort(server.port())(client)
			if err != nil {
				t.Fatal(err)
			}
			err = client.SetTLSConfig(&tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12})
			if err != nil {
				t.Fatal(err)
			}
			pdf := []byte("%PDF-1.7\nlocal SMTP test\n")
			path := filepath.Join(t.TempDir(), "edition.pdf")
			err = os.WriteFile(path, pdf, 0600)
			if err != nil {
				t.Fatal(err)
			}
			message, err := deliverer.message(path)
			if err != nil {
				t.Fatal(err)
			}
			sendContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err = client.DialAndSendWithContext(sendContext, message)
			if err != nil {
				t.Fatal(err)
			}
			result := <-server.result
			if result.err != nil {
				t.Fatal(result.err)
			}
			if !result.encrypted || !result.authenticated || result.startTLS == implicitTLS {
				t.Fatalf("unexpected TLS/auth state: encrypted=%v auth=%v STARTTLS=%v",
					result.encrypted, result.authenticated, result.startTLS)
			}
			if !strings.Contains(result.sender, "reader@example.com") || !strings.Contains(result.recipient, "reader@kindle.com") {
				t.Fatalf("unexpected envelope: %s / %s", result.sender, result.recipient)
			}
			if !bytes.Contains(result.message, []byte(base64.StdEncoding.EncodeToString(pdf))) ||
				!bytes.Contains(result.message, []byte("edition.pdf")) {
				t.Fatal("server did not receive the original PDF attachment")
			}
		})
	}
}

func TestSendRequiresVerifiedTLS(t *testing.T) {
	certificate, _ := smtpTestCertificate(t)
	for _, advertiseTLS := range []bool{false, true} {
		name := "STARTTLS unavailable"
		if advertiseTLS {
			name = "untrusted certificate"
		}
		t.Run(name, func(t *testing.T) {
			server := startTestSMTPServer(t, certificate, false, advertiseTLS)
			config := testConfig()
			config.Host, config.Port = "127.0.0.1", server.port()
			deliverer, err := New(config)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "edition.pdf")
			err = os.WriteFile(path, []byte("%PDF-1.7\nlocal test\n"), 0600)
			if err != nil {
				t.Fatal(err)
			}
			sendContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err = deliverer.Send(sendContext, path)
			if !errors.Is(err, ErrSend) {
				t.Fatalf("expected TLS delivery failure, got %v", err)
			}
			if advertiseTLS {
				var verificationError *tls.CertificateVerificationError
				if !errors.As(err, &verificationError) {
					t.Fatalf("certificate verification error lost: %v", err)
				}
			}
			server.close()
			result := <-server.result
			if result.authenticated || len(result.message) != 0 {
				t.Fatal("credentials or message transmitted without verified TLS")
			}
		})
	}
}

func smtpTestCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	return server.TLS.Certificates[0], roots
}

type smtpTestResult struct {
	encrypted     bool
	startTLS      bool
	authenticated bool
	sender        string
	recipient     string
	message       []byte
	err           error
}

type testSMTPServer struct {
	listener net.Listener
	accepted chan net.Conn
	result   chan smtpTestResult
	close    func()
}

func startTestSMTPServer(t *testing.T, certificate tls.Certificate, implicitTLS, advertiseTLS bool) *testSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &testSMTPServer{
		listener: listener,
		accepted: make(chan net.Conn, 1),
		result:   make(chan smtpTestResult, 1),
	}
	var once sync.Once
	server.close = func() {
		once.Do(func() {
			listener.Close()
			for connection := range server.accepted {
				connection.Close()
			}
		})
	}
	t.Cleanup(server.close)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			close(server.accepted)
			server.result <- smtpTestResult{err: err}
			return
		}
		server.accepted <- connection
		close(server.accepted)
		defer connection.Close()
		connection.SetDeadline(time.Now().Add(10 * time.Second))
		server.result <- handleTestSMTP(connection, certificate, implicitTLS, advertiseTLS)
	}()
	return server
}

func (server *testSMTPServer) port() int {
	return server.listener.Addr().(*net.TCPAddr).Port
}

func handleTestSMTP(connection net.Conn, certificate tls.Certificate, implicitTLS, advertiseTLS bool) (result smtpTestResult) {
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	if implicitTLS {
		secured := tls.Server(connection, tlsConfig)
		result.err = secured.Handshake()
		if result.err != nil {
			return result
		}
		connection = secured
		result.encrypted = true
	}
	protocol := textproto.NewConn(connection)
	result.err = protocol.PrintfLine("220 localhost ESMTP")
	if result.err != nil {
		return result
	}
	for {
		line, err := protocol.ReadLine()
		if err != nil {
			result.err = err
			return result
		}
		command, argument, _ := strings.Cut(line, " ")
		switch command {
		case "EHLO":
			err = protocol.PrintfLine("250-localhost")
			if err == nil && advertiseTLS && !result.encrypted {
				err = protocol.PrintfLine("250-STARTTLS")
			}
			if err == nil {
				err = protocol.PrintfLine("250 AUTH PLAIN")
			}
		case "STARTTLS":
			if !advertiseTLS || result.encrypted {
				result.err = fmt.Errorf("unexpected STARTTLS")
				return result
			}
			err = protocol.PrintfLine("220 Ready for TLS")
			if err == nil {
				secured := tls.Server(connection, tlsConfig)
				err = secured.Handshake()
				connection = secured
				protocol = textproto.NewConn(connection)
				result.encrypted, result.startTLS = err == nil, err == nil
			}
		case "AUTH":
			if !result.encrypted {
				result.err = fmt.Errorf("authentication attempted without TLS")
				return result
			}
			mechanism, credentials, _ := strings.Cut(argument, " ")
			if credentials == "" {
				err = protocol.PrintfLine("334 ")
				if err == nil {
					credentials, err = protocol.ReadLine()
				}
			}
			decoded, decodeError := base64.StdEncoding.DecodeString(credentials)
			if err == nil && (mechanism != "PLAIN" || decodeError != nil || string(decoded) != "\x00reader\x00secret") {
				err = fmt.Errorf("unexpected SMTP authentication")
			}
			if err == nil {
				result.authenticated = true
				err = protocol.PrintfLine("235 Authenticated")
			}
		case "MAIL":
			result.sender = argument
			err = protocol.PrintfLine("250 Sender accepted")
		case "RCPT":
			result.recipient = argument
			err = protocol.PrintfLine("250 Recipient accepted")
		case "DATA":
			if !result.authenticated {
				result.err = fmt.Errorf("message attempted without authentication")
				return result
			}
			err = protocol.PrintfLine("354 Send message")
			if err == nil {
				result.message, err = protocol.ReadDotBytes()
			}
			if err == nil {
				err = protocol.PrintfLine("250 Message accepted")
			}
		case "RSET", "NOOP":
			err = protocol.PrintfLine("250 OK")
		case "QUIT":
			result.err = protocol.PrintfLine("221 Bye")
			return result
		default:
			err = fmt.Errorf("unexpected SMTP command %q", command)
		}
		if err != nil {
			result.err = err
			return result
		}
	}
}
