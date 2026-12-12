package validate_test

import (
	"errors"
	"testing"

	"github.com/imabg/authx/internal/validate"
)

var errSentinel = errors.New("sentinel")

type mapProbe struct {
	Name string `json:"name" validate:"required"`
}

func TestMapWrapsMessages(t *testing.T) {
	verr := validate.Struct(mapProbe{})
	tests := []struct {
		name     string
		err      error
		sentinel error
		fn       validate.MessageFunc
		want     string
		wantIs   bool
	}{
		{name: "nil error stays nil", err: nil, want: ""},
		{name: "non-validator error wrapped with sentinel", err: errors.New("boom"), sentinel: errSentinel, want: "sentinel: boom", wantIs: true},
		{name: "non-validator error without sentinel returned as-is", err: errors.New("boom"), want: "boom"},
		{name: "fn message wrapped with sentinel", err: verr, sentinel: errSentinel, fn: func(string, string, string) (string, bool) { return "custom", true }, want: "sentinel: custom", wantIs: true},
		{name: "fn message without sentinel", err: verr, fn: func(string, string, string) (string, bool) { return "custom", true }, want: "custom"},
		{name: "fn miss falls back with sentinel", err: verr, sentinel: errSentinel, fn: func(string, string, string) (string, bool) { return "", false }, want: "sentinel: name is invalid", wantIs: true},
		{name: "fn miss falls back without sentinel", err: verr, fn: func(string, string, string) (string, bool) { return "", false }, want: "name is invalid"},
		{name: "nil fn falls back", err: verr, sentinel: errSentinel, want: "sentinel: name is invalid", wantIs: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validate.Map(tt.err, tt.sentinel, tt.fn)
			if tt.err == nil {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if got == nil || got.Error() != tt.want {
				t.Fatalf("error = %v, want %q", got, tt.want)
			}
			if errors.Is(got, errSentinel) != tt.wantIs {
				t.Fatalf("errors.Is(sentinel) = %v, want %v", !tt.wantIs, tt.wantIs)
			}
		})
	}
}

func TestStandardMessages(t *testing.T) {
	tests := []struct {
		path, tag, param string
		want             string
		ok               bool
	}{
		{"name", "required", "", "name is required", true},
		{"name", "required_if", "", "name is required", true},
		{"auth_method", "oneof", "password otp magic_link", "auth_method must be one of: password, otp, magic_link", true},
		{"email", "authemail", "", "email is invalid", true},
		{"email", "email", "", "email is invalid", true},
		{"user.email", "authemail", "", "user.email is invalid", true},
		{"password.min_length", "gte", "6", "password.min_length must be at least 6", true},
		{"otp.length", "lte", "12", "otp.length must be at most 12", true},
		{"name", "min", "3", "name must be at least 3 characters", true},
		{"name", "max", "3", "name must be at most 3 characters", true},
		{"name", "runemax", "25", "name must be at most 25 characters", true},
		{"api_key", "secret_set", "", "api_key is required", true},
		{"name", "unknown", "", "", false},
	}
	for _, tt := range tests {
		got, ok := validate.StandardMessages(tt.path, tt.tag, tt.param)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("StandardMessages(%q,%q,%q) = (%q,%v), want (%q,%v)", tt.path, tt.tag, tt.param, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRangeMessage(t *testing.T) {
	tests := []struct {
		path, tag, param string
		want             string
		ok               bool
	}{
		{"", "gte", "4", "", false},
		{"otp.length", "gte", "4", "otp.length must be between 4 and 12", true},
		{"otp.length", "gte", "5", "", false},
		{"otp.length", "lte", "12", "otp.length must be between 4 and 12", true},
		{"otp.length", "lte", "11", "", false},
		{"otp.length", "min", "4", "", false},
	}
	for _, tt := range tests {
		got, ok := validate.RangeMessage(tt.path, tt.tag, tt.param, 4, 12)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("RangeMessage(%q,%q,%q) = (%q,%v), want (%q,%v)", tt.path, tt.tag, tt.param, got, ok, tt.want, tt.ok)
		}
	}
}
