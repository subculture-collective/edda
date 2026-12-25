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
