package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmGuardian places the caster's guardian in the ruled space
// (docs/spell-cohort.md). An earlier one is replaced.
func confirmGuardian(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, request PreparedAction, item *srd521.ItemCasting, r *srd521.CohortCastReceipt) error {
	scene, _ := game.ReadGuardianScene(pc.Stats, pc.CurrentLocationID)
	if scene.Space == nil || !scene.Space.CanAppear(srd521.GuardianRangeFeet) {
		return ErrActionRefresh
	}
	g := srd521.Guardian{Profile: srd521.GuardianProfile, CastID: request.ActionID.String(), LocationID: pc.CurrentLocationID.String(), Slot: r.SlotLevel, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.GuardianSeconds, ItemDC: item.LaterDC()}
	if err := saveGuardian(ctx, tx, campaignID, pc.ID, &g); err != nil {
		return err
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: "Guardian of Faith", Outcome: fmt.Sprintf("a Large spectral guardian appears in an unoccupied space %d feet from you, for 8 hours or until it has dealt %d damage; it can't be harmed", scene.Space.DistanceFeet, srd521.GuardianLimit)})
	return nil
}

// saveGuardian writes the caster's guardian, or removes it when nil.
func saveGuardian(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, g *srd521.Guardian) error {
	if g == nil {
		return guarded(ctx, tx, `UPDATE player_characters SET stats=stats-'`+srd521.GuardianKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, caster, campaignID)
	}
	encoded, err := json.Marshal(g)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.GuardianKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, caster, campaignID)
}

// guardianMembers are the enemies the GM rules within 10 feet of the guardian:
// never the caster or an ally.
func guardianMembers(encounter *combat.Encounter, caster *areaCaster) []uuid.UUID {
	scene, _ := game.ReadGuardianScene(caster.Stats, caster.Location)
	members := []uuid.UUID{}
	for _, a := range encounter.Actors {
		if !a.Player && !a.Ally && slices.Contains(scene.Within, a.ID) {
			members = append(members, a.ID)
		}
	}
	return members
}

// syncGuardian keeps the encounter's guardian zone true to the saved guardian.
// An encounter that starts, or a cast made, beside a creature does not count as
// that creature moving near it.
func (r *emanationRun) syncGuardian(encounter *combat.Encounter, caster *areaCaster, now int) {
	g := game.ReadGuardian(caster.Stats)
	live := caster.Location != nil && g.Live(caster.Location.String(), now)
	held := false
	encounter.Ground = slices.DeleteFunc(slices.Clone(encounter.Ground), func(z *combat.SpellZone) bool {
		if z.Spell != srd521.GuardianOfFaithSpell {
			return false
		}
		if live && z.CastID == g.CastID {
			held = true
			return false
		}
		return true
	})
	if !live || held {
		return
	}
	encounter.AddGround(&combat.SpellZone{CastID: g.CastID, Spell: srd521.GuardianOfFaithSpell, CasterID: caster.ID, Slot: g.Slot, ItemDC: g.ItemDC, Members: guardianMembers(encounter, caster), Saved: map[string]string{},
		Round: encounter.Round, Turn: encounter.Turn, EndsRound: encounter.Round + srd521.GuardianSeconds/6, EndsTurn: encounter.Turn})
}

// guardianStrike is the Dexterity save against the guardian and its damage,
// added to the guardian's total. At 60 it vanishes.
func (r *emanationRun) guardianStrike(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone, id uuid.UUID, trigger string) error {
	// The total is read again: another creature may have just added to it.
	var stats []byte
	if err := r.tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, caster.ID, r.campaignID).Scan(&stats); err != nil {
		return err
	}
	g := game.ReadGuardian(stats)
	actor := encounterActor(encounter, id)
	if g == nil || g.CastID != zone.CastID || g.Dealt >= srd521.GuardianLimit || actor == nil || actor.HP <= 0 {
		return nil
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	facts, err := game.FightFacts(ctx, r.tx, r.campaignID, id, caster.ID, caster.Location, true, encounter)
	if err != nil {
		return err
	}
	if facts == nil {
		delete(zone.Saved, id.String())
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Guardian of Faith waits on the GM's ruling of %s's Dexterity save.", actor.Name))
		return nil
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, caster.ID, caster.Location, id, "dexterity", "none", dc, encounter)
	if err != nil {
		return err
	}
	ok, err := saver.Save.Resolve(r.dice)
	if err != nil {
		return err
	}
	h, err := damageAreaTarget(ctx, r.tx, r.campaignID, id, false, []srd521.DamagePart{{Type: "radiant", Amount: srd521.GuardianStrike(ok)}}, fmt.Sprintf("guardian-%s-%s", zone.CastID, turnKey(encounter)), encounter, r.dice)
	if err != nil {
		return err
	}
	g.Dealt += h.Taken
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: zone.CastID, Spell: zone.Spell, CreatureID: id.String(), Creature: actor.Name, Trigger: trigger, Success: ok, Damage: h.Taken, SourceIDs: []string{srd521.SourceID(zone.Spell)}}
	receipt.Reason = fmt.Sprintf("%s %s the Dexterity save against Guardian of Faith (%s) and takes %d radiant damage.", actor.Name, map[bool]string{true: "succeeds on", false: "fails"}[ok], trigger, h.Taken) + h.Note
	if g.Dealt >= srd521.GuardianLimit {
		g = nil
		encounter.Ground = slices.DeleteFunc(slices.Clone(encounter.Ground), func(z *combat.SpellZone) bool { return z == zone })
		receipt.Reason += " The guardian has dealt its 60 damage and vanishes."
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return saveGuardian(ctx, r.tx, r.campaignID, caster.ID, g)
}
