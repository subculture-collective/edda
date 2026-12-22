//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// knockedOut requires a live knock-out on creature id: alive at 1 Hit Point,
// Prone and Unconscious.
func (e *circleEnv) knockedOut(id uuid.UUID) {
	e.t.Helper()
	var hp int
	var alive bool
	var properties, raw []byte
	e.must(testPool.QueryRow(context.Background(), `SELECT hp,alive,properties,properties->'srd521_knock_out' FROM npcs WHERE id=$1`, id).Scan(&hp, &alive, &properties, &raw))
	conditions, err := srd521.DecodeConditions(properties)
	e.must(err)
	record, err := srd521.DecodeKnockOut(raw)
	e.must(err)
	if hp != 1 || !alive || !conditions.Prone || !conditions.KnockedOut() || !record.Live() || record.Rest != srd521.KnockOutResting {
		e.t.Fatalf("not knocked out: hp=%d alive=%t %+v %+v", hp, alive, conditions, record)
	}
}

// #2066: a melee spell attack may knock its target out, in and out of an
// encounter. The spell's own effects still follow the hit.
func TestIntegrationKnockOutWithAMeleeSpellAttack(t *testing.T) {
	t.Run("in an encounter", func(t *testing.T) {
		e := newCircleEnv(t, "Knock Out Chill Touch")
		e.entitle("chill-touch")
		rival := startWaveEncounter(t, e, false)
		p := e.prepare(e.spell("chill-touch+knock-out", 0))
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Knock out: if this hit") || !slices.Contains(p.SourceIDs, srd521.KnockOutSource) {
			t.Fatalf("preview: %+v", p)
		}
		// 3d10 of 10 on a Critical Hit leaves 140 of 200 Hit Points: no knock-out.
		e.dice.face = 20
		if hit := e.cast("chill-touch+knock-out", 0, rival); e.hp(rival) != "140" || strings.Contains(e.encode(hit), "Knock out") {
			t.Fatalf("above 0: %+v", hit)
		}
		e.endTurnWith(3)
		e.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, rival)
		e.dice.face = 20
		hit := e.cast("chill-touch+knock-out", 0, rival)
		if !strings.Contains(hit.Results[0].Outcome, "Unconscious instead of dying") || !slices.Contains(hit.SourceIDs, srd521.KnockOutSource) || e.encounter().Status != "completed" {
			t.Fatalf("knock-out: %+v encounter %s", hit, e.encounter().Status)
		}
		e.knockedOut(rival)
	})
	t.Run("outside an encounter", func(t *testing.T) {
		e := newCircleEnv(t, "Knock Out Vampiric Touch")
		e.entitle("vampiric-touch")
		first, second := e.creature("Ghoul", 5, 5, "none"), e.creature("Ghast", 5, 5, "none")
		e.exec(`UPDATE player_characters SET hp=40 WHERE id=$1`, e.mira)
		// Half the damage dealt is regained, and the repeat may choose it too.
		e.dice.face = 12
		if touch := e.cast("vampiric-touch+knock-out", 3, first); !strings.Contains(touch.Results[0].Outcome, "Unconscious instead of dying") || e.casterHP() != "49" {
			t.Fatalf("Vampiric Touch: %+v caster %s", touch, e.casterHP())
		}
		e.knockedOut(first)
		if again := e.cast("vampiric-touch:repeat+knock-out", 0, second); !strings.Contains(again.Results[0].Outcome, "Unconscious instead of dying") {
			t.Fatalf("repeat: %+v", again)
		}
		e.knockedOut(second)
		// Without the choice the next touch kills.
		e.cast("vampiric-touch:repeat", 0, first)
		if e.hp(first) != "0" {
			t.Fatalf("killed: %s", e.hp(first))
		}
	})
	t.Run("a later strike", func(t *testing.T) {
		e := newCircleEnv(t, "Knock Out Flame Blade")
		e.entitle(srd521.FlameBladeSpell)
		rival := startWaveEncounter(t, e, false)
		// Evoking the blade attacks nobody, a Fire Bolt is ranged and a
		// Fireball asks for a save.
		e.unavailable("flame-blade+knock-out", 2, srd521.KnockOutNoAttackReason)
		e.unavailable("fire-bolt+knock-out", 0, srd521.KnockOutMeleeReason)
		e.unavailable("fireball+knock-out", 3, srd521.KnockOutNoAttackReason)
		e.cast("flame-blade", 3, e.mira)
		e.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, rival)
		e.dice.face = 15
		if hit := e.cast("flame-blade:repeat+knock-out", 0, rival); !strings.Contains(hit.Results[0].Outcome, "Unconscious instead of dying") {
			t.Fatalf("strike: %+v", hit)
		}
		e.knockedOut(rival)
	})
}

// #2066: the choice made with the cast holds through Seeking Spell's and
// Empowered Spell's decisions.
func TestIntegrationKnockOutThroughMetamagicDecisions(t *testing.T) {
	for _, c := range []struct {
		name, option, choice string
		cast, decision       []int
	}{
		{"seeking", "seeking-spell", srd521.SeekingDecision, []int{2}, []int{15, 8, 8}},
		{"empowered", "empowered-spell", srd521.EmpoweredAccept, []int{15, 8, 8}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newMetamagicTable(t, []string{c.option, "subtle-spell", "distant-spell", "quickened-spell"}, "shocking-grasp")
			f.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			f.act(srd521.SpellCast, "shocking-grasp+knock-out", f.target, c.cast...)
			if f.encounter().RollWindowOpen() == nil {
				t.Fatal("no decision is open")
			}
			result := f.act(combat.EncounterRollChoice, c.choice, uuid.Nil, c.decision...)
			if !strings.Contains(result.Narrative, "Unconscious instead of dying") || f.encounter().Status != "completed" {
				t.Fatalf("%s", result.Narrative)
			}
			f.asleep(f.target, srd521.KnockOutResting)
		})
	}
}
