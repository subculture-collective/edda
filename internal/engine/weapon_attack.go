package engine

import (
	"cmp"
	"context"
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

// confirmWeaponAttack resolves the previewed weapon attack inside the
// confirmation transaction: the roll, its damage riders (Rage Damage, Sneak
// Attack with any Cunning Strike, Radiant Strikes, Divine Strike), the damage,
// then the weapon's mastery property and the Cunning Strike effect. The caller
// has spent the attack or Reaction. It returns the receipt and its narration.
func confirmWeaponAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, target *game.MartialTarget, dice srd521.Dice) (*srd521.AttackReceipt, string, error) {
	table, known := srd521.LookupWeapon(prepared.Weapon)
	item, options, ok := srd521.ParseWeaponEntry(request.Intent.EntryID)
	if !known || !ok {
		return nil, "", ErrActionRefresh
	}
	// +two-hands and +throw change the weapon this attack rolls.
	weapon := srd521.AttackWeapon(table, options).ForRider(prepared.MountedLance)
	if prepared.MartialArts {
		weapon = srd521.MonkAttack(sheet, weapon)
	}
	ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
	if err != nil {
		return nil, "", err
	}
	// Slow takes 2 off its Armor Class.
	ac -= encounter.ArmorPenalty(target.ID)
	active := encounter != nil && encounter.Status == "active"
	own := active && encounter.Active().ID == pc.ID
	heavy := srd521.HeavyDisadvantage(sheet, weapon)
	// The Light property's extra attack follows an Attack action attack with a
	// different Light weapon on this turn; the spend has already checked the
	// rest of the turn's budget.
	extra := options.Extra()
	if extra && (!own || request.Intent.Kind != srd521.MartialAttack || encounter.Budget.LightWeapon == "" || encounter.Budget.LightWeapon == item && !encounter.OtherOfStack(options.Throw, prepared.Spare) || !weapon.Has("light")) {
		return nil, "", ErrActionRefresh
	}
	// A Barbarian's and a Monk's choices need their own turn in an encounter.
	if (options.Reckless || len(options.Brutal) > 0 || options.Stun) && !own {
		return nil, "", ErrActionRefresh
	}
	var facts srd521.IncomingAttack
	var factSources []string
	if active {
		if facts, factSources, err = encounter.PlayerWeaponAttack(weapon, heavy); err != nil {
			return nil, "", ErrActionRefresh
		}
		if err := encounter.PlayerAttackRoll(true, options.Reckless); err != nil {
			return nil, "", ErrActionRefresh
		}
		// The roll spends an open Vex on this creature.
		if slices.Contains(facts.Advantage, srd521.VexAdvantage) {
			encounter.TakeVex(target.ID)
		}
	} else {
		reach, err := game.WeaponSpace(target.Space, weapon, true)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		if heavy != "" {
			facts.Disadvantage = append(facts.Disadvantage, heavy)
		}
		facts.Disadvantage = append(facts.Disadvantage, reach.Disadvantage...)
		factSources = reach.SourceIDs
	}
	if heavy != "" {
		factSources = append(factSources, "srd-5.2.1:content/weapons/properties/heavy")
	}
	if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
		return nil, "", err
	}
	facts.MagicWeapon, facts.MagicItem, facts.Shot = prepared.MagicWeapon, prepared.MagicItem, prepared.Ammo.Shot()
	magic, err := startWeaponItem(ctx, tx, campaignID, prepared, target, &facts)
	if err != nil {
		return nil, "", err
	}
	facts.PactWeapon = prepared.PactWeapon
	facts.SacredWeapon = prepared.SacredWeapon
	preciseHunter(&facts, &factSources, sheet, target.ID, prepared.Clock)
	// A live Shillelagh: its die in place of the weapon's, Force damage if
	// chosen, and the spellcasting ability in place of Strength.
	if prepared.Shillelagh {
		weapon = srd521.ShillelaghAttack(weapon, pc.Level, options.Force)
		facts.SpellAbility = srd521.ShillelaghAbility(sheet)
	} else if options.Force {
		return nil, "", ErrActionRefresh
	}
	// A bonded pact weapon's attack may deal Necrotic, Psychic or Radiant damage
	// in place of its own type, chosen for each attack.
	if options.Pact != "" {
		if !prepared.PactWeapon {
			return nil, "", ErrActionRefresh
		}
		weapon.Damage.Type = options.Pact
	}
	// A live Sacred Weapon's hit deals Radiant damage instead of the weapon's own
	// type when chosen for this attack.
	if options.Sacred {
		if prepared.SacredWeapon == 0 {
			return nil, "", ErrActionRefresh
		}
		weapon.Damage.Type = "radiant"
	}
	if options.Speed && (!own || request.Intent.Kind != srd521.MartialAttack || srd521.SpeedAttackReason(magic) != "") {
		return nil, "", ErrActionRefresh
	}
	resolve := srd521.ResolveWeaponAttack
	if extra {
		resolve = srd521.ResolveLightAttack
	} else if own && options.TrueStrike == "" && !options.Speed && request.Intent.Kind == srd521.MartialAttack && weapon.Has("light") {
		encounter.Budget.LightWeapon, encounter.Budget.LightThrown = item, options.Throw
	}
	// Off the character's own turn a miss holds the attack; on it, the failed roll
	// window below does.
	if !own {
		facts.By = playerRoller(pc)
	}
	if options.TrueStrike != "" {
		facts.SpellAbility = sheet.Spellcasting.Ability
		factSources = append(factSources, srd521.SourceID(srd521.TrueStrikeSpell))
	}
	// An arrow, bolt, bullet or thrown weapon crossing Wind Wall misses.
	facts.WindWall = active && (weapon.Ranged() || weapon.Thrown) && slices.Contains(encounter.Walled, target.ID) && srd521.WindDeflects(weapon.Name, weapon.Damage.Type)
	ability := srd521.AttackAbility(sheet, weapon, facts)
	if srd521.WeaponStrikeReason(sheet, weapon, options, ability) != "" || options.Stun && encounter.Budget.StunUsed {
		return nil, "", ErrActionRefresh
	}
	if active {
		encounter.RecklessAdvantage(&facts, &factSources, ability)
	}
	if len(options.Brutal) > 0 {
		// Brutal Strike forgoes every Advantage on a roll without Disadvantage.
		hindered := facts
		hindered.Disadvantage = slices.Clone(facts.Disadvantage)
		sheet.HinderWeaponAttack(&hindered, weapon)
		if err := chooseBrutal(sheet, encounter, pc.ID, options.Brutal, hindered.Disadvantage); err != nil {
			return nil, "", err
		}
		facts.Advantage = nil
	}
	attack, err := resolve(sheet, weapon, ac, facts, dice)
	if err != nil {
		return nil, "", err
	}
	attack.WeaponItem = magic
	attack.SourceIDs = append(attack.SourceIDs, factSources...)
	if options.TrueStrike != "" && prepared.Scroll != nil {
		attack.TrueStrikeLevel = prepared.TrueStrikeLevel(pc.Level)
	}
	attack.TargetID, attack.Target = target.ID.String(), target.Name
	if prepared.Drawn && !options.Throw {
		if err := holdItem(ctx, tx, campaignID, pc.ID, item); err != nil {
			return nil, "", err
		}
	}
	if err := spendWeaponGear(ctx, tx, campaignID, pc, item, weapon, prepared, encounter, active); err != nil {
		return nil, "", err
	}
	// A Loading weapon has fired its one shot of this Attack action.
	if active && weapon.Has("loading") && !extra && options.TrueStrike == "" {
		encounter.Budget.LoadingFired = true
	}
	// A miss on the player's own turn waits when a feature can act on it
	// (roll_choice.go); nothing that follows a miss happens yet.
	var window *combat.RollWindow
	if roll, ok := srd521.MissedAttackRoll(attack); own && ok {
		rollFacts, err := game.RollFacts(pc.Stats, prepared.Clock, encounter)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
		if choices := srd521.RollOptions(sheet, roll, rollFacts); choices != nil {
			window = &combat.RollWindow{Action: combat.RollWeaponAttack, Options: choices, TargetID: target.ID, Entry: request.Intent.EntryID, Kind: request.Intent.Kind, Weapon: prepared.Weapon, Shillelagh: prepared.Shillelagh, PoisonersKit: prepared.PoisonersKit, MagicWeapon: facts.MagicWeapon, MagicItem: facts.MagicItem != "", PactWeapon: facts.PactWeapon, MartialArts: prepared.MartialArts, SpellAbility: facts.SpellAbility, CriticalOnHit: facts.CriticalOnHit, Attack: attack}
		}
	}
	if own {
		encounter.NoteAttacked(target.ID)
	}
	if active {
		// The roll spends an open Studied Attacks window on this creature; a
		// miss opens a new one, once a waiting miss stands.
		encounter.TakeStudied(target.ID)
		if window == nil && srd521.StudiedAttacksOpens(sheet, attack.Outcome) {
			encounter.StudyMiss(target.ID)
		}
		// An Advantage rider that lasts for one attack roll is spent by it.
		encounter.SpendAdvantageAgainst(target.ID, pc.ID)
		// An attack roll ends Hide's Invisible condition after the roll. A Thief's
		// Stealth Attack holds it until the attack's Sneak Attack damage and the
		// end of the turn decide.
		if !slices.Contains(options.Cunning, srd521.CunningStealth) || !encounter.HoldHide() {
			encounter.EndHide(srd521.HideEndAttack)
		}
	}
	if window != nil && encounter.OpenRoll(*window) {
		return attack, fmt.Sprintf("%s attack against %s: miss (total %d). Choose a feature that acts on the miss, or accept it; nothing that follows the miss has happened yet.", weapon.Name, target.Name, attack.Total) + hordeWaits(options), nil
	}
	finished, text, err := holdOrFinishHit(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, target, weapon, options, request.Intent.EntryID, request.Intent.Kind, attack, dice)
	if err != nil || options.Horde == "" {
		return finished, text, err
	}
	// Horde Breaker follows a finished attack; a Savage Attacker choice holds it.
	if active := encounter.Active(); active.Savage != nil || active.Roll != nil {
		return finished, text + hordeWaits(options), nil
	}
	note, err := applyHordeBreaker(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, target, options.Horde, finished, dice)
	return finished, text + note, err
}

// hordeWaits is the note on an attack that waits for a choice before Horde
// Breaker's second attack: the second attack is not made.
func hordeWaits(options srd521.WeaponOptions) string {
	if options.Horde == "" {
		return ""
	}
	return " Horde Breaker's second attack is not made while the attack waits for a choice."
}

// holdOrFinishHit carries a rolled weapon attack on: Great Weapon Fighting
// counts 1s and 2s on the weapon's dice as 3s, and Savage Attacker then rolls
// them again once per turn and holds the hit, with no damage, until the player
// chooses a roll. Otherwise the attack finishes. entry and kind are the weapon
// attack's own.
func holdOrFinishHit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, target *game.MartialTarget, weapon srd521.Weapon, options srd521.WeaponOptions, entry, kind string, attack *srd521.AttackReceipt, dice srd521.Dice) (*srd521.AttackReceipt, string, error) {
	own := encounter != nil && encounter.Status == "active" && encounter.Active().ID == pc.ID
	srd521.ApplyGreatWeaponFighting(sheet, weapon, attack)
	if own && srd521.SavageAttackerReason(sheet, attack, own, encounter.Budget.SavageUsed) == "" {
		if err := srd521.OpenSavageAttacker(sheet, weapon, attack, dice); err != nil {
			return nil, "", err
		}
		if encounter.OpenSavage(combat.SavageWindow{TargetID: target.ID, Entry: entry, Kind: kind, Weapon: prepared.Weapon, Shillelagh: prepared.Shillelagh, PoisonersKit: prepared.PoisonersKit, PactWeapon: prepared.PactWeapon, MartialArts: prepared.MartialArts, Attack: attack}) {
			rolls := attack.SavageAttacker.Rolls
			return attack, fmt.Sprintf("%s attack against %s: %s (total %d). Savage Attacker: you rolled the weapon's damage dice twice, %s and %s. Choose which roll to use; no damage has applied yet.", weapon.Name, target.Name, attack.Outcome, attack.Total, joinFaces(rolls[0].Dice), joinFaces(rolls[1].Dice)), nil
		}
	}
	return finishWeaponAttack(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, target, entry, weapon, options, attack, dice)
}

// finishWeaponAttack carries a rolled weapon hit through its damage riders,
// its damage and the weapon's mastery. A Savage Attacker choice resumes here
// once the player has chosen the roll to use. entry is the weapon attack's own.
func finishWeaponAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, target *game.MartialTarget, entry string, weapon srd521.Weapon, options srd521.WeaponOptions, attack *srd521.AttackReceipt, dice srd521.Dice) (*srd521.AttackReceipt, string, error) {
	active := encounter != nil && encounter.Status == "active"
	own := active && encounter.Active().ID == pc.ID
	if own && !options.OutsideAttack() {
		if err := thirstingGate(sheet, encounter, prepared.PactWeapon); err != nil {
			return nil, "", err
		}
	}
	rolled := srd521.IncomingAttack{PactWeapon: prepared.PactWeapon}
	if prepared.Shillelagh {
		rolled.SpellAbility = srd521.ShillelaghAbility(sheet)
	}
	ability := srd521.AttackAbility(sheet, weapon, rolled)
	raging := active && encounter.PlayerRage() != nil
	if raging && ability == "strength" {
		srd521.ApplyRageDamage(sheet, attack)
	}
	if len(options.Brutal) > 0 {
		if err := srd521.ApplyBrutalStrikes(sheet, attack, options.Brutal, dice); err != nil {
			return nil, "", err
		}
	}
	if active && srd521.FrenzyApplies(sheet, attack, raging, encounter.PlayerReckless(), own, !encounter.Budget.FrenzyDealt, ability) {
		if err := srd521.ApplyFrenzy(sheet, attack, dice); err != nil {
			return nil, "", err
		}
		encounter.Budget.FrenzyDealt = true
	}
	// Sneak Attack needs a turn to count once in, so only an encounter has
	// one. Every target is a creature. Cunning Strike forgoes its die first.
	finesseOrRanged := weapon.Has("finesse") || weapon.Ranged()
	if active && finesseOrRanged {
		forgo := 0
		if len(options.Cunning) > 0 {
			if srd521.CunningStrikeReason(sheet, options.Cunning, prepared.PoisonersKit) != "" {
				return nil, "", ErrActionRefresh
			}
			forgo = srd521.CunningStrikeDice(options.Cunning)
		}
		applied, err := srd521.ApplySneakAttackForgoing(sheet, attack, srd521.SneakAttackFacts{FinesseOrRanged: true, Creature: true, AllyWithinFive: encounter.AllyNear(target.ID), UsedThisTurn: encounter.Budget.SneakAttackUsed}, forgo, dice)
		if err != nil {
			return nil, "", err
		}
		encounter.Budget.SneakAttackUsed = encounter.Budget.SneakAttackUsed || applied
	}
	strike := srd521.StrikeMeleeWeapon
	if weapon.Ranged() {
		strike = srd521.StrikeRangedWeapon
	}
	if srd521.RadiantStrikesApplies(sheet, strike, attack.Outcome) {
		if err := srd521.ApplyRadiantStrikes(sheet, attack, strike, dice); err != nil {
			return nil, "", err
		}
	}
	// A weapon has its own size again after its owner dropped or threw it.
	item, _, _ := srd521.ParseWeaponEntry(entry)
	resized := srd521.HasResized(pc.Stats, sheet.ResizedBy, item)
	if resized && srd521.ReduceAppliesToHit(sheet, attack.Outcome) {
		if err := srd521.ApplyReduceDamage(sheet, attack, dice); err != nil {
			return nil, "", ErrActionRefresh
		}
	}
	// An enlarged weapon deals an extra 1d4 on a hit (Enlarge).
	if resized && srd521.EnlargeAppliesToHit(sheet, attack.Outcome) {
		if err := srd521.ApplyEnlargeDamage(sheet, attack, dice); err != nil {
			return nil, "", err
		}
	}
	// A live Conjure Minor Elementals adds its chosen damage type to a hit on a
	// creature inside the Emanation.
	elementalNote, err := minorElementals(sheet, encounter, target.ID, prepared.Clock, attack, options.Elemental, dice)
	if err != nil {
		return nil, "", err
	}
	divineNote := ""
	if options.Divine != "" {
		reason := "Divine Strike needs your turn in an encounter."
		if active {
			reason = srd521.DivineStrikeReason(sheet, attack, own, encounter.Budget.DivineStrikeUsed)
		}
		if reason == "" {
			if err := srd521.ApplyDivineStrike(sheet, attack, options.Divine, dice); err != nil {
				return nil, "", err
			}
			encounter.Budget.DivineStrikeUsed = true
		} else {
			divineNote = " " + reason
		}
	}
	if options.Primal != "" {
		reason := "Primal Strike needs your turn in an encounter."
		if active {
			reason = srd521.PrimalStrikeReason(sheet, attack.Outcome != "miss", own, encounter.Budget.PrimalStrikeUsed)
		}
		if reason == "" {
			if err := srd521.ApplyPrimalStrike(sheet, attack, options.Primal, dice); err != nil {
				return nil, "", err
			}
			encounter.Budget.PrimalStrikeUsed = true
		} else {
			divineNote += " " + reason
		}
	}
	if options.Lifedrinker {
		reason := "Lifedrinker needs your turn in an encounter."
		if active {
			reason = srd521.LifedrinkerReason(sheet, prepared.PactWeapon, attack, own, encounter.Budget.LifedrinkerUsed)
		}
		if reason == "" {
			if err := srd521.ApplyLifedrinker(sheet, attack, dice); err != nil {
				return nil, "", err
			}
			encounter.Budget.LifedrinkerUsed = true
		} else {
			divineNote += " " + reason
		}
	}
	if options.EldritchSmite {
		note, err := eldritchSmite(ctx, tx, campaignID, pc, sheet, prepared.PactWeapon, attack, encounter, dice)
		if err != nil {
			return nil, "", err
		}
		divineNote += note
	}
	srd521.ApplyOverwhelming(sheet, attack)
	hpBefore := 0
	if actor := encounterActor(encounter, target.ID); actor != nil {
		hpBefore = actor.HP
	}
	// Colossus Slayer reads the creature's Hit Points before this hit lands.
	if err := applyColossusSlayer(sheet, encounter, target, attack, dice); err != nil {
		return nil, "", err
	}
	magic, err := rollWeaponItem(ctx, tx, campaignID, weapon.ID, target, attack, encounter, dice)
	if err != nil {
		return nil, "", err
	}
	var hp int
	// Knocking the creature out covers every part of this hit's damage.
	hitCtx, knockOut := weaponItemContext(ctx, attack), (*knockOutStrike)(nil)
	if options.KnockOut && attack.Outcome != "miss" {
		if weapon.Ranged() || weapon.Thrown {
			return nil, "", ErrActionRefresh
		}
		hitCtx, knockOut = withKnockOut(hitCtx, target.ID)
	}
	if options.TrueStrike != "" {
		attack.TrueStrike, err = srd521.TrueStrikeRadiant(cmp.Or(attack.TrueStrikeLevel, pc.Level), attack.Outcome, dice)
		if err != nil {
			return nil, "", err
		}
	}
	if attack.TrueStrike != nil {
		hp, err = damageTrueStrike(hitCtx, tx, campaignID, target.ID, attack, encounter)
		if err != nil {
			return nil, "", err
		}
	} else {
		nextHP, taken, resisted, err := damageCreature(withCriticalHit(hitCtx, attack.Outcome == "critical-hit"), tx, campaignID, target.ID, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
		if err != nil {
			return nil, "", err
		}
		hp, attack.Damage, attack.Resistance = nextHP, taken, resisted
	}

	for _, part := range append(attack.WeaponItem.Parts(), attack.RadiantStrikes, attack.Enlarge, attack.MinorElementals, attack.ColossusSlayer, attack.DivineStrike, attack.PrimalStrike, attack.Lifedrinker, attack.EldritchSmite, attack.Overwhelming) {
		if part != nil && hp > 0 {
			if hp, part.Taken, part.Resistance, err = damageCreature(hitCtx, tx, campaignID, target.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
				return nil, "", err
			}
		}
	}
	if attack.Lifedrinker != nil && options.LifedrinkerHeal {
		note, err := lifedrinkerHeal(ctx, tx, campaignID, pc, sheet, attack, encounter, dice)
		if err != nil {
			return nil, "", err
		}
		divineNote += note
	}
	markNote := ""
	if hp > 0 {
		// Hunter's Mark or Hex: a hit on the marked creature adds 1d6 Force or Necrotic damage.
		mark, err := huntersMarkDamage(hitCtx, tx, campaignID, sheet, target.ID, prepared.Clock, attack.Outcome, encounter, dice)
		if err != nil {
			return nil, "", err
		}
		if mark != nil {
			mark.Record(attack)
			hp, markNote = mark.HP, mark.Note()
		}
	}
	poisonNote := ""
	if hp, poisonNote, err = weaponPoison(hitCtx, tx, campaignID, pc.ID, entry, weapon, prepared, attack, target.ID, hp, encounter, dice); err != nil {
		return nil, "", err
	}
	markNote += poisonNote
	if knockOut.landed() {
		if hp, attack.KnockOut, err = applyKnockOut(ctx, tx, campaignID, request.ActionID, target, encounter, dice); err != nil {
			return nil, "", err
		}
		attack.SourceIDs = append(attack.SourceIDs, attack.KnockOut.SourceIDs...)
	}
	if active {
		encounter.SetHP(target.ID, knockOut.hitPoints(hp))
	}
	magicNote := ""
	if !knockOut.landed() {
		if hp, magicNote, err = magic.follow(ctx, tx, campaignID, pc, encounter, request.ActionID, hp, dice); err != nil {
			return nil, "", err
		}
	}
	if attack.Shot != nil && attack.Outcome != "miss" {
		note := ""
		if hp, note, err = shotHit(ctx, tx, campaignID, pc, target, attack, encounter, hp, dice); err != nil {
			return nil, "", err
		}
		magicNote += note
	}
	if options.SuperiorPrey != "" && active && hp < hpBefore {
		note, err := superiorHuntersPrey(ctx, tx, campaignID, sheet, encounter, target.ID, options.SuperiorPrey, prepared.Clock, attack, dice)
		if err != nil {
			return nil, "", err
		}
		markNote += note
	}
	if attack.EldritchSmite != nil && options.SmiteProne && hp > 0 {
		divineNote += eldritchSmiteProne(target, encounter, attack)
	}
	if options.Hurl {
		note := " Hurl Through Hell needs an encounter."
		if active {
			if hp, note, err = hurlThroughHell(ctx, tx, campaignID, request.ActionID, pc, sheet, target, attack, encounter, options.HurlSlot, hp, dice); err != nil {
				return nil, "", err
			}
		}
		divineNote += note
	}
	// A Paladin that casts may smite right after a melee weapon hit on its own
	// turn, as after an Unarmed Strike hit. A hit that knocked its target out
	// discards the smite's damage too.
	if own && !knockOut.landed() && strike == srd521.StrikeMeleeWeapon && srd521.SmiteHit(attack.Outcome) && srd521.HasFeature(sheet, srd521.FeaturePaladinSpellcasting) {
		encounter.OpenSmite(target.ID, srd521.StrikeMeleeWeapon)
	}
	// A Ranger that casts may cast Ensnaring Strike right after a weapon hit,
	// melee or ranged, on its own turn.
	if own && !knockOut.landed() && srd521.SmiteHit(attack.Outcome) && srd521.RangerCohortLevel(sheet) > 0 {
		encounter.OpenSmite(target.ID, strike)
	}
	text := fmt.Sprintf("%s attack against %s: %s (total %d), %d %s damage.", weapon.Name, target.Name, attack.Outcome, attack.Total, attack.Damage, attack.DamageType) + magicNote + markNote
	switch {
	case options.Nick:
		text = "Nick: the Light property's extra attack, as part of the Attack action. " + text
	case options.Light:
		text = "Light: the extra attack, with your Bonus Action. " + text
	case options.Speed:
		text = "Scimitar of Speed: one attack with your Bonus Action. " + text
	}
	if attack.RageDamage > 0 {
		text += fmt.Sprintf(" It includes %d Rage Damage.", attack.RageDamage)
	}
	if b := attack.BrutalStrike; b != nil {
		text += fmt.Sprintf(" Brutal Strike adds %d (%s) and applies %s.", b.Damage, joinFaces(b.Dice), brutalNames(options.Brutal))
	} else if len(options.Brutal) > 0 {
		text += " Brutal Strike missed: no extra damage and no effect."
	}
	if f := attack.Frenzy; f != nil {
		text += fmt.Sprintf(" Frenzy adds %d (%s).", f.Damage, joinFaces(f.Dice))
	}
	if sneak := attack.SneakAttack; sneak != nil {
		text += fmt.Sprintf(" Sneak Attack added %d (%dd6); it is spent for this turn.", sneak.Damage, len(sneak.Dice))
	}
	if rider := attack.TrueStrike; rider != nil {
		text += fmt.Sprintf(" True Strike adds %d (%s) Radiant damage; it takes %d.", rider.Damage, joinFaces(rider.Dice), rider.Taken)
	}
	if rs := attack.RadiantStrikes; rs != nil {
		text += fmt.Sprintf(" Radiant Strikes adds %d (%s) Radiant damage; it takes %d.", rs.Damage, joinFaces(rs.Dice), rs.Taken)
	}
	if reduce := attack.Reduce; reduce != nil {
		text += fmt.Sprintf(" Reduce: d4 %d, damage %d to %d before defenses.", reduce.Die, reduce.Before, reduce.After)
	}
	if en := attack.Enlarge; en != nil {
		text += fmt.Sprintf(" Enlarge adds %d (%s) %s damage; it takes %d.", en.Damage, joinFaces(en.Dice), en.DamageType, en.Taken)
	}
	if me := attack.MinorElementals; me != nil {
		text += fmt.Sprintf(" Conjure Minor Elementals adds %d (%s) %s damage; it takes %d.", me.Damage, joinFaces(me.Dice), me.DamageType, me.Taken)
	}
	text += elementalNote
	if cs := attack.ColossusSlayer; cs != nil {
		text += fmt.Sprintf(" Colossus Slayer adds %d (%s) %s damage; it takes %d.", cs.Damage, joinFaces(cs.Dice), cs.DamageType, cs.Taken)
	}
	if ds := attack.DivineStrike; ds != nil {
		text += fmt.Sprintf(" Divine Strike adds %d (%s) %s damage; it takes %d.", ds.Damage, joinFaces(ds.Dice), map[string]string{"radiant": "Radiant", "necrotic": "Necrotic"}[ds.DamageType], ds.Taken)
	}
	text += overwhelmingNote(attack)
	if es := attack.EldritchSmite; es != nil {
		text += fmt.Sprintf(" Eldritch Smite expends a level %d Pact Magic slot and adds %d (%s) Force damage; it takes %d.", attack.EldritchSmiteSlot, es.Damage, joinFaces(es.Dice), es.Taken)
	}
	if ps := attack.PrimalStrike; ps != nil {
		text += fmt.Sprintf(" Primal Strike adds %d (%s) %s damage; it takes %d.", ps.Damage, joinFaces(ps.Dice), strings.ToUpper(ps.DamageType[:1])+ps.DamageType[1:], ps.Taken)
	}
	text += divineNote
	if note := attack.RollNote(); note != "" {
		text += " " + note
	}
	text += srd521.ResistanceNote(attack.Resistance)
	if attack.KnockOut != nil {
		text += " " + attack.KnockOut.Effect
	}
	mastery, ordinaryMastery, err := srd521.WeaponMasteryForStrike(sheet, pc.Stats, weapon.ID, options.TacticalMaster)
	if err != nil {
		return nil, "", ErrActionRefresh
	}
	// With several foes the encounter goes on after one drops.
	live := active && encounter.Status == "active" && hp > 0
	// Cleave is a choice: without a named second creature it does nothing.
	// Nick only changes how the Light property's extra attack is paid.
	if mastery != "" && mastery != srd521.MasteryNick && !options.NoMastery && (mastery != srd521.MasteryCleave || options.Cleave != "") {
		if err := applyMastery(ctx, tx, campaignID, pc, prepared, sheet, weapon, mastery, attack, encounter, target, active, live, options, resized, request.ActionID, dice); err != nil {
			return nil, "", err
		}
		if options.TacticalMaster != "" {
			attack.Mastery.OriginalProperty = ordinaryMastery
			attack.Mastery.SourceIDs = append(attack.Mastery.SourceIDs, srd521.TacticalMasterSource)
			attack.SourceIDs = append(attack.SourceIDs, srd521.TacticalMasterSource)
			text += fmt.Sprintf(" Tactical Master replaces %s with %s for this attack.", ordinaryMastery, mastery)
		}
		text += " " + attack.Mastery.Effect
	}
	if b := attack.BrutalStrike; b != nil && live {
		for _, effect := range options.Brutal {
			note, err := applyBrutalEffect(encounter, pc.ID, target.ID, effect, options.Follow)
			if err != nil {
				// The weapon's mastery moved the creature first.
				note = srd521.BrutalEffectNames[effect] + " can't move it any farther."
			}
			text += " " + note
		}
		if slices.Contains(options.Brutal, srd521.BrutalForcefulBlow) {
			b.FollowFeet = options.Follow
		}
	}
	if options.Stun && attack.Outcome != "miss" && live && !knockOut.landed() {
		focus := newFocusLedger(ctx, tx, campaignID, pc.ID, sheet)
		receipt, note, err := resolveStun(ctx, tx, campaignID, request.ActionID, pc, sheet, target, encounterActor(encounter, target.ID), encounter, focus, dice)
		if err != nil {
			return nil, "", err
		}
		attack.Stun, attack.Focus = receipt, focus.spent()
		attack.SourceIDs = append(attack.SourceIDs, srd521.StunningStrikeSource)
		text += note
	}
	if options.Reckless {
		text += recklessText
	}
	if len(options.Cunning) > 0 {
		c, err := applyCunningStrike(ctx, tx, campaignID, pc, sheet, attack, options.Cunning, encounter, target, live, request.ActionID.String(), dice)
		if err != nil {
			return nil, "", err
		}
		attack.CunningStrike = c
		attack.SourceIDs = append(attack.SourceIDs, c.SourceIDs...)
		text += " " + c.Note
	}
	// Stealth Attack rides on Sneak Attack damage: without any, Hide ends with
	// the attack roll after all.
	if active && slices.Contains(options.Cunning, srd521.CunningStealth) && attack.SneakAttack == nil {
		encounter.ReleaseHold()
	}
	// Cleave can itself score a Critical Hit against its second target.
	critical := attack
	criticalTarget := target.ID
	if attack.Mastery != nil && attack.Mastery.Cleave != nil && attack.Mastery.Cleave.Outcome == "critical-hit" {
		critical = attack.Mastery.Cleave
		var err error
		criticalTarget, err = uuid.Parse(critical.TargetID)
		if err != nil {
			return nil, "", ErrActionRefresh
		}
	}
	text += offerChampionMove(encounter, sheet, request, criticalTarget, critical, &attack.SourceIDs)
	text += offerGiantWeaponHit(encounter, pc, prepared, sheet, request.ActionID, target, attack, attack.Damage > 0 || hp < hpBefore)
	return attack, text, nil
}

// applyMastery applies the weapon's mastery property to the resolved attack.
// active says the attack was made in an encounter; live that the encounter is
// still running after its damage.
func applyMastery(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, weapon srd521.Weapon, mastery string, attack *srd521.AttackReceipt, encounter *combat.Encounter, target *game.MartialTarget, active, live bool, options srd521.WeaponOptions, resized bool, actionID uuid.UUID, dice srd521.Dice) error {
	if mastery == srd521.MasterySap {
		srd521.ApplySap(attack, active)
		if attack.Mastery.Applied && live {
			encounter.Sap(target.ID)
		}
		return nil
	}
	m := srd521.NewMastery(mastery, attack)
	hit := attack.Outcome != "miss"
	name := map[string]string{srd521.MasteryCleave: "Cleave", srd521.MasteryGraze: "Graze", srd521.MasteryPush: "Push", srd521.MasterySlow: "Slow", srd521.MasteryTopple: "Topple", srd521.MasteryVex: "Vex"}[mastery]
	switch {
	case mastery == srd521.MasteryGraze:
		amount := srd521.GrazeDamage(sheet, weapon)
		switch {
		case hit:
			m.Effect = "Graze applies only on a miss."
		case amount == 0:
			m.Effect = "Graze deals no damage: the attack's ability modifier is not positive."
		default:
			hp, taken, _, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: weapon.Damage.Type, Amount: amount}, encounter)
			if err != nil {
				return err
			}
			if active {
				encounter.SetHP(target.ID, hp)
			}
			m.Applied, m.Damage, m.DamageType = true, taken, weapon.Damage.Type
			m.Effect = fmt.Sprintf("Graze: the miss still deals %d %s damage.", taken, weapon.Damage.Type)
		}
	case !hit:
		m.Effect = name + " has no effect on a miss."
	case !active:
		m.Effect = name + " has no effect outside an encounter."
	case mastery == srd521.MasteryCleave:
		// The first creature dropping does not stop Cleave.
		return applyCleave(ctx, tx, campaignID, pc, prepared, sheet, weapon, m, encounter, target, options, resized, actionID, dice)
	case !live:
		m.Effect = name + " has no effect: the creature is down."
	case mastery == srd521.MasteryPush:
		size, err := target.TargetSize()
		if err != nil {
			m.Effect = "Push needs the creature's size: " + err.Error()
			break
		}
		if ok, _ := srd521.PushSizeAllows(encounter.SizeNow(target.ID, size)); !ok {
			m.Effect = "Push moves only a Large or smaller creature."
			break
		}
		if moved := encounter.MasteryPush(srd521.PushFeet); moved > 0 {
			m.Applied = true
			m.Effect = fmt.Sprintf("Push: %s is pushed %d feet straight away from you; the distance is now %d feet.", target.Name, moved, *encounter.Space.DistanceFeet)
		} else {
			m.Effect = "Push: the declared path is blocked, so the creature does not move."
		}
	case mastery == srd521.MasterySlow, mastery == srd521.MasteryVex:
		if attack.Damage+partTaken(attack.TrueStrike)+partTaken(attack.RadiantStrikes)+partTaken(attack.Enlarge)+partTaken(attack.MinorElementals)+partTaken(attack.ColossusSlayer)+partTaken(attack.DivineStrike)+partTaken(attack.PrimalStrike)+attack.WeaponItem.Taken() <= 0 {
			m.Effect = name + " needs the hit to deal damage."
			break
		}
		m.Applied = true
		if mastery == srd521.MasterySlow {
			encounter.MasterySlow(target.ID, pc.ID)
			m.Effect = fmt.Sprintf("Slow: %s's Speed drops by %d feet until the start of your next turn.", target.Name, srd521.SlowFeet)
		} else {
			encounter.Vex(target.ID)
			m.Effect = fmt.Sprintf("Vex: your next attack roll against %s before the end of your next turn has Advantage.", target.Name)
		}
	case mastery == srd521.MasteryTopple:
		foe := encounterActor(encounter, target.ID)
		con, err := target.ConstitutionSave()
		switch {
		case foe == nil:
			return ErrActionRefresh
		case err != nil:
			m.Effect = "Topple needs the creature's Constitution saving throw: " + err.Error() + "."
		case slices.ContainsFunc(target.ConditionImmunities(), func(c string) bool { return strings.EqualFold(c, "prone") }):
			m.Effect = "Topple has no effect: the creature can't be knocked Prone."
		case foe.Prone:
			m.Effect = "Topple has no effect: the creature is already Prone."
		default:
			bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
			if err != nil {
				return err
			}
			m.DC = srd521.ToppleDC(sheet, weapon)
			if m.Save, err = srd521.ResolveTargetSaveOf("constitution", con, foe.SaveConditions(), bless, m.DC, srd521.SavedBy(dice, target.ID.String(), target.Name)); err != nil {
				return err
			}
			if m.Save.Outcome == "failure" {
				m.Applied, foe.Prone = true, true
				m.SourceIDs = append(m.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
				m.Effect = fmt.Sprintf("Topple: %s failed its Constitution saving throw (DC %d) and has the Prone condition.", target.Name, m.DC)
			} else {
				m.Effect = fmt.Sprintf("Topple: %s succeeded on its Constitution saving throw (DC %d).", target.Name, m.DC)
			}
		}
	}
	return nil
}

// applyCunningStrike resolves the chosen Cunning Strike effects, in order,
// after the attack's damage. They happen only when Sneak Attack dealt damage.
func applyCunningStrike(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, attack *srd521.AttackReceipt, effects []string, encounter *combat.Encounter, target *game.MartialTarget, live bool, actionID string, dice srd521.Dice) (*srd521.CunningStrikeReceipt, error) {
	c := srd521.NewCunningStrike(sheet, effects)
	if attack.SneakAttack == nil {
		c.Forgone, c.DC = 0, 0
		c.Note = "Cunning Strike: no Sneak Attack damage, so no effect and no die forgone."
		return c, nil
	}
	if !live {
		c.Note = "Cunning Strike: the creature is down, so the effect does nothing."
		return c, nil
	}
	foe := encounterActor(encounter, target.ID)
	if foe == nil {
		return nil, ErrActionRefresh
	}
	var notes []string
	for _, effect := range effects {
		e := srd521.CunningEffect{Effect: effect}
		if err := cunningEffect(ctx, tx, campaignID, pc, c, &e, encounter, foe, target, actionID, dice); err != nil {
			return nil, err
		}
		c.Effects = append(c.Effects, e)
		c.Applied = c.Applied || e.Applied
		notes = append(notes, e.Note)
	}
	first := c.Effects[0]
	c.Save, c.MovedFeet, c.Note = first.Save, first.MovedFeet, strings.Join(notes, " ")
	return c, nil
}

// cunningTargetSave reads the creature's trusted saving throw modifier for
// ability, or says why it is unknown.
func cunningTargetSave(target *game.MartialTarget, ability string) (int, error) {
	if ability == "constitution" {
		return target.ConstitutionSave()
	}
	saves, err := target.PhysicalSaves()
	if err != nil {
		return 0, err
	}
	return saves[ability], nil
}

// cunningEffect resolves one effect on the creature the hit struck.
func cunningEffect(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, c *srd521.CunningStrikeReceipt, e *srd521.CunningEffect, encounter *combat.Encounter, foe *combat.EncounterActor, target *game.MartialTarget, actionID string, dice srd521.Dice) error {
	label := "Cunning Strike (" + srd521.CunningLabel(e.Effect) + ")"
	if e.Effect == srd521.CunningStealth {
		// No saving throw: the attack roll left Hide in place, and the end of
		// the turn decides whether it stays.
		held := encounter.Active().Hidden != nil && encounter.Active().Hidden.StealthAttack
		if e.Applied = held; held {
			e.Note = label + ": you stay hidden if you end this turn behind Three-Quarters or Total Cover."
		} else {
			e.Note = label + ": you were not hidden, so there is nothing to keep."
		}
		return nil
	}
	if e.Effect == srd521.CunningWithdraw {
		// Move as far as half the Speed and the declared path allow.
		for feet := encounter.HalfSpeedFeet(); feet >= 5; feet -= 5 {
			if encounter.FreeMove(combat.EncounterRetreat, feet, label) == nil {
				e.Applied, e.MovedFeet = true, feet
				break
			}
		}
		if e.Applied {
			e.Note = fmt.Sprintf("%s: you move %d feet away without provoking Opportunity Attacks; the distance is now %d feet.", label, e.MovedFeet, *encounter.Space.DistanceFeet)
		} else {
			e.Note = label + ": you can't move away now."
		}
		return nil
	}
	ability := srd521.CunningSave(e.Effect)
	if ability == "" {
		return ErrActionRefresh
	}
	// The condition a failed save would give, which an immune creature can't have.
	condition := map[string]string{srd521.CunningTrip: "prone", srd521.CunningPoison: "poisoned", srd521.CunningKnockOut: "unconscious", srd521.CunningObscure: "blinded"}[e.Effect]
	switch {
	case e.Effect == srd521.CunningTrip:
		size, err := target.TargetSize()
		switch {
		case err != nil:
			e.Note = label + " needs the creature's size: " + err.Error()
			return nil
		case !slices.Contains([]string{"tiny", "small", "medium", "large"}, encounter.SizeNow(target.ID, size)):
			e.Note = label + " works only on a Large or smaller creature."
			return nil
		case foe.Prone:
			e.Note = label + " has no effect: the creature is already Prone."
			return nil
		}
	}
	modifier, err := cunningTargetSave(target, ability)
	switch {
	case err != nil:
		e.Note = fmt.Sprintf("%s needs the creature's %s saving throw: %s.", label, ability, strings.TrimSuffix(err.Error(), "."))
		return nil
	case condition != "" && slices.ContainsFunc(target.ConditionImmunities(), func(n string) bool { return strings.EqualFold(n, condition) }):
		e.Note = fmt.Sprintf("%s has no effect: the creature can't have the %s condition.", label, condition)
		return nil
	}
	bless, err := rollBlessCast(ctx, tx, campaignID, target.ID, encounter)
	if err != nil {
		return err
	}
	if e.Save, err = srd521.ResolveTargetSaveOf(ability, modifier, foe.SaveConditions(), bless, c.DC, srd521.SavedBy(dice, target.ID.String(), target.Name)); err != nil {
		return err
	}
	if e.Save.Outcome != "failure" {
		e.Note = fmt.Sprintf("%s: %s succeeded on its %s saving throw (DC %d).", label, target.Name, ability, c.DC)
		return nil
	}
	fail := fmt.Sprintf("%s: %s failed its %s saving throw (DC %d)", label, target.Name, ability, c.DC)
	id := actionID + ":" + e.Effect
	switch e.Effect {
	case srd521.CunningTrip:
		e.Applied, foe.Prone = true, true
		e.Note = fail + " and has the Prone condition."
	case srd521.CunningDaze:
		encounter.AddTurnEffect(combat.TurnEffect{ID: id, Kind: combat.TurnEffectDaze, Spell: label, CasterID: pc.ID, TargetID: target.ID, At: combat.TurnStart}, 1)
		e.Applied = true
		e.Note = fail + ": on its next turn it can do only one of moving, taking an action or taking a Bonus Action."
	case srd521.CunningObscure:
		instance := srd521.ConditionInstance{ID: "cunning-obscure:" + actionID, Condition: srd521.ConditionBlinded, Source: srd521.CunningObscureSource}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
		if err != nil {
			return err
		}
		if !applied.Applied {
			e.Note = label + " has no effect: the creature can't have the blinded condition."
			return nil
		}
		encounter.AddTimed(combat.TimedCondition{HolderID: target.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: target.ID})
		e.Applied = true
		e.Note = fail + " and has the Blinded condition until the end of its next turn."
	case srd521.CunningPoison, srd521.CunningKnockOut:
		source, kind, name := srd521.CunningPoisonSource, combat.TurnEffectPoison, srd521.ConditionPoisoned
		if e.Effect == srd521.CunningKnockOut {
			source, kind, name = srd521.CunningKnockOutSource, combat.TurnEffectKnockOut, srd521.ConditionUnconscious
		}
		instance := srd521.ConditionInstance{ID: "cunning-" + e.Effect + ":" + actionID, Condition: name, Source: source}
		// An Unconscious creature is Prone, and stays so when the condition ends.
		wasProne := foe.Prone
		if e.Effect == srd521.CunningKnockOut {
			foe.Prone = true
		}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, target.ID, encounter, instance, dice)
		if err != nil {
			return err
		}
		if !applied.Applied {
			foe.Prone = wasProne
			e.Note = fmt.Sprintf("%s has no effect: the creature can't have the %s condition.", label, name)
			return nil
		}
		// The instance and its end-of-turn save live 1 minute, which is 10 rounds.
		encounter.StartAffliction(combat.Affliction{CastID: id, Spell: label, CasterID: pc.ID, TargetID: target.ID, InstanceID: instance.ID, Source: instance.Source}, srd521.CunningStrikeSeconds/6)
		encounter.AddTurnEffect(combat.TurnEffect{ID: id, Kind: kind, Spell: label, CasterID: pc.ID, TargetID: target.ID, At: combat.TurnEnd, Ability: ability, DC: c.DC, Amount: modifier, Choice: instance.ID}, srd521.CunningStrikeSeconds/6)
		e.Applied = true
		e.Note = fail + " and has the " + name + " condition for 1 minute"
		if e.Effect == srd521.CunningKnockOut {
			e.Note += " or until it takes damage"
		}
		e.Note += ", saving again at the end of each of its turns."
	}
	if e.Applied && condition != "" {
		c.SourceIDs = append(c.SourceIDs, "srd-5.2.1:content/rules-glossary/"+condition)
	}
	return nil
}

// partTaken is what a separate damage part dealt, or 0.
func partTaken(part *srd521.ExtraDamage) int {
	if part == nil {
		return 0
	}
	return part.Taken
}

// resolveSavageChoice settles the player's open Savage Attacker window with the
// roll the entry names, then carries the hit through the rest of the attack.
// The attack and its action were spent when the window opened.
func resolveSavageChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.AttackReceipt, string, error) {
	if encounter == nil {
		return nil, "", ErrActionRefresh
	}
	window := encounter.SavageWindowOpen()
	if window == nil || request.TargetID != uuid.Nil {
		return nil, "", ErrActionRefresh
	}
	weapon, known := srd521.LookupWeapon(window.Weapon)
	_, options, ok := srd521.ParseWeaponEntry(window.Entry)
	weapon = srd521.AttackWeapon(weapon, options)
	target := preparedTarget(prepared, window.TargetID)
	if !known || !ok || target == nil || srd521.ChooseSavageAttacker(window.Attack, srd521.SavageChoiceNumber(request.Intent.EntryID)) != nil {
		return nil, "", ErrActionRefresh
	}
	if window.MartialArts {
		weapon = srd521.MonkAttack(sheet, weapon)
	}
	if window.Shillelagh {
		weapon = srd521.ShillelaghAttack(weapon, pc.Level, options.Force)
	}
	if options.Sacred {
		weapon.Damage.Type = "radiant"
	}
	encounter.CloseSavage()
	prepared.PoisonersKit, prepared.PactWeapon, prepared.MartialArts, prepared.Shillelagh = window.PoisonersKit, window.PactWeapon, window.MartialArts, window.Shillelagh
	attack, text, err := finishWeaponAttack(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, target, window.Entry, weapon, options, window.Attack, dice)
	if err != nil {
		return nil, "", err
	}
	chosen := window.Attack.SavageAttacker
	return attack, fmt.Sprintf("Savage Attacker: you rolled %s and %s and use the %s roll. %s", joinFaces(chosen.Rolls[0].Dice), joinFaces(chosen.Rolls[1].Dice), map[int]string{1: "first", 2: "second"}[chosen.Chosen], text), nil
}

// spendWeaponGear takes the gear the attack used: a thrown weapon leaves the
// hand for the rest of the encounter (outside one it is picked up at once), and
// a weapon with ammunition spends one piece, eligible for a later
// one-minute battlefield search. The preview read the stacks under the same lock.
func spendWeaponGear(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, item string, weapon srd521.Weapon, prepared *game.StoredAction, encounter *combat.Encounter, active bool) error {
	actorID := pc.ID
	if weapon.Thrown && !active {
		if err := game.LetGo(ctx, tx, campaignID, actorID, item, 1); err != nil {
			return err
		}
	}
	if weapon.Thrown && active {
		id, err := uuid.Parse(item)
		if err != nil {
			return ErrActionRefresh
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{`+game.ThrownKey+`}',to_jsonb(COALESCE((properties->>'`+game.ThrownKey+`')::int,0)+1)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>COALESCE((properties->>'`+game.ThrownKey+`')::int,0)`, id, campaignID, actorID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
	}
	if ammo := prepared.Ammo; ammo != nil {
		var tag interface{ RowsAffected() int64 }
		var err error
		if active {
			if encounter == nil || encounter.ID == uuid.Nil || pc.CurrentLocationID == nil {
				return ErrActionRefresh
			}
			// A pre-upgrade unbound spend count completes in legacy mode; new
			// expenditures always name their encounter and actual battlefield.
			tag, err = tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,properties=CASE
    WHEN properties ? '`+game.ExpendedKey+`' AND NOT properties ? '`+srd521.AmmoEncounterKey+`' THEN jsonb_set(properties,'{`+game.ExpendedKey+`}',to_jsonb((properties->>'`+game.ExpendedKey+`')::int+1))
    ELSE properties||jsonb_build_object('`+game.ExpendedKey+`',CASE WHEN properties->>'`+srd521.AmmoEncounterKey+`'=$5 THEN COALESCE((properties->>'`+game.ExpendedKey+`')::int,0)+1 ELSE 1 END,'`+srd521.AmmoEncounterKey+`',$5::text,'`+srd521.AmmoLocationKey+`',$6::text) END, updated_at=clock_timestamp()
    WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>0 AND (COALESCE(properties->>'`+srd521.AmmoEncounterKey+`','')<>$5 OR properties->>'`+srd521.AmmoLocationKey+`'=$6)`, ammo.ItemID, campaignID, actorID, ammo.Quantity, encounter.ID.String(), pc.CurrentLocationID.String())
		} else {
			tag, err = tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>0`, ammo.ItemID, campaignID, actorID, ammo.Quantity)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
	}
	return nil
}

// holdItem takes a weapon an attack drew in hand.
func holdItem(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, item string) error {
	id, err := uuid.Parse(item)
	if err != nil {
		return ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET equipped=true,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND NOT equipped AND quantity>0`, id, campaignID, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return leaveContainer(ctx, tx, campaignID, actorID, id)
}

// recoverWeaponGear returns thrown weapons to each participant and preserves
// only the explicitly legacy unbound expenditure behavior. New ammunition is
// recovered by the authorized one-minute battlefield search. A character whom
// magic took out of the fight leaves all of it behind.
func recoverWeaponGear(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) (bool, error) {
	var actors []uuid.UUID
	for _, a := range encounter.Actors {
		if a.Player {
			if err := game.PickedUp(ctx, tx, campaignID, a.ID); err != nil {
				return false, err
			}
			actors = append(actors, a.ID)
		}
	}
	if encounter.Departed {
		tag, err := tx.Exec(ctx, `UPDATE items SET quantity=GREATEST(quantity-COALESCE((properties->>'`+game.ThrownKey+`')::int,0),0),equipped=equipped AND quantity>COALESCE((properties->>'`+game.ThrownKey+`')::int,0),properties=CASE WHEN NOT properties ? '`+srd521.AmmoEncounterKey+`' THEN properties-'`+game.ExpendedKey+`'-'`+game.ThrownKey+`' ELSE properties-'`+game.ThrownKey+`' END,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=ANY($2::uuid[]) AND (properties ? '`+game.ThrownKey+`' OR (properties ? '`+game.ExpendedKey+`' AND NOT properties ? '`+srd521.AmmoEncounterKey+`'))`, campaignID, actors)
		return tag.RowsAffected() > 0, err
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity+CASE WHEN NOT properties ? '`+srd521.AmmoEncounterKey+`' THEN COALESCE((properties->>'`+game.ExpendedKey+`')::int,0)/2 ELSE 0 END,properties=CASE WHEN NOT properties ? '`+srd521.AmmoEncounterKey+`' THEN properties-'`+game.ExpendedKey+`'-'`+game.ThrownKey+`' ELSE properties-'`+game.ThrownKey+`' END,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=ANY($2::uuid[]) AND (properties ? '`+game.ThrownKey+`' OR (properties ? '`+game.ExpendedKey+`' AND NOT properties ? '`+srd521.AmmoEncounterKey+`'))`, campaignID, actors)
	return tag.RowsAffected() > 0, err
}

// overwhelmingNote says what Overwhelming Strike added to a hit, or "".
func overwhelmingNote(attack *srd521.AttackReceipt) string {
	os := attack.Overwhelming
	if os == nil {
		return ""
	}
	return fmt.Sprintf(" Overwhelming Strike adds %d %s damage; it takes %d.", os.Damage, os.DamageType, os.Taken)
}
