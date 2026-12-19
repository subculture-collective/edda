package srd521

import "testing"

func TestMagicAuraMaskTypeLifetime(t *testing.T) {
	first := MagicAura{Cast: "first", Mode: "mask", MaskType: "humanoid", MaskOrder: 1, LastAt: 1, Days: 1, ExpiresAt: 86401}
	second := MagicAura{Cast: "second", Mode: "mask", MaskType: "fiend", MaskOrder: 2, LastAt: 1, Days: 1, ExpiresAt: 86401}
	effects := map[string]MagicAura{"a": first, "b": second}
	if got := ApparentMagicType(effects, "undead", 86400); got != "fiend" {
		t.Fatalf("latest %s", got)
	}
	if got := ApparentMagicType(effects, "undead", 86401); got != "undead" {
		t.Fatalf("expiry %s", got)
	}
	second.MaskType = "unqualified"
	effects["b"] = second
	if got := ApparentMagicType(effects, "undead", 2); got != "humanoid" {
		t.Fatalf("invalid type %s", got)
	}
}
