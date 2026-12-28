package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func abilityLabel(ability string) string { return strings.ToUpper(ability[:1]) + ability[1:] }

func activeEncounter(e *combat.Encounter) bool { return e != nil && e.Status == "active" }

// encounterActor returns the active encounter's actor with the ID, or nil.
func encounterActor(e *combat.Encounter, id uuid.UUID) *combat.EncounterActor {
	if !activeEncounter(e) {
		return nil
	}
	for i := range e.Actors {
		if e.Actors[i].ID == id {
			return &e.Actors[i]
		}
	}
	return nil
}

// areaSaver is one creature's saving throw, as the transaction read it.
type areaSaver struct {
	Name      string
	Character bool
	Save      srd521.AreaSave
	Defense   *game.SpellDefense
	// Notes name what gave the save Advantage, such as Magic Resistance, or say what
	// else changed it.
	Notes []string
	// sheet and ability are the character's sheet and the save's ability.
	sheet   *srd521.CharacterSheet
	ability string
	// warded names the worn item that gives Advantage because the save is against a
	// spell, if nothing else gave it.
	warded string
}

// notSpell takes back the Advantage a character's item gives on saves against
// spells: this save is against something else.
func (s *areaSaver) notSpell() *areaSaver {
	if item := s.sheet.SpellSaveItem().Label; item != "" {
		s.Notes = slices.DeleteFunc(s.Notes, func(note string) bool { return note == item })
		s.Save.Advantage = s.Save.Advantage && s.warded == ""
		s.warded = ""
	}
	return s
}

// against gives a character the Advantage its species has on a save to avoid
// or end a condition.
func (s *areaSaver) against(condition string) {
	name, _ := srd521.SpeciesSaveAdvantage(s.sheet, s.ability, condition)
	if name != "" && !slices.Contains(s.Notes, name) {
		s.Save.Advantage = true
		s.Notes = append(s.Notes, name)
	}
}

// hindered gives the save the Disadvantage a condition brings: a Restrained
// creature's Dexterity saving throw has it.
func (s *areaSaver) hindered(c srd521.Conditions, ability string) {
	if name := c.SaveDisadvantage(ability); name != "" {
		s.Save.Disadvantage = true
		s.Notes = append(s.Notes, name+" gives Disadvantage")
	}
}

// resized gives a Strength saving throw what a live Enlarge or Reduce does to it.
func (s *areaSaver) resized(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, ability string, encounter *combat.Encounter) error {
	if ability != "strength" {
		return nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	choice, err := game.ResizeOn(ctx, tx, campaignID, id, now)
	switch choice {
	case srd521.ReduceChoice:
		s.Save.Disadvantage = true
		s.Notes = append(s.Notes, "Reduce gives Disadvantage")
	case srd521.EnlargeChoice:
		s.Save.Advantage = true
		s.Notes = append(s.Notes, "Enlarge gives Advantage")
	}
	return err
}

// from names what gave the save Advantage or Disadvantage, as " (Brave)", or
// is "".
func (s *areaSaver) from() string {
	if len(s.Notes) == 0 {
		return ""
	}
	return " (" + strings.Join(s.Notes, "; ") + ")"
}

// saverFor reads id's saving throw against dc: a creature from its trusted
// rulings, a character from its sheet with Bless and Warding Bond, and either
// one's conditions. cover is the cover from the area's origin.
func saverFor(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, location *uuid.UUID, id uuid.UUID, ability, cover string, dc int, encounter *combat.Encounter) (*areaSaver, error) {
	facts, err := game.FightFacts(ctx, tx, campaignID, id, caster, location, true, encounter)
	if err != nil {
		return nil, err
	}
	return saverForFacts(ctx, tx, campaignID, caster, id, ability, cover, dc, encounter, facts)
}

func saverForFacts(ctx context.Context, tx pgx.Tx, campaignID, caster, id uuid.UUID, ability, cover string, dc int, encounter *combat.Encounter, facts *game.CreatureFacts) (*areaSaver, error) {
	bless, err := rollBlessCast(ctx, tx, campaignID, id, encounter)
	if err != nil {
		return nil, err
	}
	s := &areaSaver{Save: srd521.AreaSave{DC: dc, Bless: bless}}
	bonus := srd521.CoverSaveBonus(ability, encounter.CoverFrom(caster, id, cover))
	actor := encounterActor(encounter, id)
	if facts != nil {
		s.Name, s.Defense = facts.Name, facts.Defense
		if s.Save.Held, err = heldDie(ctx, tx, campaignID, id, encounter); err != nil {
			return nil, err
		}
		notesInspiration(ctx, s.Name, s.Save.Held)
		switch {
		case ability == "dexterity":
			// Slow takes 2 off its Dexterity saving throws.
			s.Save.Modifier = facts.Dex + bonus - encounter.ArmorPenalty(id)
		case ability == "constitution" && facts.Defense != nil:
			s.Save.Modifier = facts.Defense.Constitution
		case ability == "wisdom" && facts.Defense != nil:
			s.Save.Modifier = facts.Defense.Wisdom
		case ability == "strength" && facts.Defense != nil && facts.Defense.Strength != nil:
			s.Save.Modifier = *facts.Defense.Strength
		case ability == "charisma" && facts.Defense != nil && facts.Defense.Charisma != nil:
			s.Save.Modifier = *facts.Defense.Charisma
		case ability == "intelligence" && facts.Defense != nil && facts.Defense.Intelligence != nil:
			s.Save.Modifier = *facts.Defense.Intelligence
		default:
			return nil, ErrActionRefresh
		}
		if aura := encounter.AuraOn(id); aura != nil {
			s.Save.Modifier += aura.Bonus
			s.Notes = append(s.Notes, fmt.Sprintf("Aura of Protection adds %d", aura.Bonus))
		}
		if glow := encounter.GlowOn(id); glow != nil {
			s.Save.Modifier += glow.Bonus
			s.Notes = append(s.Notes, fmt.Sprintf("Rod of Alertness adds %d", glow.Bonus))
		}
		if actor != nil {
			s.Save.Creature, s.Save.Ability = srd521.Roller{ID: id.String(), Name: s.Name}, ability
			// A pending Staggering Blow gives this save Disadvantage and is
			// spent by it, whatever the spell is: every creature save of a
			// spell, a zone or a turn effect is built here.
			s.Save.AutoFail = actor.Conditions.AutoFailsSave(ability)
			s.Save.Disadvantage = actor.TakeStaggered()
			s.hindered(actor.Conditions, ability)
			// Bane takes its d4 off the save; Ray of Enfeeblement gives a
			// Strength save Disadvantage.
			s.Save.Bane = encounter.BaneOn(id)
			s.Save.Disadvantage = s.Save.Disadvantage || (ability == "strength" && encounter.Enfeebled(id)) || encounter.CursedSave(id, ability)
			// The Dodge action gives Advantage on Dexterity saving throws.
			s.Save.Advantage = ability == "dexterity" && actor.Dodging && !actor.IsIncapacitated()
		}
		// Magic Resistance: Advantage on saving throws against spells.
		if facts.Defense != nil && facts.Defense.MagicResistance {
			s.Save.Advantage = true
			s.Notes = append(s.Notes, srd521.MagicResistanceAdvantage)
		}
		if err := s.resized(ctx, tx, campaignID, id, ability, encounter); err != nil {
			return nil, err
		}
		return s, wardSave(ctx, tx, campaignID, id, ability, encounter, s)
	}
	var level, hp, maxHP, xp int
	var stats []byte
	err = tx.QueryRow(ctx, `SELECT name,level,hp,max_hp,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaignID).Scan(&s.Name, &level, &hp, &maxHP, &xp, &stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrActionRefresh
	}
	if err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil, ErrActionRefresh
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	if err := game.ApplyWardingBond(ctx, tx, campaignID, id, now, sheet); err != nil {
		return nil, err
	}
	conditions, err := srd521.DecodeConditions(stats)
	if actor != nil {
		conditions, err = actor.Conditions, nil
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	// A Paladin's own active Aura of Protection adds to its saving throw.
	srd521.ApplyAuraOfProtection(sheet, &conditions)
	save, ok := sheet.Saves[ability]
	if !ok {
		return nil, ErrActionRefresh
	}
	s.Character, s.sheet, s.ability = true, sheet, ability
	s.Save.Saver, s.Save.Ability = id.String(), ability
	if source := encounterActor(encounter, caster); source != nil && caster != id {
		s.Save.Against, s.Save.Deathly = source.Name, npcType(encounter, caster) == "undead"
	}
	s.Save.Modifier, s.Save.AutoFail = save.Value+bonus, conditions.AutoFailsSave(ability)
	if srd521.HasLuck(sheet) {
		s.Save.Lucky = s.Name
	}
	// Haste gives Advantage on Dexterity saving throws.
	s.Save.Advantage = ability == "dexterity" && encounter.Hasted(id)
	s.hindered(conditions, ability)
	s.against("")
	for _, reason := range sheet.Hindered(ability, "") {
		s.Save.Disadvantage = true
		s.Notes = append(s.Notes, strings.ToUpper(reason[:1])+reason[1:]+" gives Disadvantage")
	}
	if ability == "strength" {
		if err := s.resized(ctx, tx, campaignID, id, ability, encounter); err != nil {
			return nil, err
		}
		cast, err := game.PackStrengthCast(ctx, tx, campaignID, id, now, encounter)
		if err != nil {
			return nil, err
		}
		if cast != "" {
			s.Save.Advantage = true
			s.Notes = append(s.Notes, srd521.ConjureAnimalsAdvantage)
		}
	}
	// Holy Ward: Advantage on a save a Fiend or an Undead forces.
	if forcer := foeType(encounter, caster); srd521.HolyWardForcer(forcer) {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(stats, &envelope) == nil && srd521.HolyWardApplies(srd521.HolyWardActive(&envelope.Build, sheet, now), &conditions, forcer) {
			s.Save.Advantage = true
			s.Notes = append(s.Notes, srd521.HolyWardAdvantage)
		}
	}
	if err := wardSave(ctx, tx, campaignID, id, ability, encounter, s); err != nil {
		return nil, err
	}
	// A Mantle of Spell Resistance; a save that no spell forces takes it back (notSpell).
	if item := sheet.SpellSaveItem().Label; item != "" {
		if !s.Save.Advantage {
			s.Save.Advantage, s.warded = true, item
		}
		s.Notes = append(s.Notes, item)
	}
	return s, nil
}

// hurt is what damage did to one creature.
type hurt struct {
	Taken int
	// Note is the Resistance, Concentration and zero Hit Points that followed.
	Note              string
	HPBefore, HPAfter *int
	Killed            bool
}

// damageAreaTarget applies one instance of damage, possibly of two types, to a
// creature or a character.
func damageAreaTarget(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, character bool, parts []srd521.DamagePart, source string, encounter *combat.Encounter, dice srd521.Dice) (*hurt, error) {
	h := &hurt{}
	if len(parts) == 0 {
		return h, nil
	}
	if !character {
		for _, part := range parts {
			hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, id, part, encounter)
			if err != nil {
				return nil, err
			}
			h.Taken += taken
			h.Note += srd521.ResistanceNote(resisted)
			h.Killed = hp <= 0
			if actor := encounterActor(encounter, id); actor != nil {
				encounter.SetHP(id, strikeOn(ctx, id).hitPoints(hp))
			}
		}
		return h, nil
	}
	return damageAreaCharacter(ctx, tx, campaignID, id, parts, source, encounter, dice)
}

// damageAreaCharacter is damageAreaTarget on a character: however many types the damage
// has, it is one instance, with one Concentration save and one Death Saving Throw
// failure.
func damageAreaCharacter(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, parts []srd521.DamagePart, source string, encounter *combat.Encounter, dice srd521.Dice) (*hurt, error) {
	h := &hurt{}
	var follows *combat.Encounter
	if actor := encounterActor(encounter, id); actor != nil {
		follows = encounter
	}
	var damage *playerDamage
	var err error
	if len(parts) == 1 {
		damage, err = damagePlayer(ctx, tx, campaignID, id, parts[0], false, source, follows, dice)
	} else {
		damage, err = damagePlayerGroupedArea(ctx, tx, campaignID, id, parts[0], parts[1:], source, follows, dice)
	}
	if err != nil {
		return nil, err
	}
	before, after := damage.HPBefore, damage.HP
	h.Taken, h.HPBefore, h.HPAfter = damage.Taken, &before, &after
	h.Note = srd521.ResistanceNote(damage.Resistance)
	for _, effect := range damage.Concentration {
		h.Note += " " + effect.Reason
	}
	if damage.ZeroHP != nil {
		h.Note += " " + damage.ZeroHP.Reason
		h.Killed = damage.ZeroHP.After.Dead
	}
	if damage.Woke {
		h.Note += " The damage wakes you."
	}
	return h, nil
}

func damageList(parts []srd521.DamagePart) string {
	var out []string
	for _, p := range parts {
		out = append(out, fmt.Sprintf("%d %s", p.Amount, p.Type))
	}
	return strings.Join(out, " and ")
}

// saveWord words a saving throw's result.
func saveWord(success bool, ability string) string {
	if success {
		return "succeeds on the " + abilityLabel(ability) + " save"
	}
	return "fails the " + abilityLabel(ability) + " save"
}

// confirmCircle commits one Circle spell's effect in the cast's transaction.
func confirmCircle(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	plan := prepared.Cohort
	spell, first := plan.Spell, targets[0]
	area, hasArea := srd521.AreaSpellByID(spell.ID)
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	active := activeEncounter(encounter)
	// A new concentration ends the caster's earlier zone and the spells that hold
	// creatures while they concentrate.
	if active && spell.Concentrates(r.SlotLevel) && !srd521.FollowUp(plan.Choice) && plan.Choice != srd521.CohortRepeat {
		endConcentrationEffects(encounter)
	}
	dc := srd521.SpellSaveDC(sheet)
	_, attacks := srd521.AttackSpellByID(spell.ID)
	if plan.Choking != nil {
		// The dust is another than it seems.
		truth := *plan
		truth.Area, truth.Choking = plan.Choking, nil
		truth.Spell, _ = srd521.CohortSpellByID(srd521.ChokingDustID)
		plan, spell, dc, r.Spell = &truth, truth.Spell, srd521.ChokingDC, srd521.ChokingDustID
		area, _ = srd521.AreaSpellByID(spell.ID)
	}
	switch {
	case hasArea && srd521.StrikeBinds(spell.ID):
		return confirmBinding(ctx, tx, campaignID, pc, plan, first, encounter, request, r, dc, dice)
	case plan.Choice == srd521.CohortShake && spell.ID == srd521.HypnoticPatternSpell:
		return shakeHypnotized(encounter, r)
	case plan.Choice == srd521.CohortShake:
		if !active {
			return ErrActionRefresh
		}
		near := encounter.SleepersWithin(5)
		if len(near) == 0 {
			return ErrActionRefresh
		}
		target := near[0].TargetID
		encounter.EndAffliction(target, near[0].CastID)
		r.Results = append(r.Results, srd521.CohortResult{TargetID: target.String(), Target: actorName(encounter, target), Outcome: "is shaken awake: Sleep ends on it"})
	case plan.Choice == srd521.CohortDisperse:
		if active {
			endZone(encounter)
		}
		result(first, "A ruled strong wind disperses your "+spell.Label)
	case spell.ID == srd521.BlurSpell:
		result(first, "blurs: attack rolls against you have Disadvantage for up to 1 minute, except from an attacker that perceives you with Blindsight or Truesight")
	case spell.ID == srd521.MistyStepSpell:
		tp := plan.Teleport
		if tp == nil {
			return ErrActionRefresh
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_teleport',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
			return err
		}
		outcome := fmt.Sprintf("teleports %d feet to the ruled unoccupied space; no Opportunity Attack is provoked", tp.Distance)
		if active {
			text, moved, err := teleportTo(ctx, tx, campaignID, pc, encounter, tp, dice)
			if err != nil {
				return err
			}
			if outcome += "; " + text; !moved {
				outcome = text
			}
		}
		result(first, outcome)
	case spell.ID == srd521.LesserRestoration:
		var enc *combat.Encounter
		if encounterActor(encounter, first.Holder) != nil {
			enc = encounter
		}
		ended, err := EndConditionsByEffect(ctx, tx, campaignID, first.Holder, enc, srd521.ConditionEndEvent{Source: "srd-5.2.1:content/spells/lesser-restoration", Conditions: []string{plan.Choice}, InstanceID: first.Instance})
		if err != nil {
			return err
		}
		if len(ended.Ended) != 1 {
			return ErrActionRefresh
		}
		result(first, fmt.Sprintf("loses one %s condition; every other source and condition stays", plan.Choice))
	case spell.ID == srd521.BlightSpell && plan.Choice == srd521.CohortPlant:
		if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+game.WitheredKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND NOT properties ? '`+game.WitheredKey+`'`, fmt.Sprintf(`{"cast_id":%q}`, request.ActionID), first.ID, campaignID); err != nil {
			return err
		}
		result(first, "withers and dies; it makes no saving throw")
	case spell.ID == srd521.DragonsBreathSpell && plan.Choice != srd521.CohortRepeat:
		result(first, "you can exhale a 15-foot Cone of "+plan.Choice+" with a Magic action while you concentrate, up to 1 minute: a Dexterity save, 3d6 "+plan.Choice+" damage on a failure and half on a success, 1d6 more for each slot level above 2")
	case spell.ID == srd521.PrismaticSpraySpell:
		return confirmPrismaticSpray(ctx, tx, campaignID, pc, plan, encounter, request, r, dc, dice)
	case spell.ID == srd521.AnimalFriendshipSpell:
		return confirmAnimalFriendship(ctx, tx, campaignID, pc, targets, encounter, request, r, dc, dice)
	case spell.ID == srd521.FreedomOfMovementSpell:
		for _, t := range targets {
			effect, err := json.Marshal(srd521.FreedomOfMovementEffect{CastID: request.ActionID.String(), CasterID: pc.ID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.FreedomOfMovementSeconds})
			if err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.FreedomOfMovementKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, effect, t.ID, campaignID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrActionRefresh
			}
			if a := encounterActor(encounter, t.ID); a != nil {
				a.FreeMovement, a.RingFree, a.SlowedFeet, a.SlowedBy = true, false, 0, uuid.Nil
			}
			result(t, "is freed for 1 hour: Difficult Terrain doesn't slow it, spells and other magical effects can neither reduce its Speed nor give it the Paralyzed or Restrained condition, it has a Swim Speed equal to its Speed, and it can spend 5 feet of movement to escape a nonmagical restraint")
		}
	case spell.ID == srd521.DisintegrateSpell && first.Kind == game.MagicEffect:
		return disintegrateMagic(ctx, tx, campaignID, plan.Ongoing[first.ID], r)
	case srd521.CreatureSave(spell.ID):
		return confirmCreatureSave(ctx, tx, campaignID, pc, spell, first, plan.EvokerPotentSave, encounter, request, r, dc, dice)
	case spell.ID == srd521.MagicMissileSpell:
		return confirmMissiles(ctx, tx, campaignID, pc, targets, encounter, request, r, dice)
	case spell.ID == srd521.IceKnifeSpell:
		return confirmIceKnife(ctx, tx, campaignID, pc, sheet, plan, first, encounter, request, r, dc, dice)
	case attacks:
		return confirmSpellAttacks(ctx, tx, campaignID, pc, sheet, plan, targets, encounter, request, r, dice)
	case spell.ID == srd521.ChainLightningSpell:
		return confirmChainLightning(ctx, tx, campaignID, pc, targets, encounter, request, r, dc, dice)
	case srd521.IsFoeRollSpell(spell.ID):
		return confirmFoeRoll(ctx, tx, campaignID, pc, plan, targets, encounter, request, r, dc, dice)
	case spell.ID == srd521.PhantasmalKillerSpell:
		return confirmPhantasmal(ctx, tx, campaignID, pc, first, encounter, request, r, dc, dice)
	case spell.ID == srd521.CommandSpell:
		return confirmCommand(ctx, tx, campaignID, pc, plan.Choice, targets, encounter, request, r, dc, dice)
	case spell.ID == srd521.DivineWordSpell:
		return confirmDivineWord(ctx, tx, campaignID, pc, targets, encounter, request, r, dc, dice)
	case plan.Heat != nil:
		return confirmHeatObject(ctx, tx, campaignID, pc, plan, encounter, request, r, dc, dice)
	case spell.ID == srd521.HeatMetalSpell:
		return confirmHeatMetal(ctx, tx, campaignID, pc, plan, first, encounter, request, r, dc, dice)
	case spell.ID == srd521.CalmEmotionsSpell:
		return confirmCalm(ctx, tx, campaignID, pc, plan, targets, encounter, request, r, dc, dice)
	case isAfflictionSpell(spell.ID):
		return confirmAffliction(ctx, tx, campaignID, pc, plan, targets, encounter, request, r, dc, dice)
	case spell.ID == srd521.SlowSpell:
		return confirmSlow(ctx, tx, campaignID, pc, targets, encounter, request, r, dc, dice)
	case spell.ID == srd521.ConjureCelestialSpell:
		return shineLights(ctx, tx, campaignID, pc, sheet, plan, area, encounter, request, r, dice)
	case hasArea:
		return confirmArea(ctx, tx, campaignID, pc, plan, area, encounter, request, r, dc, srd521.PotentCantripBonus(sheet, spell), dice)
	default:
		return ErrActionRefresh
	}
	return nil
}

// confirmCreatureSave rolls the save of one visible creature (Blight,
// Disintegrate, Finger of Death). A Plant creature fails Blight's save
// automatically. potent is an Evoker's Potent Cantrip.
func confirmCreatureSave(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, spell srd521.CohortSpell, t game.CohortTarget, potent bool, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	area, _ := srd521.AreaSpellByID(spell.ID)
	rolls, err := srd521.RollAreaDamage(spell, pc.Level, r.SlotLevel, dice)
	if err != nil {
		return err
	}
	if other := otherKind(encounter, t, area.Kinds); other != "" {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: other})
		return nil
	}
	id := t.ID
	private := t.HearingNPC != uuid.Nil
	var saver *areaSaver
	if private {
		id = t.HearingNPC
		if spell.ID != srd521.ViciousMockerySpell || t.Defense == nil || !activeEncounter(encounter) || !encounter.Living(id) {
			return ErrActionRefresh
		}
		saver, err = saverForFacts(ctx, tx, campaignID, pc.ID, id, area.Ability, "none", dc, encounter, &game.CreatureFacts{ID: id, Name: "Audible contact", Defense: t.Defense})
	} else {
		saver, err = saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, id, area.Ability, "none", dc, encounter)
	}
	if err != nil || saver.Character || saver.Defense == nil {
		return cmpErr(err)
	}
	if srd521.IsItemStrike(spell.ID) {
		saver.notSpell()
	}
	if slices.Contains(area.Hinders, creatureKind(encounter, t)) {
		saver.Save.Disadvantage = true
	}
	plant := spell.ID == srd521.BlightSpell && saver.Defense.Plant
	saver.Save.AutoFail = saver.Save.AutoFail || plant
	save, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	ok := save.Success
	if spell.ID == srd521.BefuddlementSpell {
		r.BefuddlementSave = &srd521.BefuddlementSaveReceipt{Dice: save.Dice, Success: save.Success, Automatic: save.Auto}
	}
	if area.Swallows && !ok {
		if err := killCreatureOutright(ctx, tx, campaignID, id, encounter); err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(ok, area.Ability) + saver.from() + ": it falls into the fissure and is destroyed, and nothing of it remains"})
		return dustCreature(ctx, tx, campaignID, id)
	}
	r.Dice, r.Total = rolls[0].Dice, rolls[0].Total
	amount := area.SaveDamage(rolls[0].Total, ok)
	if potent = potent && ok; potent {
		amount = rolls[0].Total / 2
		r.SourceIDs = append(r.SourceIDs, srd521.EvokerPotentAttackSource)
	}
	parts := []srd521.DamagePart{{Type: rolls[0].Type, Amount: amount}}
	h, err := damageAreaTarget(ctx, tx, campaignID, id, false, parts, spell.ID+"-"+request.ActionID.String(), encounter, dice)
	if err != nil {
		return err
	}
	word := saveWord(ok, area.Ability)
	if plant {
		word = "is a Plant creature and fails the Constitution save automatically"
	}
	outcome := fmt.Sprintf("%s: takes %d %s damage", word, h.Taken, rolls[0].Type) + h.Note
	if potent {
		outcome += potentCantripNote
	}
	if spell.ID == srd521.DisintegrateSpell {
		switch {
		case amount == 0:
			outcome = word + ": no effect"
		case h.Killed:
			outcome += "; it is reduced to 0 Hit Points and disintegrates: only fine dust remains, and its nonmagical worn and carried gear turns to dust with it"
			if err := dustCreature(ctx, tx, campaignID, id); err != nil {
				return err
			}
		}
	}
	if !ok && area.Topples && !h.Killed {
		outcome += falls(encounter, id)
	}
	if area.Obliterates && h.Killed {
		outcome += "; it is obliterated, and only its possessions are left"
		if err := dustCreature(ctx, tx, campaignID, id); err != nil {
			return err
		}
	}
	if spell.ID == srd521.FingerOfDeathSpell && h.Killed && humanoidSlain(encounter, t, saver) {
		rises := srd521.Rises{CasterID: pc.ID.String(), CastID: request.ActionID.String(), Feet: t.Distance}
		if activeEncounter(encounter) {
			rises.Turn = turnKey(encounter)
			outcome += "; it rises as your Zombie at the start of your next turn"
		}
		if err := markToRise(ctx, tx, campaignID, id, rises); err != nil {
			return err
		}
	}
	if spell.ID == srd521.DissonantWhispersSpell && !ok && !h.Killed {
		flight, err := whispersFlight(ctx, tx, campaignID, encounter, id)
		if err != nil {
			return err
		}
		outcome += flight
	}
	if spell.ID == srd521.HarmSpell && !ok && h.Taken > 0 && !h.Killed {
		note, err := reduceCreatureHitPointMaximum(ctx, tx, campaignID, t, encounter, srd521.HPMaxReduction{ID: request.ActionID.String(), Source: srd521.HarmSource, Amount: h.Taken})
		if err != nil {
			return err
		}
		outcome += note
	}
	if spell.ID == srd521.ViciousMockerySpell && !ok && amount > 0 {
		// Without an encounter no turn order is tracked, so the Disadvantage
		// has nothing to attach to.
		if encounterActor(encounter, id) != nil {
			if private {
				encounter.MockPrivate(id)
			} else {
				encounter.Mock(id)
			}
			outcome += "; its next attack roll before the end of its next turn has Disadvantage"
		} else {
			outcome += "; its next attack roll has Disadvantage until the end of its next turn (no turn order is tracked for it here)"
		}
	}
	if spell.ID == srd521.BefuddlementSpell && !ok && !h.Killed {
		if err := befuddle(ctx, tx, campaignID, pc.ID, id, saver, r, request.ActionID, encounter, dice); err != nil {
			return err
		}
		outcome += "; it can't cast spells or take the Magic action, and repeats the save at the end of every 30 days"
	}
	if spell.ID == srd521.MindSpikeSpell && !ok && !h.Killed {
		if err := mindSpikes(ctx, tx, campaignID, pc.ID, id, r); err != nil {
			return err
		}
		outcome += "; you always know its location while you concentrate, as long as the two of you are on the same plane, and it can't become hidden from you or gain the benefit of the Invisible condition against you"
	}
	if private {
		// No target identifier, actual taken damage, HP or private defense
		// is returned. The caster's rolled dice and rule outcome are theirs.
		outcome = word + ": no damage"
		if !ok {
			outcome = word + ": Psychic damage resolved; its next attack roll before the end of its next turn has Disadvantage"
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Audible contact", Outcome: outcome})
		return nil
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	return nil
}

func cmpErr(err error) error {
	if err != nil {
		return err
	}
	return ErrActionRefresh
}

// spellAttackFacts are what conditions and nearby foes do to the caster's spell
// attack roll: in an encounter the encounter's own facts, otherwise the
// caster's saved conditions. A ranged attack within 5 feet of a foe that can
// act has Disadvantage; outside encounters no foe is known.
func spellAttackFacts(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, ranged bool, encounter *combat.Encounter, now int) (srd521.IncomingAttack, []string, error) {
	var facts srd521.IncomingAttack
	var sources []string
	if encounterActor(encounter, t.ID) != nil {
		var err error
		if t.SwordOrigin {
			facts, sources, err = encounter.PlayerAttackFrom(t.Distance)
		} else {
			facts, sources, err = encounter.PlayerAttack()
		}
		if err != nil {
			return facts, nil, ErrActionRefresh
		}
		if ranged {
			facts.Disadvantage = game.AcidArrowDisadvantage(encounter)
		}
		facts.AttackerBane = encounter.BaneOn(pc.ID)
	} else {
		conditions, err := srd521.DecodeConditions(pc.Stats)
		if err != nil {
			return facts, nil, ErrActionRefresh
		}
		attack, err := srd521.ConditionAttack(srd521.Combatant{ID: pc.ID.String(), Conditions: conditions}, srd521.Combatant{ID: t.ID.String()}, t.Distance <= 5, nil)
		if err != nil {
			return facts, nil, ErrActionRefresh
		}
		facts.Advantage, facts.Disadvantage, sources = attack.Advantage, attack.Disadvantage, attack.SourceIDs
		wards, err := game.StoredWards(ctx, tx, campaignID, pc.ID, now)
		if err != nil {
			return facts, nil, err
		}
		labels, from := wards.Advantage("", "")
		facts.Advantage, sources = append(facts.Advantage, labels...), append(sources, from...)
	}
	bless, err := game.BlessCastID(ctx, tx, campaignID, pc.ID, now)
	facts.AttackerBless, facts.By = bless, playerRoller(pc)
	return facts, sources, err
}

// confirmSpellAttack rolls one spell attack cantrip and applies its damage and
// rider on a hit.
func spellAttackArmorClass(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, sheet *srd521.CharacterSheet, t game.CohortTarget, encounter *combat.Encounter, now int) (int, error) {
	actor := encounterActor(encounter, t.ID)
	var ac, cover int
	switch {
	case t.Kind == "object" && t.Object != nil:
		ac, cover = t.Object.ArmorClass, combat.Space{Cover: t.Object.Cover}.CoverBonus()
	case t.Kind == "creature" && t.Defense != nil:
		ac, cover = t.Defense.ArmorClass, combat.Space{Cover: t.Cover}.CoverBonus()
		if actor != nil {
			if !t.SwordOrigin {
				cover = encounter.Space.CoverBonus()
			}
			if encounter.Bandit != nil {
				m, _, err := encounter.Bandit.Record()
				if err != nil {
					return 0, ErrActionRefresh
				}
				ac = m.AC
			}
			if encounter.Beast != nil {
				m, err := encounter.Beast.Pinned()
				if err != nil {
					return 0, ErrActionRefresh
				}
				ac = m.AC
			}
		}
		faith, err := game.ReadFaithEffect(ctx, tx, campaignID, t.ID, now)
		if err != nil {
			return 0, err
		}
		if faith != nil {
			ac += 2
		}
		// Slow takes 2 off its Armor Class.
		ac -= encounter.ArmorPenalty(t.ID)
	default:
		return 0, ErrActionRefresh
	}
	if t.Leap {
		// The orb comes from the target before, and what stands between them is unknown.
		cover = 0
	}
	if srd521.SpellsPassHalfCover(sheet) && cover == (combat.Space{Cover: "half"}).CoverBonus() {
		cover = 0
	}
	return ac + cover, nil
}

func confirmSpellAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) ([]int, error) {
	spell := plan.Spell
	// A later beam or ray finds no one once Hurl Through Hell sent them away.
	if hurl, _ := srd521.HurlEntry(request.Intent.EntryID); hurl && encounter != nil && encounter.Away(t.ID) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "it is away in the Lower Planes; this attack hits nothing"})
		return nil, nil
	}
	cantrip, _ := srd521.AttackSpellByID(spell.ID)
	// Chromatic Orb's damage type is the caster's choice.
	damageType := ""
	if spell.ID == srd521.ChromaticOrbSpell || spell.ID == srd521.SorcerousBurstSpell {
		damageType, cantrip.Type = plan.Choice, plan.Choice
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	actor := encounterActor(encounter, t.ID)
	// With several foes, each target's own facts are the focus while it is
	// attacked, so a Chromatic Orb leap reads the creature it leaps to.
	if actor != nil && encounter.Multi() && encounter.IsFoe(t.ID) {
		if err := encounter.FocusOn(t.ID); err != nil {
			return nil, ErrActionRefresh
		}
	}
	ac, err := spellAttackArmorClass(ctx, tx, campaignID, sheet, t, encounter, now)
	if err != nil {
		return nil, err
	}
	facts, sources, err := spellAttackFacts(ctx, tx, campaignID, pc, t, cantrip.Ranged, encounter, now)
	if err != nil {
		return nil, err
	}
	preciseHunter(&facts, &sources, sheet, t.ID, now)
	slot := r.SlotLevel
	if plan.Choice == srd521.CohortRepeat || srd521.HandLater(plan.Choice) {
		slot = plan.RepeatSlot
	}
	attack, err := srd521.ResolveChoiceSpellAttack(sheet, spell, plan.Level, slot, damageType, ac, facts, dice)
	if err != nil {
		return nil, err
	}
	// Seeking Spell rolls a missed attack again, once, and keeps the new roll.
	metamagicNote := ""
	if m := plan.Metamagic; attack.Outcome == "miss" && m.Has("seeking-spell") && !m.Seeking {
		metamagicNote = fmt.Sprintf(" (Seeking Spell rolls the miss, d20 %d, again)", attack.Die)
		var reroll *srd521.SeekingReroll
		if attack, reroll, err = srd521.ResolveSeekingSpellAttack(sheet, spell, plan.Level, slot, ac, facts, attack, m.Plan, dice); err != nil {
			return nil, err
		}
		m.Seeking, m.Plan.SeekingRoll = true, reroll
		m.Plan.SourceIDs = append(m.Plan.SourceIDs, srd521.SeekingRerollSource, srd521.SeekingNewFaceSource)
		r.SourceIDs = append(r.SourceIDs, srd521.SeekingRerollSource, srd521.SeekingNewFaceSource)
	}
	// Empowered Spell rolls the lowest damage dice of the first hit again.
	if m := plan.Metamagic; attack.Outcome != "miss" && m.Has("empowered-spell") && !m.Empowered {
		m.Empowered = true
		if indices := srd521.EmpowerIndices(sheet, attack.DamageDice, cantrip.Sides); len(indices) > 0 {
			e, err := srd521.EmpowerRolls(sheet, m.Plan, attack.DamageDice, cantrip.Sides, indices, dice)
			if err != nil {
				return nil, err
			}
			attack.Damage += e.Total - sumFaces(e.Before)
			attack.DamageDice = e.After
			metamagicNote += srd521.EmpowerNote(e)
		}
	}
	if m := plan.Metamagic; m != nil {
		cantrip.Type = srd521.TransmutedDamageType(m.Plan, cantrip.Type)
		attack.DamageType = cantrip.Type
	}
	attack.SourceIDs = append(attack.SourceIDs, sources...)
	if encounter != nil && encounter.Status == "active" {
		// A spell attack roll spends an Advantage rider that lasts for one
		// attack roll and ends Hide's Invisible condition after the roll.
		encounter.SpendAdvantageAgainst(t.ID, pc.ID)
		encounter.EndHide(srd521.HideEndAttack)
	}
	if attack.Outcome == "miss" && openSeekingWindow(pc, sheet, plan, t, encounter, request, attack, facts) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("miss (d20 %d, total %d). Seeking Spell awaits your choice; no damage or reroll yet. /seeking-reroll [first|second] or /seeking-decline", attack.Die, attack.Total)})
		return nil, nil
	}
	if openEmpoweredWindow(pc, sheet, plan, t, encounter, request, attack, now) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("%s: original %s damage dice %v await your choice; no damage has applied. /empowered-reroll 1,2 or /empowered-decline", attack.Outcome, attack.DamageType, attack.DamageDice)})
		return nil, nil
	}
	return finishResolvedSpellAttack(ctx, tx, campaignID, pc, sheet, plan, t, encounter, request, r, attack, cantrip, now, metamagicNote, dice)
}

// leapDice are the dice that decide Chromatic Orb's leap: the damage dice, or
// the rolled d8s when Overchannel sets the damage.
func leapDice(attack *srd521.AttackReceipt) []int {
	if attack.LeapDice != nil {
		return attack.LeapDice
	}
	return attack.DamageDice
}

func finishResolvedSpellAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, attack *srd521.AttackReceipt, cantrip srd521.AttackSpell, now int, metamagicNote string, dice srd521.Dice) ([]int, error) {
	spell := plan.Spell
	actor := encounterActor(encounter, t.ID)
	r.Dice, r.Total = append(r.Dice, attack.DamageDice...), r.Total+attack.Damage
	outcome := fmt.Sprintf("%s (d20 %d, total %d)", attack.Outcome, attack.Die, attack.Total) + metamagicNote
	outcome += offerChampionMove(encounter, sheet, request, t.ID, attack, &r.SourceIDs)
	if note := attack.RollNote(); note != "" {
		outcome += " " + note
	}
	if srd521.StrikeBinds(spell.ID) {
		caught, err := ": the bands contract into a sphere again", error(nil)
		if attack.Outcome != "miss" {
			caught, err = binds(ctx, tx, campaignID, pc, plan, t, encounter, request, dice)
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome + caught})
		return nil, err
	}

	if attack.Outcome == "miss" && t.Kind == "creature" && srd521.EvokerPotentAttackEligible(sheet, spell) {
		count := srd521.CantripTier(plan.Level)
		if cantrip.Fixed {
			count = cantrip.Dice
		}
		rolled, total, _, err := srd521.RollSpellDamage(count, cantrip.Sides, cantrip.Type, dice)
		if err != nil {
			return nil, err
		}
		half := total / 2
		r.Dice = append(r.Dice, rolled...)
		r.Total += half
		r.SourceIDs = append(r.SourceIDs, srd521.EvokerPotentAttackSource)
		taken := 0
		note := ""
		if half > 0 {
			h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, false, []srd521.DamagePart{{Type: cantrip.Type, Amount: half}}, "spell-"+request.ActionID.String(), encounter, dice)
			if err != nil {
				return nil, err
			}
			taken, note = h.Taken, h.Note
		}
		outcome += fmt.Sprintf(": Potent Cantrip deals %d %s damage (half, rounded down); no additional effect", taken, cantrip.Type) + note
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
		return rolled, nil
	}
	if attack.Outcome == "miss" && spell.ID != srd521.AcidArrowSpell {
		if spell.ID == srd521.IceKnifeSpell {
			outcome += ": no Piercing damage"
		} else {
			outcome += ": no damage and no rider"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
		return nil, nil
	}
	// Acid Arrow's later damage is scheduled before the damage: a target it
	// defeats ends the encounter, which then closes the event instead.
	delayed := spell.ID == srd521.AcidArrowSpell && attack.Outcome != "miss"
	if delayed {
		if actor == nil || !activeEncounter(encounter) {
			return nil, ErrActionRefresh
		}
		if _, err := encounter.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: request.ActionID.String(), Spell: srd521.AcidArrowSpell, CasterID: pc.ID.String(), TargetID: t.ID.String(), Target: t.Name, DamageType: cantrip.Type, Slot: r.SlotLevel}); err != nil {
			return nil, ErrActionRefresh
		}
	}
	parts := []srd521.DamagePart{{Type: cantrip.Type, Amount: attack.Damage}}
	if strike := srd521.ApplyOverwhelming(sheet, attack); strike != nil {
		strike.DamageType = cantrip.Type
		parts = append(parts, srd521.DamagePart{Type: cantrip.Type, Amount: strike.Damage})
		outcome += fmt.Sprintf(" (Overwhelming Strike adds %d)", strike.Damage)
		r.SourceIDs = append(r.SourceIDs, srd521.IrresistibleSource)
	}
	if t.Kind == "object" {
		harm, err := damageObject(ctx, tx, campaignID, t, parts, encounter, now)
		if err != nil {
			return nil, err
		}
		citeOil(r, harm)
		outcome += ": " + harm.Outcome
		if spell.ID == srd521.StarryWispSpell && !harm.Broken {
			outcome += "; it sheds Dim Light in a 10-foot radius until the end of your next turn"
		}
		if spell.ID == srd521.FireBoltSpell && !harm.Broken {
			ignited, err := ignite(ctx, tx, campaignID, request, encounter, []game.CohortTarget{t})
			if err != nil {
				return nil, err
			}
			if len(ignited) > 0 {
				outcome += "; it starts burning"
			} else {
				outcome += "; it does not start burning"
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
		return leapDice(attack), nil
	}
	// Hunter's Mark or Hex: a hit on the marked creature adds 1d6 Force or Necrotic damage.
	rider, _ := srd521.MarkRiderOn(sheet.Concentration, t.ID.String(), now)
	mark, err := srd521.RollHuntersMarkOn(sheet.Concentration, t.ID.String(), now, attack.Outcome, srd521.HuntersMarkDieOf(sheet), dice)
	if err == nil && mark == nil {
		mark, err = srd521.RollHexOn(sheet.Concentration, t.ID.String(), now, attack.Outcome, dice)
	}
	if err != nil {
		return nil, err
	}
	if mark != nil {
		parts = append(parts, srd521.DamagePart{Type: rider.DamageType, Amount: mark.Damage})
	}
	// Bestow Curse's necrotic curse adds 1d8 Necrotic to a hit on the cursed.
	curse, err := bestowCurseDamage(encounter, t.ID, attack.Outcome, dice)
	if err != nil {
		return nil, err
	}
	if curse != nil {
		parts = append(parts, srd521.DamagePart{Type: "necrotic", Amount: curse.Damage})
		outcome += fmt.Sprintf(" (Bestow Curse adds %d Necrotic: %s)", curse.Damage, joinFaces(curse.Dice))
	}
	// Conjure Minor Elementals adds its dice to a hit on a creature in the Emanation.
	if _, err := minorElementals(sheet, encounter, t.ID, now, attack, "", dice); err != nil {
		return nil, err
	}
	if spirits := attack.MinorElementals; spirits != nil {
		parts = append(parts, srd521.DamagePart{Type: spirits.DamageType, Amount: spirits.Damage})
		outcome += fmt.Sprintf(" (Conjure Minor Elementals adds %d %s: %s)", spirits.Damage, damageTypeLabel(spirits.DamageType), joinFaces(spirits.Dice))
		r.SourceIDs = append(r.SourceIDs, srd521.MinorElementalsSource)
	}
	// Knocking the creature out covers every part of this hit's damage.
	hitCtx, knockOut := ctx, (*knockOutStrike)(nil)
	if plan.KnockOut && !cantrip.Ranged {
		hitCtx, knockOut = withKnockOut(ctx, t.ID)
	}
	h, err := damageAreaTarget(hitCtx, tx, campaignID, t.ID, false, parts, "spell-"+request.ActionID.String(), encounter, dice)
	if err != nil {
		return nil, err
	}
	var spared *srd521.KnockOutReceipt
	if knockOut.landed() {
		if _, spared, err = applyKnockOut(ctx, tx, campaignID, request.ActionID, spellKnockOutTarget(plan, t, encounter), encounter, dice); err != nil {
			return nil, err
		}
		if actor != nil {
			encounter.SetHP(t.ID, 1)
		}
		r.SourceIDs = append(r.SourceIDs, spared.SourceIDs...)
	}
	if mark != nil {
		outcome += fmt.Sprintf(": takes %d damage (%d %s, and %d %s from %s: %s)", h.Taken, attack.Damage, cantrip.Type, mark.Damage, damageTypeLabel(rider.DamageType), rider.Label, joinFaces(mark.Dice)) + h.Note
	} else {
		outcome += fmt.Sprintf(": takes %d %s damage", h.Taken, cantrip.Type) + h.Note
	}
	if attack.PotentSpellcasting != 0 {
		outcome += fmt.Sprintf(" (Potent Spellcasting adds your Wisdom modifier, %+d, to the damage)", attack.PotentSpellcasting)
	}
	if attack.SpellModifier != 0 {
		outcome += fmt.Sprintf(" (your spellcasting modifier, %+d, is added to the damage)", attack.SpellModifier)
	}
	if attack.AgonizingBlast != 0 {
		outcome += fmt.Sprintf(" (Agonizing Blast adds your Charisma modifier, %+d, to the damage)", attack.AgonizingBlast)
	}
	if attack.SpellBonus != 0 {
		outcome += fmt.Sprintf(" (%+d is added to this damage roll)", attack.SpellBonus)
	}
	rides := spell.ID
	if srd521.IsAfterEffect(spell.ID) && !activeEncounter(encounter) {
		rides = ""
		if !h.Killed {
			after, err := leaves(ctx, tx, campaignID, pc, spell.ID, t, r, request.ActionID, 0, dice)
			if err != nil {
				return nil, err
			}
			outcome += "; " + after
		}
	}
	switch rides {
	case srd521.RayOfFrostSpell:
		encounter.Slow(t.ID, pc.ID, srd521.RayOfFrostSlowFeet)
		outcome += "; its Speed is reduced by 10 feet until the start of your next turn"
	case srd521.ShockingGraspSpell:
		encounter.DenyOpportunity(t.ID)
		outcome += "; it can't make Opportunity Attacks until the start of its next turn"
	case srd521.GuidingBoltSpell:
		outcome += guidingBoltRider(encounter, pc, t, request)
	case srd521.StarryWispSpell:
		outcome += starryWispRider(encounter, pc, t, request)
	case srd521.AcidArrowSpell:
		if delayed {
			outcome += fmt.Sprintf("; %dd4 more Acid damage waits for the end of its next turn", 2+r.SlotLevel-srd521.AcidArrowSlotLevel)
		} else {
			outcome += "; the arrow splashes it for half the initial damage only, and nothing follows"
		}
	case srd521.VampiricTouchSpell:
		heal, err := healCaster(ctx, tx, campaignID, pc, srd521.VampiricHeal(h.Taken), encounter, dice)
		if err != nil {
			return nil, err
		}
		if srd521.VampiricHeal(h.Taken) == 0 {
			heal.Outcome = "regains no Hit Points"
		}
		outcome += fmt.Sprintf("; %s %s", pc.Name, heal.Outcome)
	case srd521.ChillTouchSpell:
		encounter.BlockHealing(t.ID, pc.ID, true)
		outcome += "; " + srd521.ChillTouchBlocksHealing
	case srd521.ConjureFeySpell:
		if h.Killed {
			break
		}
		fear, err := feyFrightens(ctx, tx, campaignID, pc, t, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		outcome += fear
	case srd521.RayOfSicknessSpell:
		instance, _ := srd521.HeldInstance(spell.ID, "", request.ActionID.String(), "")
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
		if err != nil {
			return nil, err
		}
		if applied.Applied {
			encounter.AddTimed(combat.TimedCondition{HolderID: t.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: pc.ID, SkipApplied: true})
			outcome += "; it has the Poisoned condition until the end of your next turn"
		} else {
			outcome += "; it is immune to the Poisoned condition"
		}
	}
	if attack.Outcome != "miss" && h.Taken > 0 && spared == nil {
		outcome += offerGiantHit(encounter, pc.Stats, sheet, request.ActionID, t.ID, nil, attack.Outcome == "critical-hit", now)
	}
	push, err := repellingBlast(ctx, tx, campaignID, sheet, spell, t.ID, attack.Outcome, encounter)
	if err != nil {
		return nil, err
	}
	outcome += push
	if shove := srd521.StrikePush(spell.ID, r.SlotLevel); shove > 0 && attack.Outcome != "miss" && !h.Killed {
		outcome += "; it " + blownBack(encounter, t.ID, shove)
	}
	if hurl, restore := srd521.HurlEntry(request.Intent.EntryID); hurl && t.Kind == "creature" {
		i := slices.IndexFunc(plan.HurlTargets, func(m game.MartialTarget) bool { return m.ID == t.ID })
		if i < 0 {
			outcome += ". Hurl Through Hell needs a creature in an encounter."
		} else {
			hp := 1
			if h.Killed {
				hp = 0
			}
			// The hit's own receipt carries the sources to the cast's.
			hit := &srd521.AttackReceipt{Outcome: attack.Outcome}
			_, note, err := hurlThroughHell(ctx, tx, campaignID, request.ActionID, pc, sheet, &plan.HurlTargets[i], hit, encounter, restore, hp, dice)
			if err != nil {
				return nil, err
			}
			outcome += "." + note
			r.SourceIDs = append(r.SourceIDs, hit.SourceIDs...)
		}
	}
	if spared != nil {
		outcome = strings.TrimSuffix(outcome, ".") + ". " + strings.TrimSuffix(spared.Effect, ".")
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	return leapDice(attack), nil
}

// ignite sets each flammable, unworn and uncarried object burning, once, and
// returns those that started. Nothing burns underwater.
func ignite(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, request PreparedAction, encounter *combat.Encounter, objects []game.CohortTarget) ([]game.CohortTarget, error) {
	if submerged(encounter) {
		return nil, nil
	}
	var started []game.CohortTarget
	for _, o := range objects {
		if !o.Object.Ignites() || o.Burning {
			continue
		}
		known, open, _, err := game.RainIgnition(ctx, tx, campaignID, o)
		if err != nil {
			return nil, err
		}
		if !known {
			return nil, ErrActionRefresh
		}
		if open {
			continue
		} // Rain immediately extinguishes the exposed ordinary flame.
		tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+game.BurningKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND NOT properties ? '`+game.BurningKey+`'`, fmt.Sprintf(`{"cast_id":%q}`, request.ActionID), o.ID, campaignID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 1 {
			started = append(started, o)
		}
	}
	return started, nil
}

// confirmArea resolves an area spell whose creatures save: one damage roll for
// all of them, then each one's save.
func confirmArea(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, area srd521.AreaSpell, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc, potent int, dice srd521.Dice) error {
	spell, ruled := plan.Spell, plan.Area
	if ruled == nil {
		return ErrActionRefresh
	}
	if spell.ID == srd521.WonderGems {
		return gemStream(ctx, tx, campaignID, plan, encounter, request, r, dice)
	}
	// An area that waits hurts nobody and lights nothing as it appears, but a Flaming
	// Sphere lights what it touches.
	if area.Waits {
		area.Damage, area.Ignites = nil, spell.ID == srd521.FlamingSphereSpell
	}
	if spell.ID == srd521.SunburstSpell {
		if err := endSunburstDarkness(ctx, tx, campaignID, pc, plan, encounter, r); err != nil {
			return err
		}
	}
	var rolls []srd521.DamageRoll
	if len(area.Damage) > 0 {
		var err error
		slot := r.SlotLevel
		if plan.Choice == srd521.CohortRepeat || srd521.MovesArea(plan.Choice) {
			slot = plan.RepeatSlot
		}
		// Lightning called from a storm that is there already strikes harder.
		extra := 0
		if plan.Storm {
			extra = srd521.StormBonusDice
		}
		if rolls, err = srd521.RollAreaDamageWith(spell, plan.Level, slot, extra, dice); err != nil {
			return err
		}
		// Dragon's Breath deals the type its cast chose.
		if spell.ID == srd521.DragonsBreathSpell && len(rolls) == 1 && plan.BreathType != "" {
			rolls[0].Type = plan.BreathType
		}
		// Potent Spellcasting adds the Druid's Wisdom modifier once to the
		// first damage type of a Druid cantrip; a save that stops the damage
		// stops it too.
		if len(rolls) > 0 && potent != 0 {
			rolls[0].Total = max(0, rolls[0].Total+potent)
		}
		if err := empowerArea(plan, area, rolls, r, dice); err != nil {
			return err
		}
		if m := plan.Metamagic; m != nil {
			for i := range rolls {
				rolls[i].Type = srd521.TransmutedDamageType(m.Plan, rolls[i].Type)
			}
		}
		for _, roll := range rolls {
			r.Dice = append(r.Dice, roll.Dice...)
			r.Total += roll.Total
		}
	}
	castSaved := []uuid.UUID{}
	// bound are the creatures that failed a save against a Moonbeam or a Zone of Truth as
	// it reached them, and holding those that hold on to something fixed under Reverse
	// Gravity.
	var bound, holding []uuid.UUID
	// struck are the results of those that the thunder of a Storm of Vengeance deafens, and
	// whether each is a character.
	struck := map[int]bool{}
	strike := srd521.IsItemStrike(spell.ID)
	// enclosed are those that the sphere of a Bead of Force holds.
	var enclosed []game.WallOne
	if area.Ability != "" && (len(rolls) > 0 || strike && area.ConditionSeconds > 0) {
		for _, t := range ruled.Creatures {
			if other := otherKind(encounter, t, area.Kinds); other != "" {
				r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: other})
				continue
			}
			if kind := creatureKind(encounter, t); slices.Contains(area.Spares, kind) {
				r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("succeeds on the %s save automatically (%s): no effect", abilityLabel(area.Ability), titled(kind))})
				continue
			}
			saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, t.Cover, dc, encounter)
			if err != nil {
				return err
			}
			if strike {
				saver.notSpell()
			}
			// Circle of Death can catch its own caster.
			saver.Save.Deathly = saver.Save.Deathly || srd521.Necromancy(spell.ID)
			// Shatter: a Construct saves with Disadvantage.
			construct := area.ConstructDisadvantage && saver.Defense != nil && saver.Defense.Construct != nil && *saver.Defense.Construct
			// Heightened Spell: the named creature saves with Disadvantage.
			heightened := plan.Metamagic.Names("heightened-spell", t.ID)
			saver.Save.Disadvantage = saver.Save.Disadvantage || construct || heightened
			// Careful Spell or Sculpt Spells: a protected creature succeeds
			// without a roll and takes no damage on the success.
			protection := plan.Protection(t.ID)
			careful := protection != ""
			ok := careful
			if !careful {
				if ok, err = saver.Save.Resolve(dice); err != nil {
					return err
				}
			}
			var parts []srd521.DamagePart
			potentSave := ok && !careful && plan.EvokerPotentSave && r.SlotLevel == 0
			for _, roll := range rolls {
				amount := area.SaveDamage(roll.Total, ok)
				if potentSave {
					amount = roll.Total / 2
				}
				if amount > 0 && !careful {
					parts = append(parts, srd521.DamagePart{Type: roll.Type, Amount: amount})
				}
			}
			// A failed save may also leave later damage (scheduled before the
			// damage, which can end the encounter) and a lasting condition.
			var later string
			if !ok && area.Later != nil {
				if later, err = scheduleAreaLater(encounter, area, spell.ID, pc, t, request, r.SlotLevel); err != nil {
					return err
				}
			}
			source := "area-" + request.ActionID.String()
			h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, saver.Character, parts, source, encounter, dice)
			if err != nil {
				return err
			}
			if spell.ID == srd521.DragonsBreathSpell && plan.Choice == srd521.CohortRepeat && h.Taken > 0 {
				r.BreathDamageDealt = true
			}
			castSaved = append(castSaved, t.ID)
			outcome := saveWord(ok, area.Ability)
			if construct {
				outcome += " (a Construct, with Disadvantage)"
			}
			switch {
			case careful:
				outcome += " (" + protection + ")"
			case heightened:
				outcome += " (Heightened Spell, with Disadvantage)"
			}
			switch {
			case len(rolls) == 0 && ok:
				outcome += ": no effect"
			case len(rolls) == 0:
			case len(parts) == 0:
				outcome += ": no damage"
			default:
				outcome += fmt.Sprintf(": takes %s damage", damageList(parts))
			}
			outcome += h.Note
			if potentSave {
				outcome += potentCantripNote
				if !slices.Contains(r.SourceIDs, srd521.EvokerPotentAttackSource) {
					r.SourceIDs = append(r.SourceIDs, srd521.EvokerPotentAttackSource)
				}
			}
			outcome += later
			if !ok && area.Later != nil && later == "" && !h.Killed {
				note, err := laterAtOnce(ctx, tx, campaignID, t.ID, saver.Character, area.Later, h, source, encounter, dice)
				if err != nil {
					return err
				}
				outcome += note
			}
			if !ok && area.Effect == srd521.EffectWeird && !h.Killed {
				outcome += applyWeird(ctx, tx, campaignID, pc, t, encounter, request, dc, dice)
			}
			if !ok && area.Lasting && !h.Killed {
				note, err := restrain(ctx, tx, campaignID, pc, spell.ID, t, encounter, r, dc, dice)
				if err != nil {
					return err
				}
				outcome += "; " + note
			}
			if !ok && area.PushFeet > 0 && !h.Killed {
				outcome += "; it " + blownBack(encounter, t.ID, area.PushFeet)
			}
			if !ok && area.Topples && !h.Killed {
				outcome += falls(encounter, t.ID)
			}
			if !ok && area.UntilStart {
				note, err := applyUntilStart(ctx, tx, campaignID, pc, area, spell.ID, t, encounter, request, dice)
				if err != nil {
					return err
				}
				outcome += note
			}
			if !ok && spell.ID == srd521.ChokingDustID {
				note, err := chokes(ctx, tx, campaignID, pc, t, saver.Character, encounter, request, dc, dice)
				if err != nil {
					return err
				}
				outcome += note
			} else if !ok && area.ConditionSeconds > 0 && !h.Killed {
				note, err := applyLastingAreaCondition(ctx, tx, campaignID, pc, area, spell.ID, t, encounter, request, r, dc, dice)
				if err != nil {
					return err
				}
				outcome += note
			}
			if spell.ID == srd521.BeadOfForceID && !h.Killed {
				if ok {
					outcome += "; it is pushed out of the area"
				} else {
					outcome += "; a sphere of force holds it for 1 minute"
					enclosed = append(enclosed, game.WallOne{ID: t.ID, Name: t.Name, Character: saver.Character, Caster: t.ID == pc.ID})
				}
			}
			if !ok && spell.ID == srd521.MoonbeamSpell && !h.Killed {
				was, err := trueForm(ctx, tx, campaignID, t.ID, encounter)
				if err != nil {
					return err
				}
				if was {
					outcome += srd521.MoonbeamTrueForm
				}
				bound = append(bound, t.ID)
			}
			entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome, HPBefore: h.HPBefore, HPAfter: h.HPAfter}
			if spell.ID == srd521.ConeOfColdSpell && h.Killed {
				if err := freeze(ctx, tx, campaignID, t.ID, saver.Character, request); err != nil {
					return err
				}
				entry.Outcome += "; it becomes a frozen statue until it thaws"
			}
			if !ok && !h.Killed && spell.ID == srd521.StormOfVengeanceSpell {
				struck[len(r.Results)] = saver.Character
			}
			r.Results = append(r.Results, entry)
		}
	}
	if len(enclosed) > 0 {
		if err := encloseInForce(ctx, tx, campaignID, pc, enclosed, request.ActionID, r, dc); err != nil {
			return err
		}
	}
	// A caster in its own area can lose its Concentration to the damage.
	broke := false
	if r.After != nil && slices.ContainsFunc(ruled.Creatures, func(t game.CohortTarget) bool { return t.ID == pc.ID }) {
		lasts, err := concentrates(ctx, tx, campaignID, pc.ID, r.After.ID)
		if err != nil {
			return err
		}
		if !lasts {
			broke, r.After = r.After.Spell == spell.ID, nil
			// Nothing holds whom the area caught before that.
			if broke && area.Lasting && activeEncounter(encounter) {
				encounter.EndSource(area.Source)
			}
		}
	}
	for i := range r.Results {
		character, deaf := struck[i]
		if !deaf || broke {
			continue
		}
		id, err := uuid.Parse(r.Results[i].TargetID)
		if err != nil || r.After == nil {
			return ErrActionRefresh
		}
		note, err := deafens(ctx, tx, campaignID, id, character, r.After, encounter, dice)
		if err != nil {
			return err
		}
		r.Results[i].Outcome += note
	}
	if area.Condition != "" && area.ConditionSeconds == 0 && !area.Lasting && !area.UntilStart {
		if err := applyAreaCondition(ctx, tx, campaignID, pc, area, spell.ID, ruled, encounter, request, r, dc, dice); err != nil {
			return err
		}
	}
	switch area.Effect {
	case srd521.EffectVanish:
		return confirmVanish(ctx, tx, campaignID, pc, ruled, encounter, request, r, dice)
	case srd521.EffectExposed:
		if err := applyFaerieFire(ctx, tx, campaignID, pc, area, ruled, encounter, request, r, dc, dice); err != nil {
			return err
		}
	case srd521.EffectHypnotic:
		if err := applyHypnoticPattern(ctx, tx, campaignID, pc, area, ruled, encounter, request, r, dc, dice); err != nil {
			return err
		}
	case srd521.EffectConfusion:
		if err := applyConfusion(ctx, tx, campaignID, pc, area, ruled, encounter, request, r, dc, dice); err != nil {
			return err
		}
	case srd521.EffectGrease:
		if err := applyGrease(ctx, tx, campaignID, pc, plan.Item, area, ruled, encounter, r, dc, dice); err != nil {
			return err
		}
	case srd521.EffectTruth:
		var err error
		if bound, err = applyTruth(ctx, tx, campaignID, pc, area, ruled, encounter, r, dc, dice); err != nil {
			return err
		}
	case srd521.EffectReverse:
		var err error
		if holding, err = applyReverse(ctx, tx, campaignID, pc, area, ruled, encounter, r, dc, dice); err != nil {
			return err
		}
		if err := game.SaveGravityHolds(ctx, tx, campaignID, pc.ID, request.ActionID.String(), holding); err != nil {
			return err
		}
	case srd521.EffectQuake:
		lasts, err := applyQuake(ctx, tx, campaignID, pc, ruled, encounter, request, r, dc, dice)
		if err != nil {
			return err
		}
		if !lasts {
			// Nothing stays of a spell whose Concentration broke as it began.
			r.After = nil
			return nil
		}
	case srd521.EffectGust:
		if err := applyGust(ctx, tx, campaignID, pc, plan, area, ruled, encounter, r, dc, dice); err != nil {
			return err
		}
	case srd521.EffectFear:
		if err := applyFear(ctx, tx, campaignID, pc, area, ruled, encounter, request, r, dc, plan.Item != nil && plan.Item.Casting.Beasts, dice); err != nil {
			return err
		}
	}
	if area.Ignites {
		started, err := ignite(ctx, tx, campaignID, request, encounter, ruled.Objects)
		if err != nil {
			return err
		}
		for _, o := range started {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: "starts burning"})
		}
	}
	if srd521.MovesArea(plan.Choice) {
		if len(bound) > 0 && activeEncounter(encounter) && encounter.Zone != nil && encounter.Zone.Spell == spell.ID {
			encounter.Zone.Bound = append(encounter.Zone.Bound, bound...)
		}
		return nil
	}
	if area.Objects && len(rolls) > 0 {
		// Nonmagical objects that are neither worn nor carried take the damage in
		// full, with no save. An object's ruling must state that it is not magical.
		for _, o := range ruled.Objects {
			outcome := "is unaffected: it is worn or carried, or magical"
			silenced := false
			if spell.ID == srd521.ShatterSpell {
				var err error
				if silenced, err = game.InSilence(ctx, tx, campaignID, o.ID); err != nil {
					return err
				}
			}
			if silenced {
				outcome = "takes no Thunder damage: it is entirely inside a Silence"
			} else if !*o.Object.Attended && !*o.Object.Magical {
				var parts []srd521.DamagePart
				for _, roll := range rolls {
					parts = append(parts, srd521.DamagePart{Type: roll.Type, Amount: roll.Total})
				}
				harm, err := damageObject(ctx, tx, campaignID, o, parts, encounter, r.TimeAfter)
				if err != nil {
					return err
				}
				citeOil(r, harm)
				outcome = harm.Outcome
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: outcome})
		}
	}
	if area.PushFeet > 0 {
		for _, o := range ruled.Objects {
			if !*o.Object.Attended {
				r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: fmt.Sprintf("is pushed %d feet away from you: it is unsecured and entirely inside the Cube", area.PushFeet)})
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Thunderwave", Outcome: fmt.Sprintf("a thunderous boom is heard within %d feet of you", srd521.ThunderwaveBoomFeet)})
	}
	if broke {
		// Nothing stays of a spell whose Concentration broke as it struck.
		r.Results = append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: "ends at once: you lose your Concentration"})
		return nil
	}
	if spell.ID == srd521.SunbeamSpell {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Sunbeam", Outcome: fmt.Sprintf("a line of sunlight 5 feet wide and 60 feet long streaks from you, and until the spell ends you shed sunlight: Bright Light %d feet and Dim Light %d feet beyond", srd521.SunbeamLightFeet, srd521.SunbeamLightFeet)})
	}
	switch spell.ID {
	case srd521.EntangleSpell:
		if err := confirmEntangle(ctx, tx, campaignID, pc, ruled, encounter, request, r, dc, dice); err != nil {
			return err
		}
	case srd521.AlarmSpell:
		alert := "a handbell sounds for 10 seconds within 60 feet of the area"
		if srd521.AlarmMode(plan.Choice) == srd521.AlarmMental {
			alert = "a mental ping reaches you, and wakes you, while you are within 1 mile of the area"
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Alarm", Outcome: fmt.Sprintf("guards the ruled area, no larger than a 20-foot Cube (%d feet), for 8 hours; whenever a creature touches or enters it, %s. Designated not to set it off: %s", *ruled.Ruling.Size, alert, ruled.Names())})
	case srd521.SpikeGrowthSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Spike Growth", Outcome: fmt.Sprintf("the ruled %d-foot-radius Sphere of ground becomes Difficult Terrain for up to 10 minutes, camouflaged to look natural; ruled in it: %s", *ruled.Ruling.Size, ruled.Names())})
	case srd521.SilenceSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Silence", Outcome: fmt.Sprintf("no sound is created within or passes through the ruled %d-foot-radius Sphere for up to 10 minutes: everything entirely inside has Immunity to Thunder damage, creatures there are Deafened, and no spell with a Verbal component can be cast there; ruled entirely inside: %s", *ruled.Ruling.Size, ruled.Names())})
	case srd521.DarknessSpell:
		outcome := fmt.Sprintf("magical Darkness fills the ruled %d-foot-radius Sphere for up to 10 minutes: Darkvision can't see through it and nonmagical light can't illuminate it; ruled in it: %s", *ruled.Ruling.Size, ruled.Names())
		dispelled, err := darknessDispels(ctx, tx, campaignID, pc, ruled)
		if err != nil {
			return err
		}
		if dispelled != "" {
			outcome += "; " + dispelled
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Darkness", Outcome: outcome})
		if plan.Daylight != nil {
			// Sunlight's Darkness rule: the casting is spent and nothing stays.
			if r.After == nil {
				return ErrActionRefresh
			}
			if err := removeOwnDarkness(ctx, tx, campaignID, pc.ID, r.After.ID, ""); err != nil {
				return err
			}
			r.After = nil
			if encounter != nil && encounter.Zone != nil && encounter.Zone.Spell == srd521.DarknessSpell {
				endZone(encounter)
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Darkness", Outcome: "your Daylight dispels it at once"})
		}
	case srd521.FogCloudSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Fog Cloud", Outcome: fmt.Sprintf("a Heavily Obscured %d-foot-radius Sphere of fog fills the ruled area for up to 1 hour or until a strong wind disperses it; ruled in it: %s", *ruled.Ruling.Size, ruled.Names())})
	case srd521.StinkingCloudSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Stinking Cloud", Outcome: fmt.Sprintf("a Heavily Obscured %d-foot-radius Sphere of gas fills the ruled area for up to 1 minute or until a strong wind disperses it; a creature that starts its turn inside saves or is Poisoned until the end of that turn and can't take an action or a Bonus Action; ruled in it: %s", *ruled.Ruling.Size, ruled.Names())})
	case srd521.WebSpell:
		webs := "a 20-foot Cube of webs, Difficult Terrain and Lightly Obscured, fills"
		if slices.Contains(r.SourceIDs, srd521.EquipmentIdentityForSlug(srd521.CloakOfArachnidaID)) {
			webs = "two 20-foot Cubes of webs, Difficult Terrain and Lightly Obscured, fill"
		}
		outcome := webs + " the ruled area for up to 1 hour; a creature that enters first on a turn or starts its turn there saves or is Restrained"
		switch ruled.Ruling.Anchor {
		case srd521.WebSurface:
			outcome += fmt.Sprintf("; the webs are layered over a flat surface and are %d feet deep", srd521.WebSurfaceDepthFeet)
		case srd521.WebUnanchored:
			outcome += "; the webs are not anchored, so they collapse and the spell ends at the start of your next turn"
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Web", Outcome: outcome + "; ruled in it: " + ruled.Names()})
	case srd521.SleetStormSpell:
		doused, err := douse(ctx, tx, campaignID, ruled)
		if err != nil {
			return err
		}
		outcome := "Heavily Obscured, Difficult Terrain sleet fills the ruled Cylinder; a creature that enters first on a turn or starts its turn there saves or falls Prone and loses Concentration"
		if doused > 0 {
			outcome += fmt.Sprintf("; %d exposed flames are doused", doused)
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Sleet Storm", Outcome: outcome})
	case srd521.WindWallSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Wind Wall", Outcome: fmt.Sprintf("a wall of strong wind rises from the ground along the ruled continuous path, %d feet long, 15 feet high and 1 foot thick, for up to 1 minute; its damage was rolled once, as it appeared; ruled in it: %s", *ruled.Ruling.Size, ruled.Names())})
	case srd521.InsectPlagueSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Insect Plague", Outcome: "locusts fill the ruled Sphere, Lightly Obscured and Difficult Terrain, for up to 10 minutes"})
	case srd521.MoonbeamSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Moonbeam", Outcome: "a silvery beam of pale light fills the ruled 5-foot-radius Cylinder with Dim Light, Lightly Obscured, for up to 1 minute; a creature that enters first on a turn or ends its turn there saves again once per turn"})
	case srd521.BlackTentaclesSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Black Tentacles", Outcome: fmt.Sprintf("squirming tentacles fill the ruled %d-foot square, Difficult Terrain, for up to 1 minute; a creature that enters or ends its turn there saves once per turn; ruled in it: %s", *ruled.Ruling.Size, ruled.Names())})
	case srd521.CallLightningSpell, srd521.CloudkillSpell, srd521.IncendiaryCloudSpell, srd521.WallOfFireSpell, srd521.BladeBarrierSpell, srd521.WallOfThornsSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: listAreaOutcome(encounter, plan)})
	case srd521.FlamingSphereSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: sphereOutcome(plan)})
	case srd521.StormOfVengeanceSpell, srd521.TsunamiSpell:
		if spell.ID == srd521.TsunamiSpell && ruled.Ruling.Storm == nil {
			return ErrActionRefresh
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: stormOutcome(ruled, spell.ID)})
	case srd521.ConjureAnimalsSpell, srd521.ConjureElementalSpell, srd521.DelayedBlastSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: waitingOutcome(plan, r.SlotLevel)})
	case srd521.FreezingSphereSpell:
		if ruled.Ruling.Water {
			ice, err := globe{cast: request.ActionID.String(), caster: pc.ID, dc: dc, swimming: ruled.Ruling.Swimming}.freezes(ctx, tx, campaignID, encounter, dice)
			if err != nil {
				return err
			}
			r.Results = append(r.Results, ice...)
		}
	case srd521.IceStormSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Ice Storm", Outcome: "the hailstones make the ruled Cylinder Difficult Terrain until the end of your next turn"})
	}
	if !activeEncounter(encounter) {
		if spell.ID == srd521.IceStormSpell {
			return hails(ctx, tx, campaignID, pc, request.ActionID, r)
		}
		return nil
	}
	members := ruledMembers(encounter, spell.ID, ruled.Ruling)
	switch {
	case srd521.ZoneSpell(spell.ID) && spell.Concentration == 0:
		// No Concentration owns this zone: it holds for its own span.
		span := srd521.GreaseSeconds
		if spell.ID == srd521.ZoneOfTruthSpell {
			span = srd521.ZoneOfTruthSeconds
		} else if r.Metamagic.ExtendsSpell(srd521.GreaseSpell) {
			span = srd521.ExtendedOwnedSpellDuration(srd521.GreaseSpell)
		} else if plan.Item != nil && plan.Item.Casting.Seconds > 0 {
			span = plan.Item.Casting.Seconds
		}
		rounds := span / 6
		zone := &combat.SpellZone{CastID: request.ActionID.String(), Spell: spell.ID, CasterID: pc.ID, Slot: r.SlotLevel, ItemDC: plan.Item.LaterDC(), Members: members, Saved: map[string]string{}, Round: encounter.Round, Turn: encounter.Turn, DC: dc, EndsRound: encounter.Round + rounds, EndsTurn: encounter.Turn, Bound: bound}
		// The appearance save counts as these creatures' save for the turn.
		for _, id := range members {
			zone.Saved[id.String()] = turnKey(encounter)
		}
		encounter.AddGround(zone)
	case srd521.ZoneSpell(spell.ID):
		zone := &combat.SpellZone{CastID: request.ActionID.String(), Spell: spell.ID, CasterID: pc.ID, Slot: r.SlotLevel, ItemDC: plan.Item.LaterDC(), Members: members, Bound: bound, Near: ruledNear(encounter, ruled.Ruling), Saved: map[string]string{}, Anchor: ruled.Ruling.Anchor, Round: encounter.Round, Turn: encounter.Turn, DC: dc}
		if rule := zone.Rule(); (rule.Damage && !rule.Sure) || spell.ID == srd521.BlackTentaclesSpell {
			// The appearance save counts as these creatures' save for the turn.
			for _, id := range castSaved {
				zone.Saved[id.String()] = turnKey(encounter)
			}
		}
		if spell.ID == srd521.ReverseGravitySpell {
			zone.Top, zone.Spared = *ruled.Ruling.Top, holding
		}
		if srd521.HasTurns(spell.ID) {
			zone.Stage = 1
		}
		encounter.Zone = zone
	case spell.ID == srd521.IceStormSpell:
		encounter.Hail = &combat.SpellHail{CasterID: pc.ID, Members: members, Round: encounter.Round, Turn: encounter.Turn, Extra: encounter.Extra}
	}
	return nil
}

// ruledMembers are the ruled creatures that are actors of the encounter and that the spell
// can affect.
func ruledMembers(encounter *combat.Encounter, spell string, ruling game.AreaRuling) []uuid.UUID {
	members := []uuid.UUID{}
	for _, a := range encounter.Actors {
		if slices.Contains(ruling.Creatures, a.ID) && !a.Wards.Shuts(spell) {
			members = append(members, a.ID)
		}
	}
	return members
}

// ruledNear are the actors of the encounter ruled near a Wall of Fire's hot side.
func ruledNear(encounter *combat.Encounter, ruling game.AreaRuling) []uuid.UUID {
	var near []uuid.UUID
	for _, a := range encounter.Actors {
		if slices.Contains(ruling.Near, a.ID) {
			near = append(near, a.ID)
		}
	}
	return near
}

func turnKey(e *combat.Encounter) string { return e.TurnKey() }

// freeze marks the remains of a creature Cone of Cold killed as a frozen
// statue. A character that is only at 0 Hit Points is not one.
func freeze(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, character bool, request PreparedAction) error {
	marker := fmt.Sprintf(`{"cast_id":%q}`, request.ActionID)
	if character {
		_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+game.StatueKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, marker, id, campaignID)
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+game.StatueKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND NOT alive`, marker, id, campaignID)
	return err
}

// douse puts out the burning objects Sleet Storm's ruling names.
func douse(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, ruled *game.CohortArea) (int, error) {
	count := 0
	for _, o := range ruled.Objects {
		tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties-'`+game.BurningKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties ? '`+game.BurningKey+`'`, o.ID, campaignID)
		if err != nil {
			return 0, err
		}
		count += int(tag.RowsAffected())
	}
	return count, nil
}

// endZone ends the caster's live zone. A Web's or Entangle's Restrained
// instances go with it: the webs and plants are gone, so nobody is held by them.
func endZone(e *combat.Encounter) {
	if e.Zone != nil && e.Zone.Spell == srd521.WebSpell {
		e.EndSource(srd521.WebSource)
	}
	// Entangle's plants disappear when the spell ends.
	if e.Zone != nil && e.Zone.Spell == srd521.EntangleSpell {
		e.EndSource(srd521.EntangleSource)
	}
	// A creature is Deafened only while the Silence lasts.
	if e.Zone != nil && e.Zone.Spell == srd521.SilenceSpell {
		e.EndSource(srd521.SilenceSource)
	}
	// So do Black Tentacles' tentacles.
	if e.Zone != nil && e.Zone.Spell == srd521.BlackTentaclesSpell {
		e.EndSource(srd521.BlackTentaclesSource)
	}
	// Whoever a Storm of Vengeance deafened hears again.
	if e.Zone != nil && e.Zone.Spell == srd521.StormOfVengeanceSpell {
		e.EndSource(srd521.StormSource)
	}
	// Whoever the conjured spirit holds is free when it vanishes, and the bead
	// explodes when its spell ends (explodeBead).
	if e.Zone != nil && e.Zone.Spell == srd521.ConjureElementalSpell {
		e.EndSource(srd521.ElementalSource)
	}
	if e.Zone != nil && e.Zone.Spell == srd521.DelayedBlastSpell {
		e.Bead = e.Zone
	}
	e.Zone = nil
}

// endConcentrationEffects ends the effects the caster's Concentration owns.
func endConcentrationEffects(e *combat.Encounter) {
	e.EndConcentrationAfflictions("")
	endZone(e)
	e.EndConcentrationEffects("")
}

// confirmEntangle makes each creature in the area when the spell is cast, other
// than the caster, save (Strength). A failure is Restrained through the shared
// condition adapter, unless it is immune; the restraint lasts until the spell
// ends or the creature frees itself. The ground is Difficult Terrain through the
// zone the cast starts.
func confirmEntangle(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, ruled *game.CohortArea, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	r.Results = append(r.Results, srd521.CohortResult{Target: "Entangle", Outcome: fmt.Sprintf("grasping plants turn the ruled 20-foot square into Difficult Terrain for up to 1 minute; a creature in it, other than you, saves or is Restrained; ruled in it: %s", ruled.Names())})
	for _, t := range ruled.Creatures {
		if t.ID == pc.ID {
			continue
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "strength", "none", dc, encounter)
		if err != nil {
			return err
		}
		ok, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		if ok {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(true, "strength") + ": it is not restrained"})
			continue
		}
		note, err := restrain(ctx, tx, campaignID, pc, srd521.EntangleSpell, t, encounter, r, dc, dice)
		if err != nil {
			return err
		}
		outcome := saveWord(false, "strength") + ": " + note
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// confirmAnimalFriendship rolls each chosen Beast's Wisdom save. A creature that
// fails is Charmed by the caster through the shared condition adapter, unless it
// is immune; the Charmed instance ends when the creature takes damage.
func confirmAnimalFriendship(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	for _, t := range targets {
		if t.Kind != "creature" || encounterActor(encounter, t.ID) == nil || t.Defense == nil {
			return ErrActionRefresh
		}
		switch srd521.StatedValidity(t.Defense.Beast) {
		case srd521.TargetUnverified:
			return ErrActionRefresh
		case srd521.TargetInvalid:
			// The slot stays spent. The spell does nothing on a success, so the
			// creature appears to succeed; no save is rolled.
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: srd521.InvalidTargetOutcome(saveWord(true, "wisdom")+": it is not charmed", true)})
			continue
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", "none", dc, encounter)
		if err != nil || saver.Defense == nil {
			return cmpErr(err)
		}
		ok, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		if ok {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(true, "wisdom") + ": it is not charmed"})
			continue
		}
		instance := srd521.ConditionInstance{ID: "animal-friendship:" + request.ActionID.String() + ":" + t.ID.String(), Condition: srd521.ConditionCharmed, Source: srd521.AnimalFriendshipSource, Creator: pc.ID.String()}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
		if err != nil {
			return err
		}
		outcome := saveWord(false, "wisdom")
		if applied.Applied {
			outcome += ": it is Charmed by you; damage to it ends the spell on it"
		} else {
			outcome += ": it is immune to the Charmed condition"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// darknessDispels ends the light Darkness overlaps that a spell of level 2 or
// lower made: a Continual Flame on an object the caster carries, when the
// caster is ruled inside the area. (A cohort caster holds no Light cantrip.)
// It returns what ended, or "".
func darknessDispels(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, ruled *game.CohortArea) (string, error) {
	inside := slices.ContainsFunc(ruled.Creatures, func(t game.CohortTarget) bool { return t.ID == pc.ID })
	if !inside {
		return "", nil
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET properties=properties-'`+srd521.ContinualFlameKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND properties ? '`+srd521.ContinualFlameKey+`'`, campaignID, pc.ID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() > 0 {
		return "the Continual Flame you carry is dispelled", nil
	}
	return "", nil
}

func sumFaces(faces []int) int {
	total := 0
	for _, f := range faces {
		total += f
	}
	return total
}

// empowerArea rolls again, once for the cast, the lowest damage dice of an
// area spell under Empowered Spell: up to the Charisma modifier across its
// damage rolls, keeping the new rolls.
func empowerArea(plan *game.CohortPlan, area srd521.AreaSpell, rolls []srd521.DamageRoll, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	m := plan.Metamagic
	if !m.Has("empowered-spell") || m.Empowered {
		return nil
	}
	m.Empowered = true
	left := srd521.MetamagicCharismaLimit(m.Caster)
	note := ""
	for i := range rolls {
		indices := srd521.EmpowerIndices(m.Caster, rolls[i].Dice, area.Damage[i].Sides)
		if len(indices) > left {
			indices = indices[:left]
		}
		if len(indices) == 0 {
			continue
		}
		left -= len(indices)
		e, err := srd521.EmpowerRolls(m.Caster, m.Plan, rolls[i].Dice, area.Damage[i].Sides, indices, dice)
		if err != nil {
			return err
		}
		rolls[i].Total += e.Total - sumFaces(e.Before)
		rolls[i].Dice = e.After
		note += srd521.EmpowerNote(e)
	}
	if note == "" {
		note = " (Empowered Spell: no damage die was below its average)"
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Empowered Spell", Outcome: strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(note, " ("), ")"), "Empowered Spell ")})
	return nil
}
