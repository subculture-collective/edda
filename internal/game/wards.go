package game

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// StoredWards reads the ward spells saved on a character and its live Gaseous
// Form. A creature that is not a character has only Wind Walk and Spell Immunity.
func StoredWards(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) (srd521.Wards, error) {
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return srd521.Wards{}, err
		}
		var properties []byte
		if err := database.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 AND properties ? '`+srd521.SpellImmunitiesKey+`'`, actor, campaign).Scan(&properties); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return srd521.Wards{}, err
		}
		immunities, err := srd521.DecodeSpellImmunities(properties, now)
		if err != nil {
			return srd521.Wards{}, err
		}
		wards := srd521.ShutWards(immunities)
		walk, err := ReadWindWalk(ctx, database, campaign, actor, now)
		if walk.IsCloud(now) {
			wards.Cloud = walk.Cast
		}
		return wards, err
	}
	wards, err := srd521.StoredWards(stats, actor.String(), now)
	if err != nil {
		return wards, err
	}
	mist, err := GaseousFormOn(ctx, database, campaign, actor, now)
	if err == nil && mist != nil {
		wards.Mist = mist.Concentration.ID
	}
	return wards, err
}

// ReadWards reads every live ward spell on actor at campaign second now: those
// saved on it, and a Holy Aura that names it while it is in the Emanation.
// encounter may be nil.
func ReadWards(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, encounter *combat.Encounter) (srd521.Wards, error) {
	wards, err := StoredWards(ctx, database, campaign, actor, now)
	if err != nil {
		return wards, err
	}
	auras, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.HolyAuraSpell, now)
	if err != nil {
		return wards, err
	}
	for _, aura := range auras {
		inside, err := insideEmanation(ctx, database, campaign, actor, aura.CasterID, srd521.HolyAuraFeet, encounter)
		if err != nil {
			return wards, err
		}
		if inside {
			wards.HolyAura = aura.Concentration.ID
			break
		}
	}
	return wards, nil
}

// insideEmanation reports actor inside caster's Emanation of feet: the caster
// itself, a creature of the caster's own encounter at its tracked distance, or
// a character whose ruling places it that near, in the same scene and not
// behind Total Cover. It is read live, so leaving the Emanation takes effect at
// once.
func insideEmanation(ctx context.Context, database statedb.DBTX, campaign, actor, caster uuid.UUID, feet int, encounter *combat.Encounter) (bool, error) {
	if caster == actor {
		return true, nil
	}
	if encounter != nil && encounter.Status == "active" && slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == actor }) {
		space := encounter.SpaceOf(actor)
		return slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == caster }) &&
			space != nil && space.Validate() == nil && space.Cover != "total" && *space.DistanceFeet <= feet, nil
	}
	var ruling []byte
	var at, casterAt *uuid.UUID
	if err := database.QueryRow(ctx, `SELECT t.stats->'`+spellTargetKey+`',t.current_location_id,c.current_location_id FROM player_characters t JOIN player_characters c ON c.id=$3 AND c.campaign_id=t.campaign_id WHERE t.id=$2 AND t.campaign_id=$1`, campaign, actor, caster).Scan(&ruling, &at, &casterAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if at == nil || casterAt == nil || *at != *casterAt {
		return false, nil
	}
	f, ok := parseSpellTarget(ruling, caster, at, false)
	return ok && (cohortNeeds{rangeFeet: feet}).allows(f), nil
}

// ApplyWards puts a character's live wards on its sheet. Applying them again
// changes nothing.
func ApplyWards(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	if sheet == nil || sheet.Wards != (srd521.Wards{}) {
		return nil
	}
	wards, err := ReadWards(ctx, database, campaign, actor, now, nil)
	if err != nil {
		return err
	}
	sheet.Wards = wards
	sheet.Resistances = append(sheet.Resistances, wards.Resistances()...)
	sheet.Capabilities = append(sheet.Capabilities, wards.Capabilities()...)
	return nil
}

// fightSide is the caster and each ally of the fight within feet of it that
// Total Cover doesn't shield.
func fightSide(encounter *combat.Encounter, self CohortTarget, feet int) []CohortTarget {
	side := []CohortTarget{self}
	for _, ally := range encounter.Allies() {
		space := encounter.SpaceOf(ally.ID)
		if encounter.IsAlly(ally.ID) && !encounter.Away(ally.ID) && space != nil && space.Validate() == nil && space.Cover != "total" && *space.DistanceFeet <= feet {
			side = append(side, CohortTarget{ID: ally.ID, Kind: "creature", Name: ally.Name, Distance: *space.DistanceFeet})
		}
	}
	return side
}

// prepareWard offers a ward spell's targets.
func prepareWard(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, characters func(cohortNeeds) ([]CohortTarget, error), rangeFeet int, lock bool) (string, error) {
	needs := cohortNeeds{rangeFeet: rangeFeet, willing: true}
	switch plan.Spell.ID {
	case srd521.HeroesFeastSpell:
		needs = cohortNeeds{rangeFeet: srd521.HeroesFeastRange, willing: true}
	case srd521.HolyAuraSpell:
		needs = cohortNeeds{rangeFeet: srd521.HolyAuraFeet}
	case srd521.SanctuarySpell:
		needs = cohortNeeds{rangeFeet: rangeFeet}
	}
	found, err := characters(needs)
	if err != nil {
		return "", err
	}
	plan.Targets = slices.DeleteFunc(append([]CohortTarget{self}, found...), func(t CohortTarget) bool { return t.HP < 1 })
	switch plan.Spell.ID {
	case srd521.HeroesFeastSpell:
		plan.MaxTargets = srd521.HeroesFeastGuests
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.HeroesFeastBowl, srd521.HeroesFeastBowlGP, lock); err == nil && plan.Material == nil {
			return "Heroes' Feast consumes a gem-encrusted bowl you own, recorded at 1,000 GP or more.", nil
		}
		return "", err
	case srd521.HolyAuraSpell:
		// In a fight the aura reaches the creatures on your side of it.
		encounter, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return "", err
		}
		if encounter != nil && encounter.Status == "active" {
			plan.Targets = fightSide(encounter, self, srd521.HolyAuraFeet)
		}
		// MaxTargets above one selects a list, even when only one is offered.
		plan.MaxTargets = max(2, len(plan.Targets))
		material, err := plan.costly(ctx, database, campaign.ID, pc.ID, srd521.HolyAuraReliquary, srd521.HolyAuraReliquaryGP, lock)
		if err == nil && material == nil {
			return "Holy Aura needs a reliquary you own, recorded at 1,000 GP or more. The spell doesn't consume it.", nil
		}
		return "", err
	}
	return "", nil
}

// wardNotes are what the live wards change about an action, for its preview.
func wardNotes(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, intent ActionIntent) (notes, casts []string, err error) {
	saves, tests, attack := false, false, false
	// ends says that the action ends the actor's Sanctuary.
	ends := false
	switch intent.Kind {
	case srd521.MartialAttack, combat.EncounterUnarmed, combat.EncounterBonusUnarmed, combat.EncounterReact:
		ends = true
	case srd521.SpellCast:
		_, choice, _ := srd521.ParseCohortEntry(intent.EntryID)
		ends = !srd521.FollowUp(choice)
	}
	switch intent.Kind {
	case srd521.SavingThrow, srd521.SaveDamageResolve, srd521.DeathSave, srd521.CounterspellReact:
		saves, tests = true, true
	case srd521.AbilityCheck, combat.EncounterStart:
		tests = true
	case srd521.MartialAttack:
		tests, attack = true, true
	case combat.EncounterEndTurn, combat.EncounterReact:
		saves, tests = true, true
	}
	if !tests && !ends {
		return nil, nil, nil
	}
	wards, err := ReadWards(ctx, database, campaign, actor, now, nil)
	if err != nil {
		return nil, nil, err
	}
	if wards.Sanctuary != "" && ends {
		notes, casts = append(notes, "This ends the Sanctuary on you."), append(casts, wards.Sanctuary)
	} else if wards.Sanctuary != "" && intent.Kind == combat.EncounterEndTurn {
		notes, casts = append(notes, fmt.Sprintf("Sanctuary: a creature must succeed on a Wisdom saving throw (DC %d) to attack you.", wards.SanctuaryDC)), append(casts, wards.Sanctuary)
	}
	if tests && wards.Foresight != "" {
		note := "Foresight: Advantage on this D20 Test."
		if intent.Kind == combat.EncounterEndTurn || intent.Kind == combat.EncounterReact {
			note = "Foresight: Advantage on your D20 Tests, and attack rolls against you have Disadvantage."
		} else if attack {
			note = "Foresight: Advantage on this attack roll."
		}
		notes, casts = append(notes, note), append(casts, wards.Foresight)
	}
	if saves && wards.HolyAura != "" {
		notes, casts = append(notes, "Holy Aura: Advantage on your saving throws, and attack rolls against you have Disadvantage."), append(casts, wards.HolyAura)
	}
	if saves && wards.Mist != "" {
		notes, casts = append(notes, "Gaseous Form: Advantage on Strength, Dexterity and Constitution saving throws."), append(casts, wards.Mist)
	}
	return notes, casts, nil
}
