package srd521

import (
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestMagicMouthDeclarationBoundaries(t *testing.T) {
	yes, no := true, false
	dist := 30
	loc := uuid.New()
	d := MagicMouthDeclaration{Profile: "magic-mouth-declaration-v1", Location: loc, Object: uuid.New(), Distance: &dist, Visible: &yes, CarriedByOther: &no, Spoken: &yes, Message: strings.TrimSpace(strings.Repeat("word ", 25)), DeliverySeconds: 600, TriggerSense: "visual", Trigger: "a creature approaches", Repeat: &no}
	if d.Validate(loc) != nil || !d.Eligible() {
		t.Fatal("valid boundary rejected")
	}
	d.Message += " word"
	if d.Validate(loc) == nil {
		t.Fatal("26 words")
	}
	d.Message = "message"
	d.DeliverySeconds = 601
	if d.Validate(loc) == nil {
		t.Fatal("601 seconds")
	}
	d.DeliverySeconds = 600
	d.TriggerSense = "smell"
	if d.Validate(loc) == nil {
		t.Fatal("nonvisual/inaudible trigger")
	}
	d.TriggerSense = "audible"
	d.Spoken = &no
	if d.Validate(loc) == nil {
		t.Fatal("unspoken message")
	}
	d.Spoken = &yes
	dist = 31
	if d.Eligible() {
		t.Fatal("31ft")
	}
	dist = 30
	d.CarriedByOther = &yes
	if d.Eligible() {
		t.Fatal("other's object")
	}
}
