package mail

import (
	"encoding/base64"
	"testing"

	"github.com/imabg/authx/internal/secret"
	"github.com/imabg/authx/internal/validate"
)

type probeSMTP struct {
	Host string `json:"host" validate:"smtp_host"`
	Port int    `json:"port" validate:"smtp_port"`
}

type probeMail struct {
	Provider string    `json:"provider"`
	SMTP     probeSMTP `json:"smtp"`
}

// Config.Validate never reaches the smtp.* mappings because SMTPConfig carries no
// tags, so the mapping is exercised directly with a struct producing the same paths.
func TestMapMailValidationSMTPMessages(t *testing.T) {
	tests := []struct {
		name  string
		probe probeMail
		want  string
	}{
		{name: "smtp host required", probe: probeMail{Provider: "smtp", SMTP: probeSMTP{Port: 587}}, want: "mail.smtp.host is required"},
		{name: "smtp port range", probe: probeMail{Provider: "smtp", SMTP: probeSMTP{Host: "h", Port: 70000}}, want: "mail.smtp.port must be between 1 and 65535"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapMailValidationError(validate.Struct(tt.probe))
			if got == nil || got.Error() != tt.want {
				t.Fatalf("error = %v, want %q", got, tt.want)
			}
		})
	}
}

func TestDecodeIncomingSMTP(t *testing.T) {
	if err := DecodeIncomingSMTP(nil); err != nil {
		t.Fatalf("nil config: %v", err)
	}

	masked := &Config{SMTP: SMTPConfig{Password: MaskedSecret}}
	if err := DecodeIncomingSMTP(masked); err != nil || masked.SMTP.Password != MaskedSecret {
		t.Fatalf("masked password changed to %q (err %v)", masked.SMTP.Password, err)
	}

	box, err := secret.NewBox("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatalf("NewBox: %v", err)
	}
	encrypted, err := box.Encrypt("stored-secret")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	atRest := &Config{SMTP: SMTPConfig{Password: encrypted}}
	if err := DecodeIncomingSMTP(atRest); err != nil || atRest.SMTP.Password != encrypted {
		t.Fatalf("encrypted password was re-decoded to %q (err %v)", atRest.SMTP.Password, err)
	}

	incoming := &Config{SMTP: SMTPConfig{Password: base64.StdEncoding.EncodeToString([]byte("s3cret"))}}
	if err := DecodeIncomingSMTP(incoming); err != nil || incoming.SMTP.Password != "s3cret" {
		t.Fatalf("base64 password = %q (err %v), want s3cret", incoming.SMTP.Password, err)
	}

	bad := &Config{SMTP: SMTPConfig{Password: "not-base64!"}}
	if err := DecodeIncomingSMTP(bad); err == nil {
		t.Fatal("expected error for invalid base64 password")
	}
}

type probeOther struct {
	Foo string `json:"foo" validate:"required"`
}

func TestMapMailValidationAddsMailPrefix(t *testing.T) {
	got := mapMailValidationError(validate.Struct(probeOther{}))
	if got == nil || got.Error() != "mail.foo is required" {
		t.Fatalf("error = %v, want mail.foo is required", got)
	}
}
