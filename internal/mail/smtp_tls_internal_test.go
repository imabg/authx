package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type smtpOpts struct {
	implicitTLS bool
	startTLS    bool
	auth        bool
	tlsConfig   *tls.Config
}

type smtpServer struct {
	port int
	mu   sync.Mutex
	cmds []string
	done chan struct{}
}

func (s *smtpServer) record(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cmds = append(s.cmds, line)
}

func (s *smtpServer) commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.cmds...)
}

// testTLSConfig borrows a self-signed certificate from httptest.
func testTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	cfg := ts.TLS.Clone()
	ts.Close()
	return cfg
}

func startSMTPServer(t *testing.T, o smtpOpts) *smtpServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &smtpServer{port: ln.Addr().(*net.TCPAddr).Port, done: make(chan struct{})}
	if o.implicitTLS {
		ln = tls.NewListener(ln, o.tlsConfig)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		defer close(srv.done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		srv.session(conn, o)
	}()
	return srv
}

func (s *smtpServer) session(conn net.Conn, o smtpOpts) {
	writeSMTP(conn, "220 test ESMTP")
	br := bufio.NewReader(conn)
	tlsActive := o.implicitTLS
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		s.record(cmd)
		upper := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			lines := []string{"localhost"}
			if o.startTLS && !tlsActive {
				lines = append(lines, "STARTTLS")
			}
			if o.auth {
				lines = append(lines, "AUTH PLAIN")
			}
			for i, l := range lines {
				sep := "250-"
				if i == len(lines)-1 {
					sep = "250 "
				}
				writeSMTP(conn, sep+l)
			}
		case upper == "STARTTLS" && o.startTLS && !tlsActive:
			writeSMTP(conn, "220 Ready to start TLS")
			tc := tls.Server(conn, o.tlsConfig)
			if err := tc.Handshake(); err != nil {
				return
			}
			conn = tc
			br = bufio.NewReader(conn)
			tlsActive = true
		case strings.HasPrefix(upper, "AUTH"):
			if o.auth {
				writeSMTP(conn, "235 2.7.0 Authentication successful")
			} else {
				writeSMTP(conn, "504 authentication not enabled")
			}
		case strings.HasPrefix(upper, "MAIL"), strings.HasPrefix(upper, "RCPT"):
			writeSMTP(conn, "250 OK")
		case upper == "DATA":
			writeSMTP(conn, "354 End data with <CR><LF>.<CR><LF>")
			for {
				dl, err := br.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimSpace(dl) == "." {
					break
				}
			}
			writeSMTP(conn, "250 OK")
		case strings.HasPrefix(upper, "QUIT"):
			writeSMTP(conn, "221 Bye")
			return
		default:
			writeSMTP(conn, "250 OK")
		}
	}
}

// routeTo sends every dial to the fake server, so the configured port (for
// example 465 for implicit TLS) can differ from the random listener port.
func routeTo(port int) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", port))
	}
}

func sendOverFake(t *testing.T, srv *smtpServer, cfg SMTPConfig, fromEmail string) error {
	t.Helper()
	sender := &SMTPSender{DialContext: routeTo(srv.port)}
	err := sender.Send(t.Context(), Config{FromEmail: fromEmail, SMTP: cfg}, Message{To: "[EMAIL]", Subject: "s", Text: "t"})
	<-srv.done
	return err
}

func TestSMTPSenderImplicitTLSOnPort465(t *testing.T) {
	tlsCfg := testTLSConfig(t)
	srv := startSMTPServer(t, smtpOpts{implicitTLS: true, tlsConfig: tlsCfg})
	err := sendOverFake(t, srv, SMTPConfig{Host: "127.0.0.1", Port: 465, TLS: true, SkipVerify: true}, "[EMAIL]")
	if err != nil {
		t.Fatalf("implicit TLS send: %v", err)
	}
}

func TestSMTPSenderSTARTTLSOnPort587(t *testing.T) {
	srv := startSMTPServer(t, smtpOpts{startTLS: true, tlsConfig: testTLSConfig(t)})
	err := sendOverFake(t, srv, SMTPConfig{Host: "127.0.0.1", Port: 587, TLS: true, SkipVerify: true}, "[EMAIL]")
	if err != nil {
		t.Fatalf("STARTTLS send: %v", err)
	}
	if !containsCommand(srv.commands(), "STARTTLS") {
		t.Fatalf("STARTTLS was not issued: %v", srv.commands())
	}
}

func TestSMTPSenderAuthenticatesWhenUsernameSet(t *testing.T) {
	srv := startSMTPServer(t, smtpOpts{startTLS: true, auth: true, tlsConfig: testTLSConfig(t)})
	err := sendOverFake(t, srv, SMTPConfig{Host: "127.0.0.1", Port: 587, TLS: true, SkipVerify: true, Username: "acme", Password: "pw"}, "[EMAIL]")
	if err != nil {
		t.Fatalf("authenticated send: %v", err)
	}
	if !containsPrefix(srv.commands(), "AUTH PLAIN") {
		t.Fatalf("AUTH not issued: %v", srv.commands())
	}
}

func TestSMTPSenderSkipsAuthWithoutUsername(t *testing.T) {
	// The server does not advertise AUTH, so any AUTH attempt would fail.
	srv := startSMTPServer(t, smtpOpts{})
	err := sendOverFake(t, srv, SMTPConfig{Host: "127.0.0.1", Port: 25}, "[EMAIL]")
	if err != nil {
		t.Fatalf("unauthenticated send: %v", err)
	}
	if containsPrefix(srv.commands(), "AUTH") {
		t.Fatalf("AUTH should not be issued without username: %v", srv.commands())
	}
}

func containsCommand(cmds []string, want string) bool {
	for _, c := range cmds {
		if strings.EqualFold(c, want) {
			return true
		}
	}
	return false
}

func containsPrefix(cmds []string, prefix string) bool {
	for _, c := range cmds {
		if strings.HasPrefix(strings.ToUpper(c), prefix) {
			return true
		}
	}
	return false
}
