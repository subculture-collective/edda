package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// GaseousFormOn is the live Gaseous Form on a character, from the spell or a
// potion, or nil.
func GaseousFormOn(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) (*CohortEffect, error) {
	live, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.GaseousFormSpell, now)
	if err != nil || len(live) == 0 {
		return nil, err
	}
	return &live[0], nil
}

// mistGate names why a character in Gaseous Form can't take intent, or "". The
// mist can't talk, handle objects, attack or cast, and it only drifts.
func mistGate(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent) (string, error) {
	reason := mistRefuses(pc.ID, intent)
	if reason == "" {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	mist, err := GaseousFormOn(ctx, database, campaign, pc.ID, now)
	if err != nil || mist == nil {
		return "", err
	}
	return reason, nil
}

// mistRefuses is why a cloud of mist can't take intent, or "".
func mistRefuses(actor uuid.UUID, intent ActionIntent) string {
	if intent.ItemID != uuid.Nil || srd521.IsEquipment(intent.Kind) || isFormAttack(intent) || IsLightIntent(intent) && intent.Kind != srd521.DismissLight {
		return srd521.GaseousFormReason
	}
	switch intent.Kind {
	case srd521.MartialAttack, combat.EncounterUnarmed, combat.EncounterReact, combat.EncounterBreathWeapon, combat.EncounterFamiliarAttack,
		// Quivering Palm's vibrations end on the monk's own word.
		combat.EncounterEndPalm,
		combat.EncounterHellishRebuke, combat.EncounterShield, combat.EncounterCounterspell, srd521.CounterspellReact, combat.EncounterDeflect,
		srd521.ItemUse, srd521.ItemAttune, srd521.ItemUnattune, srd521.ConsumableUse, combat.EncounterUtilize, combat.EncounterSleight, combat.EncounterCollectSelf,
		srd521.AmmoStoreAction, srd521.AmmoRecoverAction, srd521.BackpackStore, srd521.OilDouse, srd521.GearUse, srd521.OpenDoor, srd521.FirstAid,
		srd521.MinorIllusionTouch, srd521.DisguiseTouch, srd521.TerrainTouch,
		srd521.CoinPayment, srd521.TradeBuy, srd521.TradeSell, srd521.ProvisionBuy, srd521.ShipRepair, srd521.VehicleHitch, srd521.CraftStart, srd521.SpellbookCopy,
		combat.EncounterChannelDivinity, combat.EncounterLayOnHands, srd521.BardicInspirationGive, srd521.CountercharmAction, combat.EncounterCuttingWords:
		return srd521.GaseousFormReason
	case srd521.SpellCast:
		if spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID); ok && mistDirects(spell, choice) {
			return ""
		}
		return srd521.GaseousFormReason
	case srd521.TravelHour, srd521.DeepWaterSwimHour, combat.EncounterJump, combat.EncounterDropProne, combat.EncounterExtinguish, combat.EncounterStand, combat.EncounterMount:
		return srd521.GaseousFormMoveReason
	}
	return ""
}

// mistDirects reports a later use of a live spell that casts nothing and makes no
// attack, which the mist can still direct.
func mistDirects(spell srd521.CohortSpell, choice string) bool {
	if spell.ID == srd521.MeldStoneSpell && choice != "" {
		return true // stepping or being thrown out of stone
	}
	_, attack := srd521.AttacksWith(spell.ID, choice)
	return !attack && !spell.NeedsComponents(choice) && !srd521.IsItemPower(spell.ID) && choice != srd521.FlameAttack
}

// prepareEndGaseousForm previews a target's own way out of the mist: a Magic
// action ends the spell on it, and a Bonus Action ends a Potion of Gaseous Form.
func prepareEndGaseousForm(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets = false, nil, []ActionTarget{}
	p.Reason = "You are not in Gaseous Form."
	if intent != (ActionIntent{ActorID: intent.ActorID, Kind: srd521.EndGaseousForm}) {
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	live, err := ReadCohortEffects(ctx, database, campaign.ID, pc.ID, srd521.GaseousFormSpell, result.Clock)
	if err != nil || len(live) == 0 {
		return result, err
	}
	// A potion's mist is the quicker one to end. Another cast keeps the form.
	potion := false
	casts := make([]string, 0, len(live))
	for _, e := range live {
		potion = potion || e.Potion
		casts = append(casts, e.Concentration.ID)
	}
	result.EndsPotionMist = potion
	action, resource, source := "a Magic action", "magic-action", srd521.SourceID(srd521.GaseousFormSpell)
	if potion {
		action, resource, source = "a Bonus Action", "bonus-action", srd521.EquipmentIdentityForSlug(srd521.PotionOfGaseousFormID)
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		if reason := speciesTurnReason(encounter, pc.ID, result.SpendKind(intent)); reason != "" {
			p.Reason = reason
			return result, nil
		}
		result.Encounter = encounter
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, result.Clock, encounter, casts, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("end-gaseous-form-v1:%x", sha256.Sum256(encoded))
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{source}
	p.Costs = []ActionCost{{ResourceID: resource, Amount: 1}}
	p.Options = []string{fmt.Sprintf("End Gaseous Form on yourself with %s and take your own shape again.", action)}
	if len(live) > 1 {
		p.Options = append(p.Options, "Another Gaseous Form still holds you: end that one too.")
	} else if HasFlyLanding(pc.Stats) {
		p.Options = append(p.Options, "You are in the air: unless something else holds you up, you fall.")
	}
	p.Available, p.Reason = true, ""
	return result, nil
}

// SceneEffects are the magical effects on a character that the people around it
// would notice, for the storyteller.
func SceneEffects(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	var out []string
	mist, err := GaseousFormOn(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	if mist != nil {
		out = append(out, "is a cloud of mist (Gaseous Form): it drifts at 10 feet a turn, hovers, slips through narrow openings and through a space another creature fills, and floats over liquids but not into them, but it can't talk, handle objects, attack or cast spells until it takes its own shape again")
	}
	source, err := SpellInvisibility(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	if source != "" {
		out = append(out, "is Invisible: nobody sees it without a special sense or magic, but it can be heard")
	}
	if mist == nil {
		fly, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.FlySpell, now)
		if err != nil {
			return nil, err
		}
		if len(fly) > 0 {
			out = append(out, "can fly")
		}
	}
	resized, err := ResizeOn(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	if resized != "" {
		out = append(out, "is "+resizedWords(resized))
	}
	others, err := resizedLine(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	if others != "" {
		out = append(out, others)
	}
	var stats []byte
	var location *uuid.UUID
	if err := database.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats, &location); err != nil {
		return nil, err
	}
	for _, line := range []string{wishStressLine(stats, now), alterSelfLine(stats, actor, now), glibnessLine(stats, now)} {
		if line != "" {
			out = append(out, line)
		}
	}
	cursed, err := curseLines(stats, now)
	if err != nil {
		return nil, err
	}
	out = append(out, cursed...)
	out = append(out, plantLines(stats, location, now)...)
	immune, err := immunityLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	out = append(out, immune...)
	var stored struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, err
	}
	b := stored.Build
	if shape := srd521.WornShape(b, now); shape.WildShaped() {
		if form, err := shape.Shape(); err == nil {
			out = append(out, wildShapeLine(form, srd521.WornByForm(stats), shape.Until-now))
		}
	}
	radiant, err := radiantLines(ctx, database, campaign, actor, b, now)
	if err != nil {
		return nil, err
	}
	out = append(out, radiant...)
	if b != nil {
		if globe := liveGlobe(b.Casting, now); globe != nil {
			out = append(out, globeLine(globe, actor, now))
		}
		out = append(out, standingLines(b.Casting, stats, location, now)...)
		if b.Casting != nil {
			tracked, err := mindSpikeLine(ctx, database, campaign, actor, b.Casting.Concentration, now)
			if err != nil {
				return nil, err
			}
			enthralled, err := enthralledLine(ctx, database, campaign, b.Casting.Concentration, now)
			if err != nil {
				return nil, err
			}
			out = append(out, slices.DeleteFunc([]string{tracked, enthralled}, func(line string) bool { return line == "" })...)
		}
	}
	winds, err := windWalkLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	out = append(out, winds...)
	shapes, err := shapeLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	out = append(out, shapes...)
	held, err := etherealCompanyLine(ctx, database, campaign, actor)
	if err != nil {
		return nil, err
	}
	if held != "" {
		out = append(out, held)
	}
	astral, err := astralLines(ctx, database, campaign, actor, location)
	if err != nil {
		return nil, err
	}
	out = append(out, astral...)
	undead, err := undeadLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	drained, err := wightLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	undead = append(undead, drained...)
	fleeting, err := fleetingLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	out = append(out, fleeting...)
	regrowth, err := regrowthLine(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	if regrowth != "" {
		out = append(out, regrowth)
	}
	story, err := storyMagicLines(ctx, database, campaign, actor, now)
	return slices.Concat(out, undead, story), err
}
