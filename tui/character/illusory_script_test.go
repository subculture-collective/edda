package character

import (
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"strings"
	"testing"
)

func TestTUIIllusoryScriptAuthorizedProjection(t *testing.T) {
	m := New()
	m.SetSize(160, 100)
	sheet := &srd521.CharacterSheet{Capabilities: []srd521.Capability{{ID: "illusory-script-read:paper", Label: "Illusory Script reading: Public alternate story", SourceID: srd521.ScriptSource, Playable: false}}}
	m.Show(&game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Reader"}, RulesVersion: "srd-5.2.1", Sheet: sheet})
	if got := m.View(); !strings.Contains(got, "Public alternate story") || strings.Contains(got, "PRIVATE ORIGINAL") {
		t.Fatalf("unexpected reader view %s", got)
	}
}
