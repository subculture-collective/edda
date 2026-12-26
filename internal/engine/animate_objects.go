package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmAnimatedObjects gives life to the ruled objects (docs/summons.md): each
// becomes an NPC row with the caster's bond, and joins an active encounter right
// after the caster. The count and what each object is were read again under lock.
func confirmAnimatedObjects(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if pc.CurrentLocationID == nil || sheet.Spellcasting == nil || len(plan.Animates) == 0 {
		return ErrActionRefresh
	}
	var ids []uuid.UUID
	var joining []combat.EncounterActor
	names := map[string]int{}
	for _, o := range plan.Animates {
		summon, m, err := srd521.NewAnimatedObject(o.Kind, pc.ID.String(), request.ActionID.String(), r.SlotLevel, srd521.SpellAttackModifier(sheet).Value, sheet.Spellcasting.Modifier.Value, r.TimeAfter)
		if err != nil {
			return ErrActionRefresh
		}
		name := "Animated " + o.Name
		if names[name]++; names[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, names[name])
		}
		hp := m.HP.Average
		id, err := placeSummon(ctx, tx, campaignID, pc, name, hp, o.Feet, summon)
		if err != nil {
			return err
		}
		ids = append(ids, id)
		joining = append(joining, summonedActor(id, name, hp, m.Speeds["walk"], o.Kind, o.Feet, summon))
		r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: fmt.Sprintf("comes to life %d feet from you with AC %d and %d Hit Points", o.Feet, m.AC, hp), HPAfter: &hp})
	}
	if err := logSummoned(ctx, tx, campaignID, "Animate Objects", "Objects come to life.", ids...); err != nil {
		return err
	}
	if activeEncounter(encounter) {
		for _, a := range slices.Backward(joining) {
			encounter.JoinAlly(a)
		}
	}
	return nil
}

// settleFleeting turns the objects Animate Objects no longer holds back into
// ordinary ones, and has giant insects disappear: those at 0 Hit Points, and all of a cast
// whose Concentration or time is over. A Phantom Steed whose spell is over starts to fade,
// and is gone a minute later. An ally of Planar Ally whose service is over has gone home. In
// an encounter each keeps its place in the turn order at 0 Hit Points, where it does
// nothing. The note says what became of them.
func settleFleeting(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (string, error) {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return "", err
	}
	gone, err := db.SettleFleeting(ctx, tx, campaignID, now)
	if err != nil {
		return "", err
	}
	if activeEncounter(encounter) {
		// The clock may have ended some before the encounter heard of it.
		for _, a := range encounter.Allies() {
			if a.HP <= 0 || a.Foe == nil || a.Foe.Summon == nil || !a.Foe.Summon.Fleeting() && !a.Foe.Summon.Hired() && !a.Foe.Summon.Phantom() {
				continue
			}
			// An ally that goes home lives on. It has lost its bond.
			var serves bool
			var fades int
			if err := tx.QueryRow(ctx, `SELECT alive AND properties ? '`+srd521.SummonKey+`',COALESCE((CASE WHEN properties->'`+srd521.SummonKey+`' ? 'fading' THEN properties->'`+srd521.SummonKey+`'->>'controlled_until' END)::int,0) FROM npcs WHERE id=$1 AND campaign_id=$2`, a.ID, campaignID).Scan(&serves, &fades); err != nil {
				return "", err
			}
			if serves {
				if fades > 0 && !a.Foe.Summon.Fading {
					encounter.Fade(a.ID, fades)
					if !slices.ContainsFunc(gone, func(o db.GoneSummon) bool { return o.ID == a.ID }) {
						gone = append(gone, db.GoneSummon{ID: a.ID, Name: a.Name, Source: a.Foe.Summon.Source, FadesAt: fades})
					}
				}
				continue
			}
			encounter.SetHP(a.ID, 0)
			if !slices.ContainsFunc(gone, func(o db.GoneSummon) bool { return o.ID == a.ID }) {
				gone = append(gone, db.GoneSummon{ID: a.ID, Name: a.Name, Source: a.Foe.Summon.Source})
			}
		}
	}
	return goneNote(gone), nil
}

// goneNote says which objects are ordinary ones again, and which insects,
// spirits, steeds and allies are gone.
func goneNote(gone []db.GoneSummon) string {
	var whole, notes []string
	for _, o := range gone {
		if o.Source == srd521.GiantInsectSpell || o.Source == srd521.SummonDragonSpell {
			notes = append(notes, o.Name+" disappears.")
			continue
		}
		if o.Source == srd521.PhantomSteedSpell {
			if o.FadesAt > 0 {
				notes = append(notes, "The spell that made "+o.Name+" is over: the steed starts to fade, and is gone in a minute. Whoever rides it has that long to dismount.")
			} else {
				notes = append(notes, o.Name+" is gone, and its gear with it.")
			}
			continue
		}
		if o.Source == srd521.PlanarAllySpell {
			notes = append(notes, o.Name+" goes back to its home plane.")
			continue
		}
		if o.Damage > 0 {
			notes = append(notes, fmt.Sprintf("%s is an ordinary object again, and takes the %d damage that was left.", o.Name, o.Damage))
			continue
		}
		whole = append(whole, o.Name)
	}
	switch n := len(whole); {
	case n == 1:
		notes = append(notes, whole[0]+" is an ordinary object again.")
	case n > 1:
		notes = append(notes, strings.Join(whole[:n-1], ", ")+" and "+whole[n-1]+" are ordinary objects again.")
	}
	return strings.Join(notes, " ")
}
