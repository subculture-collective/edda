package engine

import (
	"context"
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type charmAwareRecorder struct {
	pgx.Tx
	writes [][]any
}

func (r *charmAwareRecorder) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	r.writes = append(r.writes, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestOnlyExactCharmSpellsRecordEndingAwareness(t *testing.T) {
	for _, c := range []struct {
		spell, source string
		want          bool
	}{
		{srd521.CharmPersonSpell, srd521.CharmPersonSource, true},
		{srd521.CharmMonsterSpell, srd521.CharmMonsterSource, true},
		{srd521.CharmPersonSpell, srd521.CharmMonsterSource, false},
		{srd521.CharmMonsterSpell, "", false},
		{srd521.HypnoticPatternSpell, srd521.SourceID(srd521.HypnoticPatternSpell), false},
		{srd521.EyebiteSpell, srd521.SourceID(srd521.EyebiteSpell), false},
		{srd521.TurnUndeadSpell, srd521.TurnUndeadConditionSource, false},
		{srd521.AbjureFoesSpell, srd521.SourceID(srd521.AbjureFoesSpell), false},
	} {
		t.Run(c.spell+"/"+c.source, func(t *testing.T) {
			tx := &charmAwareRecorder{}
			a := combat.Affliction{Spell: c.spell, Source: c.source, CastID: uuid.NewString(), CasterID: uuid.New(), TargetID: uuid.New(), DamageEnds: true}
			campaign := uuid.New()
			if err := recordCharmEnded(t.Context(), tx, campaign, []combat.Affliction{a}); err != nil {
				t.Fatal(err)
			}
			if !c.want {
				if len(tx.writes) != 0 {
					t.Fatalf("unrelated source granted awareness: %+v", tx.writes)
				}
				return
			}
			if len(tx.writes) != 1 {
				t.Fatalf("lost actual spell awareness: %+v", tx.writes)
			}
			args := tx.writes[0]
			var stored srd521.CharmAwareness
			if json.Unmarshal(args[0].([]byte), &stored) != nil || stored.CastID != a.CastID || stored.CasterID != a.CasterID.String() || stored.Spell != a.Spell ||
				args[1] != a.TargetID || args[2] != campaign {
				t.Fatalf("wrong private recipient or source: %+v %+v", stored, args)
			}
		})
	}
}
