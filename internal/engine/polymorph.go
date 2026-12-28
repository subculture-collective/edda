package engine

import (
	"context"
	"encoding/json"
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

// Polymorph, True Polymorph, Shapechange and Animal Shapes in play (srd521/polymorph.go,
// true_polymorph.go and shape_spells.go; docs/spell-cohort.md). The shape is saved on the creature, and an
// encounter follows what is saved: settleShapes ends every shape that no longer holds,
// and syncShapes changes the encounter's facts with it.

// fighter is the character as its sheet has it in a fight. The caller adds its
// conditions.
func fighter(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) (combat.EncounterActor, error) {
	flight, mist, err := flightFeet(ctx, tx, campaignID, pc.ID, sheet, pc.Stats, now)
	if err != nil {
		return combat.EncounterActor{}, err
	}
	speed, walkBeforeFlight := encounterSpeeds(pc, sheet, now, flight, mist)
	a := combat.EncounterActor{ID: pc.ID, Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Speed: speed, WalkBeforeFlight: walkBeforeFlight, LargeForm: largeFormFeet(pc.Stats, now) > 0, Exhaustion: sheet.Exhaustion, AttacksPerAction: sheet.AttacksPerAction(), Elusive: srd521.HasFeature(sheet, srd521.FeatureElusive), Courage: srd521.HasFeature(sheet, srd521.FeatureAuraOfCourage) && srd521.PaladinLevel(sheet) >= srd521.AuraOfCourageLevel, Devotion: srd521.HasFeature(sheet, srd521.FeatureAuraOfDevotion) && srd521.PaladinLevel(sheet) >= srd521.AuraOfDevotionLevel, PoisonImmune: srd521.HasFeature(sheet, srd521.FeatureNaturesWard), Grappler: srd521.HasFeat(sheet, srd521.FeatGrappler), Lucky: srd521.HasLuck(sheet)}
	if source, ok := srd521.SelfAuraSource(sheet, &srd521.Conditions{}, "self"); ok {
		bonus, err := srd521.ChooseAura([]srd521.AuraSource{source}, "")
		if err != nil || bonus == nil {
			return combat.EncounterActor{}, ErrActionRefresh
		}
		a.Aura = &combat.Aura{Feet: srd521.AuraRadius(source.Level), Bonus: bonus.Bonus}
	}
	if srd521.Glows(pc.Stats, now) {
		a.Glow = &combat.Aura{Feet: srd521.GlowFeet, Bonus: srd521.GlowBonus}
	}
	if a.LargeForm {
		a.Size = "large"
	}
	if p := game.WornShape(pc.Stats, now); p != nil {
		a.Shape, a.Size = &combat.Shape{Cast: p.Cast, Form: p.Form, Wild: p.WildShaped()}, srd521.CurrentSize(pc.Stats, now)
	}
	return a, nil
}

// settleShapes ends each Polymorph that no longer holds and gives the encounter what
// the creatures are now. Damage that takes the last Temporary Hit Points, or the
// caster's Concentration, calls it at once.
func settleShapes(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter) error {
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	if _, err := db.SettlePolymorphs(ctx, tx, campaignID, now); err != nil {
		return err
	}
	if !activeEncounter(encounter) {
		return nil
	}
	return syncShapes(ctx, tx, campaignID, encounter, now)
}

// syncShapes brings an encounter in line with the saved shapes. A creature that changes
// lets go of what it holds, and the player no longer rides.
func syncShapes(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, now int) error {
	saved, err := game.ReadShifted(ctx, tx, campaignID)
	if err != nil {
		return err
	}
	if err := syncServants(ctx, tx, campaignID, encounter); err != nil {
		return err
	}
	for i := range encounter.Actors {
		a := &encounter.Actors[i]
		var live *srd521.Polymorphed
		if at := slices.IndexFunc(saved, func(s game.Shifted) bool { return s.ID == a.ID }); at >= 0 {
			live = &saved[at].Shape
		} else if a.Player {
			if live, err = wildShape(ctx, tx, campaignID, a.ID, now); err != nil {
				return err
			}
		}
		if a.Ally && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Transformed() {
			// A creature made of an object is nothing but the creature, until it is the
			// object again.
			if live == nil && a.HP > 0 {
				encounter.SetHP(a.ID, 0)
			}
			continue
		}
		if live == nil && a.Shape == nil || live != nil && a.Shape != nil && a.Shape.Cast == live.Cast && a.Shape.Form == live.Form {
			continue
		}
		switch {
		case a.Player:
			err = refit(ctx, tx, campaignID, encounter, a.ID, now)
		case live == nil:
			encounter.LoseShape(a.ID)
		case live.IsObject():
			encounter.TakeShape(a.ID, combat.ShapeFacts{Cast: live.Cast, Object: true})
		default:
			var facts *combat.ShapeFacts
			if facts, err = creatureShape(encounter, a.ID, live); err == nil {
				encounter.TakeShape(a.ID, *facts)
			}
		}
		if err != nil {
			return err
		}
		encounter.Slips(a.ID)
	}
	return nil
}

// wildShape is the Wild Shape form a character has at campaign second now, or nil.
func wildShape(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, now int) (*srd521.Polymorphed, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&stats); err != nil {
		return nil, err
	}
	if live := game.WornShape(stats, now); live.WildShaped() {
		return live, nil
	}
	return nil, nil
}

// creatureShape is what p makes of a creature in the encounter.
func creatureShape(encounter *combat.Encounter, id uuid.UUID, p *srd521.Polymorphed) (*combat.ShapeFacts, error) {
	facts, ok := encounter.OwnBlocks(id)
	if !ok {
		return nil, ErrActionRefresh
	}
	own, err := npcRecord(facts)
	if err != nil || own == nil {
		return nil, ErrActionRefresh
	}
	shape, err := game.BeastFacts(p, *own)
	if err != nil {
		return nil, ErrActionRefresh
	}
	return shape, nil
}

// refit gives the player in the encounter what its saved sheet says.
func refit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, id uuid.UUID, now int) error {
	pc := domain.PlayerCharacter{ID: id, CampaignID: campaignID}
	if err := tx.QueryRow(ctx, `SELECT name,stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&pc.Name, &pc.Stats, &pc.Level, &pc.HP, &pc.MaxHP, &pc.Experience); err != nil {
		return err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return ErrActionRefresh
	}
	a, err := fighter(ctx, tx, campaignID, pc, sheet, now)
	if err != nil {
		return err
	}
	encounter.Refit(a)
	return nil
}

// shapesOver names the creatures of before that have their own shape again.
func shapesOver(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, before []game.Shifted) (string, error) {
	if len(before) == 0 {
		return "", nil
	}
	after, err := game.ReadShifted(ctx, tx, campaignID)
	if err != nil {
		return "", err
	}
	note := ""
	for _, s := range before {
		if slices.ContainsFunc(after, func(o game.Shifted) bool { return o.ID == s.ID }) {
			continue
		}
		if s.Shape.WasObject() {
			note += fmt.Sprintf(" %s on %s ends: it is %s again.", s.Shape.Label(), s.Name, s.Shape.Object.Is())
			continue
		}
		name := s.Shape.Form
		if f, err := s.Shape.Shape(); err == nil {
			name = f.WithArticle()
		} else if s.Shape.IsObject() {
			name = s.Shape.Object.Is()
		}
		spell := "The Polymorph"
		if s.Shape.Spell != "" {
			spell = s.Shape.Label()
		}
		note += fmt.Sprintf(" %s on %s ends: it is no longer %s.", spell, s.Name, name)
	}
	return note, nil
}

// polymorphTakes ends what the caster concentrated on before a Polymorph or True
// Polymorph and says whether the new one turns the target: an object, a willing creature,
// or one that fails its Wisdom saving throw.
func polymorphTakes(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, before *srd521.Concentration, target game.CohortTarget, encounter *combat.Encounter, sheet *srd521.CharacterSheet, dice srd521.Dice) (bool, error) {
	if err := breaksOff(ctx, tx, campaignID, pc.ID, build, before); err != nil {
		return false, err
	}
	if err := settleShapes(ctx, tx, campaignID, encounter); err != nil {
		return false, err
	}
	if target.Kind == "objects" {
		return true, nil
	}
	if target.Shape == nil {
		return false, ErrActionRefresh
	}
	if target.Shape.Willing {
		return true, nil
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, target.ID, "wisdom", target.Cover, srd521.SpellSaveDC(sheet), encounter)
	if err != nil {
		return false, err
	}
	// The receipt says how it went, not the target's own numbers.
	roll, err := saver.Save.Roll(dice)
	return !roll.Success, err
}

// polymorph saves the shape on the target of a cast that took hold, gives it the
// Beast's Hit Points as Temporary Hit Points, and says what became of it. mind says that
// it keeps its own Intelligence, Wisdom and Charisma.
func polymorph(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, target game.CohortTarget, held *srd521.Concentration, mind bool, encounter *combat.Encounter, now int) (string, error) {
	form, err := srd521.BeastFormRecord(held.Choice)
	if err != nil {
		return "", ErrActionRefresh
	}
	shape := &srd521.Polymorphed{Cast: held.ID, Caster: pc.ID.String(), Form: form.Slug, Revision: form.Revision, Until: held.ExpiresAt, Mind: mind}
	pool, err := takeShape(ctx, tx, campaignID, pc.ID, build, target.ID, target.Shape.Own == nil, shape, true, now)
	if err != nil {
		return "", err
	}
	outcome := "becomes " + form.WithArticle() + pool + ", until the spell ends or it has none left"
	if !activeEncounter(encounter) {
		return outcome, nil
	}
	return outcome, syncShapes(ctx, tx, campaignID, encounter, now)
}

// takeShape saves the shape that a spell of caster gives a creature. first says that it
// also gains the Hit Points of the shape as Temporary Hit Points, and the text says so. A
// character has a sheet; build is the caster's, which may be saved again.
func takeShape(ctx context.Context, tx pgx.Tx, campaignID, caster uuid.UUID, build *srd521.Build, id uuid.UUID, character bool, shape *srd521.Polymorphed, first bool, now int) (string, error) {
	form, err := shape.Shape()
	if err != nil {
		return "", ErrActionRefresh
	}
	hp := form.Monster.HP.Average
	if !character && first {
		shape.TempHP = hp
	}
	if !character {
		if err := saveCreatureShape(ctx, tx, campaignID, id, shape); err != nil || !first {
			return "", err
		}
		return fmt.Sprintf(" and has %d Temporary Hit Points", hp), nil
	}
	raw, err := json.Marshal(shape)
	if err != nil {
		return "", err
	}
	if id == caster {
		build.Polymorph = shape
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,polymorph}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND hp>0`, id, campaignID, raw); err != nil || !first {
		return "", err
	}
	pool, err := grantTempHP(ctx, tx, campaignID, id, hp, shape.Source(), now)
	if err != nil {
		return "", err
	}
	return " and " + tempHPOutcome(pool), nil
}

// absorb takes damage from the Beast's Hit Points of a creature under Polymorph and
// returns what is left of the damage. Without any left, the creature has its own shape
// again.
func (t *creatureDamageTarget) absorb(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, damage int, encounter *combat.Encounter) (int, error) {
	if t.shape == nil || t.shape.TempHP <= 0 || damage <= 0 {
		return damage, nil
	}
	taken := min(t.shape.TempHP, damage)
	t.shape.TempHP -= taken
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.PolymorphKey+`,temp_hp}',to_jsonb($3::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID, t.shape.TempHP); err != nil {
		return 0, err
	}
	if t.shape.TempHP > 0 || !t.shape.Breaks() {
		return damage - taken, nil
	}
	if err := settleShapes(ctx, tx, campaignID, encounter); err != nil {
		return 0, err
	}
	own, err := readCreatureDamageTarget(ctx, tx, campaignID, creatureID, encounter)
	if err == nil {
		*t = *own
	}
	return damage - taken, err
}

// inItsShape gives a prepared target the stat block it has now: between two attacks of
// one action a Polymorph on it can end.
func inItsShape(encounter *combat.Encounter, target *game.MartialTarget) {
	if facts, ok := encounter.FactsOf(target.ID); ok {
		target.Bandit, target.Beast, target.Foe = facts.Bandit, facts.Beast, facts.Foe
	}
}

// confirmFormAttack makes an action of the shape the player has: each of its attacks in
// order, and a snake's Constrict. An attack that can't reach the target is not made, nor
// one at a creature that is down.
func confirmFormAttack(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.FormActionReceipt, error) {
	target := preparedTarget(prepared, request.TargetID)
	if target == nil || !activeEncounter(encounter) {
		return nil, ErrActionRefresh
	}
	strike, err := game.FormAttack(pc.Stats, prepared.Clock, request.Intent)
	if err != nil {
		return nil, ErrActionRefresh
	}
	form, action := strike.Form, strike.Action
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	block, err := strike.Shape.Block(srd521.Monster{Type: "humanoid", HP: form.Monster.HP})
	if err != nil {
		return nil, ErrActionRefresh
	}
	player, foe := encounterActor(encounter, pc.ID), encounterActor(encounter, target.ID)
	if player == nil || foe == nil {
		return nil, ErrActionRefresh
	}
	if err := encounter.PlayerAttackRoll(true, false); err != nil {
		return nil, ErrActionRefresh
	}
	m := form.Monster
	r := &srd521.FormActionReceipt{RulesVersion: "srd-5.2.1", Kind: "form-attack", Form: form.Slug, Action: action.Name, Target: target.Name, TargetID: target.ID.String(), Attacks: []*srd521.AttackReceipt{}, SourceIDs: []string{strike.Shape.Source(), m.ID}}
	var texts []string
	knockedOut := false
	attacks := slices.Clone(action.Attacks)
	// A slowed creature can make only one attack.
	if encounter.Slowed(pc.ID) {
		attacks = attacks[:1]
	}
	for i := 0; i < len(attacks); i++ {
		id := attacks[i]
		part, err := form.Part(id)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if !activeEncounter(encounter) || foe.HP <= 0 || knockedOut || player.Shape == nil {
			texts = append(texts, "The rest of its attacks are not made.")
			break
		}
		if encounter.Space == nil || encounter.Space.Reaches(form.Reach(id)) != nil {
			texts = append(texts, fmt.Sprintf("%s: %s is out of its reach.", part.Name, target.Name))
			continue
		}
		if form.SparesHeld(id) && encounter.Grips(pc.ID, target.ID) {
			texts = append(texts, fmt.Sprintf("%s: it can't target the creature that its Bite holds.", part.Name))
			continue
		}
		if id == srd521.FormConstrict {
			text, err := constrict(ctx, tx, campaignID, pc, form, encounter, r, dice)
			if err != nil {
				return nil, err
			}
			texts = append(texts, text)
			continue
		}
		inItsShape(encounter, target)
		ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
		if err != nil {
			return nil, err
		}
		// Slow takes 2 off its Armor Class.
		ac -= encounter.ArmorPenalty(target.ID)
		facts, conditionSources, err := encounter.PlayerAttack()
		if err != nil {
			return nil, ErrActionRefresh
		}
		if facts.AttackerBless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
			return nil, err
		}
		if facts.Struck, err = struck(ctx, tx, campaignID, encounter, pc.ID, target.ID); err != nil {
			return nil, err
		}
		facts.AttackerBane, facts.Shaped, facts.By = encounter.BaneOn(pc.ID), sheet, playerRoller(pc)
		// A foe without a stat block has the size its ruling gives it.
		if facts.Struck.Size == "" {
			if size, err := target.TargetSize(); err == nil {
				facts.Struck.Size = encounter.SizeNow(target.ID, size)
			}
		}
		waterHinders(encounter, pc.ID, nil, block, id, &facts)
		attack, err := srd521.ResolveFoeAttack(*block, id, ac, *encounter.Space.DistanceFeet, facts, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := srd521.ApplyResize(attack, encounter.ResizedBy(pc.ID), dice); err != nil {
			return nil, err
		}
		encounter.EndRun()
		encounter.SpendAdvantageAgainst(target.ID, pc.ID)
		encounter.EndHide(srd521.HideEndAttack)
		attack.SourceIDs = append(attack.SourceIDs, conditionSources...)
		attack.CiteWater()
		attack.TargetID, attack.Target = r.TargetID, r.Target
		r.Attacks = append(r.Attacks, attack)
		text := fmt.Sprintf("%s %s against %s: %s (total %d)", m.Name, part.Name, target.Name, attack.Outcome, attack.Total)
		if note := attack.RollNote(); note != "" {
			text += "; " + strings.TrimSuffix(note, ".")
		}
		if attack.Outcome == "miss" {
			attack.Damage = 0
			texts = append(texts, text+".")
			continue
		}
		hitCtx, knockOut := withCriticalHit(ctx, attack.Outcome == "critical-hit"), (*knockOutStrike)(nil)
		if strike.KnockOut {
			hitCtx, knockOut = withKnockOut(hitCtx, target.ID)
		}
		hp, err := settleMixedHit(hitCtx, tx, campaignID, target.ID, encounter, attack)
		if err != nil {
			return nil, err
		}
		text += ", " + npcDamageNote(attack) + "." + srd521.ResistanceNote(attack.Resistance)
		// Primal Strike: the first hit of the turn, on the Druid's own turn.
		if strike.Primal != "" && hp > 0 && srd521.PrimalStrikeReason(sheet, true, true, encounter.Budget.PrimalStrikeUsed) == "" {
			if err := srd521.ApplyPrimalStrike(sheet, attack, strike.Primal, dice); err != nil {
				return nil, err
			}
			encounter.Budget.PrimalStrikeUsed = true
			part := attack.PrimalStrike
			if hp, part.Taken, part.Resistance, err = damageCreature(hitCtx, tx, campaignID, target.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
				return nil, err
			}
			text += fmt.Sprintf(" Primal Strike adds %d (%s) %s damage; it takes %d.", part.Damage, joinFaces(part.Dice), capitalWord(part.DamageType), part.Taken)
		}
		if part := srd521.ApplyOverwhelming(sheet, attack); part != nil && hp > 0 {
			if hp, part.Taken, part.Resistance, err = damageCreature(hitCtx, tx, campaignID, target.ID, srd521.DamagePart{Type: part.DamageType, Amount: part.Damage}, encounter); err != nil {
				return nil, err
			}
			text += overwhelmingNote(attack)
		}
		if knockOut.landed() {
			if hp, attack.KnockOut, err = applyKnockOut(ctx, tx, campaignID, request.ActionID, target, encounter, dice); err != nil {
				return nil, err
			}
			attack.SourceIDs = append(attack.SourceIDs, attack.KnockOut.SourceIDs...)
			text += " " + attack.KnockOut.Effect
			knockedOut = attack.KnockOut.Applied
		}
		encounter.SetHP(target.ID, knockOut.hitPoints(hp))
		if hp > 0 && !knockedOut {
			follow, err := applyFormHit(ctx, tx, campaignID, encounter, pc.ID, target.ID, id, attack, dice)
			if err != nil {
				return nil, err
			}
			attacks = append(attacks, follow...)
			text += attack.FormHit.Note()
		}
		texts = append(texts, text)
	}
	r.Effect = strings.Join(texts, " ")
	return r, nil
}

// constrict is a snake's squeeze: a Strength saving throw, and on a failure damage and
// its coils.
func constrict(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, form srd521.CreatureForm, encounter *combat.Encounter, r *srd521.FormActionReceipt, dice srd521.Dice) (string, error) {
	squeeze, err := form.Squeeze()
	if err != nil {
		return "", ErrActionRefresh
	}
	target, err := uuid.Parse(r.TargetID)
	if err != nil {
		return "", ErrActionRefresh
	}
	size, err := sizeInFight(ctx, tx, campaignID, encounter, target)
	if err != nil {
		return "", err
	}
	if !squeeze.Holds(size) {
		return fmt.Sprintf("Constrict: %s is too large for it.", r.Target), nil
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, target, "strength", encounter.Space.Cover, squeeze.DC, encounter)
	if err != nil {
		return "", err
	}
	roll, err := saver.Save.Roll(dice)
	if err != nil {
		return "", err
	}
	r.Squeeze = &srd521.SqueezeReceipt{DC: squeeze.DC, Success: roll.Success}
	if roll.Success {
		return fmt.Sprintf("Constrict: %s succeeds on its Strength saving throw against DC %d.", r.Target, squeeze.DC), nil
	}
	rolled, amount, err := squeeze.Roll(dice)
	if err != nil {
		return "", ErrActionRefresh
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target, srd521.DamagePart{Type: "bludgeoning", Amount: amount}, encounter)
	if err != nil {
		return "", err
	}
	r.Squeeze.Dice, r.Squeeze.Damage, r.Squeeze.Resistance = rolled, taken, resisted
	encounter.SetHP(target, hp)
	text := fmt.Sprintf("Constrict: %s fails its Strength saving throw against DC %d and takes %d bludgeoning damage.%s", r.Target, squeeze.DC, taken, srd521.ResistanceNote(resisted))
	if hp <= 0 {
		return text, nil
	}
	note, err := formHold(encounter, pc.ID, target, form, srd521.FormConstrict, size, srd521.FormHit{Grapple: squeeze.Escape})
	return text + note, err
}

// sizeInFight is a creature's size as an attack on it reads it. A character that has not
// said its size is Medium, and a creature whose stat block allows several is the largest.
func sizeInFight(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, id uuid.UUID) (string, error) {
	a := encounterActor(encounter, id)
	if a == nil {
		return "", ErrActionRefresh
	}
	if a.Size != "" {
		return encounter.SizeNow(id, a.Size), nil
	}
	if a.Player {
		var stats []byte
		if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&stats); err != nil {
			return "", err
		}
		now, err := damageClock(ctx, tx, campaignID, encounter)
		size := srd521.CurrentSize(stats, now)
		if size == "" {
			size = "medium"
		}
		return encounter.SizeNow(id, size), err
	}
	facts, _ := encounter.FactsOf(id)
	m, err := npcRecord(facts)
	if err != nil || m == nil {
		return "", err
	}
	return encounter.SizeNow(id, srd521.LargestSize(m.Sizes)), nil
}

// struck is what an attacker's stat block asks about the creature it attacks.
func struck(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker, target uuid.UUID) (srd521.StruckCreature, error) {
	a, t := encounterActor(encounter, attacker), encounterActor(encounter, target)
	if a == nil || t == nil {
		return srd521.StruckCreature{}, ErrActionRefresh
	}
	size, err := sizeInFight(ctx, tx, campaignID, encounter, target)
	s := srd521.StruckCreature{Size: size, Hurt: t.HP < t.MaxHP, Bloodied: 2*t.HP <= t.MaxHP, Held: encounter.Grips(attacker, target),
		Beset: encounter.Beset(attacker, target), Waned: 2*a.HP <= a.MaxHP, Opening: encounter.Round == 1,
		// No attack roll has Advantage against an Elusive creature that can act.
		Guarded: t.Elusive && !t.IsIncapacitated()}
	if encounter.Active().ID == attacker {
		s.Run = encounter.RunAgainst(target)
	}
	return s, err
}

// formSkips reports an attack of a Multiattack that its creature doesn't make at
// target, feet away: out of its reach, or a tail at the creature its bite holds.
func formSkips(encounter *combat.Encounter, foe *srd521.FoeStatBlock, attacker, target uuid.UUID, id string, feet int) bool {
	form := foe.Body()
	return form != nil && (form.Reach(id) < feet || form.SparesHeld(id) && encounter.Grips(attacker, target))
}

// applyFormHit gives the target what the attacker's stat block says a hit does beyond
// damage, and says so on the attack's receipt. It returns the attacks that the hit adds to the action.
func applyFormHit(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, attacker, target uuid.UUID, action string, attack *srd521.AttackReceipt, dice srd521.Dice) ([]string, error) {
	hit, t, form := attack.FormHit, encounterActor(encounter, target), encounter.BodyOf(attacker)
	if hit == nil || t == nil || form == nil || attackRedirected(attack) || !activeEncounter(encounter) || !t.Player && t.HP <= 0 {
		attack.FormHit = nil
		return nil, nil
	}
	name := t.Name
	facts, _ := encounter.FactsOf(target)
	immune := func(condition string) bool {
		return !t.Player && slices.Contains(game.MartialTarget{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}.ConditionImmunities(), condition)
	}
	if hit.Charge && len(hit.ChargeDice) > 0 {
		hit.Effect += " Its charge adds " + joinFaces(hit.ChargeDice) + "."
	}
	if len(hit.EdgeDice) > 0 {
		hit.Effect += " Its Advantage adds " + joinFaces(hit.EdgeDice) + "."
	}
	if hit.Prone {
		switch {
		case t.IsProne():
			hit.Effect += fmt.Sprintf(" %s is already Prone.", name)
		case immune(srd521.ConditionProne) || !t.FallProne():
			hit.Effect += fmt.Sprintf(" %s is immune to Prone.", name)
		default:
			hit.Effect += fmt.Sprintf(" %s has the Prone condition.", name)
		}
	}
	for _, condition := range hit.Conditions {
		if condition == srd521.ConditionCharmed || condition == srd521.ConditionFrightened {
			ward, err := mindWard(ctx, tx, campaignID, encounter, attacker, target, condition)
			if err != nil {
				return nil, err
			}
			if ward != "" {
				hit.Effect += fmt.Sprintf(" %s can't be %s: %s.", name, capitalWord(condition), ward)
				continue
			}
		}
		instance := srd521.ConditionInstance{ID: "form-" + condition + ":" + uuid.NewString(), Condition: condition, Source: form.Monster.ID}
		if condition == srd521.ConditionCharmed || condition == srd521.ConditionFrightened {
			instance.Creator = attacker.String()
		}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, target, encounter, instance, dice)
		if err != nil {
			return nil, err
		}
		if !applied.Applied {
			hit.Effect += fmt.Sprintf(" %s is immune to %s.", name, capitalWord(condition))
			continue
		}
		until := combat.TimedCondition{HolderID: target, InstanceID: instance.ID, Source: instance.Source, EndsOn: attacker, AtStart: hit.AtStart, SkipApplied: true}
		moment, whose := "end", "the "+form.Monster.Name+"'s"
		if hit.AtStart {
			moment = "start"
		}
		if hit.OnTarget {
			until.EndsOn, whose = target, "its"
		}
		encounter.AddTimed(until)
		hit.Effect += fmt.Sprintf(" %s is %s until the %s of %s next turn.", name, capitalWord(condition), moment, whose)
	}
	if hit.Exposed {
		round, turn := encounter.UntilTurnStartOf(attacker)
		encounter.AddAdvantageRider(combat.TurnEffect{ID: "form-exposed:" + attacker.String(), TargetID: target, Amount: 1, Spell: form.Monster.ID, Choice: "the " + form.Monster.Name + "'s hit"}, round, turn)
		hit.Effect += fmt.Sprintf(" The next attack roll against %s before the start of the %s's next turn has Advantage.", name, form.Monster.Name)
	}
	if hit.Drain && t.Player {
		note, err := formDrain(ctx, tx, campaignID, encounter, t, form.Monster.ID, attack)
		if err != nil {
			return nil, err
		}
		hit.Effect += note
	}
	if hit.Grapple > 0 {
		size, err := sizeInFight(ctx, tx, campaignID, encounter, target)
		if err != nil {
			return nil, err
		}
		note, err := formHold(encounter, attacker, target, *form, action, size, *hit)
		if err != nil {
			return nil, err
		}
		hit.Effect += note
	}
	if hit.Follow == "" {
		return nil, nil
	}
	if encounter.Active().ID != attacker || encounter.Slowed(attacker) || encounter.Budget.OneAttack {
		hit.Follow = ""
		return nil, nil
	}
	hit.Effect += fmt.Sprintf(" It makes one %s attack against %s at once.", capitalWord(hit.Follow), name)
	encounter.Budget.Follow = hit.Follow
	return []string{hit.Follow}, nil
}

// formDrain lowers a character's Hit Point maximum by the damage the hit did. A maximum
// that only Aid or Heroes' Feast would hold above 0 is left at 1.
func formDrain(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, t *combat.EncounterActor, source string, attack *srd521.AttackReceipt) (string, error) {
	_, maxHP, stats, saves, err := lockedCharacter(ctx, tx, campaignID, t.ID)
	if err != nil {
		return "", err
	}
	bonus, err := srd521.MaximumBonus(stats)
	if err != nil {
		return "", err
	}
	amount := min(attack.Damage, maxHP)
	if bonus > 0 {
		amount = min(amount, maxHP-bonus-1)
	}
	if amount <= 0 || saves.Dead {
		return "", nil
	}
	lowered, err := ReduceHitPointMaximum(ctx, tx, campaignID, t.ID, encounter, srd521.HPMaxReduction{ID: uuid.NewString(), Source: source, Amount: amount})
	switch {
	case err != nil:
		return "", err
	case lowered.Prevented:
		return " Aura of Life keeps the Hit Point maximum.", nil
	case lowered.MaxHPAfter == 0:
		return " The Hit Point maximum reaches 0: " + t.Name + " dies.", nil
	}
	return fmt.Sprintf(" Hit Point maximum reduced by %d, from %d to %d.", amount, lowered.MaxHPBefore, lowered.MaxHPAfter), nil
}

// formHold is a creature's hold on the target: Grappled, and Restrained for as long when
// the attack says so. One that holds the target already keeps the hold it has.
func formHold(encounter *combat.Encounter, attacker, target uuid.UUID, form srd521.CreatureForm, action, size string, hit srd521.FormHit) (string, error) {
	t := encounterActor(encounter, target)
	facts, _ := encounter.FactsOf(target)
	if !t.Player && slices.Contains(game.MartialTarget{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe}.ConditionImmunities(), srd521.ConditionGrappled) {
		return fmt.Sprintf(" %s is immune to Grappled.", t.Name), nil
	}
	if encounter.Grips(attacker, target) {
		return fmt.Sprintf(" It still holds %s.", t.Name), nil
	}
	if t.Size == "" {
		t.Size = size
	}
	hold := srd521.ConditionInstance{ID: "form-hold:" + uuid.NewString(), Condition: srd521.ConditionGrappled, Source: form.Monster.ID, Creator: attacker.String(), Hand: srd521.GrappleHandMain, ReachFeet: form.Reach(action), EscapeDC: hit.Grapple}
	if err := encounter.Grip(target, hold, hit.Restrained); err != nil {
		return "", ErrActionRefresh
	}
	if hit.Restrained {
		return fmt.Sprintf(" %s is Grappled (escape DC %d), and Restrained while it is held.", t.Name, hit.Grapple), nil
	}
	return fmt.Sprintf(" %s is Grappled (escape DC %d).", t.Name, hit.Grapple), nil
}
