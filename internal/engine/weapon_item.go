package engine

import (
	"context"
	"encoding/json"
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

// weaponItemHit is one hit with a named magic weapon (srd521/weapon_items.go):
// the creature's type and Hit Points as the attack found it, and whether the
// weapon cut its head off.
type weaponItemHit struct {
	target *game.MartialTarget
	attack *srd521.AttackReceipt
	kind   string
	before int
	severs bool
}

// startWeaponItem puts the named magic weapon on the attack about to be rolled
// and gives the roll its bonus against this creature, which a Mace of Smiting
// raises against a Construct.
func startWeaponItem(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, prepared *game.StoredAction, target *game.MartialTarget, facts *srd521.IncomingAttack) (*srd521.WeaponItemReceipt, error) {
	if prepared.WeaponItem == nil {
		return nil, nil
	}
	kind, err := game.MagicCreatureType(ctx, tx, campaignID, target.ID, target.CreatureType())
	if err != nil {
		return nil, err
	}
	facts.MagicWeapon = srd521.WeaponItemBonus(prepared.WeaponItem.Family, kind)
	receipt := *prepared.WeaponItem
	return &receipt, nil
}

// rollWeaponItem rolls the damage the weapon's magic adds to a hit. It returns
// nil for a miss and for any other weapon.
func rollWeaponItem(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, weaponID string, target *game.MartialTarget, attack *srd521.AttackReceipt, encounter *combat.Encounter, dice srd521.Dice) (*weaponItemHit, error) {
	if attack.WeaponItem == nil || attack.Outcome == "miss" {
		return nil, nil
	}
	weapon, known := srd521.LookupWeapon(weaponID)
	if !known {
		return nil, ErrActionRefresh
	}
	kind, err := game.MagicCreatureType(ctx, tx, campaignID, target.ID, target.CreatureType())
	if err != nil {
		return nil, err
	}
	hit := &weaponItemHit{target: target, attack: attack, kind: kind, before: target.HP}
	if actor := encounterActor(encounter, target.ID); actor != nil {
		hit.before = actor.HP
	}
	if err := srd521.ApplyWeaponItem(attack, weapon.Damage.Type, kind, dice); err != nil {
		return nil, err
	}
	if srd521.SeversAt(attack) {
		// A creature whose size is unknown is not known to be too big.
		size, _ := target.TargetSize()
		if hit.severs = srd521.Beheads(kind, encounter.SizeNow(target.ID, size), target.ImmuneTo("slashing")); !hit.severs {
			srd521.ApplyVorpal(attack)
		}
	}
	return hit, nil
}

// weaponItemContext is ctx for the damage of an attack a Vorpal Sword makes,
// which ignores Resistance to Slashing damage.
func weaponItemContext(ctx context.Context, attack *srd521.AttackReceipt) context.Context {
	if attack.WeaponItem != nil && attack.WeaponItem.Family == srd521.VorpalSwordID {
		return context.WithValue(ctx, slashingKey{}, true)
	}
	return ctx
}

// follow plays what the weapon does once the hit's damage is dealt: the
// creature has hp left, and the return value is what it has afterwards. The
// text is the narration of the damage and of what followed.
func (h *weaponItemHit) follow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, actionID uuid.UUID, hp int, dice srd521.Dice) (int, string, error) {
	if h == nil {
		return hp, "", nil
	}
	r := h.attack.WeaponItem
	text := ""
	for _, part := range r.Parts() {
		switch {
		case part == nil:
		case len(part.Dice) > 0:
			text += fmt.Sprintf(" %s adds %d (%s) %s damage; it takes %d.", r.Item, part.Damage, joinFaces(part.Dice), part.DamageType, part.Taken)
		default:
			text += fmt.Sprintf(" %s rolled a 20 and adds %d %s damage; it takes %d.", r.Item, part.Damage, part.DamageType, part.Taken)
		}
	}
	var err error
	if r.Family == srd521.SwordOfLifeStealing && r.Twenty != nil && r.Twenty.Taken > 0 {
		err = h.stealLife(ctx, tx, campaignID, pc, encounter)
	} else if hp > 0 {
		hp, err = h.afflict(ctx, tx, campaignID, pc, encounter, actionID, hp, dice)
	}
	if err != nil {
		return hp, "", err
	}
	if r.Effect != "" {
		text += " " + r.Effect
	}
	return hp, text, nil
}

// stealLife gives the wielder the Necrotic damage taken as Temporary Hit Points.
func (h *weaponItemHit) stealLife(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter) error {
	r := h.attack.WeaponItem
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return err
	}
	granted, err := grantTempHP(ctx, tx, campaignID, pc.ID, r.Twenty.Taken, r.Source(), now)
	if err != nil {
		return err
	}
	r.Effect = fmt.Sprintf("%s: %s %s.", r.Item, pc.Name, tempHPOutcome(granted))
	return nil
}

// afflict plays the weapon's effect on a creature its damage left standing.
func (h *weaponItemHit) afflict(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, actionID uuid.UUID, hp int, dice srd521.Dice) (int, error) {
	r, name := h.attack.WeaponItem, h.target.Name
	fiendish := h.kind == "fiend" || h.kind == "undead"
	foe := encounterActor(encounter, h.target.ID)
	switch {
	case h.severs:
		return h.slay(ctx, tx, campaignID, encounter, fmt.Sprintf("%s cuts off %s's head: it dies.", r.Item, name))
	case r.Family == srd521.MaceOfSmitingID && r.Twenty != nil && h.kind == "construct" && hp <= srd521.DestroyedHitPoints:
		return h.slay(ctx, tx, campaignID, encounter, fmt.Sprintf("%s destroys %s, a Construct left with %d Hit Points or fewer.", r.Item, name, srd521.DestroyedHitPoints))
	case r.Family == srd521.NineLivesStealerID && h.attack.Die == 20 && h.before < srd521.NineLivesHitPoints:
		return h.stealSoul(ctx, tx, campaignID, encounter, hp, dice)
	case r.Family == srd521.GiantSlayerID && h.kind == "giant":
		switch {
		case foe == nil:
			r.Effect = r.Item + ": the saving throw against the Prone condition needs an encounter."
			return hp, nil
		case foe.Prone || h.immune("prone"):
			return hp, nil
		}
		failed, err := h.save(ctx, tx, campaignID, "strength", encounter, dice)
		if err != nil || !failed {
			return hp, err
		}
		foe.Prone = true
		r.Effect += " and has the Prone condition."
	case r.Family == srd521.MaceOfDisruptionID && fiendish && hp <= srd521.DestroyedHitPoints:
		failed, err := h.save(ctx, tx, campaignID, "wisdom", encounter, dice)
		if err != nil || r.Save == nil {
			return hp, err
		}
		if failed {
			return h.slay(ctx, tx, campaignID, encounter, r.Effect+" and is destroyed.")
		}
		if foe == nil {
			return hp, nil
		}
		instance := srd521.ConditionInstance{ID: r.Family + ":" + actionID.String(), Condition: srd521.ConditionFrightened, Source: r.Source(), Creator: pc.ID.String()}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, h.target.ID, encounter, instance, dice)
		if err != nil {
			return hp, err
		}
		if applied.Applied {
			encounter.AddTimed(combat.TimedCondition{HolderID: h.target.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: pc.ID, SkipApplied: true})
			r.Effect += " It has the Frightened condition until the end of your next turn."
		}
	case r.Family == srd521.SwordOfWoundingID:
		if foe == nil {
			r.Effect = r.Item + ": the saving throw against its wound needs an encounter."
			return hp, nil
		}
		failed, err := h.save(ctx, tx, campaignID, "constitution", encounter, dice)
		if err != nil || !failed {
			return hp, err
		}
		modifier, _ := h.target.SaveModifier("constitution")
		resists := ""
		if h.target.MagicResistant() {
			resists = srd521.MagicResistanceAdvantage
		}
		encounter.AddTurnEffect(combat.TurnEffect{ID: r.ItemID, Kind: combat.TurnEffectWound, Spell: r.Item, CasterID: pc.ID, TargetID: h.target.ID, At: combat.TurnEnd, Ability: "constitution", DC: srd521.WeaponItemSaveDC, Amount: modifier, Choice: resists}, srd521.WoundingRounds)
		r.Effect += " and can't regain Hit Points for 1 hour, saving again at the end of each of its turns."
	}
	return hp, nil
}

func (h *weaponItemHit) immune(condition string) bool {
	return slices.ContainsFunc(h.target.ConditionImmunities(), func(c string) bool { return strings.EqualFold(c, condition) })
}

// slay ends the creature's life outright.
func (h *weaponItemHit) slay(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, effect string) (int, error) {
	h.attack.WeaponItem.Slain, h.attack.WeaponItem.Effect = true, effect
	return 0, killCreatureOutright(ctx, tx, campaignID, h.target.ID, encounter)
}

// save rolls the creature's saving throw against the weapon and starts the
// effect's text with it. A creature whose modifier is unknown makes none, and
// nothing follows.
func (h *weaponItemHit) save(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, ability string, encounter *combat.Encounter, dice srd521.Dice) (failed bool, err error) {
	r := h.attack.WeaponItem
	if r.Save, r.Effect, err = struckSave(ctx, tx, campaignID, h.target, r.Item, srd521.WeaponItemSaveDC, ability, encounter, dice); err != nil || r.Save == nil {
		return false, err
	}
	if r.Save.Success {
		r.Effect += "."
	}
	return !r.Save.Success, nil
}

// struckSave rolls the saving throw a creature makes against the magic of the weapon or the
// ammunition that struck it. The text says how it went, without a full stop. The roll is nil
// for a creature whose modifier is unknown, and the text says what is missing.
func struckSave(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, target *game.MartialTarget, item string, dc int, ability string, encounter *combat.Encounter, dice srd521.Dice) (*srd521.SaveRoll, string, error) {
	modifier, unknown := target.SaveModifier(ability)
	if unknown != nil {
		return nil, fmt.Sprintf("%s needs the creature's %s saving throw: %s.", item, srd521.AbilityLabel(ability), strings.TrimSuffix(unknown.Error(), ".")), nil
	}
	save := srd521.AreaSave{DC: dc, Modifier: modifier, Advantage: target.MagicResistant()}
	var err error
	if save.Bless, err = rollBlessCast(ctx, tx, campaignID, target.ID, encounter); err != nil {
		return nil, "", err
	}
	if actor := encounterActor(encounter, target.ID); actor != nil {
		save.Creature, save.Ability = creatureRoller(actor), ability
		save.AutoFail = actor.Conditions.AutoFailsSave(ability)
		save.Disadvantage = actor.TakeStaggered() || ability == "strength" && encounter.Enfeebled(target.ID) || encounter.Weakened(target.ID, ability) || encounter.CursedSave(target.ID, ability)
		save.Advantage = save.Advantage || encounter.Strengthened(target.ID, ability)
		save.Bane = encounter.BaneOn(target.ID)
	}
	roll, err := save.Roll(dice)
	if err != nil {
		return nil, "", err
	}
	verb := "fails"
	if roll.Success {
		verb = "succeeds on"
	}
	return &roll, fmt.Sprintf("%s: %s %s the DC %d %s saving throw", item, target.Name, verb, roll.DC, srd521.AbilityLabel(ability)), nil
}

// stealSoul is a Nine Lives Stealer's natural 20 on a creature with fewer than
// 100 Hit Points. Its charges are rolled the first time they matter, and each
// life it takes spends one.
func (h *weaponItemHit) stealSoul(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, hp int, dice srd521.Dice) (int, error) {
	r := h.attack.WeaponItem
	if h.kind == "construct" || h.kind == "undead" {
		r.Effect = fmt.Sprintf("%s takes no life from a Construct or an Undead.", r.Item)
		return hp, nil
	}
	id, err := uuid.Parse(r.ItemID)
	if err != nil {
		return hp, ErrActionRefresh
	}
	var stored *int
	if err := tx.QueryRow(ctx, `SELECT (properties->>'`+srd521.ItemLivesKey+`')::int FROM items WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaignID).Scan(&stored); err != nil {
		return hp, err
	}
	lives := 0
	if stored != nil {
		lives = *stored
	} else {
		face := dice.Intn(srd521.NineLivesSides)
		if face < 0 || face >= srd521.NineLivesSides {
			return hp, fmt.Errorf("invalid d%d", srd521.NineLivesSides)
		}
		lives = face + 2
	}
	if lives <= 0 {
		r.Effect = r.Item + " has no charges left, so it takes no life."
		return hp, nil
	}
	failed, err := h.save(ctx, tx, campaignID, "constitution", encounter, dice)
	if err != nil {
		return hp, err
	}
	if failed {
		lives--
		if hp, err = h.slay(ctx, tx, campaignID, encounter, fmt.Sprintf("%s and is slain. The weapon has %d of its charges left.", r.Effect, lives)); err != nil {
			return hp, err
		}
	}
	left, err := json.Marshal(lives)
	if err != nil {
		return hp, err
	}
	return hp, guarded(ctx, tx, `UPDATE items SET properties=jsonb_set(properties,'{`+srd521.ItemLivesKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, left, id, campaignID)
}
