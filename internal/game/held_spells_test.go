package game

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestPhantasmRuling(t *testing.T) {
	here, who := uuid.New(), uuid.New()
	spell, _ := srd521.CohortSpellByID(srd521.PhantasmalForceSpell)
	read := func(choice, possible, rest string) *heldRuling {
		return readHeldRuling(fmt.Appendf(nil, `{"srd521_held_ruling":{"profile":"held-v1","location_id":%q,"spell":"phantasmal-force","choice":"","slot":0,"who":[%q],"what":"A cage of fire","possible":%s,"why":"",%s}}`, here, who, possible, rest), &here, spell, choice, 3)
	}
	for rest, want := range map[string]string{
		`"does":"studies"`:                         srd521.PhantasmStudied,
		`"does":"fights","harm":"phantasm-stands"`: "",
		`"does":"studies","harm":"phantasm-hunts"`: srd521.PhantasmStudied,
	} {
		for _, choice := range []string{"", srd521.CohortMastery} {
			r := read(choice, "true", rest)
			if r == nil || r.Order() != want || srd521.PhantasmHurts(r.Harm) != strings.Contains(r.said(), "2d8") {
				t.Errorf("%q %s: %+v", choice, rest, r)
			}
		}
	}
	for _, rest := range []string{`"does":""`, `"does":"goes"`, `"does":"studies","harm":"harmless"`, `"does":"studies","harm":""`, `"does":"studies","hurts":"yes"`} {
		if r := read("", "true", rest); rest != `"does":"studies","harm":""` && r != nil {
			t.Errorf("%s: %+v", rest, r)
		}
	}
	if r := read("", "false", `"does":""`); r == nil || r.Possible {
		t.Errorf("a no is an answer: %+v", r)
	}
	if r := read("", "false", `"does":"","harm":"phantasm-hunts"`); r != nil {
		t.Errorf("what can't be hurts nobody: %+v", r)
	}
	// Only a phantasm hurts.
	suggestion, _ := srd521.CohortSpellByID(srd521.SuggestionSpell)
	raw := fmt.Appendf(nil, `{"srd521_held_ruling":{"profile":"held-v1","location_id":%q,"spell":"suggestion","choice":"suggest-words","slot":0,"who":[%q],"what":"Go home","possible":true,"why":"","does":"goes","harm":"phantasm-hunts"}}`, here, who)
	if r := readHeldRuling(raw, &here, suggestion, srd521.SuggestWords, 2); r != nil {
		t.Errorf("a suggestion that hurts: %+v", r)
	}
}

// Nobody hears of a repeated save before its moment comes.
func TestRepeatedSaveFreesInTime(t *testing.T) {
	cast, here, bram, kit := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	stats := fmt.Appendf(nil, `{"srd521":{"casting":{"concentration":{"id":%q,"spell":"hold-person","started_at":100,"expires_at":160}}},
		"srd521_story_magic":[{"cast_id":%q,"spell":"hold-person","slot":3,"at":100,"held":[{"id":%q,"name":"Bram","until":112},{"id":%q,"name":"Kit"}]}]}`, cast, cast, bram, kit)
	for now, want := range map[int]string{100: "Bram and Kit", 111: "Bram and Kit", 112: "Kit", 159: "Kit", 160: ""} {
		got := ""
		for _, m := range StoryMagicOn(stats, &here, now) {
			got += m.heldNames()
		}
		if got != want {
			t.Errorf("at %d the spell holds %q, not %q", now, got, want)
		}
	}
	// A ward tells itself when its hold on a creature ends.
	if (StoryMagic{Spell: srd521.SymbolSpell, Ward: &WardRecord{}}).Freed(HeldOne{Until: 5}, 10) {
		t.Error("a ward's hold is a repeated save")
	}
}
