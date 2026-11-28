package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateCharacterName(t *testing.T) {
	longest := strings.Repeat("é", MaxCharacterNameRunes) // 128 bytes
	for _, tc := range []struct {
		name  string
		want  error
		blank bool
	}{
		{name: "", want: ErrCharacterNameRequired, blank: true},
		{name: " \t\n\u00a0\u3000", want: ErrCharacterNameRequired, blank: true},
		{name: "\u200b", want: ErrCharacterNameRequired, blank: true},
		{name: " \u200b\u200c\u200d\u200e\u2060\u00ad\ufeff ", want: ErrCharacterNameRequired, blank: true},
		{name: "\x00\x07\u009f", want: ErrCharacterNameRequired, blank: true},
		{name: "\u034f\u115f\u1160\u3164\uffa0\ufe0f\U000e0100", want: ErrCharacterNameRequired, blank: true},
		{name: strings.Repeat("\u200b", MaxCharacterNameRunes+1), want: ErrCharacterNameRequired, blank: true},
		{name: "Mara"},
		{name: "Ø"},
		{name: "李"},
		{name: "🜂"},
		{name: "می\u200cرا"}, // a joiner inside a visible name stays allowed
		{name: longest},
		{name: "  " + longest + "\n"}, // surrounding white space does not count
		{name: longest + "é", want: ErrCharacterNameTooLong},
	} {
		if err := ValidateCharacterName(tc.name); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("ValidateCharacterName(%q) = %v, want %v", tc.name, err, tc.want)
		}
		if got := CharacterNameBlank(tc.name); got != tc.blank {
			t.Errorf("CharacterNameBlank(%q) = %v, want %v", tc.name, got, tc.blank)
		}
	}
	if got, want := ErrCharacterNameTooLong.Error(), "character name must be 64 characters or fewer"; got != want {
		t.Errorf("ErrCharacterNameTooLong = %q, want %q", got, want)
	}
}
