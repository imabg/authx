package mail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendGridStatusBoundaries(t *testing.T) {
	tests := []struct {
		status  int
		wantErr bool
	}{
		{status: 200},
		{status: 299},
		{status: 300, wantErr: true},
		{status: 500, wantErr: true},
	}
	for _, tt := range tests {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tt.status)
		}))
		sender := NewSendGridSender(ts.Client()).(*SendGridSender)
		sender.BaseURL = ts.URL
		err := sender.Send(t.Context(), Config{FromEmail: "[EMAIL]", SendGrid: SendGridConfig{APIKey: "k"}}, Message{To: "[EMAIL]"})
		ts.Close()
		if tt.wantErr && err == nil {
			t.Fatalf("status %d: expected error", tt.status)
		}
		if !tt.wantErr && err != nil {
			t.Fatalf("status %d: unexpected error: %v", tt.status, err)
		}
	}
}

// fakeSMTP serves one SMTP session. ehlo lines are sent after the greeting EHLO.
func fakeSMTP(t *testing.T, ehlo ...string) (port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		writeSMTP(conn, "220 test ESMTP")
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
				for i, l := range ehlo {
					if i == len(ehlo)-1 {
						writeSMTP(conn, "250 "+l)
					} else {
						writeSMTP(conn, "250-"+l)
					}
				}
				if len(ehlo) == 0 {
					writeSMTP(conn, "250 localhost")
				}
			case strings.HasPrefix(upper, "QUIT"):
				writeSMTP(conn, "221 Bye")
				return
			default:
				writeSMTP(conn, "250 OK")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestSMTPSenderInjectedDialerIsUsed(t *testing.T) {
	injected := errors.New("injected dialer")
	var gotAddr string
	sender := &SMTPSender{DialContext: func(_ context.Context, network, address string) (net.Conn, error) {
		gotAddr = network + " " + address
		return nil, injected
	}}
	err := sender.Send(t.Context(), Config{FromEmail: "[EMAIL]", SMTP: SMTPConfig{Host: "smtp.example.com", Port: 2525}}, Message{To: "[EMAIL]"})
	if !errors.Is(err, injected) {
		t.Fatalf("error = %v, want injected dialer error", err)
	}
	if gotAddr != "tcp smtp.example.com:2525" {
		t.Fatalf("dialed %q", gotAddr)
	}
}

func TestSMTPSenderSTARTTLSRequiredOnPort587(t *testing.T) {
	// TLS on port 587 must negotiate STARTTLS, not implicit TLS. This server
	// does not advertise STARTTLS, so the sender must report that exact failure.
	port := fakeSMTP(t, "localhost")
	err := NewSMTPSender().Send(t.Context(), Config{
		FromEmail: "[EMAIL]",
		SMTP:      SMTPConfig{Host: "127.0.0.1", Port: port, TLS: true},
	}, Message{To: "[EMAIL]", Subject: "s", Text: "t"})
	if err == nil || !strings.Contains(err.Error(), "does not support STARTTLS") {
		t.Fatalf("error = %v, want STARTTLS unsupported", err)
	}
}
