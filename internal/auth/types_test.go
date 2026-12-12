package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRequestValidate(t *testing.T) {
	tests := []struct {
		name    string
		req     Request
		wantErr string
	}{
		{name: "empty email is allowed", req: Request{}},
		{name: "valid email", req: Request{Email: "ada@example.com"}},
		{name: "invalid email", req: Request{Email: "not-an-email"}, wantErr: "validation error: Email is invalid"},
		{name: "first name too long", req: Request{FirstName: strings.Repeat("a", 26)}, wantErr: "validation error: FirstName must be at most 25 characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("error = %v, want %v", err, ErrValidation)
			}
			if !strings.HasPrefix(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want prefix %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestChallengeResult(t *testing.T) {
	got := challengeResult("otp", 90*time.Second)
	if got.Status != StatusChallengeSent || got.ChallengeType != "otp" || got.ExpiresIn != 90 {
		t.Fatalf("challengeResult = %+v", got)
	}
}

func TestMagicLinkURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		token   string
		email   string
		want    string
	}{
		{
			name:    "includes token and email",
			baseURL: "http://localhost:3000/",
			token:   "tok",
			email:   "ada@example.com",
			want:    "http://localhost:3000/auth/callback?email=ada%40example.com&token=tok",
		},
		{
			name:    "omits empty email",
			baseURL: "http://localhost:3000",
			token:   "tok",
			want:    "http://localhost:3000/auth/callback?token=tok",
		},
		{
			name:    "falls back when base url cannot be parsed",
			baseURL: "http://[::1",
			token:   "a b",
			email:   "ada@example.com",
			want:    "http://[::1/auth/callback?token=a+b",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := magicLinkURL(tt.baseURL, tt.token, tt.email); got != tt.want {
				t.Fatalf("magicLinkURL = %q, want %q", got, tt.want)
			}
		})
	}
}
