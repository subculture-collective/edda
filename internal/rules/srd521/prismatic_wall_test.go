package srd521

import (
	"slices"
	"strings"
	"testing"
)

// The wall that Edda plays has the numbers of the pinned source record.
func TestPrismaticWallAgreesWithSourceRecord(t *testing.T) {
	records := loadSpells216(t).Records
	i := slices.IndexFunc(records, func(s SpellRecord) bool { return s.ID == SourceID(PrismaticWallSpell) })
	if i < 0 {
		t.Fatal("no source record")
	}
	spell, ok := StorySpellByID(PrismaticWallSpell)
	d, layers := records[i].SourceDetails.PrismaticWall, PrismaticLayers()
	if !ok || spell.Level != records[i].Level || spell.Seconds != records[i].DurationSeconds || spell.Concentration != 0 || !spell.Somatic {
		t.Fatalf("%+v and %+v", spell, records[i])
	}
	facts, _ := WallByID(PrismaticWallSpell, WallGlobe)
	if facts.AC != d.ArmorClass || facts.Room != d.GlobeDiameterFeet || !facts.Opaque || !facts.Layered || PrismaticNear != d.BlindnessDistanceFeet || PrismaticBright != d.BrightLightFeet || PrismaticDim != d.DimLightExtraFeet || len(layers) != d.LayerCount {
		t.Fatalf("%+v and %+v", facts, d)
	}
	if glare := PrismaticGlare(); glare.Ability != d.BlindnessSave || glare.Condition != ConditionBlinded || glare.Seconds != d.BlindnessSeconds {
		t.Fatalf("glare %+v", glare)
	}
	for i, l := range layers {
		want, s := d.Layers[i], l.Strike()
		if l.Color != want.Color || s.Ability != d.LayerSave || l.At != want.DestroyDamage || (l.Breaks == "") != (want.DestroyDamageType == "none") || l.Breaks != "" && l.Breaks != want.DestroyDamageType {
			t.Errorf("%+v and %+v", l, want)
		}
		if want.DiceCount > 0 && (!s.Half || !slices.Equal(s.Damage, []DamageDice{{want.DamageType, want.DiceCount, want.DieSides}})) || want.DiceCount == 0 && (s.Half || len(s.Damage) > 0) {
			t.Errorf("the %s layer deals %+v", l.Color, s.Damage)
		}
	}
	if layers[5].Condition != d.IndigoCondition || layers[6].Condition != d.VioletCondition {
		t.Errorf("%+v", layers[5:])
	}
}

func TestPrismaticLayersFallInOrder(t *testing.T) {
	for gone, want := range map[int]string{-1: "red", 0: "red", 4: "blue", 6: "violet"} {
		if left := PrismaticLeft(gone); left[0].Color != want || len(left) != 7-max(0, gone) {
			t.Errorf("without %d: %+v", gone, left)
		}
	}
	if len(PrismaticLeft(7))+len(PrismaticLeft(9)) != 0 {
		t.Error("a layer is left of none")
	}
	if got := PrismaticMeans(); !slices.Equal(got, []string{MeansWind, MeansPassage, MeansDaylight, MeansDispel}) {
		t.Errorf("means: %v", got)
	}
	if got := PrismaticLayers(); got[0].Needs() != "25 Cold damage" || got[1].Needs() != "a strong wind" {
		t.Errorf("%q, %q", got[0].Needs(), got[1].Needs())
	}
}

func TestPrismaticWallEffect(t *testing.T) {
	for choice, want := range map[string]string{WallFlat: "up to 90 feet long, 30 feet high and 1 inch thick", WallGlobe: "a globe up to 30 feet across"} {
		if got := wallEffect(PrismaticWallSpell, choice, 9); !strings.Contains(got, want) || !strings.Contains(got, "red, orange, yellow, green, blue, indigo, violet") {
			t.Errorf("%s: %s", choice, got)
		}
	}
	if !MakesWall(PrismaticWallSpell) {
		t.Error("it makes no wall")
	}
}
