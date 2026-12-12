package app

import "testing"

func TestSettingsValidationMessage(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		tag    string
		param  string
		want   string
		wantOK bool
	}{
		{name: "min_length gte", path: "password.min_length", tag: "gte", param: "6", want: "password.min_length must be at least 6", wantOK: true},
		{name: "min_length other tag uses standard message", path: "password.min_length", tag: "lte", param: "6", want: "password.min_length must be at most 6", wantOK: true},
		{name: "otp ttl gte 30", path: "otp.ttl_seconds", tag: "gte", param: "30", want: "otp.ttl_seconds must be at least 30", wantOK: true},
		{name: "otp ttl gte other param uses standard message", path: "otp.ttl_seconds", tag: "gte", param: "31", want: "otp.ttl_seconds must be at least 31", wantOK: true},
		{name: "otp ttl lte other param uses standard message", path: "otp.ttl_seconds", tag: "lte", param: "30", want: "otp.ttl_seconds must be at most 30", wantOK: true},
		{name: "otp ttl lte 86400", path: "otp.ttl_seconds", tag: "lte", param: "86400", want: "otp.ttl_seconds must be at most 86400", wantOK: true},
		{name: "otp ttl gte 86400 uses standard message", path: "otp.ttl_seconds", tag: "gte", param: "86400", want: "otp.ttl_seconds must be at least 86400", wantOK: true},
		{name: "otp ttl lte other param uses standard message", path: "otp.ttl_seconds", tag: "lte", param: "86401", want: "otp.ttl_seconds must be at most 86401", wantOK: true},
		{name: "sendgrid key required_if", path: "mail.sendgrid.api_key", tag: "required_if", want: "mail.sendgrid.api_key is required", wantOK: true},
		{name: "sendgrid key secret_set", path: "mail.sendgrid.api_key", tag: "secret_set", want: "mail.sendgrid.api_key is required", wantOK: true},
		{name: "sendgrid key sendgrid_key", path: "mail.sendgrid.api_key", tag: "sendgrid_key", want: "mail.sendgrid.api_key is required", wantOK: true},
		{name: "sendgrid key unrelated tag uses standard message", path: "mail.sendgrid.api_key", tag: "gte", param: "1", want: "mail.sendgrid.api_key must be at least 1", wantOK: true},
		{name: "unknown tag has no message", path: "mail.sendgrid.api_key", tag: "unknown", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := settingsValidationMessage(tt.path, tt.tag, tt.param)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("settingsValidationMessage(%q, %q, %q) = (%q, %v), want (%q, %v)", tt.path, tt.tag, tt.param, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
