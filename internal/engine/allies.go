package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Allies and foes fighting each other (docs/multi-creature-encounters.md).
// An ally goes to a foe and attacks it; a foe that is not within 5 feet of the
// player attacks an ally within 5 feet of it. Each uses its
// declared stat block's action against the other's Armor Class. Edda keeps no
// ruling of cover between two NPCs, so only the Half Cover of Nature's
// Sanctuary and Smite of Protection applies. A foe beast's Pack
// Tactics reads another foe ruled within 5 feet of its target.

// creatureArmorClass is a stat block's Armor Class; the unarmored fixture
// creature has 10.
func creatureArmorClass(facts combat.FoeFacts) (int, error) {
	switch {
	case facts.Horse != nil:
		m, err := facts.Horse.Record()
		return m.AC, err
	case facts.Bandit != nil:
		m, _, err := facts.Bandit.Record()
		return m.AC, err
	case facts.Beast != nil:
		m, err := facts.Beast.Pinned()
		return m.AC, err
	case facts.Summon != nil:
		m, err := facts.Summon.Record()
		return m.AC, err
	case facts.Foe != nil:
		m, err := facts.Foe.Record()
		return m.AC, err
	}
	return 10, nil
}

// npcMelee says that attack id of a creature with these facts is a melee attack.
func npcMelee(facts combat.FoeFacts, id string) bool {
	return id != srd521.InsectWeb && (facts.Bandit == nil || meleeFoeAttack(facts.Bandit))
}

// npcAlly is how a sequence treats a hit on the player's invested familiar.
// offer lets it wait for the player's Reaction; from and waiting resume at the
// hit that waited, halved when resist is set. run is the turn it is part of, which
// tells of a Wight's Life Drain; without one a Wight only uses its Sword.
type npcAlly struct {
	run     *emanationRun
	offer   bool
	from    int
	waiting *srd521.AttackReceipt
	resist  bool
}

// npcDefence is what a creature has against another one's attack now, and its Armor
// Class.
func npcDefence(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, target uuid.UUID) (*combat.FoeFacts, int, error) {
	facts := encounter.AllyFacts(target)
	if facts == nil {
		bandit, beast := encounter.FoeProfile(target)
		facts = &combat.FoeFacts{Bandit: bandit, Beast: beast, Foe: encounter.RosterOf(target)}
	}
	ac, err := creatureArmorClass(*facts)
	if err != nil {
		return nil, 0, ErrActionRefresh
	}
	change, err := spellArmor(ctx, tx, campaignID, encounter, target)
	if err != nil {
		return nil, 0, err
	}
	return facts, ac + change + combat.Space{Cover: encounter.CoverOf(target, "none")}.CoverBonus(), nil
}

// spellArmor is what spells add to a creature's Armor Class now: 2 for Shield of
// Faith, and 2 less for Slow.
func spellArmor(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, target uuid.UUID) (int, error) {
	now, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return 0, err
	}
	faith, err := game.ReadFaithEffect(ctx, tx, campaignID, target, now)
	if err != nil {
		return 0, err
	}
	change := -encounter.ArmorPenalty(target)
	if faith != nil {
		change += srd521.FaithACTerm().Value
	}
	if glow := encounter.GlowOn(target); glow != nil {
		change += glow.Bonus
	}
	return change, nil
}

// npcSequence makes attacker's whole action against target, a creature ruled
// within 5 feet of it, with the stat block in facts, or one attack of it when one is
// set. Each hit damages the target at once; the sequence stops when it drops. A
// Sundering Blow on the target adds to the first roll. A summoned target's stat block
// changes the damage it takes, and a Dodging one gives the roll Disadvantage.
func npcSequence(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker uuid.UUID, facts combat.FoeFacts, target uuid.UUID, one bool, ally npcAlly, dice srd521.Dice) ([]*srd521.AttackReceipt, error) {
	receipts := []*srd521.AttackReceipt{}
	if encounter.Disarmed(attacker) {
		return receipts, nil
	}
	if err := game.MarkSpellInvisible(ctx, tx, campaignID, encounter); err != nil {
		return nil, err
	}
	// A wisp of cloud can't attack (Wind Walk).
	if a := encounterActor(encounter, attacker); a != nil && a.Wards.Cloud != "" {
		return receipts, nil
	}
	attacks := []string{""}
	if facts.Beast != nil {
		_, actions, err := facts.Beast.Record()
		if err != nil {
			return nil, ErrActionRefresh
		}
		attacks = attacks[:0]
		for _, a := range actions {
			attacks = append(attacks, a.ID)
		}
	}
	// A roster foe strikes with its first melee attack whose save rider can
	// add something against this target, else its last melee attack.
	if facts.Foe != nil {
		attacks = attacks[:0]
		var held srd521.Conditions
		if t := encounterActor(encounter, target); t != nil {
			held = t.Conditions
		}
		if id := combat.MeleeAttackOn(facts.Foe, npcType(encounter, target), held); id != "" {
			attacks = facts.Foe.ActionSequence(id, ally.run != nil && drainable(encounter, *facts.Foe, target))
		}
	}
	// A familiar shoots at a foe out of its reach.
	shot, feet := familiarShot(encounter, facts, attacker, target)
	if shot != "" && facts.Foe != nil {
		attacks = facts.Foe.ActionSequence(shot, false)
	}
	// A giant spider has its webs for a foe out of its reach.
	if facts.Summon != nil && facts.Summon.Insect() {
		attacks = facts.Summon.InsectAttacks(insectAttack(encounter, attacker, target))
	}
	if facts.Summon != nil && facts.Summon.Draconic() {
		attacks = facts.Summon.Rends()
	}
	if (one || encounter.Slowed(attacker)) && len(attacks) > 1 {
		attacks = attacks[:1]
	}
	acting := encounter.Active().ID == attacker
	if acting {
		attacks = encounter.WithFollow(attacks)
	}
	shape := encounter.ShapeOf(attacker)
	for i := ally.from; i < len(attacks); i++ {
		id := attacks[i]
		a, t := encounterActor(encounter, attacker), encounterActor(encounter, target)
		if a == nil || t == nil || t.HP <= 0 || encounter.Status != "active" || encounter.ShapeOf(attacker) != shape || acting && encounter.Budget.Reshaped {
			break
		}
		// Life Drain is a saving throw, not an attack roll.
		if id == srd521.WightLifeDrain && facts.Foe != nil && facts.Foe.Slug == srd521.FoeWight {
			if err := ally.run.drainCreature(ctx, encounter, a, t, *facts.Foe); err != nil {
				return nil, err
			}
			continue
		}
		targetFacts, ac, err := npcDefence(ctx, tx, campaignID, encounter, target)
		if err != nil {
			return nil, err
		}
		var attack *srd521.AttackReceipt
		if i == ally.from && ally.waiting != nil {
			attack = ally.waiting
		} else {
			if formSkips(encounter, facts.Foe, attacker, target, id, feet) {
				continue
			}
			var body srd521.StruckCreature
			if encounter.BodyOf(attacker) != nil {
				if body, err = struck(ctx, tx, campaignID, encounter, attacker, target); err != nil {
					return nil, err
				}
			}
			if attack, err = rollNPCAttack(ctx, tx, campaignID, encounter, attacker, target, facts, id, ac, body, dice); err != nil {
				return nil, err
			}
			if ally.offer && wardOffered(encounter, targetFacts.Summon, attack) {
				encounter.Reaction.Pending = &combat.ReactionTrigger{ID: uuid.New(), TargetID: attacker, SpaceRevision: encounter.Space.Revision, FamiliarWard: &combat.FamiliarWardTrigger{Attack: attack, Index: i, Ally: target}}
				return receipts, nil
			}
			if ally.offer {
				if waits, err := arrowOffered(ctx, tx, campaignID, encounter, target, attack); err != nil {
					return nil, err
				} else if waits {
					encounter.Reaction.Pending = &combat.ReactionTrigger{ID: uuid.New(), TargetID: attacker, SpaceRevision: encounter.Space.Revision, FamiliarWard: &combat.FamiliarWardTrigger{Attack: attack, Index: i, Ally: target, Shield: true}}
					return receipts, nil
				}
			}
		}
		if ally.resist && i == ally.from {
			wardResistance(targetFacts.Summon, attack)
		}
		if attack.Outcome != "miss" {
			watch := watchHit(encounter, target, attack)
			var hp int
			if (targetFacts.Summon == nil || targetFacts.Summon.Roster() != nil) && targetFacts.Foe != nil && len(attack.FoeExtra) > 0 {
				hp, err = settleNPCMixedHit(ctx, tx, campaignID, target, encounter, attack)
				if err != nil {
					return nil, err
				}
			} else {
				amount, err := summonDamage(targetFacts.Summon, t.HP, attack, srd521.SavedBy(dice, t.ID.String(), t.Name))
				if err != nil {
					return nil, err
				}
				// An ally's or a summon's blow is not the player's own, so it is
				// not tracked for Dark One's Blessing.
				var taken int
				var resisted *srd521.ResistanceReceipt
				hp, taken, resisted, err = damageCreature(withSummonTraits(withoutKillTracking(ctx)), tx, campaignID, target, srd521.DamagePart{Type: attack.DamageType, Amount: amount}, encounter)
				if err != nil {
					return nil, err
				}
				attack.Damage, attack.Resistance = taken, resisted
				// A roster foe's further damage parts hit the same creature.
				for _, part := range attack.FoeExtra {
					if hp <= 0 {
						break
					}
					var more int
					if hp, more, _, err = damageCreature(withoutKillTracking(ctx), tx, campaignID, target, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
						return nil, err
					}
					attack.Damage += more
				}
			}
			encounter.SetHP(target, hp)
			if attack.SaveRider != nil && facts.Foe != nil {
				if err := foeRider(ctx, tx, campaignID, encounter, attacker, *facts.Foe, id, t, attack, hp, dice); err != nil {
					return nil, err
				}
			}
			if facts.Foe.TurnsToDust(id) {
				if err := npcRottingFist(ctx, tx, campaignID, encounter, target, hp, attack); err != nil {
					return nil, err
				}
			}
			if err := applyQuasitRend(ctx, tx, campaignID, encounter, attacker, target, id, attack, dice); err != nil {
				return nil, err
			}
			if err := applySpriteBow(ctx, tx, campaignID, encounter, attacker, target, id, attack, dice); err != nil {
				return nil, err
			}
			if attack.Condition == srd521.InsectWebbed {
				if hp > 0 {
					encounter.Web(target, attacker)
				} else {
					attack.Condition = ""
				}
			}
			follow, err := applyFormHit(ctx, tx, campaignID, encounter, attacker, target, id, attack, dice)
			if err != nil {
				return nil, err
			}
			attacks = append(attacks, follow...)
			// A roster foe's attack was chosen as a melee one, but for a familiar's shot.
			if err := holyAuraRebuke(ctx, tx, campaignID, encounter, dice, a, t, attack, npcMelee(facts, id) && shot == ""); err != nil {
				return nil, err
			}
			if err := watch.noteHit(ctx, tx, campaignID, encounter, attacker, attack, ac); err != nil {
				return nil, err
			}
		} else {
			attack.Damage = 0
		}
		receipts = append(receipts, attack)
	}
	return receipts, nil
}

// rollNPCAttack rolls one attack of a creature's action against another
// creature, spending whatever the roll uses up. ac is the target's Armor
// Class, and body what the attacker's stat block asks about it.
func rollNPCAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker, target uuid.UUID, facts combat.FoeFacts, id string, ac int, body srd521.StruckCreature, dice srd521.Dice) (*srd521.AttackReceipt, error) {
	t := encounterActor(encounter, target)
	a := encounterActor(encounter, attacker)
	shot, feet := familiarShot(encounter, facts, attacker, target)
	if shot != "" && facts.Bandit != nil {
		drawn := *facts.Bandit
		drawn.ActionID = shot
		facts.Bandit = &drawn
	}
	near := shot == "" && (facts.Summon == nil || !facts.Summon.Insect() && !facts.Summon.Draconic() || encounter.InReach(attacker, target, 5))
	conditions, err := encounter.NPCAttack(attacker, target, near)
	if err != nil {
		return nil, ErrActionRefresh
	}
	incoming := srd521.IncomingAttack{Advantage: conditions.Advantage, Disadvantage: conditions.Disadvantage, CriticalOnHit: conditions.CriticalOnHit, Sundering: encounter.TakeSundering(target, attacker), Struck: body}
	if !t.Player {
		incoming.By = srd521.Roller{ID: attacker.String(), Name: a.Name, Target: t.Name}
	}
	if incoming.AttackerBless, err = rollBlessCast(ctx, tx, campaignID, attacker, encounter); err != nil {
		return nil, err
	}
	if incoming.Held, err = heldDie(ctx, tx, campaignID, attacker, encounter); err != nil {
		return nil, err
	}
	incoming.Advantage = append(incoming.Advantage, encounter.AdvantageAgainst(target, attacker).Labels...)
	mock := encounter.TakeMock(attacker)
	if mock != "" {
		incoming.Disadvantage = append(incoming.Disadvantage, mock)
	}
	encounter.SpendAdvantageAgainst(target, attacker)
	if encounter.Haunted(attacker) {
		incoming.Disadvantage = append(incoming.Disadvantage, srd521.PhantasmalDisadvantage)
	}
	if encounter.Seared(attacker) {
		incoming.Disadvantage = append(incoming.Disadvantage, srd521.HeatMetalDisadvantage)
	}
	if label := encounter.AllyDodge(target, attacker); label != "" {
		incoming.Disadvantage = append(incoming.Disadvantage, label)
	}
	circled := encounter.CircleAgainst(attacker, target)
	if circled {
		incoming.Disadvantage = append(incoming.Disadvantage, srd521.MagicCircleDisadvantage)
	}
	warded := t.Wards.AttackDisadvantage()
	incoming.Disadvantage = append(incoming.Disadvantage, warded...)
	strength := facts.Summon == nil
	switch {
	case facts.Bandit != nil:
		strength = srd521.BanditStrengthAttack(*facts.Bandit)
	case facts.Beast != nil:
		strength = srd521.BeastStrengthAttack(*facts.Beast, id)
	case facts.Foe != nil:
		strength = srd521.FoeStrengthAttack(*facts.Foe, id)
	}
	if facts.Beast != nil && facts.Beast.PackTactics() && encounter.Beset(attacker, target) {
		reason := combat.PackTacticsReason
		if a.Ally {
			reason = combat.AllyPackTacticsReason
		}
		incoming.Advantage = append(incoming.Advantage, reason)
	}
	foeRollEffects(encounter, attacker, strength, &incoming)
	waterHinders(encounter, attacker, facts.Bandit, facts.Foe, id, &incoming)
	if encounter.SunlightSensitive(attacker) {
		incoming.Disadvantage = append(incoming.Disadvantage, srd521.SunlightSensitivityDisadvantage)
	}
	var attack *srd521.AttackReceipt
	switch {
	case facts.Horse != nil:
		m, recordErr := facts.Horse.Record()
		if recordErr != nil {
			return nil, ErrActionRefresh
		}
		attack, err = srd521.ResolveFormAttack(srd521.FormProfile{Form: srd521.RidingHorseForm, Version: facts.Horse.Form.Revision, ActionID: m.Actions[0].ID}, ac, incoming, dice)
	case facts.Bandit != nil:
		if facts.Bandit.ActionID == "light-crossbow" && shot == "" {
			incoming.Disadvantage = append(incoming.Disadvantage, "ranged attack within 5 feet of a foe")
		}
		attack, err = srd521.ResolveBanditAttackAgainst(*facts.Bandit, ac, incoming, dice)
	// A summon Create Undead made attacks with its roster stat block.
	case facts.Foe != nil:
		attack, err = srd521.ResolveFoeAttack(*facts.Foe, id, ac, feet, incoming, dice)
	case facts.Summon != nil && facts.Summon.Insect():
		attack, err = srd521.ResolveInsectAttack(*facts.Summon, id, ac, incoming, dice)
	case facts.Summon != nil:
		attack, err = srd521.ResolveSummonAttack(*facts.Summon, ac, incoming, dice)
	case facts.Beast != nil:
		attack, err = srd521.ResolveBeastAttack(*facts.Beast, srd521.BeastAttack{ActionID: id, ArmorClass: ac, Advantage: incoming.Advantage, Disadvantage: incoming.Disadvantage, TargetProne: t.IsProne(), CriticalOnHit: incoming.CriticalOnHit, AttackerBless: incoming.AttackerBless, AttackerBane: incoming.AttackerBane, Held: incoming.Held, Sundering: incoming.Sundering, By: incoming.By}, dice)
	default:
		attack, err = srd521.ResolveFixtureUnarmedAgainst(ac, incoming, dice)
	}
	if err != nil {
		return nil, err
	}
	// Its attack roll ends the attacker's Invisibility.
	encounter.RevealFoe(attacker)
	if encounter.Active().ID == attacker {
		encounter.EndRun()
	}
	if err := alterDamage(encounter, attacker, attack, dice); err != nil {
		return nil, err
	}
	if facts.Summon != nil {
		facts.Summon.Turned(attack)
	}
	attack.SourceIDs = append(attack.SourceIDs, conditions.SourceIDs...)
	attack.CiteWater()
	if circled {
		attack.SourceIDs = append(attack.SourceIDs, srd521.SourceID(srd521.MagicCircleSpell))
	}
	for _, label := range warded {
		attack.SourceIDs = append(attack.SourceIDs, srd521.WardSource(label))
	}
	if mock != "" {
		attack.SourceIDs = append(attack.SourceIDs, srd521.ViciousMockerySource)
	}
	attack.TargetID, attack.Target = target.String(), t.Name
	if shot != "" || facts.Bandit != nil && facts.Bandit.ActionID == "light-crossbow" {
		attack.Missile = srd521.MissileOf(attack.Weapon)
	}
	if attack.Condition == "prone-applied" && !t.FallProne() {
		attack.Condition = "prone-immune"
	}
	return attack, nil
}

// familiarShot is the ranged attack that a familiar or a foe makes at an enemy that is not beside it,
// and how far away that one is, or "" and 5 feet.
func familiarShot(encounter *combat.Encounter, facts combat.FoeFacts, attacker, target uuid.UUID) (string, int) {
	if facts.Foe != nil && facts.Summon != nil && facts.Summon.Familiar() || (facts.Foe != nil || facts.Bandit != nil) && encounter.IsFoe(attacker) {
		if shot, feet := encounter.ShotAt(attacker, target); shot != "" {
			return shot, feet
		}
	}
	return "", 5
}

// wardOffered reports a hit on the player's invested familiar that the
// player's Reaction can give Resistance against.
func wardOffered(encounter *combat.Encounter, s *srd521.Summon, attack *srd521.AttackReceipt) bool {
	if s == nil || !s.Familiar() || s.Investment == "" || attack.Outcome == "miss" || encounter.Reaction == nil || !encounter.Reaction.Available || encounter.Space == nil {
		return false
	}
	if !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool {
		return a.Player && a.ID.String() == s.CasterID && a.HP > 0 && !a.IsIncapacitated() && a.Wards.Cloud == ""
	}) {
		return false
	}
	// Resistance has nothing to halve when the stat block already resists or
	// ignores every part. It comes before a Vulnerability.
	for _, part := range append([]srd521.DamagePart{{Type: attack.DamageType, Amount: attack.Damage}}, extraParts(attack)...) {
		if part.Amount > 0 && s.FamiliarTakes(part.Type, 100) >= 100 {
			return true
		}
	}
	return false
}

// wardResistance halves each part of the hit the familiar's stat block does
// not already resist or ignore: Resistance doesn't stack.
func wardResistance(s *srd521.Summon, attack *srd521.AttackReceipt) {
	if s == nil {
		return
	}
	halve := func(kind string, amount int) int {
		if s.FamiliarTakes(kind, 100) >= 100 {
			return amount / 2
		}
		return amount
	}
	attack.Damage = halve(attack.DamageType, attack.Damage)
	for i := range attack.FoeExtra {
		attack.FoeExtra[i].Damage = halve(attack.FoeExtra[i].DamageType, attack.FoeExtra[i].Damage)
	}
	attack.Defense = "Resistance from Investment of the Chain Master: halved"
}

// resumeFoeOnAlly settles the hit that waited on the familiar and goes on with
// the rest of the foe's action against it.
func resumeFoeOnAlly(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, run *emanationRun, ward *combat.FamiliarWardTrigger, resist bool, dice srd521.Dice) ([]*srd521.AttackReceipt, error) {
	foe := encounter.Active()
	facts := combat.FoeFacts{Space: encounter.Space, Bandit: encounter.Bandit, Beast: encounter.Beast, Foe: encounter.Foe}
	return npcSequence(ctx, tx, campaignID, encounter, foe.ID, facts, ward.Ally, false, npcAlly{run: run, offer: true, from: ward.Index, waiting: ward.Attack, resist: resist}, dice)
}

// settleNPCMixedHit is settleMixedHit for a hit that isn't the player's, which does not
// trigger its Dark One's Blessing.
func settleNPCMixedHit(ctx context.Context, tx pgx.Tx, campaign, target uuid.UUID, encounter *combat.Encounter, attack *srd521.AttackReceipt) (int, error) {
	return settleMixedHit(withCriticalHit(withoutKillTracking(ctx), attack.Outcome == "critical-hit"), tx, campaign, target, encounter, attack)
}

// settleMixedHit applies the typed parts of one roster hit to a creature with a
// roster stat block. Mitigation stays type-specific, but HP, death and Undead Fortitude
// settle once. A later attack or delayed effect still owns its own occurrence.
func settleMixedHit(ctx context.Context, tx pgx.Tx, campaign, target uuid.UUID, encounter *combat.Encounter, attack *srd521.AttackReceipt) (int, error) {
	victim, err := readCreatureDamageTarget(ctx, tx, campaign, target, encounter)
	if err != nil {
		return 0, err
	}
	parts := append([]srd521.DamagePart{{Type: attack.DamageType, Amount: attack.Damage}}, extraParts(attack)...)
	total, before := 0, 0
	kind := ""
	var resistance *srd521.ResistanceReceipt
	for _, part := range parts {
		taken, applied, err := victim.mitigate(ctx, tx, campaign, target, part, encounter)
		if err != nil {
			return 0, err
		}
		total += taken
		if taken > 0 && (kind == "" || part.Type == "radiant") {
			kind = part.Type
		}
		if applied == nil {
			before += taken
			continue
		}
		before += applied.Before
		if resistance == nil {
			resistance = applied
		} else {
			resistance.Applied = append(resistance.Applied, applied.Applied...)
			resistance.Reason = strings.TrimSpace(resistance.Reason + " " + applied.Reason)
			resistance.OilExtra += applied.OilExtra
			for _, id := range applied.SourceIDs {
				if !slices.Contains(resistance.SourceIDs, id) {
					resistance.SourceIDs = append(resistance.SourceIDs, id)
				}
			}
		}
	}
	if resistance != nil {
		resistance.Before, resistance.After = before, total
	}
	hp, taken, err := victim.commit(ctx, tx, campaign, target, kind, total, encounter)
	if err != nil {
		return 0, err
	}
	attack.Damage, attack.Resistance = taken, resistance
	return hp, nil
}

// resolveAllyTurn runs the active ally's turn: it attacks a foe within 5 feet of it, or
// goes to the nearest one first. It returns the attacks, how it got there and a note for a
// turn without an attack.
func resolveAllyTurn(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice, emanation *emanationRun) ([]*srd521.AttackReceipt, string, string, error) {
	ally := encounter.Active()
	receipts := []*srd521.AttackReceipt{}
	way, note, tended := "", "", ""
	if !ally.IsIncapacitated() && !ally.CantTakeActions() {
		if dug, err := emanation.digsOut(ctx, encounter); err != nil {
			return nil, "", "", err
		} else if dug {
			return receipts, "", "", emanation.endTurn(ctx, encounter)
		}
		if threw, err := emanation.allyThrows(ctx, encounter); err != nil {
			return nil, "", "", err
		} else if threw {
			return receipts, "", "", emanation.endTurn(ctx, encounter)
		}
		told, done, err := emanation.companionTends(ctx, encounter)
		if err != nil {
			return nil, "", "", err
		}
		if tended = told; done || !canStillAct(encounter, ally) {
			return receipts, tended, "", emanation.endTurn(ctx, encounter)
		}
	}
	switch {
	case ally.IsIncapacitated() || ally.CantTakeActions():
		note = " " + ally.Name + " can't act and holds its turn."
	case encounter.Budget.Commanded == srd521.ConfusionIdle:
		// Calm Emotions made it Indifferent, which its turn's start told.
	case encounter.WakeByAlly(ally.ID):
		note = " " + ally.Name + " takes an action to wake you."
	case ally.Foe != nil && ally.Foe.Summon != nil && !ally.IsSteed() && !ally.Foe.Summon.Attacks():
		var acted bool
		var err error
		if way, note, acted, err = emanation.familiarObeys(ctx, encounter, ally); err != nil {
			return nil, "", "", err
		}
		if acted || !canStillAct(encounter, ally) {
			break
		}
		// A raised undead with no command, or told to, dodges, as does a
		// familiar with none.
		if err := encounter.Spend(ally.ID, combat.EncounterDodge); err != nil {
			return nil, "", "", ErrActionRefresh
		}
		note += " " + ally.Name + " takes the Dodge action."
	default:
		foe := steedQuarry(encounter, ally, encounter.EngagedFoe(ally.ID))
		if foe == nil {
			foe = webQuarry(encounter, ally)
		}
		// A familiar goes to a foe that it can get to, and shoots at one only when there is
		// none.
		if foe == nil && ally.Foe != nil && ally.Foe.Summon != nil && ally.Foe.Summon.Familiar() && !encounter.CanReach(ally.ID) {
			foe = encounter.Shot(ally.ID)
		}
		if foe == nil {
			var err error
			if foe, way, note, err = allyClosesIn(ctx, encounter, ally, emanation); err != nil {
				return nil, "", "", err
			}
		}
		if foe == nil {
			if err := emanation.insectSpew(ctx, encounter, ally, uuid.Nil); err != nil {
				return nil, "", "", err
			}
			breath, err := emanation.dragonBreath(ctx, encounter, ally)
			if err != nil {
				return nil, "", "", err
			}
			note += breath
			break
		}
		if ally.Foe == nil {
			return nil, "", "", ErrActionRefresh
		}
		var err error
		if receipts, err = npcSequence(ctx, tx, campaignID, encounter, ally.ID, *ally.Foe, foe.ID, false, npcAlly{run: emanation}, dice); err != nil {
			return nil, "", "", err
		}
		// A Mummy's Multiattack also uses Dreadful Glare, which one attack alone
		// is not.
		if stat := ally.Foe.Foe; stat != nil && stat.Slug == srd521.FoeMummy && !encounter.Slowed(ally.ID) {
			if err := emanation.allyGlare(ctx, encounter, ally.ID, foe.ID); err != nil {
				return nil, "", "", err
			}
		}
		if err := emanation.insectSpew(ctx, encounter, ally, foe.ID); err != nil {
			return nil, "", "", err
		}
		if note, err = emanation.dragonBreath(ctx, encounter, ally); err != nil {
			return nil, "", "", err
		}
	}
	// A familiar's command is one action, except that it helps or stays beside a foe until it
	// is told something else; a raised undead keeps its command until the task is done.
	if ally.Foe != nil && ally.Foe.Summon != nil && ally.Foe.Summon.Familiar() && ally.Foe.Summon.Command != "" && !srd521.FamiliarStands(ally.Foe.Summon.Command) {
		encounter.Command([]uuid.UUID{ally.ID}, "")
	}
	return receipts, tended + way, note, emanation.endTurn(ctx, encounter)
}

// allyClosesIn has an ally with no foe beside it go to the nearest one. It returns that
// foe when the ally can still attack it, what the ally did on the way, and otherwise why
// it makes no attack.
func allyClosesIn(ctx context.Context, encounter *combat.Encounter, ally *combat.EncounterActor, emanation *emanationRun) (*combat.EncounterActor, string, string, error) {
	if ally.IsProne() {
		_ = encounter.Spend(ally.ID, combat.EncounterStand)
	}
	// A familiar is told to attack, which leaves it no action to Dash with. One that is
	// Dazed moves or acts.
	familiar := ally.Foe != nil && ally.Foe.Summon != nil && ally.Foe.Summon.Familiar()
	dazed := encounter.Budget.Dazed
	// A Draconic Spirit flies near enough for its breath rather than Dash.
	breathes := dragonOf(ally) != nil && encounter.CanNear(ally.ID, srd521.DraconicBreathFeet)
	went := encounter.CloseIn(!familiar && !dazed && !firesWebs(ally) && !breathes)
	switch {
	case encounter.KeepsAway(ally.ID):
		return nil, "", " " + ally.Name + " keeps away while its ink lasts.", nil
	case went.Foe == nil:
		return nil, "", " " + ally.Name + " holds its turn: it can't get to a foe.", nil
	case went.Feet == 0 && !went.Beside:
		return nil, "", fmt.Sprintf(" %s holds its turn: it can't get closer to %s.", ally.Name, went.Foe.Name), nil
	}
	way := ""
	if went.Feet > 0 {
		verb, to := "moves", "toward"
		if went.Dashed {
			verb = "dashes"
		}
		if went.Beside {
			to = "to"
		}
		way = fmt.Sprintf(" %s %s %d feet %s %s.", ally.Name, verb, went.Feet, to, went.Foe.Name)
	}
	if err := emanation.thorns(ctx, encounter); err != nil {
		return nil, "", "", err
	}
	if !went.Beside && !dazed && activeEncounter(encounter) && ally.HP > 0 && !ally.IsIncapacitated() {
		if near := webQuarry(encounter, ally); near != nil {
			return near, way, "", nil
		}
	}
	if !went.Beside || went.Dashed || dazed && went.Feet > 0 || !activeEncounter(encounter) || ally.HP <= 0 || ally.IsIncapacitated() {
		return nil, way, "", nil
	}
	return went.Foe, way, "", nil
}

// foeAttacksAlly runs the active foe's turn against an ally when the player is
// not within 5 feet of it and an ally is. It reports false, doing nothing,
// otherwise.
func foeAttacksAlly(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, run *emanationRun, dice srd521.Dice) ([]*srd521.AttackReceipt, bool, error) {
	foe := encounter.Active()
	if _, seeks := encounter.SeeksPlayer(); encounter.DistanceTo(foe.ID) <= 5 && !seeks {
		return nil, false, nil
	}
	ally := encounter.EngagedAlly(foe.ID)
	if ally == nil || encounter.Disarmed(foe.ID) {
		return nil, false, nil
	}
	if err := encounter.Spend(foe.ID, srd521.MartialAttack); err != nil {
		return nil, false, err
	}
	facts := combat.FoeFacts{Space: encounter.Space, Bandit: encounter.Bandit, Beast: encounter.Beast, Foe: encounter.Foe}
	receipts, err := npcSequence(ctx, tx, campaignID, encounter, foe.ID, facts, ally.ID, false, npcAlly{run: run, offer: true}, dice)
	return receipts, true, err
}

// foeShootsAlly has the active foe, which has no attack on the player from where it is,
// shoot at the nearest ally it can. It reports false, doing nothing, when it can't.
func foeShootsAlly(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, run *emanationRun, dice srd521.Dice) ([]*srd521.AttackReceipt, bool, error) {
	ally := encounter.AllyShot()
	if ally == nil {
		return nil, false, nil
	}
	foe := encounter.Active()
	if err := encounter.Spend(foe.ID, srd521.MartialAttack); err != nil {
		return nil, false, err
	}
	facts := combat.FoeFacts{Space: encounter.Space, Bandit: encounter.Bandit, Foe: encounter.Foe}
	receipts, err := npcSequence(ctx, tx, campaignID, encounter, foe.ID, facts, ally.ID, false, npcAlly{run: run, offer: true}, dice)
	return receipts, true, err
}

// commandedStrike is a dominated creature's attack on the creature its charmer
// named: one attack without a run. A target that fell or moved out of its reach is not
// attacked.
func commandedStrike(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, run *emanationRun, attacker, target uuid.UUID, dice srd521.Dice) ([]*srd521.AttackReceipt, error) {
	t := encounterActor(encounter, target)
	if t == nil || t.HP <= 0 {
		return []*srd521.AttackReceipt{}, nil
	}
	if within, err := encounter.Within5(attacker, target); err != nil || !within {
		return []*srd521.AttackReceipt{}, nil
	}
	facts := encounter.AllyFacts(attacker)
	if facts == nil {
		bandit, beast := encounter.FoeProfile(attacker)
		facts = &combat.FoeFacts{Bandit: bandit, Beast: beast, Foe: encounter.RosterOf(attacker)}
	}
	return npcSequence(ctx, tx, campaignID, encounter, attacker, *facts, target, run == nil, npcAlly{run: run}, dice)
}
