package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestIllusoryScriptActualLanguageAndReadModes(t *testing.T) {
	if !ScriptLanguageKnown("Common") || ScriptLanguageKnown("Elvish") {
		t.Fatal("unproven language grant")
	}
	yes := true
	caster, reader, other := uuid.New(), uuid.New(), uuid.New()
	d := ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: uuid.New(), Material: uuid.New(), TouchSeconds: 60, Suitable: &yes, Original: "original", Readers: []uuid.UUID{reader}, Mode: "alternate", Alternate: "alternate", Handwriting: "other hand", Language: "Common"}
	m := ScriptMark{CastID: uuid.New(), Caster: caster, CasterName: "Writer", ItemName: "Paper", Started: 10, Expires: 10 + ScriptSeconds, Script: d}
	if !m.Valid() || m.View(caster, 10).Text != "original" || m.View(reader, 10).Text != "original" || m.View(other, 10).Text != "alternate" || m.View(other, m.Expires).Text != "original" {
		t.Fatal("reader or lifecycle mismatch")
	}
}
