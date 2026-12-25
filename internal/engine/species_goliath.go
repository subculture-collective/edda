package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// speciesBuild decodes the saved build whose species uses a trait changes.
func speciesBuild(stats []byte) (*srd521.Build, error) {
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	if envelope.Build == nil || envelope.Build.Species == nil {
		return nil, ErrActionRefresh
	}
	return envelope.Build, nil
}

// offerGiantHit opens the Goliath's benefit on a hit that dealt damage to a
// creature still standing. A hit made as a Reaction pauses the foe's turn, so
// it opens only when the benefit can take effect. target is nil for a spell.
func offerGiantHit(encounter *combat.Encounter, stats []byte, sheet *srd521.CharacterSheet, actionID, targetID uuid.UUID, target *game.MartialTarget, critical bool, now int) string {
	id, name := srd521.GiantHitBoon(sheet)
	if id == "" || !activeEncounter(encounter) || !encounter.Living(targetID) || !srd521.GiantTraitReady(stats, sheet, id, now) {
		return ""
	}
	reason := ""
	if target != nil {
		reason = game.GiantBoonReason(id, encounter, *target)
	}
	if reason != "" && encounter.AsReaction() {
		return ""
	}
	encounter.OpenGiantHit(actionID, targetID, critical)
	switch {
	case reason != "":
		return ""
	case encounter.GiantHits.Paused:
		return fmt.Sprintf(" You can now use %s on this hit, or decline it. The creature's turn waits.", name)
	}
	return fmt.Sprintf(" You can now use %s on this hit, before you do anything else.", name)
}

// offerGiantWeaponHit offers the benefit on a weapon hit and on Cleave's hit
// against a second creature.
func offerGiantWeaponHit(encounter *combat.Encounter, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, actionID uuid.UUID, target *game.MartialTarget, attack *srd521.AttackReceipt, damaged bool) string {
	text := ""
	if damaged && attack.Outcome != "miss" && attack.KnockOut == nil {
		text = offerGiantHit(encounter, pc.Stats, sheet, actionID, target.ID, target, attack.Outcome == "critical-hit", prepared.Clock)
	}
	if attack.Mastery == nil || attack.Mastery.Cleave == nil {
		return text
	}
	second := attack.Mastery.Cleave
	id, err := uuid.Parse(second.TargetID)
	if err != nil || second.Outcome == "miss" || second.Damage <= 0 || second.KnockOut != nil {
		return text
	}
	if offer := offerGiantHit(encounter, pc.Stats, sheet, actionID, id, preparedTarget(prepared, id), second.Outcome == "critical-hit", prepared.Clock); text == "" {
		text = offer
	}
	return text
}

// confirmGiantBoon spends a use of the benefit on the hit it follows.
func confirmGiantBoon(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.GiantReceipt, string, error) {
	target := preparedTarget(prepared, request.TargetID)
	id, name := srd521.GiantHitBoon(sheet)
	if target == nil || !activeEncounter(encounter) || !srd521.GiantTraitReady(pc.Stats, sheet, id, prepared.Clock) || game.GiantBoonReason(id, encounter, *target) != "" {
		return nil, "", ErrActionRefresh
	}
	hit, err := encounter.TakeGiantHit(target.ID)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	build, err := speciesBuild(pc.Stats)
	if err != nil {
		return nil, "", err
	}
	r, err := srd521.UseGiantBoon(build, sheet, id, name)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, build); err != nil {
		return nil, "", err
	}
	r.TargetID, r.Target = target.ID.String(), target.Name
	text := name + ": "
	if id == srd521.TraitHillsTumble {
		encounterActor(encounter, target.ID).Prone, r.Prone = true, true
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
		text += target.Name + " has the Prone condition."
	} else {
		count, sides, damageType := srd521.GiantBoonDamage(id, hit.Critical)
		if r.Dice, r.Damage, err = srd521.RollCohortDice(count, sides, dice); err != nil {
			return nil, "", err
		}
		hp, taken, resisted, err := damageCreature(withCriticalHit(ctx, hit.Critical), tx, campaignID, target.ID, srd521.DamagePart{Type: damageType, Amount: r.Damage}, encounter)
		if err != nil {
			return nil, "", err
		}
		encounter.SetHP(target.ID, hp)
		r.DamageType, r.Taken = damageType, taken
		text += fmt.Sprintf("%s takes %d %s damage (%dd%d: %s).", target.Name, taken, damageTypeLabel(damageType), count, sides, joinFaces(r.Dice)) + srd521.ResistanceNote(resisted)
		if id == srd521.TraitFrostsChill && hp > 0 {
			encounter.Chill(target.ID, pc.ID)
			r.SlowedFeet = srd521.ChillSpeedFeet
			text += fmt.Sprintf(" Its Speed drops by %d feet until the start of your next turn.", r.SlowedFeet)
		}
	}
	return r, text + fmt.Sprintf(" No action spent; %d of %d uses remain.", r.UsesAfter, r.UsesBefore), nil
}

// resumePausedHit goes on with the foe's turn once every choice after a hit
// made as a Reaction is made.
func (r *emanationRun) resumePausedHit(ctx context.Context, encounter *combat.Encounter) (*npcResume, string, error) {
	switch {
	case encounter.GiantPaused():
		return nil, " Your Giant Ancestry benefit is still yours to use or decline.", nil
	case encounter.HitPaused():
		return nil, " Your Remarkable Athlete movement is still yours to take or decline.", nil
	}
	if encounter.Reaction != nil && encounter.Reaction.Pending != nil && encounter.Reaction.Pending.Damaged != nil {
		next := &npcResume{index: encounter.Reaction.Pending.Damaged.Index}
		encounter.Reaction.Pending = nil
		return next, map[bool]string{true: " Your turn goes on.", false: " The creature's turn resumes."}[encounter.Active().Player], nil
	}
	return nil, " The foe's withdrawal resumes.", r.finishWithdrawal(ctx, encounter)
}

// confirmCloudsJaunt teleports the Goliath to the ruled space. The caller
// already spent the Bonus Action.
func confirmCloudsJaunt(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, dice srd521.Dice) (*srd521.CloudsJauntReceipt, string, error) {
	tp, ok := game.ReadTeleport(pc.Stats, pc.CurrentLocationID)
	if !ok {
		return nil, "", ErrActionRefresh
	}
	where, moved, err := teleportTo(ctx, tx, campaignID, pc, encounter, tp, dice)
	if err != nil {
		return nil, "", err
	}
	build, err := speciesBuild(pc.Stats)
	if err != nil {
		return nil, "", err
	}
	use, err := srd521.UseGiantBoon(build, sheet, srd521.TraitCloudsJaunt, "Cloud's Jaunt")
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, build); err != nil {
		return nil, "", err
	}
	// The ruling is spent with the teleport.
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_teleport' WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
		return nil, "", err
	}
	r := &srd521.CloudsJauntReceipt{GiantReceipt: *use, TeleportFeet: tp.Distance, FoeDistanceFeet: encounter.DistanceTo(encounter.FocusFoe().ID)}
	if !moved {
		r.TeleportFeet = 0
		return r, fmt.Sprintf("Cloud's Jaunt with a Bonus Action: you %s. %d of %d uses remain.", where, r.UsesAfter, r.UsesBefore), nil
	}
	return r, fmt.Sprintf("Cloud's Jaunt with a Bonus Action: you teleport %d feet to the free space. No Opportunity Attack is provoked and no movement is spent; %s. %d of %d uses remain.", r.TeleportFeet, where, r.UsesAfter, r.UsesBefore), nil
}

// stonesEnduranceReady reports a Goliath that can lower the waiting hit.
func stonesEnduranceReady(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet, attack *srd521.AttackReceipt) (bool, error) {
	if !srd521.HasSpeciesTrait(sheet, srd521.TraitStonesEndurance) {
		return false, nil
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actorID, campaignID).Scan(&stats); err != nil {
		return false, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	return srd521.CanStonesEndurance(stats, sheet, attack, now), err
}

// confirmStonesEndurance lowers the waiting hit's damage and lets the hit
// resolve.
func confirmStonesEndurance(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, now int, dice srd521.Dice) (*srd521.StonesEnduranceReceipt, string, *npcResume, error) {
	attack, index := encounter.WaitingHit()
	if attack == nil || !srd521.CanStonesEndurance(pc.Stats, sheet, attack, now) || encounter.SpendStonesEndurance() != nil {
		return nil, "", nil, ErrActionRefresh
	}
	build, err := speciesBuild(pc.Stats)
	if err != nil {
		return nil, "", nil, err
	}
	r, err := srd521.ApplyStonesEndurance(build, sheet, attack, dice)
	if err != nil {
		return nil, "", nil, ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, build); err != nil {
		return nil, "", nil, err
	}
	encounter.Reaction.Pending = nil
	text := fmt.Sprintf("Stone's Endurance: d12 %d %+d (Constitution) = %d; the damage drops from %d to %d, before any Resistance. One reaction spent; %d of %d uses remain.", r.Die, r.Constitution, r.Reduction, r.DamageBefore, r.DamageAfter, r.UsesAfter, r.UsesBefore)
	return r, text, &npcResume{attack: attack, index: index}, nil
}

// stormsThunderReady reports a Goliath that can answer the hit it just took
// from attacker.
func stormsThunderReady(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker uuid.UUID, stats []byte, sheet *srd521.CharacterSheet) (bool, error) {
	if !srd521.HasSpeciesTrait(sheet, srd521.TraitStormsThunder) || game.StormsThunderReason(encounter, attacker) != "" {
		return false, nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	return srd521.GiantTraitReady(stats, sheet, srd521.TraitStormsThunder, now), err
}

// confirmStormsThunder deals the Thunder damage to the creature that hurt the
// Goliath. It returns the attack the creature's action resumes from.
func confirmStormsThunder(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, now int, dice srd521.Dice) (*srd521.GiantReceipt, string, int, error) {
	if !activeEncounter(encounter) || encounter.Striker() == nil {
		return nil, "", 0, ErrActionRefresh
	}
	attacker := encounter.Striker()
	if !srd521.GiantTraitReady(pc.Stats, sheet, srd521.TraitStormsThunder, now) || game.StormsThunderReason(encounter, attacker.ID) != "" || encounter.SpendStormsThunder() != nil {
		return nil, "", 0, ErrActionRefresh
	}
	build, err := speciesBuild(pc.Stats)
	if err != nil {
		return nil, "", 0, err
	}
	r, err := srd521.UseGiantBoon(build, sheet, srd521.TraitStormsThunder, "Storm's Thunder")
	if err != nil {
		return nil, "", 0, ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, build); err != nil {
		return nil, "", 0, err
	}
	r.TargetID, r.Target, r.DamageType = attacker.ID.String(), attacker.Name, "thunder"
	if r.Dice, r.Damage, err = srd521.RollCohortDice(1, 8, dice); err != nil {
		return nil, "", 0, err
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, attacker.ID, srd521.DamagePart{Type: r.DamageType, Amount: r.Damage}, encounter)
	if err != nil {
		return nil, "", 0, err
	}
	r.Taken = taken
	encounter.SetHP(attacker.ID, hp)
	next := encounter.Reaction.Pending.Damaged.Index
	encounter.Reaction.Pending = nil
	return r, fmt.Sprintf("Storm's Thunder: %s takes %d Thunder damage (1d8: %d).", r.Target, taken, r.Damage) + srd521.ResistanceNote(resisted) + fmt.Sprintf(" One reaction spent; %d of %d uses remain.", r.UsesAfter, r.UsesBefore), next, nil
}

// confirmLargeForm starts or ends Large Form. The caller already spent the
// Bonus Action that starting it takes in an encounter.
func confirmLargeForm(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, entry string, now int) (*srd521.LargeFormReceipt, string, error) {
	build, err := speciesBuild(pc.Stats)
	if err != nil {
		return nil, "", err
	}
	var r *srd521.LargeFormReceipt
	text := "You end Large Form with no action. You are Medium again and your Speed drops by 10 feet."
	start := entry == ""
	if start {
		r, err = srd521.StartLargeForm(build, sheet, now)
		text = "Large Form with a Bonus Action: you are Large for 10 minutes, or until you end it, with Advantage on Strength checks and 10 feet more Speed."
	} else {
		r, err = srd521.EndLargeForm(build, now)
	}
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	if err := saveSpecies(ctx, tx, campaignID, pc.ID, build); err != nil {
		return nil, "", err
	}
	if start {
		// The ruling on the space is spent with the change.
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+game.LargeSpaceKey+`' WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
			return nil, "", err
		}
	}
	if activeEncounter(encounter) {
		encounter.SetLargeForm(start, srd521.Shifted(build, now))
	}
	return r, text, nil
}

// expireLargeForm ends a Large Form whose 10 minutes ran out in an encounter,
// and says so.
func expireLargeForm(encounter *combat.Encounter, stats []byte, now int) string {
	for _, actor := range encounter.Actors {
		if !actor.Player || !actor.LargeForm {
			continue
		}
		build, err := speciesBuild(stats)
		if err != nil {
			return ""
		}
		if _, running := srd521.LargeFormUntil(build, now); running {
			return ""
		}
		encounter.SetLargeForm(false, srd521.Shifted(build, now))
		return " Large Form ends: its 10 minutes are over. You are Medium again."
	}
	return ""
}

// largeFormFeet is the Speed a running Large Form adds to the character. It is part of
// a body that Polymorph replaces.
func largeFormFeet(stats []byte, now int) int {
	build, err := speciesBuild(stats)
	if err != nil {
		return 0
	}
	if _, running := srd521.LargeFormUntil(build, now); running && srd521.PolymorphShape(build) == nil {
		return srd521.LargeFormSpeedFeet
	}
	return 0
}

// DeclareSpace records the campaign owner's ruling on a space around the
// active character. It moves nobody and spends nothing.
func (e *Engine) DeclareSpace(ctx context.Context, campaign, owner uuid.UUID, r game.SpaceRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	key, fact, reason := r.Fact()
	if reason != "" {
		return RulingRefusal{Reason: reason}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.Location {
		return RulingRefusal{Reason: "The character isn't in that scene now. Refresh before ruling.", Conflict: true}
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if r.Teleport != nil && activeEncounter(encounter) && r.Teleport.Foe == nil {
		return RulingRefusal{Reason: "Give the space's distance from the foe too."}
	}
	if r.Teleport != nil && activeEncounter(encounter) && encounter.Multi() {
		return RulingRefusal{Reason: "Several creatures are in this fight. Answer the teleport's scene questions, which ask how far each one is from the space."}
	}
	raw, err := json.Marshal(fact)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, key, raw, pc.ID, campaign); err != nil {
		return err
	}
	text := "GM ruling: you don't have room to become Large where you stand."
	switch {
	case r.Teleport != nil:
		text = fmt.Sprintf("GM ruling: you see a free space %d feet away that a teleport could reach.", r.Teleport.Distance)
	case *r.Room:
		text = "GM ruling: you have room to become Large where you stand."
	}
	return recordRuling(ctx, tx, campaign, "gm_declare_space", r, text)
}
