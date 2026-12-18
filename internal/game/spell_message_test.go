package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestMessagePathRequiresExactKnownBarrierFacts(t *testing.T) {
	distance, inches, silence, familiar, beyond := 120, 0, false, false, false
	p := MessagePathInput{Recipient: uuid.New(), Distance: &distance, Silence: &silence, Barrier: "open", Inches: &inches, Familiar: &familiar, KnownBeyond: &beyond}
	if !p.Passes() {
		t.Fatal("open path must not require familiarity or knowing beyond")
	}
	inches = 1
	if p.Valid() {
		t.Fatal("open path accepted a solid barrier thickness")
	}
	p.Barrier = "metal"
	if p.Passes() {
		t.Fatal("unknown creature beyond metal accepted")
	}
	familiar, beyond = true, true
	if !p.Passes() {
		t.Fatal("one inch of metal is not Message's threshold")
	}
	inches = 12
	if p.Passes() {
		t.Fatal("a foot of metal is blocked")
	}
	inches = 1
	p.Barrier = "lead"
	if p.Passes() {
		t.Fatal("a thin lead sheet blocks")
	}
	p.Barrier = "other-solid"
	if !p.Passes() {
		t.Fatal("known creature beyond another solid material allowed")
	}
	p.Silence = nil
	if p.Valid() {
		t.Fatal("unknown magical silence inferred safe")
	}
}
