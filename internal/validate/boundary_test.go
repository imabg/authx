package validate_test

import (
	"testing"

	"github.com/imabg/authx/internal/validate"
)

func TestRuneMaxBoundaries(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		tag     string
		wantErr bool
	}{
		{name: "length equal to limit passes", value: "ab", tag: "runemax=2"},
		{name: "length over limit fails", value: "abc", tag: "runemax=2", wantErr: true},
		{name: "zero limit accepts empty", value: "", tag: "runemax=0"},
		{name: "zero limit rejects one rune", value: "a", tag: "runemax=0", wantErr: true},
		{name: "negative limit rejects empty", value: "", tag: "runemax=-1", wantErr: true},
		{name: "non-numeric limit rejects empty", value: "", tag: "runemax=x", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validate.V().Var(tt.value, tt.tag)
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

type skippedJSON struct {
	Plain  string `validate:"required"`
	Hidden string `json:"-" validate:"required"`
}

func TestFieldNameFallbacks(t *testing.T) {
	err := validate.Struct(skippedJSON{Plain: "x"})
	fe, ok := validate.First(err)
	if !ok || fe.Field != "Hidden" {
		t.Fatalf("json:\"-\" field name = %+v, want Hidden", fe)
	}
	err = validate.Struct(skippedJSON{Hidden: "x"})
	fe, ok = validate.First(err)
	if !ok || fe.Field != "Plain" {
		t.Fatalf("untagged field name = %+v, want Plain", fe)
	}
}

type innerJSON struct {
	Value string `json:"value" validate:"required"`
}

type outerJSON struct {
	Inner *innerJSON `json:"inner" validate:"required"`
}

func TestJSONPathStopsAtNestedLeaf(t *testing.T) {
	// A nil pointer-to-struct leaf exercises the loop bound on the final path segment.
	if path := validate.JSONPath(validate.Struct(outerJSON{})); path != "inner" {
		t.Fatalf("path = %q, want inner", path)
	}
}
