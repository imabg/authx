package users

import (
	"strings"
	"testing"

	"github.com/imabg/authx/internal/validate"
)

type runeProbe struct {
	FirstName *string `json:"first_name" validate:"omitempty,runemax=30"`
	LastName  *string `json:"last_name" validate:"omitempty,runemax=60"`
}

type maxProbe struct {
	FirstName *string `json:"first_name" validate:"omitempty,max=30"`
	LastName  *string `json:"last_name" validate:"omitempty,max=60"`
}

func TestProfileMessagesUseConfiguredLimits(t *testing.T) {
	long := strings.Repeat("a", 31)
	longLast := strings.Repeat("b", 61)

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "runemax first name uses package limit",
			err:  validate.Struct(runeProbe{FirstName: &long}),
			want: "first_name must be at most 25 characters",
		},
		{
			name: "runemax last name uses package limit",
			err:  validate.Struct(runeProbe{LastName: &longLast}),
			want: "last_name must be at most 50 characters",
		},
		{
			name: "max first name uses package limit",
			err:  validate.Struct(maxProbe{FirstName: &long}),
			want: "first_name must be at most 25 characters",
		},
		{
			name: "max last name uses package limit",
			err:  validate.Struct(maxProbe{LastName: &longLast}),
			want: "last_name must be at most 50 characters",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapProfileValidationError(tt.err)
			if got == nil || !strings.Contains(got.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", got, tt.want)
			}
		})
	}
}
