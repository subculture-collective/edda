package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CohortEffect is one live effect of a concentration spell on a character.
type CohortEffect struct {
	CasterID      uuid.UUID
	Concentration srd521.Concentration
	// Potion says a potion gives it: nobody concentrates on it. Item is the worn
	// item that gives it instead, without Concentration either.
	Potion bool
	Item   *srd521.WornPower
}

// FlyFeet is the Fly Speed the effect gives a creature with a Speed of walk feet:
// the spell gives 60 feet, a Potion of Flying the creature's own Speed and an item
// what it says.
func (e CohortEffect) FlyFeet(walk int) int {
	switch {
	case e.Item != nil:
		return e.Item.Feet
	case e.Potion:
		return walk
	}
	return srd521.FlySpeedFeet
}

// ReadCohortEffects returns the live casts of a concentration spell on
// recipient, latest first. The caster's saved Concentration is the authority,
// and for a potion or a worn item that gives the spell's effect the recipient's
// own list of them; equal casts never stack.
func ReadCohortEffects(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, spell string, now int) ([]CohortEffect, error) {
	const castID = `p.stats#>>'{srd521,casting,concentration,id}'`
	query := `SELECT p.id,p.stats#>'{srd521,casting,concentration}'
 FROM player_characters p
 WHERE p.campaign_id=$1 AND p.hp>0 AND p.status='active'
 AND p.stats#>>'{srd521,casting,concentration,spell}'=$2
 AND p.stats#>'{srd521,casting,concentration,recipient_ids}' ? $3
 AND (p.stats#>>'{srd521,casting,concentration,started_at}')::int<=$4
 AND (p.stats#>>'{srd521,casting,concentration,expires_at}')::int>$4` + outsideAntimagic("$3") + `
 ORDER BY (p.stats#>>'{srd521,casting,concentration,started_at}')::int DESC,`
	if spell == srd521.ResistanceSpell {
		// Outside combat several confirmations can share one campaign second.
		// Only a completed receipt proves the tie-break order; a caster UUID
		// cannot stand in for recency. Legacy effects without a receipt retain
		// their existing deterministic order after receipt-backed effects.
		query += ` (SELECT t.turn_number FROM turn_attempts t
  WHERE t.campaign_id=p.campaign_id AND t.status='completed'
  AND t.id=CASE WHEN pg_input_is_valid(` + castID + `,'uuid') THEN (` + castID + `)::uuid END) DESC NULLS LAST,`
	}
	rows, err := database.Query(ctx, query+` p.id`, campaign, spell, recipient.String(), now)
	if err != nil {
		return nil, err
	}
	var out []CohortEffect
	for rows.Next() {
		var e CohortEffect
		var raw []byte
		if err := rows.Scan(&e.CasterID, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal(raw, &e.Concentration); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil || !srd521.PotionSpell(spell) {
		return out, err
	}
	potions, err := ReadPotions(ctx, database, campaign, recipient, now)
	if err != nil {
		return nil, err
	}
	for _, p := range potions {
		if p.Spell == spell {
			e := CohortEffect{CasterID: recipient, Concentration: p.Cast(recipient.String())}
			if power, worn := p.Power(); worn {
				e.Item = &power
			} else {
				e.Potion = !p.Stored()
			}
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b CohortEffect) int { return cmp.Compare(b.Concentration.StartedAt, a.Concentration.StartedAt) })
	return out, nil
}

// GuidanceCastID names the live Guidance whose d4 an ability check using skill
// by actor adds, or "".
func GuidanceCastID(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, skill string, now int) (string, error) {
	if skill == "" {
		return "", nil
	}
	effects, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.GuidanceSpell, now)
	if err != nil {
		return "", err
	}
	for _, e := range effects {
		if e.Concentration.Choice == skill {
			return e.Concentration.ID, nil
		}
	}
	return "", nil
}

// ActiveAlterSelf reads only a form that the actor cast on itself. The same
// clock and concentration ID govern movement, sheet effects and strikes.
func ActiveAlterSelf(stats []byte, actor uuid.UUID, now int) *srd521.Concentration {
	var saved struct {
		Rules struct {
			Casting struct {
				Concentration *srd521.Concentration `json:"concentration"`
			} `json:"casting"`
		} `json:"srd521"`
	}
	if json.Unmarshal(stats, &saved) != nil {
		return nil
	}
	c := saved.Rules.Casting.Concentration
	if c == nil || c.Spell != srd521.AlterSelfSpell || c.StartedAt > now || c.ExpiresAt <= now || len(c.RecipientIDs) != 1 || c.RecipientIDs[0] != actor.String() || !srd521.AlterSelfChoice(c.Choice) {
		return nil
	}
	return c
}

// WardingBond is one live bond on its target.
type WardingBond struct {
	CasterID uuid.UUID
	Link     srd521.WardingBondLink
}

// ReadWardingBond returns the live Warding Bond protecting target: its caster
// has Hit Points, both are in the same scene, and the target's ruling still
// places it within 60 feet of that caster.
func ReadWardingBond(ctx context.Context, database statedb.DBTX, campaign, target uuid.UUID, now int) (*WardingBond, error) {
	rows, err := database.Query(ctx, `SELECT c.id,c.stats#>'{srd521,casting,spell_cohort,warding_bond}',t.stats->'`+spellTargetKey+`',t.current_location_id FROM player_characters c JOIN player_characters t ON t.id=$2 AND t.campaign_id=c.campaign_id AND t.current_location_id=c.current_location_id WHERE c.campaign_id=$1 AND c.hp>0 AND c.status='active' AND c.stats#>>'{srd521,casting,spell_cohort,warding_bond,target_id}'=$3`+outsideAntimagic("$3")+` ORDER BY (c.stats#>>'{srd521,casting,spell_cohort,warding_bond,started_at}')::int DESC,c.id`, campaign, target, target.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var bond WardingBond
		var link, ruling []byte
		var location uuid.UUID
		if err := rows.Scan(&bond.CasterID, &link, &ruling, &location); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(link, &bond.Link); err != nil {
			return nil, err
		}
		f, ok := parseSpellTarget(ruling, bond.CasterID, &location, false)
		if ok && *f.Distance <= srd521.WardingBondRangeFeet && bond.Link.StartedAt <= now && bond.Link.ExpiresAt > now {
			return &bond, rows.Err()
		}
	}
	return nil, rows.Err()
}

// SeparatedWardingBonds lists the casters whose Warding Bond on target has
// ended because the two are no longer together: in different scenes, or with
// the target's ruling placing it more than 60 feet from the caster. A missing
// or unreadable ruling is unknown, which does not end it. The caller removes
// each link in its own transaction, so the bond does not resume when the two
// come within 60 feet again.
func SeparatedWardingBonds(ctx context.Context, database statedb.DBTX, campaign, target uuid.UUID) ([]uuid.UUID, error) {
	rows, err := database.Query(ctx, `SELECT c.id,t.stats->'`+spellTargetKey+`',t.current_location_id,c.current_location_id FROM player_characters c JOIN player_characters t ON t.id=$2 AND t.campaign_id=c.campaign_id WHERE c.campaign_id=$1 AND c.stats#>>'{srd521,casting,spell_cohort,warding_bond,target_id}'=$3 ORDER BY c.id`, campaign, target, target.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var caster uuid.UUID
		var ruling []byte
		var targetAt, casterAt *uuid.UUID
		if err := rows.Scan(&caster, &ruling, &targetAt, &casterAt); err != nil {
			return nil, err
		}
		switch {
		case targetAt != nil && casterAt != nil && *targetAt != *casterAt:
			out = append(out, caster)
		case targetAt == nil:
		default:
			if f, ok := parseSpellTarget(ruling, caster, targetAt, false); ok && *f.Distance > srd521.WardingBondRangeFeet {
				out = append(out, caster)
			}
		}
	}
	return out, rows.Err()
}

// ApplyWardingBond adds the bond's +1 to the target's AC and saving throws,
// once, and lists its Resistances.
func ApplyWardingBond(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	bond, err := ReadWardingBond(ctx, database, campaign, actor, now)
	if err != nil || bond == nil {
		return err
	}
	add := func(v srd521.Value) srd521.Value {
		term := srd521.WardingBondTerm()
		v.Derivation = append(append([]srd521.Term(nil), v.Derivation...), term)
		v.Value += term.Value
		return v
	}
	sheet.Defenses["armor-class"] = add(sheet.Defenses["armor-class"])
	for ability, save := range sheet.Saves {
		sheet.Saves[ability] = add(save)
	}
	sheet.Resistances = append(sheet.Resistances, srd521.WardingBondResistances(bond.Link.CastID)...)
	return nil
}

// AuraOfLife is one live Aura of Life a character is within.
type AuraOfLife struct {
	CasterID uuid.UUID
	CastID   string
}

// ReadAuraOfLife returns the live Aura of Life that target is within: its own,
// or that of an ally. An ally is another of the campaign owner's characters in
// the same scene whose ruling places it within 30 feet of the caster without
// Total Cover. The caster's saved Concentration is the authority, and nothing
// about membership is cached, so entry, exit and the end take effect at once.
// allyOnly skips the caster's own aura: the start-of-turn healing is for allies.
func ReadAuraOfLife(ctx context.Context, database statedb.DBTX, campaign, target uuid.UUID, now int, allyOnly bool) (*AuraOfLife, error) {
	rows, err := database.Query(ctx, `SELECT c.id,c.stats#>>'{srd521,casting,concentration,id}',t.stats->'`+spellTargetKey+`',t.current_location_id,c.current_location_id,t.user_id=g.created_by FROM player_characters c JOIN campaigns g ON g.id=c.campaign_id JOIN player_characters t ON t.id=$2 AND t.campaign_id=c.campaign_id WHERE c.campaign_id=$1 AND c.hp>0 AND c.status='active' AND c.user_id=g.created_by AND c.stats#>>'{srd521,casting,concentration,spell}'=$3 AND (c.stats#>>'{srd521,casting,concentration,started_at}')::int<=$4 AND (c.stats#>>'{srd521,casting,concentration,expires_at}')::int>$4`+outsideAntimagic("$2")+` ORDER BY (c.stats#>>'{srd521,casting,concentration,started_at}')::int DESC,c.id`, campaign, target, srd521.AuraOfLifeSpell, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var aura AuraOfLife
		var ruling []byte
		var targetAt, casterAt *uuid.UUID
		var owned bool
		if err := rows.Scan(&aura.CasterID, &aura.CastID, &ruling, &targetAt, &casterAt, &owned); err != nil {
			return nil, err
		}
		if aura.CasterID == target {
			if !allyOnly {
				return &aura, rows.Err()
			}
			continue
		}
		if !owned || targetAt == nil || casterAt == nil || *targetAt != *casterAt {
			continue
		}
		if f, ok := parseSpellTarget(ruling, aura.CasterID, targetAt, false); ok && (cohortNeeds{rangeFeet: srd521.AuraOfLifeRadiusFeet}).allows(f) {
			return &aura, rows.Err()
		}
	}
	return nil, rows.Err()
}

// ApplyAuraOfLife lists the aura's Necrotic Resistance on a sheet within it.
func ApplyAuraOfLife(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	aura, err := ReadAuraOfLife(ctx, database, campaign, actor, now, false)
	if err != nil || aura == nil {
		return err
	}
	sheet.Resistances = append(sheet.Resistances, srd521.AuraOfLifeResistance(aura.CastID))
	return nil
}

// applyCohortNote tells a preview which cohort effects change the rolls it
// confirms, and fingerprints them. It never rolls.
func applyCohortNote(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, preview *ActionPreview) error {
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return err
	}
	var seen []string
	skill := preview.Intent.Skill
	if preview.Intent.Kind == srd521.AbilityCheck && preview.Intent.EntryID == EasyAthleticsEntry {
		skill = "athletics"
	}
	if _, sight := SightPerceptionTarget(preview.Intent.EntryID); sight && preview.Intent.Kind == srd521.AbilityCheck {
		skill = "perception"
	}
	if skill == "perception" && preview.Intent.Kind == srd521.AbilityCheck {
		effects, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.EnthrallSpell, now)
		if err != nil {
			return err
		}
		if len(effects) > 0 {
			seen = append(seen, effects[0].Concentration.ID)
			if preview.Modifier != nil {
				preview.Modifier.Value -= 10
				preview.Modifier.Derivation = append(preview.Modifier.Derivation, srd521.EnthrallTerm())
			}
			preview.Options = append(preview.Options, "Enthrall: -10 to Wisdom (Perception) checks.")
			preview.SourceIDs = append(preview.SourceIDs, srd521.EnthrallSource)
		}
	}
	if preview.Intent.Kind == srd521.AbilityCheck || preview.Intent.Kind == srd521.FallResolve {
		cast, err := GuidanceCastID(ctx, database, campaign, actor, skill, now)
		if err != nil {
			return err
		}
		if cast != "" {
			seen = append(seen, cast)
			preview.Options = append(preview.Options, "Guidance: add 1d4 to this ability check.")
		}
		ability := preview.Intent.Ability
		if skill == "athletics" && preview.Intent.EntryID == EasyAthleticsEntry {
			ability = "strength"
		}
		if _, sight := SightPerceptionTarget(preview.Intent.EntryID); sight {
			ability = "wisdom"
		}
		if preview.Intent.Kind == srd521.AbilityCheck {
			enhanced, err := EnhanceAbilityCastID(ctx, database, campaign, actor, ability, now)
			if err != nil {
				return err
			}
			if enhanced != "" {
				seen = append(seen, enhanced)
				preview.Options = append(preview.Options, "Enhance Ability: Advantage on this ability check.")
			}
		}
	}
	if preview.Intent.Kind == srd521.SavingThrow && preview.Intent.Ability == "strength" {
		cast, err := PackStrengthCast(ctx, database, campaign, actor, now, nil)
		if err != nil {
			return err
		}
		if cast != "" {
			seen = append(seen, cast)
			preview.Options = append(preview.Options, "Conjure Animals: Advantage on this Strength saving throw.")
		}
	}
	// An enlarged creature has Advantage on Strength checks and saving throws.
	strengthTest := (preview.Intent.Kind == srd521.AbilityCheck || preview.Intent.Kind == srd521.SavingThrow) &&
		(preview.Intent.Ability == "strength" || preview.Intent.EntryID == EasyAthleticsEntry)
	if strengthTest && preview.Intent.Kind == srd521.AbilityCheck {
		var stats []byte
		if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if large, end := srd521.LargeFormChecks(stats, now); large {
			seen = append(seen, fmt.Sprintf("large-form:%d", end))
			preview.Options = append(preview.Options, "Large Form: Advantage on this Strength check.")
		}
	}
	physical := preview.Intent.Kind == srd521.MartialAttack || preview.Intent.Kind == combat.EncounterUnarmed ||
		preview.Intent.Kind == combat.EncounterBonusUnarmed || preview.Intent.Kind == combat.EncounterReact
	if strengthTest || physical {
		enlarged, err := ReadCohortEffects(ctx, database, campaign, actor, srd521.EnlargeReduceSpell, now)
		if err != nil {
			return err
		}
		if len(enlarged) > 0 {
			cast := enlarged[0].Concentration
			seen = append(seen, cast.ID)
			var stats []byte
			if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			item, _, armed := srd521.ParseWeaponEntry(preview.Intent.EntryID)
			reduced, note := cast.Choice == srd521.ReduceChoice, ""
			switch {
			case strengthTest && reduced:
				note = "Reduce: Disadvantage on this Strength check or saving throw."
			case strengthTest:
				note = "Enlarge: Advantage on this Strength check or saving throw."
			case preview.Intent.Kind == srd521.MartialAttack && armed && !srd521.HasResized(stats, cast.ID, item):
				note = "This weapon didn't change size with you, so Enlarge/Reduce leaves its damage alone."
			case reduced:
				note = "Reduce: a weapon or Unarmed Strike hit deals 1d4 less damage, minimum 1."
			default:
				note = "Enlarge: a weapon or Unarmed Strike hit deals an extra 1d4 damage."
			}
			preview.Options = append(preview.Options, note)
		}
	}
	if beaconChangesRoll(preview.Intent) {
		cast, err := BeaconOfHopeCastID(ctx, database, campaign, actor, now)
		if err != nil {
			return err
		}
		if cast != "" {
			seen = append(seen, cast)
			preview.Options = append(preview.Options, srd521.BeaconOfHopeNote)
		}
	}
	notes, casts, err := wardNotes(ctx, database, campaign, actor, now, preview.Intent)
	if err != nil {
		return err
	}
	seen, preview.Options = append(seen, casts...), append(preview.Options, notes...)
	switch preview.Intent.Kind {
	case srd521.SavingThrow, srd521.SaveDamageResolve, srd521.DeathSave, srd521.CounterspellReact, srd521.MartialAttack, combat.EncounterReact, combat.EncounterEndTurn:
		bond, err := ReadWardingBond(ctx, database, campaign, actor, now)
		if err != nil {
			return err
		}
		if bond != nil {
			seen = append(seen, bond.Link.CastID)
			preview.Options = append(preview.Options, "Warding Bond: +1 AC and saving throws, and Resistance to all damage; the bond's caster takes the same damage.")
		}
	}
	switch preview.Intent.Kind {
	case srd521.SaveDamageResolve, srd521.FallResolve, combat.EncounterReact, combat.EncounterEndTurn:
		aura, err := ReadAuraOfLife(ctx, database, campaign, actor, now, false)
		if err != nil {
			return err
		}
		if aura != nil {
			seen = append(seen, aura.CastID)
			preview.Options = append(preview.Options, "Aura of Life: Resistance to Necrotic damage, and your Hit Point maximum can't be reduced.")
		}
	}
	if len(seen) == 0 {
		return nil
	}
	data, err := json.Marshal([]any{preview.ExpectedRevision, seen})
	if err != nil {
		return err
	}
	preview.ExpectedRevision = fmt.Sprintf("cohort-effects-v1:%x", sha256.Sum256(data))
	return nil
}
