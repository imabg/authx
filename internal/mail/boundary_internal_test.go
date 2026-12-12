package mail

import (
	"testing"
	"time"
)

func TestNewLogMailerFallsBackToGlobalLogger(t *testing.T) {
	if NewLogMailer(nil).logger == nil {
		t.Fatal("nil logger should fall back to zap.L()")
	}
}

func TestMessageSubjectFallsBackToDefaultName(t *testing.T) {
	if got := otpMessage(Config{}, "a@example.com", "1").Subject; got != "Authx verification code" {
		t.Fatalf("otp subject = %q", got)
	}
	if got := magicLinkMessage(Config{}, "a@example.com", "l").Subject; got != "Authx sign-in link" {
		t.Fatalf("magic link subject = %q", got)
	}
	if got := otpMessage(Config{FromName: "Acme"}, "a@example.com", "1").Subject; got != "Acme verification code" {
		t.Fatalf("otp subject with name = %q", got)
	}
	if got := magicLinkMessage(Config{FromName: "Acme"}, "a@example.com", "l").Subject; got != "Acme sign-in link" {
		t.Fatalf("magic link subject with name = %q", got)
	}
}

func TestSendGridDefaultClientTimeout(t *testing.T) {
	s := NewSendGridSender(nil).(*SendGridSender)
	if s.HTTPClient == nil {
		t.Fatal("nil client should get a default http client")
	}
	if s.HTTPClient.Timeout != 10*time.Second {
		t.Fatalf("timeout = %s, want 10s", s.HTTPClient.Timeout)
	}
}
