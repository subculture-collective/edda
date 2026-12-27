package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// physicalSaveProfile names the only ruling that states the Strength and
// Dexterity saving throw modifiers of an NPC without a stat block, stored in
// npcs.properties.srd521_physical_saves.
const physicalSaveProfile = "physical-saves-v1"

// statBlock returns the target's pinned stat block, or nil for an ordinary
// fixture creature.
func (t MartialTarget) statBlock() (*srd521.Monster, error) {
	switch {
	case t.Bandit != nil:
		m, _, err := t.Bandit.Record()
		return &m, err
	case t.Beast != nil:
		m, err := t.Beast.Pinned()
		return &m, err
	case t.Foe != nil:
		m, err := t.Foe.Record()
		return &m, err
	}
	return nil, nil
}

// CreatureType is the target's creature type from its pinned stat block, such
// as "humanoid" or "beast", or "" when it is unknown.
func (t MartialTarget) CreatureType() string {
	block, err := t.statBlock()
	if err != nil || block == nil {
		return ""
	}
	return srd521.CreatureTypeOf(block.Type)
}

// PhysicalSaves is the target's trusted Strength and Dexterity saving throw
// modifiers: from its pinned stat block, or from an exact reserved ruling when
// it has none. It is server-only.
func (t MartialTarget) PhysicalSaves() (map[string]int, error) {
	unknown := fmt.Errorf("its Strength and Dexterity saving throw modifiers are unknown")
	block, err := t.statBlock()
	if err != nil {
		return nil, unknown
	}
	if block != nil {
		strength, str := block.Abilities["str"]
		dexterity, dex := block.Abilities["dex"]
		if !str || !dex {
			return nil, unknown
		}
		return map[string]int{"strength": strength.Save, "dexterity": dexterity.Save}, nil
	}
	var ruling struct {
		Profile   string `json:"profile"`
		Strength  *int   `json:"strength"`
		Dexterity *int   `json:"dexterity"`
	}
	valid := func(n *int) bool { return n != nil && *n >= -5 && *n <= 30 }
	if !exactFields(t.physicalRuling, "profile", "strength", "dexterity") || json.Unmarshal(t.physicalRuling, &ruling) != nil || ruling.Profile != physicalSaveProfile || !valid(ruling.Strength) || !valid(ruling.Dexterity) {
		return nil, unknown
	}
	return map[string]int{"strength": *ruling.Strength, "dexterity": *ruling.Dexterity}, nil
}

// Sizes returns the player's and the target's sizes for a Grapple or Shove.
// The player's comes from the target facts' "actor_size", a Beast profile's
// declared target size or the character's own record.
// The target's comes from its "size" fact, or a stat block with only one size.
// Missing or conflicting facts need a ruling.
func (t MartialTarget) Sizes() (actor, target string, err error) {
	clarify := fmt.Errorf("Clarify both creatures' sizes before a Grapple or Shove.")
	var facts struct {
		Size      string `json:"size"`
		ActorSize string `json:"actor_size"`
	}
	if len(t.targetFacts) > 0 && json.Unmarshal(t.targetFacts, &facts) != nil {
		return "", "", clarify
	}
	actor, target = facts.ActorSize, facts.Size
	if t.Beast != nil && t.Beast.TargetSize != "" {
		if actor != "" && actor != t.Beast.TargetSize {
			return "", "", clarify
		}
		actor = t.Beast.TargetSize
	}
	if actor == "" {
		actor = t.actorSize
	}
	block, err := t.statBlock()
	if err != nil {
		return "", "", clarify
	}
	if block != nil {
		switch {
		case target == "" && len(block.Sizes) == 1:
			target = block.Sizes[0]
		case !slices.Contains(block.Sizes, target):
			return "", "", clarify
		}
	}
	if _, err := srd521.UnarmedSizeAllows(actor, target); err != nil {
		return "", "", err
	}
	return actor, target, nil
}

// TargetSize is the target's size alone, as Push and Trip read it: its "size"
// fact, or its stat block's only size. Missing or conflicting facts need a
// ruling.
func (t MartialTarget) TargetSize() (string, error) {
	clarify := fmt.Errorf("Clarify the creature's size.")
	var facts struct {
		Size string `json:"size"`
	}
	if len(t.targetFacts) > 0 && json.Unmarshal(t.targetFacts, &facts) != nil {
		return "", clarify
	}
	size := facts.Size
	block, err := t.statBlock()
	if err != nil {
		return "", clarify
	}
	if block != nil {
		switch {
		case size == "" && len(block.Sizes) == 1:
			size = block.Sizes[0]
		case !slices.Contains(block.Sizes, size):
			return "", clarify
		}
	}
	if _, err := srd521.PushSizeAllows(size); err != nil {
		return "", clarify
	}
	return size, nil
}

// ConstitutionSave is the target's trusted Constitution saving throw modifier
// from its pinned stat block, which a Stunning Strike needs. It is server-only.
func (t MartialTarget) ConstitutionSave() (int, error) {
	block, err := t.statBlock()
	if err != nil || block == nil {
		return 0, fmt.Errorf("its Constitution saving throw modifier is unknown")
	}
	con, ok := block.Abilities["con"]
	if !ok {
		return 0, fmt.Errorf("its Constitution saving throw modifier is unknown")
	}
	return con.Save, nil
}

// CharismaSave is the target's trusted Charisma saving throw modifier from its
// pinned stat block, which Hurl Through Hell needs. It is server-only.
func (t MartialTarget) CharismaSave() (int, error) {
	block, err := t.statBlock()
	if err != nil || block == nil {
		return 0, fmt.Errorf("its Charisma saving throw modifier is unknown")
	}
	cha, ok := block.Abilities["cha"]
	if !ok {
		return 0, fmt.Errorf("its Charisma saving throw modifier is unknown")
	}
	return cha.Save, nil
}

// SaveModifier is the target's trusted saving throw modifier for ability, or why
// it is unknown. It is server-only.
func (t MartialTarget) SaveModifier(ability string) (int, error) {
	if ability == "strength" || ability == "dexterity" {
		saves, err := t.PhysicalSaves()
		return saves[ability], err
	}
	if block, err := t.statBlock(); err == nil && block != nil && len(ability) > 3 {
		if a, ok := block.Abilities[ability[:3]]; ok {
			return a.Save, nil
		}
	}
	return 0, fmt.Errorf("its %s saving throw modifier is unknown", srd521.AbilityLabel(ability))
}

// MagicResistant reports a target whose stat block has Magic Resistance.
func (t MartialTarget) MagicResistant() bool {
	block, err := t.statBlock()
	return err == nil && block != nil && srd521.MagicResistant(*block)
}

// ImmuneTo reports a target whose stat block has Immunity to a damage type.
func (t MartialTarget) ImmuneTo(damageType string) bool {
	block, err := t.statBlock()
	return err == nil && block != nil && slices.Contains(block.Immunities, damageType)
}

// ConditionImmunities are the target's stat block's.
func (t MartialTarget) ConditionImmunities() []string {
	if block, err := t.statBlock(); err == nil && block != nil {
		return block.ConditionImmunities
	}
	return nil
}

// FreeHand returns the hand a new grapple would occupy, or why none is free.
// Each equipped weapon and a Shield fill a hand, as does each grapple the
// character already holds. An equipped item that may be held or worn needs a
// ruling when it decides the answer.
func FreeHand(held HeldObjects, grappling []string) (string, error) {
	weapons, shield := 0, held.BuildShield
	for _, item := range held.Drop {
		if item.Shield {
			shield = true
		} else {
			weapons++
		}
	}
	occupied := weapons + len(grappling)
	if shield {
		occupied++
	}
	switch {
	case occupied >= 2:
		return "", fmt.Errorf("Both of your hands are occupied; a Grapple needs a free hand.")
	case occupied+len(held.Unclassified) >= 2:
		names := make([]string, len(held.Unclassified))
		for i, item := range held.Unclassified {
			names[i] = item.Name
		}
		return "", fmt.Errorf("Clarify whether %s is held: a Grapple needs a free hand.", joinNames(names))
	}
	if weapons == 0 && !slices.Contains(grappling, srd521.GrappleHandMain) {
		return srd521.GrappleHandMain, nil
	}
	if !slices.Contains(grappling, srd521.GrappleHandOff) {
		return srd521.GrappleHandOff, nil
	}
	return srd521.GrappleHandMain, nil
}

// GrapplingHands lists the hands the player's current grapples occupy.
func GrapplingHands(encounter *combat.Encounter, player uuid.UUID) []string {
	hands := []string{}
	for _, actor := range encounter.Actors {
		for _, i := range actor.Instances {
			if i.Condition == srd521.ConditionGrappled && i.Creator == player.String() {
				hands = append(hands, i.Hand)
			}
		}
	}
	return hands
}

// GrapplerSize is the player's size for a Grapple or Shove: Large in Large
// Form, or its declared size.
func GrapplerSize(encounter *combat.Encounter, player uuid.UUID, declared string) string {
	if slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == player && a.LargeForm }) {
		return "large"
	}
	return declared
}

// unarmedTargetReason says why the choice can't be made against target.
func unarmedTargetReason(encounter *combat.Encounter, player uuid.UUID, target MartialTarget, option string) string {
	if srd521.UnarmedAttackRoll(option) {
		return ""
	}
	actorSize, targetSize, err := target.Sizes()
	if err != nil {
		return err.Error()
	}
	actorSize, targetSize = encounter.SizeNow(player, GrapplerSize(encounter, player, actorSize)), encounter.SizeNow(target.ID, targetSize)
	if ok, err := srd521.UnarmedSizeAllows(actorSize, targetSize); err != nil {
		return err.Error()
	} else if !ok {
		return "This creature is more than one size larger than you."
	}
	if _, err := target.PhysicalSaves(); err != nil {
		return "Clarify this creature's saving throws: " + err.Error() + "."
	}
	condition := map[string]string{srd521.UnarmedGrapple: srd521.ConditionGrappled, srd521.UnarmedShoveProne: "prone"}[option]
	if condition != "" && slices.ContainsFunc(target.ConditionImmunities(), func(name string) bool { return strings.EqualFold(name, condition) }) {
		return "This creature is immune to that condition."
	}
	var foe combat.EncounterActor
	for _, actor := range encounter.Actors {
		if actor.ID == target.ID {
			foe = actor
		}
	}
	switch {
	case option == srd521.UnarmedGrapple && foe.HasFrom(srd521.ConditionGrappled, player.String()):
		return "You already grapple this creature."
	case option == srd521.UnarmedShoveProne && foe.Prone:
		return "This creature is already Prone."
	case option == srd521.UnarmedShovePush:
		space := target.Space
		if space.Move(combat.EncounterRetreat) != nil {
			return "Clarify an unobstructed path before pushing."
		}
	}
	return ""
}

// applyUnarmed previews one Unarmed Strike on the player's encounter turn. It
// marks the targets the choice can't affect and rolls nothing.
func applyUnarmed(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent, lock bool) error {
	p := result.Preview
	refuse := func(reason string) error {
		p.Available, p.Reason = false, reason
		return nil
	}
	choice, ok := srd521.ParseUnarmedEntry(intent.EntryID)
	martialArts, force, damage := choice.MartialArts, choice.Force, choice.Option == srd521.UnarmedDamage
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !ok {
		return refuse("Choose Unarmed Strike damage, Grapple or Shove.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	// Dexterity and the Bonus Action strike are Martial Arts benefits too.
	posture := martialArts || choice.Dexterity || choice.Bonus
	if posture && !srd521.HasFeature(sheet, srd521.FeatureMartialArts) {
		return refuse("Martial Arts needs a Monk with no armor and no Shield.")
	}
	if (choice.Bonus || choice.Flurry) && !encounter.Budget.BonusAction {
		return refuse("You have already taken your Bonus Action this turn.")
	}
	// A Flurry of Blows needs its Focus Point and, if the same choice adds a
	// Stunning Strike, a second one: whether a strike hits is not known yet.
	extra := 0
	if choice.Stun {
		extra = srd521.StunFocus
	}
	if choice.Flurry {
		if reason := srd521.FlurryReason(sheet, extra); reason != "" {
			return refuse(reason)
		}
	}
	if choice.Stun {
		if reason := srd521.StunReason(sheet, map[bool]int{true: srd521.FlurryFocus}[choice.Flurry]); reason != "" {
			return refuse(reason)
		}
		if encounter.Budget.StunUsed {
			return refuse("You have already used Stunning Strike this turn.")
		}
	}
	if choice.Palm {
		if reason := srd521.PalmReason(sheet, result.Clock); reason != "" {
			return refuse(reason)
		}
	}
	if choice.Hurl {
		if reason := srd521.HurlChoiceReason(sheet, choice.HurlSlot, 0); reason != "" {
			return refuse(reason)
		}
	}
	if choice.Grab && !srd521.HasFeat(sheet, srd521.FeatGrappler) {
		return refuse("Punch and Grab needs the Grappler feat.")
	}
	if choice.Grab && encounter.Budget.PunchAndGrab {
		return refuse("You have already used Punch and Grab this turn.")
	}
	if force && !srd521.HasFeature(sheet, srd521.FeatureEmpoweredStrikes) {
		return refuse("Empowered Strikes needs Monk level 6.")
	}
	if posture {
		// Martial Arts works with an unarmed strike or only Monk weapons. No
		// equipped weapon's Monk eligibility is recorded, so any one blocks it.
		held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(held.Drop, func(item HeldItem) bool { return !item.Shield }) {
			return refuse("Martial Arts needs an unarmed strike or only Monk weapons; clarify the equipped weapon.")
		}
	}
	// Every option is an attack, so a charmer can't be targeted by any.
	if _, _, err := encounter.PlayerAttack(); err != nil {
		return refuse(err.Error())
	}
	ability := choice.Ability()
	abilityName := map[string]string{"strength": "Strength", "dexterity": "Dexterity"}[ability]
	dc := srd521.UnarmedDC(sheet, ability)
	p.Modifier = nil
	p.SourceIDs = []string{srd521.UnarmedSource}
	if posture && !martialArts {
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/martial-arts")
	}
	switch {
	case damage:
		modifier := srd521.UnarmedModifier(sheet, ability)
		if active := ActiveAlterSelf(pc.Stats, pc.ID, result.Clock); active != nil && srd521.AlterSelfDamageType(active.Choice) != "" && sheet.Spellcasting != nil {
			alterSelf, castID := active.Choice, active.ID
			modifier = srd521.Value{Value: sheet.Spellcasting.Modifier.Value + sheet.Proficiency.Value}
			kind := strings.ToUpper(srd521.AlterSelfDamageType(alterSelf)[:1]) + srd521.AlterSelfDamageType(alterSelf)[1:]
			p.Modifier = &modifier
			p.Options = []string{fmt.Sprintf("Alter Self %s: an attack roll; a hit deals 1d6 %+d (%s) %s damage, and a Critical Hit rolls the die twice.", alterSelf, sheet.Spellcasting.Modifier.Value, sheet.Spellcasting.Ability, kind)}
			p.SourceIDs = append(p.SourceIDs, srd521.SourceID(srd521.AlterSelfSpell), castID)
			break
		}
		p.Modifier = &modifier
		kind := "Bludgeoning"
		if force {
			kind = "Force"
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/empowered-strikes")
		}
		if martialArts {
			p.Options = []string{fmt.Sprintf("Unarmed Strike, Martial Arts: an attack roll; a hit deals 1d%d %+d (%s) %s damage, and a Critical Hit rolls the die twice.", srd521.MartialArtsDie(sheet.MonkLevel), sheet.Abilities[ability].Modifier.Value, abilityName, kind)}
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/martial-arts")
		} else {
			p.Options = []string{fmt.Sprintf("Unarmed Strike, damage: an attack roll; a hit deals %d %s damage (1 + %s).", srd521.UnarmedDamageAmount(sheet, ability), kind, abilityName)}
		}
		raging := encounter.RageOf(pc.ID) != nil
		if bonus := srd521.RageDamage(sheet); bonus > 0 && raging {
			p.Options[0] += fmt.Sprintf(" Rage Damage adds %d.", bonus)
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/rage")
		}
		attacker := encounter
		if choice.Reckless {
			if reason := srd521.RecklessReason(sheet, encounter.Budget.AttackRolled); reason != "" {
				return refuse(reason)
			}
			// The preview rolls what the declared Reckless Attack gives.
			attacker = encounter.WithReckless()
			p.Options = append(p.Options, "Reckless Attack: until your next turn starts, your attack rolls using Strength have Advantage, and attack rolls against you have Advantage.")
			p.SourceIDs = append(p.SourceIDs, srd521.RecklessSource)
		}
		if choice.Brutal != "" {
			facts, _, err := attacker.PlayerAttack()
			if err != nil {
				return refuse(err.Error())
			}
			sheet.HinderAttack(&facts, ability)
			if reason := srd521.BrutalStrikeReason(sheet, choice.Brutal, attacker.PlayerReckless(), facts.Disadvantage); reason != "" {
				return refuse(reason)
			}
			if choice.Brutal2 != "" {
				if reason := srd521.BrutalSecondReason(sheet, choice.Brutal, choice.Brutal2); reason != "" {
					return refuse(reason)
				}
			}
			note, err := brutalEffectNote(encounter, choice)
			if err != nil {
				return refuse(err.Error())
			}
			dice := srd521.BrutalStrikeDice(sheet)
			text := fmt.Sprintf("Brutal Strike: you forgo Advantage, so this attack roll uses one d20. A hit deals an extra %dd10 damage of the same type (%dd10 on a Critical Hit) and applies %s: %s", dice, 2*dice, srd521.BrutalEffectNames[choice.Brutal], note)
			if choice.Brutal2 != "" {
				second := choice
				second.Brutal = choice.Brutal2
				secondNote, err := brutalEffectNote(encounter, second)
				if err != nil {
					return refuse(err.Error())
				}
				text = fmt.Sprintf("Brutal Strike: you forgo Advantage, so this attack roll uses one d20. A hit deals an extra %dd10 damage of the same type (%dd10 on a Critical Hit) and applies two different effects, %s: %s and %s: %s", dice, 2*dice, srd521.BrutalEffectNames[choice.Brutal], note, srd521.BrutalEffectNames[choice.Brutal2], secondNote)
				p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/improved-brutal-strike-17")
			}
			p.Options = append(p.Options, text)
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/barbarian/brutal-strike")
			if facts.CriticalOnHit != "" {
				p.Options = append(p.Options, "Any hit is a Critical Hit ("+facts.CriticalOnHit+").")
			}
		} else {
			facts, sources, err := attacker.PlayerAttack()
			if err != nil {
				return refuse(err.Error())
			}
			sources = append(sources, sheet.HinderAttack(&facts, ability)...)
			p.Options, p.SourceIDs = attackFactsNote(facts, sources, p.Options, p.SourceIDs)
		}
		if srd521.HasFeature(sheet, srd521.FeatureFrenzy) && raging && attacker.PlayerReckless() && !encounter.Budget.FrenzyDealt && ability == "strength" {
			p.Options = append(p.Options, fmt.Sprintf("Frenzy: if this is your first hit this turn, it deals an extra %dd6 damage of the same type.", srd521.RageDamage(sheet)))
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/barbarian/berserker/frenzy")
		}
		if note := elementalsNote(sheet, result.Clock, ""); note != "" {
			p.Options = append(p.Options, note)
		}
	case choice.Option == srd521.UnarmedGrapple:
		held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return err
		}
		hand, err := FreeHand(held, GrapplingHands(encounter, pc.ID))
		if err != nil {
			return refuse(err.Error())
		}
		// A changed hand needs a new preview.
		encoded, err := json.Marshal([]any{p.ExpectedRevision, held})
		if err != nil {
			return err
		}
		p.ExpectedRevision = fmt.Sprintf("hands-v1:%x", sha256.Sum256(encoded))
		p.Options = []string{fmt.Sprintf("Unarmed Strike, Grapple: the target chooses a Strength or Dexterity saving throw against DC %d. On a failure it is Grappled by your %s hand; escaping is also DC %d.", dc, hand, dc)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/grappled")
	case choice.Option == srd521.UnarmedShovePush:
		p.Options = []string{fmt.Sprintf("Unarmed Strike, Shove: the target chooses a Strength or Dexterity saving throw against DC %d. On a failure you push it 5 feet away.", dc)}
	case choice.Option == srd521.UnarmedShoveProne:
		p.Options = []string{fmt.Sprintf("Unarmed Strike, Shove: the target chooses a Strength or Dexterity saving throw against DC %d. On a failure it has the Prone condition; it stands as its turn starts if its Speed allows.", dc)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
	}
	if choice.KnockOut {
		p.Options = append(p.Options, srd521.KnockOutPreview())
		p.SourceIDs = append(p.SourceIDs, srd521.KnockOutSources()...)
	}
	if choice.Hurl {
		p.Options = append(p.Options, srd521.HurlPreview(sheet, choice.HurlSlot))
		p.SourceIDs = append(p.SourceIDs, srd521.HurlThroughHellSource)
	}
	if choice.Grab {
		held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return err
		}
		hand, err := FreeHand(held, GrapplingHands(encounter, pc.ID))
		if err != nil {
			return refuse(err.Error())
		}
		encoded, err := json.Marshal([]any{p.ExpectedRevision, held})
		if err != nil {
			return err
		}
		p.ExpectedRevision = fmt.Sprintf("hands-v1:%x", sha256.Sum256(encoded))
		p.Options = append(p.Options, fmt.Sprintf("Punch and Grab (Grappler, once per turn): if this hits, it also uses the Grapple option. The target chooses a Strength or Dexterity saving throw against DC %d; on a failure it is Grappled by your %s hand.", dc, hand))
		p.SourceIDs = append(p.SourceIDs, srd521.GrapplerSource, "srd-5.2.1:content/rules-glossary/grappled")
	}
	if damage {
		if note, source := srd521.ChampionCriticalPreview(sheet); note != "" {
			p.Options = append(p.Options, note)
			p.SourceIDs = append(p.SourceIDs, source)
		}
	}

	if choice.Dexterity {
		p.Options = append(p.Options, "Martial Arts: Dexterity replaces Strength for this strike's attack roll, damage and saving throw DC.")
	}
	if srd521.IsMonkFixture(sheet) && !srd521.HasFeature(sheet, srd521.FeatureMartialArts) {
		p.Options = append(p.Options, "Martial Arts is withheld while you wear armor or carry a Shield: this is the ordinary Unarmed Strike.")
	}
	cost := "attack-action"
	focus := 0
	if choice.Flurry {
		cost, focus = "bonus-action", srd521.FlurryFocus
		p.Options = append(p.Options, fmt.Sprintf("Flurry of Blows: this Bonus Action spends 1 Focus Point for %s Unarmed Strikes, each its own attack roll against the same target. It needs no Attack action. If a strike leaves the creature down, the rest are not made.", map[int]string{2: "two", 3: "three"}[srd521.FlurryStrikes(sheet.MonkLevel)]))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/monk/monks-focus", "srd-5.2.1:content/monk/flurry-of-blows")
	} else if choice.Bonus {
		cost = "bonus-action"
		p.Options = append(p.Options, "Martial Arts: this Unarmed Strike takes your Bonus Action, not your Attack action.")
	} else if encounter.Budget.Attacks > 0 {
		cost = "extra-attack"
		p.Options = append(p.Options, "Extra Attack: this is the second attack of your Attack action.")
	} else if attacks := sheet.AttacksPerAction(); attacks > 1 {
		p.Options = append(p.Options, fmt.Sprintf("Extra Attack: this Attack action makes %d attacks.", attacks))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/extra-attack")
		if srd521.FighterAttacks(sheet) == attacks {
			p.SourceIDs = append(p.SourceIDs[:len(p.SourceIDs)-1], "srd-5.2.1:content/fighter/extra-attack")
		} else if srd521.BarbarianAttacks(sheet) == attacks {
			p.SourceIDs = append(p.SourceIDs[:len(p.SourceIDs)-1], "srd-5.2.1:content/barbarian/extra-attack")
		}
	}
	p.Costs = []ActionCost{{ResourceID: cost, Amount: 1}}
	if focus > 0 {
		p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureMonksFocus, Amount: focus})
	}
	if choice.Stun {
		p.Options = append(p.Options, fmt.Sprintf("Stunning Strike: the first hit this turn may spend 1 Focus Point (once per turn); nothing is spent if no strike hits. The target makes a Constitution saving throw against DC %d. On a failure it is Stunned until the start of your next turn. On a success its Speed is halved and the next attack roll against it before then has Advantage.", sheet.FocusSaveDC.Value))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/monk/stunning-strike")
	}
	if len(choice.Techniques) > 0 {
		if reason := srd521.TechniqueReason(sheet, len(choice.Techniques)); reason != "" {
			return refuse(reason)
		}
		names := map[string]string{srd521.TechniqueAddle: "Addle: it can't make Opportunity Attacks until the start of its next turn", srd521.TechniqueTopple: fmt.Sprintf("Topple: a Dexterity saving throw against DC %d or it has the Prone condition", sheet.FocusSaveDC.Value), srd521.TechniqueNone: "no technique"}
		for i, technique := range choice.Techniques {
			text := names[technique.Effect]
			if technique.Effect == srd521.TechniquePush {
				text = fmt.Sprintf("Push: a Strength saving throw against DC %d or it is pushed %d feet away from you", sheet.FocusSaveDC.Value, technique.Feet)
			}
			p.Options = append(p.Options, fmt.Sprintf("Open Hand Technique, strike %d: if it hits, %s. A strike that misses has no effect. A push that leaves the creature beyond 5 feet leaves the later strikes out of reach, and they are not made.", i+1, text))
		}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/open-hand-technique")
	}
	if choice.Palm {
		p.Options = append(p.Options, fmt.Sprintf("Quivering Palm: if this strike hits, spend 4 Focus Points to start imperceptible vibrations in the creature. They last %d days (your Monk level) or until you end them, which takes no action and does no harm. Only one creature at a time.", srd521.PalmDays(sheet.MonkLevel)))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm")
	}
	legal := []MartialTarget{}
	for _, target := range result.Targets {
		reason := unarmedTargetReason(encounter, pc.ID, target, choice.Option)
		if reason == "" && choice.Grab {
			reason = unarmedTargetReason(encounter, pc.ID, target, srd521.UnarmedGrapple)
		}
		for _, technique := range choice.Techniques {
			if reason == "" && srd521.TechniqueSaveAbility(technique.Effect) != "" {
				if _, err := target.PhysicalSaves(); err != nil {
					reason = "Clarify this creature's saving throws: " + err.Error() + "."
				}
			}
			if reason == "" && technique.Effect == srd521.TechniquePush {
				if space := target.Space; space.Move(combat.EncounterRetreat) != nil {
					reason = "Clarify an unobstructed path before pushing."
				}
			}
		}
		if reason == "" && choice.Stun {
			if _, err := target.ConstitutionSave(); err != nil {
				reason = "Clarify this creature's saving throws: " + err.Error() + "."
			}
		}
		if reason == "" {
			legal = append(legal, target)
			continue
		}
		for i := range p.Targets {
			if p.Targets[i].ID == target.ID {
				p.Targets[i].UnavailableReason = reason
			}
		}
	}
	result.Targets = legal
	if len(legal) == 0 {
		for _, option := range p.Targets {
			if option.UnavailableReason != "" {
				return refuse(option.UnavailableReason)
			}
		}
		return refuse("No legal target. Clarify unresolved scene facts or choose a target within reach.")
	}
	return nil
}

// applyDeflect previews the decision on an NPC hit that is waiting for the
// player's Deflect Attacks Reaction. No damage has been applied.
func applyDeflect(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	trigger := encounter.Reaction.Pending
	if encounter.UncannyDodgePending() {
		applyUncannyDodge(pc, result, encounter, intent)
		return
	}
	if intent.Kind != combat.EncounterDeflect && intent.Kind != combat.EncounterDecline {
		refuse("Choose or decline the pending reaction before continuing.")
		return
	}
	attack := trigger.Deflect.Attack
	redirect := intent.Kind == combat.EncounterDeflect && intent.EntryID == srd521.RedirectEntry
	if intent.EntryID != "" && !redirect || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || attack == nil || encounter.Striker() == nil {
		refuse("This reaction trigger is unavailable.")
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		refuse("Action previews are unavailable for this character build.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/monk/deflect-attacks", "srd-5.2.1:content/combat/reactions"}
	hit := fmt.Sprintf("%s's %s hit you for %d %s damage, which is waiting.", encounter.Striker().Name, attack.Weapon, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{hit + " Declining spends no Reaction; you take it and " + goesOn(encounter)}
		return
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendDeflect(); err != nil {
		refuse(err.Error())
		return
	}
	if !srd521.CanDeflect(sheet, attack) {
		refuse("This attack cannot be deflected.")
		return
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Deflect Attacks reduces it by 1d10 %+d (Dexterity) %+d (Monk level), before any Resistance.", hit, sheet.Abilities["dexterity"].Modifier.Value, sheet.MonkLevel)}
	if !redirect {
		return
	}
	// The choice is made before the die: Focus is spent only if the reduction
	// takes the damage to 0.
	if reason := srd521.RedirectReason(sheet, encounter.FoeDistance()); reason != "" {
		refuse(reason)
		return
	}
	if !encounter.PlayerSeesFoe() {
		refuse("You can't see the attacker, or it has Total Cover, so you can't redirect the hit.")
		return
	}
	saves, err := MartialTarget{Bandit: encounter.Bandit, Beast: encounter.Beast, Foe: encounter.Foe}.PhysicalSaves()
	if err != nil || saves == nil {
		refuse("Clarify the attacker's saving throws before redirecting its hit.")
		return
	}
	p.Options = append(p.Options, fmt.Sprintf("Redirect: only if the reduction takes the damage to 0, spend 1 Focus Point (you have %d). The attacker, %d feet away and in view, makes a Dexterity saving throw against DC %d. On a failure it takes two rolls of your Martial Arts die (1d%d) %+d (Dexterity) of the attack's damage type. If the damage stays above 0, no Focus is spent.", srd521.FocusLeft(sheet), encounter.FoeDistance(), sheet.FocusSaveDC.Value, srd521.MartialArtsDie(sheet.MonkLevel), sheet.Abilities["dexterity"].Modifier.Value))
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:character/feature/monk/monks-focus")
}

// SpendKind is the encounter resource intent spends: a Martial Arts strike
// with "+bonus", like a Flurry of Blows, spends the Bonus Action, not the
// Attack action.
func SpendKind(intent ActionIntent) string {
	if intent.Kind == srd521.OilDouse {
		return combat.EncounterForgoAttack
	}
	// A spoken order, such as to Finger of Death's Zombies, costs no action.
	if spell, _, _ := srd521.UndeadCommand(intent.EntryID); intent.Kind == combat.EncounterCommandUndead && srd521.SpokenOrder(spell) {
		return combat.EncounterFree
	}
	// A familiar always obeys, whatever its caster tells it.
	if intent.Kind == combat.EncounterOrderFamiliar {
		return combat.EncounterFree
	}
	// Dismantling a clockwork device is a Utilize action; the other species
	// actions a fight allows take a Bonus Action.
	if verb, _ := srd521.ParseClockworkEntry(intent.EntryID); intent.Kind == srd521.SpeciesAction && verb == "dismantle" {
		return combat.EncounterUtilize
	}
	if _, o, ok := srd521.ParseWeaponEntry(intent.EntryID); intent.Kind == srd521.MartialAttack && ok && o.TrueStrike != "" {
		return srd521.SpellCast
	}
	if intent.Kind == combat.EncounterMount {
		switch intent.EntryID {
		case "ride":
			return combat.EncounterMount
		case "independent":
			return "mount-independent"
		case "dismount":
			return "dismount"
		default:
			return "horse-" + intent.EntryID
		}
	}
	// Ending Quivering Palm's vibrations harmlessly takes nothing; detonating
	// them takes the action, or one attack of the Attack action.
	if intent.Kind == combat.EncounterEndPalm {
		switch intent.EntryID {
		case srd521.PalmDetonateEntry:
			return combat.EncounterDetonatePalm
		case srd521.PalmDetonateAttackEntry:
			return combat.EncounterForgoAttack
		}
	}
	// Ending Holy Nimbus or restoring its use takes no action.
	if intent.Kind == combat.EncounterHolyNimbus && intent.EntryID != "" {
		return combat.EncounterNimbusFree
	}
	// Restoring Intimidating Presence with a Rage use takes no action.
	if intent.Kind == combat.EncounterPresence && intent.EntryID != "" {
		return combat.EncounterPresenceFree
	}
	// Sacred Weapon is part of taking the Attack action: no action of its own.
	if intent.Kind == combat.EncounterChannelDivinity && srd521.ChannelEntryBase(intent.EntryID) == srd521.ChannelSacredWeapon {
		return combat.EncounterSacredFree
	}
	// Divine Sense takes a Bonus Action; every other Channel Divinity effect
	// takes the Magic action.
	if intent.Kind == combat.EncounterChannelDivinity && srd521.ChannelBonusAction(intent.EntryID) {
		return combat.EncounterChannelBonus
	}
	// A Wild Shape form's attack takes the Attack action, and so does a Beast's.
	if intent.Kind == combat.EncounterWildShape && (strings.HasPrefix(intent.EntryID, srd521.WildShapeAttackPrefix) || isFormAttack(intent)) {
		return combat.EncounterWildShapeAttack
	}
	// Dismissing Dragon Wings or restoring their use takes no action;
	// manifesting them takes a Bonus Action. So with Draconic Flight.
	if (intent.Kind == combat.EncounterDragonWings || intent.Kind == combat.EncounterDraconicFlight) && intent.EntryID != "" {
		return combat.EncounterWingsFree
	}
	// Ending Large Form takes no action; starting it takes a Bonus Action.
	if intent.Kind == combat.EncounterLargeForm && intent.EntryID != "" {
		return combat.EncounterLargeFormFree
	}
	// The Light property's extra attack spends the Bonus Action, or with Nick
	// nothing beyond the Attack action already taken. A Scimitar of Speed's own
	// extra attack spends the Bonus Action too.
	if _, o, ok := srd521.ParseWeaponEntry(intent.EntryID); intent.Kind == srd521.MartialAttack && ok && o.OutsideAttack() {
		switch {
		case o.Nick:
			return combat.EncounterNickAttack
		case o.Speed:
			return combat.EncounterSpeedAttack
		}
		return combat.EncounterLightAttack
	}
	// The Monk's Step of the Wind and the Rogue's Cunning Action take Dash,
	// Disengage or Hide with the Bonus Action.
	if intent.Kind == combat.EncounterDash {
		switch intent.EntryID {
		case srd521.ExpeditiousRetreatEntry, srd521.AdrenalineRushEntry:
			return combat.EncounterBonusDash
		case srd521.StepOfTheWindEntry:
			return combat.EncounterStepDash
		case srd521.StepOfTheWindFocusEntry:
			return combat.EncounterStepDashDisengage
		}
	}
	if intent.Kind == combat.EncounterDisengage {
		switch intent.EntryID {
		case srd521.ConjureWoodlandBeingsSpell:
			return combat.EncounterBonusDisengage
		case srd521.PatientDefenseEntry:
			return combat.EncounterBonusDisengage
		case srd521.PatientDefenseFocusEntry:
			return combat.EncounterBonusDisengageDodge
		}
	}
	if intent.EntryID == combat.CunningActionEntry {
		switch intent.Kind {
		case combat.EncounterDash:
			return combat.EncounterBonusDash
		case combat.EncounterDisengage:
			return combat.EncounterBonusDisengage
		case combat.EncounterHide:
			return combat.EncounterBonusHide
		}
	}
	if c, ok := srd521.ParseUnarmedEntry(intent.EntryID); intent.Kind == combat.EncounterUnarmed && ok && (c.Bonus || c.Flurry) {
		return combat.EncounterBonusUnarmed
	}
	return intent.Kind
}

// brutalEffectNote says what the chosen Brutal Strike effect does on a hit. A
// Forceful Blow's push and follow must fit the declared path.
func brutalEffectNote(encounter *combat.Encounter, choice srd521.UnarmedChoice) (string, error) {
	switch choice.Brutal {
	case srd521.BrutalForcefulBlow:
		turn := *encounter
		turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
		if err := turn.ForcefulPush(srd521.ForcefulBlowFeet); err != nil {
			return "", fmt.Errorf("Forceful Blow can't push the target 15 feet: %s", err.Error())
		}
		note := fmt.Sprintf("the target is pushed 15 feet straight away from you (the distance becomes %d feet).", *turn.Space.DistanceFeet)
		if choice.Follow > 0 {
			if err := turn.FreeMove(combat.EncounterApproach, choice.Follow, "Forceful Blow's follow"); err != nil {
				return "", err
			}
			note += fmt.Sprintf(" You then move %d feet straight toward it without provoking Opportunity Attacks (the distance becomes %d feet); this spends none of your movement.", choice.Follow, *turn.Space.DistanceFeet)
		}
		return note, nil
	case srd521.BrutalHamstringBlow:
		return "the target's Speed drops by 15 feet until the start of your next turn. A later Hamstring Blow replaces this one.", nil
	case srd521.BrutalSunderingBlow:
		return fmt.Sprintf("the next attack roll another creature, such as an ally, makes against the target before the start of your next turn has a +%d bonus; your own attacks don't use it.", combat.SunderingBonus), nil
	case srd521.BrutalStaggeringBlow:
		return "the target has Disadvantage on the next saving throw it makes, and it can't make Opportunity Attacks until the start of your next turn.", nil
	}
	return "Edda records this effect but does not apply it yet.", nil
}
