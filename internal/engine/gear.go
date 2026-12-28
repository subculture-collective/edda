package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// gearRun is one confirmed use of adventuring gear.
type gearRun struct {
	ctx       context.Context
	tx        pgx.Tx
	campaign  uuid.UUID
	pc        domain.PlayerCharacter
	sheet     *srd521.CharacterSheet
	encounter *combat.Encounter
	request   PreparedAction
	dice      srd521.Dice
	plan      *game.GearPlan
	now       int
	r         *srd521.GearReceipt
}

// confirmGear plays a use of adventuring gear that game.prepareGear prepared.
func confirmGear(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.GearReceipt, error) {
	plan := prepared.Gear
	if plan == nil {
		return nil, ErrActionRefresh
	}
	if !activeEncounter(encounter) {
		encounter = nil
	}
	g := &gearRun{ctx: ctx, tx: tx, campaign: campaign, pc: pc, sheet: sheet, encounter: encounter, request: request, dice: dice, plan: plan, now: prepared.Clock,
		r: &srd521.GearReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.GearUse, Use: plan.Action.Use, TimeBefore: prepared.Clock, TimeAfter: prepared.Clock, SourceIDs: prepared.Preview.SourceIDs}}
	if plan.Item != nil {
		g.r.Item = plan.Item.Name
	} else {
		g.r.Item = plan.Back.Name
	}
	var err error
	switch {
	case plan.Action.Use == srd521.GearTakeBack:
		err = g.takeBack()
	case plan.Action.Deed == srd521.GearThrow:
		err = g.throw()
	case plan.Action.Deed == srd521.GearBind:
		err = g.bind()
	case plan.Action.Deed == srd521.GearFix:
		err = g.fix()
	case plan.Action.Deed == srd521.GearLay:
		err = g.lay()
	case plan.Action.Deed == srd521.GearLight:
		err = g.light()
	case plan.Action.Deed == srd521.GearCoat:
		err = g.coat()
	case plan.Action.Deed == srd521.GearTake:
		err = g.take()
	case plan.Action.Deed == srd521.GearStabilize:
		err = g.stabilize()
	case plan.Action.Deed == srd521.GearWater:
		g.r.Reason = prepared.Preview.Options[len(prepared.Preview.Options)-1]
		err = guarded(ctx, tx, `UPDATE items SET properties=CASE WHEN $4::int>0 THEN properties||jsonb_build_object($5::text,$4::int) ELSE properties-$5::text END,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3`,
			plan.Item.ID, campaign, pc.ID, plan.Water, srd521.ContainerLiquidKey)
	case plan.Action.Deed == srd521.GearAnchor:
		err = g.anchor()
	case plan.Action.Deed == srd521.GearTell:
		err = g.tell()
	default:
		err = ErrActionRefresh
	}
	if err != nil {
		return nil, err
	}
	if g.r.TimeAfter > g.r.TimeBefore {
		if err := saveSpellClock(ctx, tx, campaign, g.r.TimeAfter); err != nil {
			return nil, err
		}
	}
	if plan.Item != nil && plan.Action.Uses > 0 {
		g.r.Left = plan.Item.Uses(plan.Action)
	}
	return g.r, nil
}

// spend takes one use of the item: a whole flask, or one use of a kit or bundle.
func (g *gearRun) spend() error {
	item, a := g.plan.Item, g.plan.Action
	if a.Uses == 0 {
		return nil
	}
	was := item.Quantity
	left := item.Spend(a)
	key := srd521.GearUsesKey(item.Slug)
	return guarded(g.ctx, g.tx, `UPDATE items SET quantity=$4,properties=CASE WHEN $5::int>0 THEN properties||jsonb_build_object($6::text,$5::int) ELSE properties-$6::text END,updated_at=clock_timestamp()
		WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$7 AND properties=$8::jsonb`, item.ID, g.campaign, g.pc.ID, item.Quantity, left, key, was, item.Properties)
}

// leave records the piece of gear that just left the character's hands.
func (g *gearRun) leave(left srd521.LeftGear) error {
	if g.pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	var kept map[string]json.RawMessage
	if err := json.Unmarshal(g.plan.Item.Properties, &kept); err != nil {
		return fmt.Errorf("read the gear: %w", err)
	}
	delete(kept, srd521.GearUsesKey(g.plan.Item.Slug))
	properties, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	left.ItemID, left.Slug, left.Name, left.Properties, left.Location = g.plan.Item.ID.String(), g.plan.Item.Slug, g.plan.Item.Name, properties, g.pc.CurrentLocationID.String()
	return changeLeftGear(g.ctx, g.tx, g.campaign, g.pc.ID, func(all []srd521.LeftGear) []srd521.LeftGear { return append(all, left) })
}

// changeLeftGear rewrites the gear that a character has out of its hands.
func changeLeftGear(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, change func([]srd521.LeftGear) []srd521.LeftGear) error {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, db.ToPgUUID(actor), db.ToPgUUID(campaign)).Scan(&stats); err != nil {
		return fmt.Errorf("read the gear a character left: %w", err)
	}
	all, err := srd521.DecodeLeftGear(stats)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(append([]srd521.LeftGear{}, change(all)...))
	if err != nil {
		return err
	}
	return setStat(ctx, tx, campaign, actor, srd521.LeftGearKey, encoded)
}

// changeOneGear changes one piece of the gear that a character has out of its hands, or
// drops it when change says that nothing is left of it.
func changeOneGear(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, id string, change func(*srd521.LeftGear) (keep bool)) error {
	return changeLeftGear(ctx, tx, campaign, actor, func(all []srd521.LeftGear) []srd521.LeftGear {
		i := slices.IndexFunc(all, func(g srd521.LeftGear) bool { return g.ID == id })
		if i < 0 || change(&all[i]) {
			return all
		}
		return slices.Delete(all, i, i+1)
	})
}

// check rolls the character's own check and says whether it succeeds.
func (g *gearRun) check() (bool, error) {
	if g.plan.Check == nil {
		return true, nil
	}
	check := *g.plan.Check
	check.Tester = g.pc.ID.String()
	rolled, err := srd521.ResolveCheck(g.sheet, check, srd521.Difficulty{Value: g.plan.Action.DC, OutcomeKnown: true}, g.dice)
	if err != nil {
		return false, err
	}
	receipt := rolled.PlayerReceipt()
	g.r.Check = &receipt
	return rolled.Success(), nil
}

// rolled is the check as the narrative tells it.
func (g *gearRun) rolled() string {
	if g.r.Check == nil {
		return ""
	}
	return fmt.Sprintf("DC %d %s check: %d. ", g.plan.Action.DC, srd521.CheckTitle(g.plan.Action.Ability, g.plan.Action.Skill), g.r.Check.Total)
}

// mundaneSaver is a creature about to make a Dexterity saving throw against something that
// isn't magic, so that Magic Resistance doesn't help it.
func mundaneSaver(ctx context.Context, tx pgx.Tx, campaign, by, id uuid.UUID, cover string, dc int, encounter *combat.Encounter, facts *game.CreatureFacts) (*areaSaver, error) {
	saver, err := saverForFacts(ctx, tx, campaign, by, id, "dexterity", cover, dc, encounter, facts)
	if err != nil {
		return nil, err
	}
	if facts == nil {
		return saver.notSpell(), nil
	}
	saver.Save.Advantage = encounter.DodgingOnDexSave(id) || encounter.Hasted(id)
	saver.Notes = slices.DeleteFunc(saver.Notes, func(note string) bool { return note == srd521.MagicResistanceAdvantage })
	if actor := encounterActor(encounter, id); actor != nil {
		if term, ok := srd521.ExhaustionTerm(actor.Exhaustion); ok {
			saver.Save.Modifier += term.Value
		}
	}
	return saver, nil
}

// throw resolves a thrown flask, vial or net.
func (g *gearRun) throw() error {
	target := g.plan.Target(g.request.TargetID)
	thrown, known := srd521.ThrownGearOf(g.plan.Action.Slug)
	if target == nil || !known {
		return ErrActionRefresh
	}
	g.r.Target, g.r.DamageType = target.Name, thrown.Type
	if g.encounter != nil {
		if err := g.encounter.PlayerAttackRoll(false, false); err != nil {
			return err
		}
	}
	if err := g.spend(); err != nil {
		return err
	}
	if target.Object != nil {
		return g.throwAtObject(target, thrown)
	}
	if target.Facts == nil || g.encounter == nil {
		return ErrActionRefresh
	}
	save := srd521.SaveRoll{DC: g.plan.DC, Auto: true, Success: true}
	if !thrown.Holds || target.Size != "huge" && target.Size != "gargantuan" {
		saver, err := mundaneSaver(g.ctx, g.tx, g.campaign, g.pc.ID, target.ID, target.Cover, g.plan.DC, g.encounter, target.Facts)
		if err != nil {
			return err
		}
		if save, err = saver.Save.Roll(g.dice); err != nil {
			return err
		}
	}
	g.r.Save = &save
	begins := fmt.Sprintf("You throw the %s at %s", g.r.Item, target.Name)
	if thrown.Holds {
		return g.net(target, save, begins)
	}
	switch {
	case save.Success:
		g.r.Reason = begins + fmt.Sprintf(", which succeeds on its DC %d Dexterity save and takes no damage.", g.plan.DC)
		return nil
	case target.Facts.Defense == nil || !thrown.Hurts(target.Facts.Defense.Type):
		g.r.Reason = begins + fmt.Sprintf(", which fails its DC %d Dexterity save, but %s hurts only a Fiend or an Undead.", g.plan.DC, g.r.Item)
		return nil
	}
	rolls, total, err := srd521.RollCohortDice(thrown.Dice, thrown.Sides, g.dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(g.ctx, g.tx, g.campaign, target.ID, srd521.DamagePart{Type: thrown.Type, Amount: total}, g.encounter)
	if err != nil {
		return err
	}
	g.encounter.SetHP(target.ID, hp)
	g.r.Dice, g.r.Damage, g.r.Resisted = rolls, taken, resisted
	g.r.Reason = begins + fmt.Sprintf(", which fails its DC %d Dexterity save and takes %d %s damage (%s)%s.", g.plan.DC, taken, titled(thrown.Type), joinFaces(rolls), srd521.ResistanceNote(resisted))
	if thrown.Burns && hp > 0 && activeEncounter(g.encounter) {
		if submerged(g.encounter) {
			g.r.Reason += " Under water it doesn't catch fire."
			return nil
		}
		g.encounter.Burn(g.request.ActionID.String(), g.pc.ID, target.ID)
		g.r.SourceIDs = append(g.r.SourceIDs, srd521.BurningHazardSource)
		g.r.Reason += fmt.Sprintf(" %s starts burning.", target.Name)
	}
	return nil
}

// throwAtObject has no save: an object has no Dexterity.
func (g *gearRun) throwAtObject(target *game.GearTarget, thrown srd521.ThrownGear) error {
	rolls, total, err := srd521.RollCohortDice(thrown.Dice, thrown.Sides, g.dice)
	if err != nil {
		return err
	}
	harm, err := damageObject(g.ctx, g.tx, g.campaign, *target.Object, []srd521.DamagePart{{Type: thrown.Type, Amount: total}}, g.encounter, g.now)
	if err != nil {
		return err
	}
	g.r.Save, g.r.Dice, g.r.Damage = &srd521.SaveRoll{DC: g.plan.DC, Auto: true}, rolls, total
	g.r.SourceIDs = append(g.r.SourceIDs, srd521.ObjectBreakSource)
	g.r.Reason = fmt.Sprintf("You throw the %s at the %s (%s), which %s.", g.r.Item, target.Name, joinFaces(rolls), harm.Outcome)
	if !thrown.Burns || harm.Broken {
		return nil
	}
	lit, err := ignite(g.ctx, g.tx, g.campaign, g.request, g.encounter, []game.CohortTarget{*target.Object})
	if err != nil {
		return err
	}
	if len(lit) > 0 {
		g.r.Reason += " It starts burning."
	}
	return nil
}

// net restrains whoever failed its save. Otherwise the Net lies on the ground.
func (g *gearRun) net(target *game.GearTarget, save srd521.SaveRoll, begins string) error {
	left := srd521.LeftGear{ID: g.request.ActionID.String()}
	switch {
	case save.Success && save.Auto:
		g.r.Reason = begins + ", which is too big for it."
	case save.Success:
		g.r.Reason = begins + fmt.Sprintf(", which succeeds on its DC %d Dexterity save.", g.plan.DC)
	default:
		hold, _ := srd521.GearHoldOf(g.plan.Action.Slug)
		applied, err := ApplyConditionInstance(g.ctx, g.tx, g.campaign, target.ID, g.encounter, hold.Instance(left.ID), g.dice)
		if err != nil {
			return err
		}
		g.r.Reason = begins + fmt.Sprintf(", which fails its DC %d Dexterity save, but nothing restrains it.", g.plan.DC)
		if applied.Applied {
			left.Holds, left.Holder = target.ID.String(), target.Name
			g.r.Reason = begins + fmt.Sprintf(", which fails its DC %d Dexterity save: it has the Restrained condition until it escapes.", g.plan.DC)
		}
	}
	return g.leave(left)
}

// bind puts a Rope, a Chain or Manacles on a creature.
func (g *gearRun) bind() error {
	target := g.plan.Target(g.request.TargetID)
	hold, known := srd521.GearHoldOf(g.plan.Action.Slug)
	if target == nil || !known {
		return ErrActionRefresh
	}
	g.r.Target = target.Name
	success, err := g.check()
	if err != nil {
		return err
	}
	if !success {
		g.r.Reason = fmt.Sprintf("%sYou don't get the %s on %s.", g.rolled(), g.r.Item, target.Name)
		return nil
	}
	if err := g.spend(); err != nil {
		return err
	}
	left := srd521.LeftGear{ID: g.request.ActionID.String(), Holds: target.ID.String(), Holder: target.Name}
	if g.encounter != nil {
		applied, err := ApplyConditionInstance(g.ctx, g.tx, g.campaign, target.ID, g.encounter, hold.Instance(left.ID), g.dice)
		if err != nil {
			return err
		}
		if !applied.Applied {
			left.Holds, left.Holder = "", ""
			g.r.Reason = fmt.Sprintf("%sThe %s doesn't hold %s.", g.rolled(), g.r.Item, target.Name)
			return g.leave(left)
		}
	}
	g.r.Reason = fmt.Sprintf("%sYou bind %s with the %s. It has the Restrained condition until it escapes.", g.rolled(), target.Name, g.r.Item)
	if hold.Condition == srd521.ConditionManacled {
		g.r.Reason = fmt.Sprintf("%sYou put the %s on %s and keep the key. It has Disadvantage on attack rolls while it wears them.", g.rolled(), g.r.Item, target.Name)
	}
	return g.leave(left)
}

// fix fastens the Manacles of a creature to an Iron Spike.
func (g *gearRun) fix() error {
	target := g.plan.Target(g.request.TargetID)
	if target == nil {
		return ErrActionRefresh
	}
	i := slices.IndexFunc(g.plan.Left, func(l srd521.LeftGear) bool { return l.Slug == "manacles" && l.Holds == target.ID.String() })
	if i < 0 {
		return ErrActionRefresh
	}
	left := g.plan.Left[i]
	if err := g.spend(); err != nil {
		return err
	}
	g.r.Target = target.Name
	if g.encounter != nil {
		if _, err := ApplyConditionInstance(g.ctx, g.tx, g.campaign, target.ID, g.encounter, left.Hold().Fixed(left.ID), g.dice); err != nil {
			return err
		}
	}
	g.r.Reason = fmt.Sprintf("You hammer in an Iron Spike and fasten the Manacles of %s to it. It has the Restrained condition while it wears them.", target.Name)
	return changeOneGear(g.ctx, g.tx, g.campaign, g.pc.ID, left.ID, func(l *srd521.LeftGear) bool { l.Fixed = true; return true })
}

// lay puts something on the ground.
func (g *gearRun) lay() error {
	if err := g.spend(); err != nil {
		return err
	}
	rule, known := srd521.GroundGearOf(g.plan.Action.Slug)
	if !known {
		return ErrActionRefresh
	}
	id := g.request.ActionID.String()
	if g.encounter != nil {
		g.encounter.LayGear(id, rule.Slug)
	}
	g.r.Reason = map[string]string{
		"ball-bearings": "You spill the Ball Bearings over the 10-foot square in front of you.",
		"caltrops":      "You spread the Caltrops over the 5-foot square in front of you.",
		"hunting-trap":  "You set the Hunting Trap in the 5-foot square in front of you and fasten its chain.",
		"oil":           "You pour the Oil over the 5-foot square in front of you.",
	}[rule.Slug]
	return g.leave(srd521.LeftGear{ID: id, Laid: true})
}

// light sets fire to poured Oil. Nothing is left of it afterwards.
func (g *gearRun) light() error {
	if g.plan.Back == nil || g.encounter == nil {
		return ErrActionRefresh
	}
	laid := g.encounter.LaidGearOf(g.plan.Back.ID)
	if laid == nil {
		return ErrActionRefresh
	}
	laid.LitRound, laid.LitBy = g.encounter.Round, g.pc.ID
	g.r.Reason = "You strike a spark and the poured Oil burns, until the end of your turn 2 rounds from now."
	return changeOneGear(g.ctx, g.tx, g.campaign, g.pc.ID, laid.ID, func(*srd521.LeftGear) bool { return false })
}

// coat puts Basic Poison on a weapon or on ammunition.
func (g *gearRun) coat() error {
	target := g.plan.Target(g.request.TargetID)
	if target == nil || target.Weapon == nil {
		return ErrActionRefresh
	}
	if err := g.spend(); err != nil {
		return err
	}
	poison := srd521.CoatWith(g.request.ActionID.String(), target.Weapon.Slug, target.Weapon.Quantity, g.now)
	if err := setItemProperties(g.ctx, g.tx, g.campaign, g.pc.ID, target.ID, map[string]any{srd521.WeaponPoisonKey: poison}); err != nil {
		return err
	}
	what := "your " + target.Name
	if _, ammunition := srd521.PoisonFits(target.Weapon.Slug); ammunition {
		what = fmt.Sprintf("%d of your %s", poison.Left, target.Name)
	}
	g.r.Target = target.Name
	g.r.Reason = fmt.Sprintf("You coat %s with the poison. For 1 minute, the next creature that takes Piercing or Slashing damage from it takes an extra 1d4 Poison damage.", what)
	return nil
}

// take is a dose of Antitoxin or Perfume.
func (g *gearRun) take() error {
	effect, known := srd521.GearEffect(g.plan.Action.Slug, g.request.ActionID.String(), g.now)
	if !known {
		return ErrActionRefresh
	}
	if err := g.spend(); err != nil {
		return err
	}
	g.r.Reason = fmt.Sprintf("You use the %s. %s", g.r.Item, srd521.GearEffectText(g.plan.Action.Slug))
	return storePotion(g.ctx, g.tx, g.campaign, g.pc.ID, effect)
}

// stabilize is one use of a Healer's Kit.
func (g *gearRun) stabilize() error {
	target := g.plan.Target(g.request.TargetID)
	if target == nil {
		return ErrActionRefresh
	}
	if err := g.spend(); err != nil {
		return err
	}
	g.r.Target = target.Name
	g.r.Reason = fmt.Sprintf("You tend to %s with the Healer's Kit: %s is Stable at 0 Hit Points.", target.Name, target.Name)
	return saveDeathSaves(g.ctx, g.tx, g.campaign, target.ID, srd521.DeathSaves{Stable: true})
}

// anchor fastens the character with its Climber's Kit, or undoes that.
func (g *gearRun) anchor() error {
	if g.plan.Action.Use == "undo" {
		if g.encounter != nil {
			g.encounter.Anchor = nil
		}
		g.r.Reason = "You undo your anchor."
		return guarded(g.ctx, g.tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, g.pc.ID, g.campaign, game.AnchorKey)
	}
	if g.encounter != nil {
		g.encounter.Anchor = &combat.Anchor{}
	}
	encoded, err := json.Marshal(map[string]any{"location_id": g.pc.CurrentLocationID})
	if err != nil {
		return err
	}
	g.r.Reason = fmt.Sprintf("You anchor yourself with the Climber's Kit. You can't fall or move more than %d feet from the anchor until you undo it.", srd521.AnchorFeet)
	return setStat(g.ctx, g.tx, g.campaign, g.pc.ID, game.AnchorKey, encoded)
}

// tell is a use that the storyteller takes from there.
func (g *gearRun) tell() error {
	a := g.plan.Action
	success, err := g.check()
	if err != nil {
		return err
	}
	if err := g.spend(); err != nil {
		return err
	}
	g.r.TimeAfter += a.Seconds
	words := a.Done
	if !success {
		words = a.Fails
	} else if g.plan.Note != "" {
		words = strings.TrimSpace(words + " " + g.plan.Note)
	}
	g.r.Reason = g.rolled() + words
	if a.Loud {
		g.r.Reason += soundsOff(g.encounter)
	}
	return nil
}

// takeBack gets gear back from the ground or off the creature it holds.
func (g *gearRun) takeBack() error {
	back := *g.plan.Back
	if back.Kept {
		g.r.Reason = fmt.Sprintf("You say the command word, and the %s coils up in your hand.", back.Name)
		if creature, err := uuid.Parse(back.Holds); err == nil {
			g.r.Target = back.Holder
			g.r.Reason = fmt.Sprintf("You say the command word and release %s from the %s.", back.Holder, back.Name)
			if g.encounter != nil {
				g.encounter.FreeOfGear(creature, back.ID)
			}
		}
		return changeOneGear(g.ctx, g.tx, g.campaign, g.pc.ID, back.ID, func(*srd521.LeftGear) bool { return false })
	}
	rule, _ := srd521.GroundGearOf(back.Slug)
	if back.Holds != "" {
		creature, err := uuid.Parse(back.Holds)
		if err != nil {
			return ErrActionRefresh
		}
		g.r.Target = back.Holder
		success, err := g.check()
		if err != nil {
			return err
		}
		if !success {
			g.r.Reason = fmt.Sprintf("%sYou don't get %s out of the %s.", g.rolled(), back.Holder, back.Name)
			if harm := back.Hold().Harm; harm > 0 && g.encounter != nil {
				hp, taken, resisted, err := damageCreature(g.ctx, g.tx, g.campaign, creature, srd521.DamagePart{Type: "piercing", Amount: harm}, g.encounter)
				if err != nil {
					return err
				}
				g.encounter.SetHP(creature, hp)
				g.r.Damage, g.r.DamageType, g.r.Resisted = taken, "piercing", resisted
				g.r.Reason += fmt.Sprintf(" The trap deals it %d Piercing damage.", taken)
			}
			return nil
		}
		if g.encounter != nil {
			g.encounter.FreeOfGear(creature, back.ID)
		}
		g.r.Reason = fmt.Sprintf("%sYou take the %s off %s, who is free.", g.rolled(), back.Name, back.Holder)
	} else {
		g.r.TimeAfter += rule.Gather
		g.r.Reason = fmt.Sprintf("You pick up the %s.", back.Name)
		if rule.Gather > 0 {
			g.r.Reason = fmt.Sprintf("You gather the %s, which takes %d minutes.", back.Name, rule.Gather/60)
		}
	}
	if err := g.restore(back); err != nil {
		return err
	}
	return changeOneGear(g.ctx, g.tx, g.campaign, g.pc.ID, back.ID, func(*srd521.LeftGear) bool { return false })
}

// restore puts a piece of gear back among the character's things: on the stack it came
// from, or as a new record when that is gone.
func (g *gearRun) restore(back srd521.LeftGear) error {
	id, err := uuid.Parse(back.ItemID)
	if err != nil {
		return ErrActionRefresh
	}
	tag, err := g.tx.Exec(g.ctx, `UPDATE items SET quantity=quantity+1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>=0 AND properties-$5::text=$4::jsonb`,
		id, g.campaign, g.pc.ID, back.Properties, srd521.GearUsesKey(back.Slug))
	if err != nil {
		return fmt.Errorf("take the gear back: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	_, err = g.tx.Exec(g.ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity) VALUES($1,$2,$3,'misc','common',$4,false,1)`, g.campaign, g.pc.ID, back.Name, back.Properties)
	if err != nil {
		return fmt.Errorf("take the gear back: %w", err)
	}
	return nil
}

// titled is a damage type as a sentence uses it.
func titled(kind string) string {
	if kind == "" {
		return ""
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

// materializeGear brings what the character laid out or bound before the fight into it, and
// the anchor of its Climber's Kit.
func materializeGear(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, dice srd521.Dice) error {
	left, err := srd521.DecodeLeftGear(pc.Stats)
	if err != nil || pc.CurrentLocationID == nil {
		return err
	}
	if game.AnchorOf(pc) != nil {
		encounter.Anchor = &combat.Anchor{}
	}
	for _, g := range left {
		if g.Location != pc.CurrentLocationID.String() {
			continue
		}
		if g.Laid {
			encounter.LayGear(g.ID, g.Slug)
		}
		creature, err := uuid.Parse(g.Holds)
		if err != nil || encounterActor(encounter, creature) == nil {
			continue
		}
		for _, i := range g.Instances() {
			if _, err := ApplyConditionInstance(ctx, tx, campaign, creature, encounter, i, dice); err != nil {
				return err
			}
		}
	}
	return nil
}

// gearOwner is the character whose gear lies around in the fight.
func gearOwner(encounter *combat.Encounter) *combat.EncounterActor {
	i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player })
	if i < 0 {
		return nil
	}
	return &encounter.Actors[i]
}

// treadGear plays what gear on the ground does to whoever just came into it.
func (r *emanationRun) treadGear(ctx context.Context, encounter *combat.Encounter) error {
	for _, step := range encounter.TakeTreads() {
		laid := encounter.LaidGearOf(step.Gear)
		actor := encounterActor(encounter, step.Creature)
		if laid == nil || actor == nil || actor.HP <= 0 && !actor.Player || !activeEncounter(encounter) || !encounter.Strikes(laid, step.Creature) {
			continue
		}
		if err := r.struckByGear(ctx, encounter, laid, actor, "enters"); err != nil {
			return err
		}
	}
	return nil
}

// struckByGear resolves what one piece of gear on the ground does to a creature in it.
func (r *emanationRun) struckByGear(ctx context.Context, encounter *combat.Encounter, laid *combat.LaidGear, actor *combat.EncounterActor, trigger string) error {
	owner := gearOwner(encounter)
	if owner == nil {
		return ErrActionRefresh
	}
	rule := laid.Rule()
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: laid.ID, Spell: rule.Slug, CreatureID: actor.ID.String(), Creature: actor.Name, Trigger: trigger, SourceIDs: []string{srd521.EquipmentIdentityForSlug(rule.Slug)}}
	harm := func(kind string, amount int) (string, error) {
		h, err := damageAreaTarget(ctx, r.tx, r.campaignID, actor.ID, actor.Player, []srd521.DamagePart{{Type: kind, Amount: amount}}, fmt.Sprintf("gear-%s-%d", r.actionID, len(r.areaSaves)), encounter, r.dice)
		if err != nil {
			return "", err
		}
		receipt.Damage = h.Taken
		return fmt.Sprintf("takes %d %s damage", h.Taken, titled(kind)) + h.Note, nil
	}
	if laid.Slug == "oil" {
		text, err := harm("fire", srd521.BurningOilFire)
		if err != nil {
			return err
		}
		receipt.Reason = fmt.Sprintf("%s comes into the burning Oil and %s.", actor.Name, text)
		if trigger == srd521.ZoneTurnEnd {
			receipt.Reason = fmt.Sprintf("%s ends its turn in the burning Oil and %s.", actor.Name, text)
		}
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	var location *uuid.UUID
	if err := r.tx.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, owner.ID, r.campaignID).Scan(&location); err != nil {
		return fmt.Errorf("find the gear on the ground: %w", err)
	}
	facts, err := game.FightFacts(ctx, r.tx, r.campaignID, actor.ID, owner.ID, location, true, encounter)
	if err != nil {
		return err
	}
	saver, err := mundaneSaver(ctx, r.tx, r.campaignID, owner.ID, actor.ID, "none", rule.DC, encounter, facts)
	if err != nil {
		return err
	}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	begins := fmt.Sprintf("%s comes into the %s and", actor.Name, rule.Name)
	if receipt.Success {
		receipt.Reason = fmt.Sprintf("%s succeeds on its DC %d Dexterity save.", begins, rule.DC)
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	receipt.Reason = fmt.Sprintf("%s fails its DC %d Dexterity save", begins, rule.DC)
	if rule.Prone {
		if actor.FallProne() {
			receipt.Reason += ": it has the Prone condition."
		} else {
			receipt.Reason += ", but nothing knocks it Prone."
		}
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	amount := rule.Harm
	if rule.Dice > 0 {
		if receipt.Dice, amount, err = srd521.RollCohortDice(rule.Dice, rule.Sides, r.dice); err != nil {
			return err
		}
	}
	text, err := harm("piercing", amount)
	if err != nil {
		return err
	}
	receipt.Reason += ": it " + text
	down := actor.HP <= 0 || !activeEncounter(encounter)
	if !down && rule.Halts && encounter.Active().ID == actor.ID {
		encounter.Sweep()
		receipt.Reason += " and has a Speed of 0 until its next turn"
	}
	receipt.Reason += "."
	if rule.Catches {
		laid.Spent = true
		holds := ""
		if !down {
			hold, _ := srd521.GearHoldOf(rule.Slug)
			applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, actor.ID, encounter, hold.Instance(laid.ID), r.dice)
			if err != nil {
				return err
			}
			if applied.Applied {
				holds = actor.ID.String()
				receipt.Reason += " The trap's chain holds it."
			}
		}
		if err := changeOneGear(ctx, r.tx, r.campaignID, owner.ID, laid.ID, func(g *srd521.LeftGear) bool {
			g.Laid = false
			if holds != "" {
				g.Holds, g.Holder = holds, actor.Name
			}
			return true
		}); err != nil {
			return err
		}
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

// gearTurnEnd burns whoever ends its turn in burning Oil, and puts the fire out when its
// time is over.
func (r *emanationRun) gearTurnEnd(ctx context.Context, encounter *combat.Encounter) error {
	for _, laid := range slices.Clone(encounter.Laid) {
		g := encounter.LaidGearOf(laid.ID)
		if g == nil || !g.Burns() {
			continue
		}
		creature := encounter.Active()
		if encounter.Treads(*g, creature.ID) && (creature.HP > 0 || creature.Player) && encounter.Strikes(g, creature.ID) {
			if err := r.struckByGear(ctx, encounter, g, creature, srd521.ZoneTurnEnd); err != nil {
				return err
			}
		}
		if !activeEncounter(encounter) {
			return nil
		}
		if encounter.BurnedOut(*g) {
			encounter.TakeGear(g.ID)
			r.areaNotes = append(r.areaNotes, "The poured Oil burns out.")
		}
	}
	return nil
}

// gearBurn is the start of the turn of a creature that Alchemist's Fire set on fire.
func (r *emanationRun) gearBurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	rolls, total, err := srd521.RollCohortDice(t.Dice, t.Sides, r.dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(ctx, r.tx, r.campaignID, t.TargetID, srd521.DamagePart{Type: t.DamageType, Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(t.TargetID, hp)
	name := actorName(encounter, t.TargetID)
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: "alchemists-fire", CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnStart, Dice: rolls, Damage: taken,
		Reason:    fmt.Sprintf("%s burns and takes %d Fire damage (%s)%s.", name, taken, joinFaces(rolls), srd521.ResistanceNote(resisted)),
		SourceIDs: []string{srd521.BurningHazardSource}}
	r.areaSaves = append(r.areaSaves, receipt)
	if hp <= 0 || !activeEncounter(encounter) {
		encounter.EndTurnEffect(t.ID, t.TargetID)
	}
	return nil
}

// smothers is the action of a burning creature to put the fire out by rolling on the ground.
// It takes it when the next burn could be its last, and reports that it did.
func (r *emanationRun) smothers(encounter *combat.Encounter) bool {
	creature := encounter.Active()
	i := slices.IndexFunc(encounter.TurnEffectsOn(creature.ID), func(t combat.TurnEffect) bool { return t.Kind == combat.TurnEffectBurning })
	if i < 0 || creature.HP > srd521.BurningHazardSides || !encounter.Budget.Action || !creature.IsProne() && !creature.FallProne() {
		return false
	}
	encounter.Budget.Action = false
	encounter.EndTurnEffect(encounter.TurnEffectsOn(creature.ID)[i].ID, creature.ID)
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s takes its action to drop down and roll on the ground, which puts the fire out. It has the Prone condition.", creature.Name))
	return true
}

// slipsGear is the action of a creature that the character's gear holds: the check that is
// likeliest to get it out, or a blow that cuts the Net. It reports whether the creature
// took its action.
func (r *emanationRun) slipsGear(ctx context.Context, encounter *combat.Encounter, held srd521.ConditionInstance) (bool, error) {
	hold, known := srd521.GearHoldFrom(held.Source)
	owner, creature := gearOwner(encounter), encounter.Active()
	if !known || owner == nil || !encounter.Budget.Action {
		return false, nil
	}
	id := srd521.HeldGear(held)
	if hold.Once > 0 {
		now, err := r.now(ctx, encounter)
		if err != nil {
			return false, err
		}
		if barred, err := spared(ctx, r.tx, r.campaignID, creature.ID, hold.Slug, now); err != nil || barred {
			return false, err
		}
	}
	best, odds, modifier := srd521.GearEscape{}, 0.0, game.CreatureCheck{}
	for _, way := range hold.Escapes {
		check, ok := game.FoeCheck(encounter, creature.ID, way.Skill, way.Ability[:3])
		if !ok {
			continue
		}
		hampered, err := r.hampered(ctx, encounter, creature, way.Ability)
		if err != nil {
			return false, err
		}
		check.Advantage = check.Advantage || encounter.Strengthened(creature.ID, way.Ability)
		if chance := oddsOf(way.DC-check.Modifier, check.Advantage, hampered); chance > odds {
			best, odds, modifier = way, chance, check
		}
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: id, Spell: hold.Slug, CreatureID: creature.ID.String(), Creature: creature.Name, Trigger: "repeat", SourceIDs: []string{hold.Source}}
	if hold.Slug == "net" {
		if cuts, err := r.cutsNet(ctx, encounter, owner.ID, id, odds, receipt); err != nil || cuts {
			return cuts, err
		}
	}
	if odds == 0 {
		return false, nil
	}
	encounter.Budget.Action = false
	hampered, err := r.hampered(ctx, encounter, creature, best.Ability)
	if err != nil {
		return false, err
	}
	test := srd521.CheckTitle(best.Ability, best.Skill) + " check"
	free, err := srd521.AreaSave{Creature: creatureRoller(creature), Test: test, DC: best.DC, Modifier: modifier.Modifier, Advantage: modifier.Advantage, Disadvantage: hampered}.Resolve(r.dice)
	if err != nil {
		return false, err
	}
	receipt.Success = free
	if !free {
		receipt.Reason = fmt.Sprintf("%s takes its action to get out of your %s and fails the DC %d %s.", creature.Name, hold.Name, best.DC, test)
		if hold.Harm > 0 {
			hp, taken, resisted, err := damageCreature(ctx, r.tx, r.campaignID, creature.ID, srd521.DamagePart{Type: "piercing", Amount: hold.Harm}, encounter)
			if err != nil {
				return false, err
			}
			encounter.SetHP(creature.ID, hp)
			receipt.Damage = taken
			receipt.Reason += fmt.Sprintf(" The trap deals it %d Piercing damage%s.", taken, srd521.ResistanceNote(resisted))
		}
		if hold.Once > 0 {
			now, err := r.now(ctx, encounter)
			if err != nil {
				return false, err
			}
			if err := spare(ctx, r.tx, r.campaignID, creature.ID, hold.Slug, now+hold.Once); err != nil {
				return false, err
			}
			receipt.Reason += " It can't try again for " + srd521.TimeLeft(hold.Once) + "."
		}
		r.areaSaves = append(r.areaSaves, receipt)
		return true, nil
	}
	receipt.Reason = fmt.Sprintf("%s takes its action and %s with a DC %d %s.", creature.Name, best.Does, best.DC, test)
	r.areaSaves = append(r.areaSaves, receipt)
	encounter.FreeOfGear(creature.ID, id)
	return true, r.letGo(ctx, owner.ID, id, best.Breaks)
}

// settleGearEscape is what follows the player's own try to get out of a piece of gear, such as
// the Hunting Trap that it was pushed into: the trap bites when the check fails.
func settleGearEscape(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, held string, escaped bool, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	if !srd521.IsGearHold(held) {
		return "", nil
	}
	if escaped {
		return "", changeOneGear(ctx, tx, campaign, actor, srd521.HeldGear(srd521.ConditionInstance{ID: held, Source: srd521.TrapSource}), func(g *srd521.LeftGear) bool {
			g.Holds, g.Holder = "", ""
			return true
		})
	}
	hit, err := damagePlayer(ctx, tx, campaign, actor, srd521.DamagePart{Type: "piercing", Amount: 1}, false, "hunting-trap:"+held, encounter, dice)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(" The Hunting Trap deals you %d Piercing damage%s.", hit.Taken, srd521.ResistanceNote(hit.Resistance)), nil
}

// letGo records that a piece of gear holds nobody any more, or is broken.
func (r *emanationRun) letGo(ctx context.Context, owner uuid.UUID, id string, broken bool) error {
	magic := ""
	err := changeOneGear(ctx, r.tx, r.campaignID, owner, id, func(g *srd521.LeftGear) bool {
		g.Holds, g.Holder, g.Fixed = "", "", false
		if g.Kept && broken {
			magic = g.ItemID
		}
		return !broken
	})
	if err != nil || magic == "" {
		return err
	}
	item, err := uuid.Parse(magic)
	if err != nil {
		return ErrActionRefresh
	}
	return destroyItem(ctx, r.tx, r.campaignID, owner, item)
}

// cutsNet is a creature that attacks the Net it is in, when that is likelier to free it than
// a check with the chance odds.
func (r *emanationRun) cutsNet(ctx context.Context, encounter *combat.Encounter, owner uuid.UUID, id string, odds float64, receipt *srd521.AreaSaveReceipt) (bool, error) {
	creature := encounter.Active()
	facts, _ := encounter.FactsOf(creature.ID)
	block, ok := game.BlockOf(facts)
	if !ok {
		return false, nil
	}
	i := slices.IndexFunc(block.Actions, func(a srd521.MonsterAction) bool {
		return a.Attack != nil && a.Attack.Reach > 0 && !slices.Contains(srd521.NetImmune, a.Attack.DamageType) && a.Attack.Damage.Average >= srd521.NetHitPoints
	})
	if i < 0 || oddsOf(srd521.NetArmorClass-block.Actions[i].Attack.Bonus, false, true) <= odds {
		return false, nil
	}
	attack := block.Actions[i].Attack
	encounter.Budget.Action = false
	hits, err := srd521.AreaSave{Creature: creatureRoller(creature), Test: "attack roll against the Net", DC: srd521.NetArmorClass, Modifier: attack.Bonus, Disadvantage: true}.Resolve(r.dice)
	if err != nil {
		return false, err
	}
	begins := fmt.Sprintf("%s attacks the Net that it is in (%s)", creature.Name, block.Actions[i].Name)
	defer func() { r.areaSaves = append(r.areaSaves, receipt) }()
	if !hits {
		receipt.Reason = begins + " and misses."
		return true, nil
	}
	rolls, total, err := srd521.RollCohortDice(attack.Damage.Dice, attack.Damage.Sides, r.dice)
	if err != nil {
		return false, err
	}
	receipt.Dice, receipt.Damage = rolls, max(0, total+attack.Damage.Modifier)
	worn := 0
	if err := changeOneGear(ctx, r.tx, r.campaignID, owner, id, func(g *srd521.LeftGear) bool {
		g.Worn += receipt.Damage
		worn = g.Worn
		return worn < srd521.NetHitPoints
	}); err != nil {
		return false, err
	}
	if worn < srd521.NetHitPoints {
		receipt.Reason = begins + fmt.Sprintf(" for %d damage. The Net still holds.", receipt.Damage)
		return true, nil
	}
	receipt.Success = true
	receipt.Reason = begins + fmt.Sprintf(" for %d damage, which cuts it open. %s is free.", receipt.Damage, creature.Name)
	encounter.FreeOfGear(creature.ID, id)
	return true, nil
}

// oddsOf is the chance of a d20 to show at least need.
func oddsOf(need int, advantage, disadvantage bool) float64 {
	p := float64(min(max(21-need, 0), 20)) / 20
	switch {
	case advantage && !disadvantage:
		return 1 - (1-p)*(1-p)
	case disadvantage && !advantage:
		return p * p
	}
	return p
}

// weaponPoison finds the poison that an attack with a weapon brings: on its ammunition, if it
// uses any, or on the weapon itself.
func weaponPoison(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, entry string, weapon srd521.Weapon, prepared *game.StoredAction, attack *srd521.AttackReceipt, target uuid.UUID, hp int, encounter *combat.Encounter, dice srd521.Dice) (int, string, error) {
	item, options, _ := srd521.ParseWeaponEntry(entry)
	id, err := uuid.Parse(item)
	ammo := prepared.Ammo
	if attack.Shot != nil {
		return hp, "", nil
	}
	if weapon.Ammunition != "none" {
		if ammo == nil {
			if ammo, _, err = game.ReadAmmunition(ctx, tx, campaign, actor, weapon, options.Shot, true); err != nil {
				return hp, "", err
			}
		}
		if ammo == nil {
			return hp, "", nil
		}
		id, err = ammo.ItemID, nil
	}
	// A weapon that a spell made is no item.
	if err != nil {
		return hp, "", nil
	}
	return poisonedHit(ctx, tx, campaign, actor, id, ammo != nil, attack, target, hp, prepared.Clock, encounter, dice)
}

// poisonedHit deals the damage of the Basic Poison on the weapon or the ammunition of an
// attack. A poisoned piece of ammunition is gone whether it hits or not.
func poisonedHit(ctx context.Context, tx pgx.Tx, campaign, actor, item uuid.UUID, ammunition bool, attack *srd521.AttackReceipt, target uuid.UUID, hp, now int, encounter *combat.Encounter, dice srd521.Dice) (int, string, error) {
	var properties []byte
	var name string
	err := tx.QueryRow(ctx, `SELECT name,properties FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND properties ? $4::text FOR UPDATE`, item, campaign, actor, srd521.WeaponPoisonKey).Scan(&name, &properties)
	if err == pgx.ErrNoRows {
		return hp, "", nil
	}
	if err != nil {
		return hp, "", fmt.Errorf("read the poisoned weapon: %w", err)
	}
	poison, err := srd521.DecodeWeaponPoison(properties)
	if err != nil || !poison.Live(now) {
		return hp, "", err
	}
	dealt := attack.Outcome != "miss" && attack.Damage > 0 && hp > 0 && (attack.DamageType == "piercing" || attack.DamageType == "slashing")
	if !dealt && !ammunition {
		return hp, "", nil
	}
	note := ""
	if dealt {
		rolls, total, err := poison.Damage(dice)
		if err != nil {
			return hp, "", err
		}
		part := &srd521.ExtraDamage{Dice: rolls, Damage: total, DamageType: "poison"}
		if hp, part.Taken, part.Resistance, err = damageCreature(ctx, tx, campaign, target, srd521.DamagePart{Type: "poison", Amount: total}, encounter); err != nil {
			return hp, "", err
		}
		attack.Poison = part
		attack.SourceIDs = append(attack.SourceIDs, srd521.WeaponPoisonSource)
		note = fmt.Sprintf(" The poison on your %s adds %d (%s) Poison damage; it takes %d.", name, part.Damage, joinFaces(rolls), part.Taken)
	}
	poison.Left--
	return hp, note, setItemProperties(ctx, tx, campaign, actor, item, map[string]any{srd521.WeaponPoisonKey: poison})
}
