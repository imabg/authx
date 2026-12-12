package validate_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/imabg/authx/internal/validate"
)

// providerTop mirrors a flat mail configuration so provider-aware tags see Top().
type providerTop struct {
	Provider  string
	FromEmail string `validate:"sendgrid_from,smtp_from"`
	APIKey    string `validate:"sendgrid_key"`
	Host      string `validate:"smtp_host"`
	Port      int    `validate:"smtp_port"`
	Secret    string `validate:"secret_set"`
}

func validProvider(provider string) providerTop {
	return providerTop{Provider: provider, FromEmail: "a@b.c", APIKey: "k", Host: "h", Port: 587, Secret: "x"}
}

// failingFields returns the struct fields that fail validation.
func failingFields(err error) []string {
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return nil
	}
	var out []string
	for _, fe := range verrs {
		out = append(out, fe.Field())
	}
	return out
}

func TestProviderAwareValidators(t *testing.T) {
	tests := []struct {
		name   string
		cfg    providerTop
		failed []string
	}{
		{name: "sendgrid missing from", cfg: func() providerTop { c := validProvider("sendgrid"); c.FromEmail = ""; return c }(), failed: []string{"FromEmail"}},
		{name: "smtp missing from", cfg: func() providerTop { c := validProvider("smtp"); c.FromEmail = ""; return c }(), failed: []string{"FromEmail"}},
		{name: "log provider ignores from", cfg: func() providerTop { c := validProvider("log"); c.FromEmail = ""; return c }()},
		{name: "sendgrid empty key", cfg: func() providerTop { c := validProvider("sendgrid"); c.APIKey = ""; return c }(), failed: []string{"APIKey"}},
		{name: "sendgrid masked key", cfg: func() providerTop { c := validProvider("sendgrid"); c.APIKey = "********"; return c }(), failed: []string{"APIKey"}},
		{name: "sendgrid blank key", cfg: func() providerTop { c := validProvider("sendgrid"); c.APIKey = "   "; return c }(), failed: []string{"APIKey"}},
		{name: "smtp ignores key", cfg: func() providerTop { c := validProvider("smtp"); c.APIKey = ""; return c }()},
		{name: "smtp empty host", cfg: func() providerTop { c := validProvider("smtp"); c.Host = ""; return c }(), failed: []string{"Host"}},
		{name: "sendgrid ignores host", cfg: func() providerTop { c := validProvider("sendgrid"); c.Host = ""; return c }()},
		{name: "smtp port zero", cfg: func() providerTop { c := validProvider("smtp"); c.Port = 0; return c }(), failed: []string{"Port"}},
		{name: "smtp port too high", cfg: func() providerTop { c := validProvider("smtp"); c.Port = 65536; return c }(), failed: []string{"Port"}},
		{name: "smtp port low bound", cfg: func() providerTop { c := validProvider("smtp"); c.Port = 1; return c }()},
		{name: "smtp port high bound", cfg: func() providerTop { c := validProvider("smtp"); c.Port = 65535; return c }()},
		{name: "sendgrid ignores port", cfg: func() providerTop { c := validProvider("sendgrid"); c.Port = 0; return c }()},
		{name: "provider normalized", cfg: func() providerTop { c := validProvider(" SMTP "); c.Host = ""; return c }(), failed: []string{"Host"}},
		{name: "secret empty", cfg: func() providerTop { c := validProvider("log"); c.Secret = ""; return c }(), failed: []string{"Secret"}},
		{name: "secret masked", cfg: func() providerTop { c := validProvider("log"); c.Secret = "********"; return c }(), failed: []string{"Secret"}},
		{name: "secret blank", cfg: func() providerTop { c := validProvider("log"); c.Secret = "  "; return c }(), failed: []string{"Secret"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := failingFields(validate.Struct(tt.cfg))
			if !slices.Equal(got, tt.failed) {
				t.Fatalf("failing fields = %v, want %v", got, tt.failed)
			}
		})
	}
}

func TestProviderValidatorsOnPointerTop(t *testing.T) {
	cfg := validProvider("smtp")
	cfg.FromEmail = ""
	if got := failingFields(validate.Struct(&cfg)); !slices.Equal(got, []string{"FromEmail"}) {
		t.Fatalf("pointer top failing fields = %v", got)
	}
}

func TestProviderValidatorsWithoutStructTop(t *testing.T) {
	if err := validate.V().Var("", "smtp_host"); err != nil {
		t.Fatalf("non-struct top should pass: %v", err)
	}
	if err := validate.V().Var(0, "smtp_port"); err != nil {
		t.Fatalf("non-struct top should pass: %v", err)
	}
}

type noProvider struct {
	Host string `validate:"smtp_host"`
}

func TestProviderValidatorsWithoutProviderField(t *testing.T) {
	if err := validate.Struct(noProvider{}); err != nil {
		t.Fatalf("struct without provider should pass: %v", err)
	}
}

type mailSection struct {
	Provider  string
	Host      string `validate:"smtp_host"`
	FromEmail string `validate:"smtp_from"`
}

type wrapperValue struct {
	Mail mailSection
}

type wrapperPointer struct {
	Mail *mailSection
}

func TestProviderFromNestedMailSection(t *testing.T) {
	smtp := mailSection{Provider: "smtp"}
	if got := failingFields(validate.Struct(wrapperValue{Mail: smtp})); !slices.Equal(got, []string{"Host", "FromEmail"}) {
		t.Fatalf("value wrapper failing fields = %v", got)
	}
	if got := failingFields(validate.Struct(wrapperPointer{Mail: &smtp})); !slices.Equal(got, []string{"Host", "FromEmail"}) {
		t.Fatalf("pointer wrapper failing fields = %v", got)
	}
	logSection := mailSection{Provider: "log"}
	if err := validate.Struct(wrapperValue{Mail: logSection}); err != nil {
		t.Fatalf("log provider nested should pass: %v", err)
	}
}
