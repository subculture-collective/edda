package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func isAcidArrow(intent game.ActionIntent) bool {
	return intent.Kind == srd521.SpellCast && intent.EntryID == srd521.AcidArrowSpell
}

// preparedTarget returns only a target revalidated in this preparation.
func preparedTarget(prepared *game.StoredAction, id uuid.UUID) *game.MartialTarget {
	for i := range prepared.Targets {
		if prepared.Targets[i].ID == id {
			return &prepared.Targets[i]
		}
	}
	return nil
}

// targetArmorClass is a fixture target's Armor Class against the player: its
// pinned or ordinary value, Shield of Faith and the declared cover.
func targetArmorClass(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, target *game.MartialTarget, now int) (int, error) {
	ac := 10
	if target.Bandit != nil {
		m, _, err := target.Bandit.Record()
		if err != nil {
			return 0, ErrActionRefresh
		}
		ac = m.AC
	}
	if target.Beast != nil {
		m, err := target.Beast.Pinned()
		if err != nil {
			return 0, ErrActionRefresh
		}
		ac = m.AC
	}
	if target.Foe != nil {
		m, err := target.Foe.Record()
		if err != nil {
			return 0, ErrActionRefresh
		}
		ac = m.AC
	}
	faith, err := game.ReadFaithEffect(ctx, tx, campaignID, target.ID, now)
	if err != nil {
		return 0, err
	}
	if faith != nil {
		ac += 2
	}
	return ac + target.Space.CoverBonus(), nil
}

// damageCreature applies one instance of damage to an NPC in the caller's
// transaction, after the Resistances its properties hold. It returns its Hit
// Points, the damage it takes and the halving that applied, if any.
func damageCreature(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, part srd521.DamagePart, encounter *combat.Encounter) (int, int, *srd521.ResistanceReceipt, error) {
	target, err := readCreatureDamageTarget(ctx, tx, campaignID, creatureID, encounter)
	if err != nil {
		return 0, 0, nil, err
	}
	damage, resisted, err := target.mitigate(ctx, tx, campaignID, creatureID, part, encounter)
	if err != nil {
		return 0, 0, nil, err
	}
	hp, taken, err := target.commit(ctx, tx, campaignID, creatureID, part.Type, damage, encounter)
	return hp, taken, resisted, err
}

type creatureDamageTarget struct {
	coatingRaw  []byte
	hp          int
	resistances []srd521.ResistanceSource
	foe         *srd521.FoeStatBlock
	block       *srd521.Monster
	summon      *srd521.Summon
	// resting says a knocked-out creature's Short Rest is running.
	resting bool
	// shape is the Beast that a Polymorph makes of it: block is then the Beast's, and
	// its Hit Points take the damage first.
	shape *srd521.Polymorphed
}

func readCreatureDamageTarget(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, encounter *combat.Encounter) (*creatureDamageTarget, error) {
	var hp int
	var resting bool
	var stored, target, coatingRaw, summonRaw, properties []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(hp,0),properties->'srd521_resistances',properties->'srd521_target',properties->'srd521_oil_coating',properties->'`+srd521.SummonKey+`',COALESCE(properties#>>'{`+srd521.KnockOutKey+`,rest}'='`+srd521.KnockOutResting+`',false),properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, creatureID, campaignID).Scan(&hp, &stored, &target, &coatingRaw, &summonRaw, &resting, &properties); err != nil {
		return nil, err
	}
	resistances, err := srd521.DecodeResistances(stored)
	if err != nil {
		return nil, err
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	if walk := srd521.WindWalkOn(properties, now); walk.IsCloud(now) {
		resistances = append(resistances, srd521.WindWalkResistances(walk.Cast)...)
	}
	// A roster foe's stat block has its own Immunities, Vulnerabilities and
	// Resistances.
	foe, block, err := game.RosterFoe(target)
	if err != nil {
		return nil, ErrActionRefresh
	}
	// An owner-ruled foe states its stat block only in the encounter, and one
	// outside a fight in the owner's ruling on who is here.
	if foe == nil && encounter != nil {
		if rf := encounter.RosterOf(creatureID); rf != nil {
			m, err := rf.Record()
			if err != nil {
				return nil, ErrActionRefresh
			}
			foe, block = rf, &m
		}
	}
	if foe == nil && (encounter == nil || encounter.Status != "active") {
		if foe, block, err = game.CompanyFoe(ctx, tx, campaignID, creatureID); err != nil {
			return nil, err
		}
	}
	summon, err := srd521.DecodeSummon(summonRaw)
	if err != nil {
		return nil, ErrActionRefresh
	}
	// A Draconic Spirit's Resistances count like a roster foe's.
	if foe == nil && summon != nil && summon.Draconic() {
		m, err := summon.Record()
		if err != nil {
			return nil, ErrActionRefresh
		}
		block = &m
	}
	shape := game.CreatureShape(properties)
	if shape != nil {
		form, err := shape.Shape()
		if err != nil {
			return nil, ErrActionRefresh
		}
		foe, block, summon = nil, &form.Monster, nil
	}
	return &creatureDamageTarget{coatingRaw: coatingRaw, hp: hp, resistances: resistances, foe: foe, block: block, summon: summon, resting: resting, shape: shape}, nil
}

// mitigate is what one part of damage comes to after the creature's Resistances,
// Immunities and Vulnerabilities, and what says so.
func (t *creatureDamageTarget) mitigate(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, part srd521.DamagePart, encounter *combat.Encounter) (int, *srd521.ResistanceReceipt, error) {
	damage, resisted, err := t.resist(ctx, tx, campaignID, creatureID, part, encounter)
	if err != nil || damage == 0 {
		return damage, resisted, err
	}
	damage, resisted = hallowed(encounter, creatureID, damage, resisted, []srd521.DamagePart{{Type: part.Type, Amount: damage}})
	return damage, resisted, nil
}

func (t *creatureDamageTarget) resist(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, part srd521.DamagePart, encounter *combat.Encounter) (int, *srd521.ResistanceReceipt, error) {
	if part.Type == "thunder" {
		silent, err := game.InSilence(ctx, tx, campaignID, creatureID)
		if err != nil {
			return 0, nil, err
		}
		if silent {
			return 0, srd521.SilenceImmunity(part.Amount), nil
		}
	}
	resistances := slices.Clone(t.resistances)
	if damage := encounter.SanctuaryResistance(creatureID); damage != "" {
		resistances = append(resistances, srd521.ResistanceSource{ID: "natures-sanctuary-" + damage, DamageType: damage, Name: "Nature's Sanctuary", Origin: srd521.NaturesSanctuarySource, Ends: "when it leaves the Cube or the Cube ends"})
	}
	resistances = append(resistances, placeResistances(encounter, creatureID)...)
	if t.block != nil {
		var own []srd521.ResistanceSource
		part.Amount, own = srd521.StatBlockDamage(*t.block, part.Type, part.Amount)
		resistances = append(resistances, own...)
	}
	// Any other summoned creature has its own Immunities and Vulnerabilities too.
	if t.summon != nil && t.block == nil && !summonTraitsApplied(ctx) {
		part.Amount = srd521.SummonDamage(*t.summon, part.Type, part.Amount)
	}
	// A Petrified creature has Resistance to all damage.
	if actor := encounterActor(encounter, creatureID); actor != nil {
		resistances = append(resistances, srd521.PetrifiedResistances(actor.Conditions)...)
	}
	// The Boon of Irresistible Offense's own Bludgeoning, Piercing and
	// Slashing damage ignores Resistance, whatever grants it.
	if penetratesPhysical(ctx, part.Type) {
		resistances = slices.DeleteFunc(resistances, func(s srd521.ResistanceSource) bool { return srd521.IsPhysicalDamage(s.DamageType) })
	}
	damage, resisted, err := srd521.ApplyResistance(resistances, part)
	if err != nil || damage == 0 {
		return damage, resisted, err
	}
	if part.Type == "fire" {
		coating, err := srd521.DecodeOilCoating(t.coatingRaw)
		if err != nil {
			return 0, nil, err
		}
		now, err := damageClock(ctx, tx, campaignID, encounter)
		if err != nil {
			return 0, nil, err
		}
		if coating.Live(now) {
			bonus := srd521.OilBonusFire
			if t.block != nil {
				bonus, _ = srd521.StatBlockDamage(*t.block, part.Type, bonus)
			}
			part.Amount += bonus
			damage, resisted, err = srd521.ApplyResistance(resistances, part)
			if err != nil {
				return 0, nil, err
			}
			resisted = srd521.WithBurningOil(resisted, part.Amount, damage)
		}
	}
	return damage, resisted, nil
}

// maxHP is the creature's Hit Point maximum: what the fight says, or its stat block.
func (t *creatureDamageTarget) maxHP(encounter *combat.Encounter, id uuid.UUID) int {
	if actor := encounterActor(encounter, id); actor != nil && actor.MaxHP > 0 {
		return actor.MaxHP
	}
	if t.block != nil {
		return max(t.hp, t.block.HP.Average)
	}
	return t.hp
}

func (t *creatureDamageTarget) commit(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, damageType string, damage int, encounter *combat.Encounter) (int, int, error) {
	if strikeOn(ctx, creatureID).landed() {
		return 0, 0, nil
	}
	if damage == 0 {
		return t.hp, 0, nil
	}
	dealt := damage
	damage, err := t.absorb(ctx, tx, campaignID, creatureID, damage, encounter)
	if err != nil {
		return 0, 0, err
	}
	absorbed, hp := dealt-damage, t.hp
	// A melee hit that knocks the creature out leaves it at 1 Hit Point,
	// neither dead nor saved by its own traits, and discards the rest of its
	// damage. The attack goes on as if it had dropped (applyKnockOut).
	knockOut := knocksOut(ctx, creatureID, hp, damage)
	// Damage interrupts a Short Rest.
	if t.resting {
		if err := interruptKnockOut(ctx, tx, campaignID, creatureID); err != nil {
			return 0, 0, err
		}
	}
	// Undead Fortitude: a creature with it that would drop to 0 Hit Points makes a
	// Constitution saving throw and may stay at 1.
	if knockOut == nil && t.foe.UndeadFortitude() && damage >= hp && hp > 0 {
		if damage, err = undeadFortitude(ctx, creatureID, *t.foe, hp, damage, damageType, encounter); err != nil {
			return 0, 0, err
		}
	}
	// The page of a Warlock's Book of Shadows does the same for a creature whose name is
	// on it, unless what is left of the damage kills it outright.
	if knockOut == nil && damage >= hp && hp > 0 && damage-hp < t.maxHP(encounter, creatureID) {
		saved, err := spendProtectors(ctx, tx, campaignID, creatureID)
		if err != nil {
			return 0, 0, err
		}
		if saved {
			damage = hp - 1
			encounter.NoteProtected(creatureID)
		}
	}
	before := hp
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return 0, 0, err
	}
	death, err := json.Marshal(srd521.NewDeathRecord(now, srd521.DeathByDamage))
	if err != nil {
		return 0, 0, err
	}
	if knockOut != nil {
		knockOut.done = true
		_, err = tx.Exec(ctx, `UPDATE npcs SET hp=1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID)
		hp, before = 0, 0
	} else {
		// Damage that kills the creature also records when, for revival rules.
		err = tx.QueryRow(ctx, `UPDATE npcs SET hp=GREATEST(0,hp-$1),alive=(hp-$1>0),properties=CASE WHEN alive AND hp-$1<=0 THEN jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.DeathRecordKey+`}',$4::jsonb) ELSE properties END,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 RETURNING hp`, damage, creatureID, campaignID, death).Scan(&hp)
	}
	if err == nil && hp == 0 && before > 0 {
		recordKill(ctx, creatureID)
		// A spell the creature cast on the player ends with its Concentration.
		encounter.EndFoeCasts(creatureID)
		// A steed at 0 Hit Points disappears, and a giant insect. An animated object is
		// an object again (settleFleeting), which takes the damage that was left.
		if t.summon != nil && t.summon.SharesInitiative() {
			gone := map[string]any{}
			if t.summon.Animated() {
				gone[srd521.RevertedObjectKey] = map[string]int{"damage": damage - before}
			}
			if _, err := tx.Exec(ctx, `UPDATE npcs SET location_id=NULL,properties=properties||$3 WHERE id=$1 AND campaign_id=$2`, creatureID, campaignID, gone); err != nil {
				return 0, 0, err
			}
		}
	}
	// Damage ends Animal Friendship on the creature that takes it, and a Cunning
	// Strike Knock Out.
	encounter.EndFriendshipOnDamage(creatureID)
	encounter.EndKnockOutOnDamage(creatureID)
	// It wakes a creature that a Pseudodragon's Sting left Unconscious.
	if actor := encounterActor(encounter, creatureID); actor != nil {
		actor.Conditions, _ = srd521.WakeStung(actor.Conditions)
	}
	// Hideous Laughter saves again when it takes damage.
	encounter.MarkLaughterDamaged(creatureID)
	encounter.MarkDamageSave(creatureID)
	// Damage ends Sleep on the creature, and a charm, which then knows who charmed
	// it.
	if err == nil {
		err = recordCharmEnded(ctx, tx, campaignID, encounter.EndOnDamage(creatureID))
	}
	if err == nil {
		err = game.HurtHeld(ctx, tx, campaignID, creatureID)
	}
	return hp, absorbed + damage, err
}

// confirmAcidArrow rolls the attack, applies the immediate damage, spends the
// slot and, after a hit, saves exactly one event for the end of the target's
// next turn, all inside the confirmation transaction.
func confirmAcidArrow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.AcidArrowReceipt, error) {
	target := preparedTarget(prepared, request.TargetID)
	if target == nil || encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
	if err != nil {
		return nil, err
	}
	// Slow takes 2 off its Armor Class.
	ac -= encounter.ArmorPenalty(target.ID)
	bless, err := game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock)
	if err != nil {
		return nil, err
	}
	cast, err := srd521.ResolveAcidArrow(sheet, request.Intent.SlotLevel, ac, srd521.IncomingAttack{Disadvantage: game.AcidArrowDisadvantage(encounter), AttackerBless: bless, By: playerRoller(pc)}, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	cast.Attack.TargetID, cast.Attack.Target = target.ID.String(), target.Name
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,wizard,level_2_slots}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, cast.SlotsAfter, pc.ID, campaignID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	if cast.Hit() {
		// Scheduled before the damage: a target it defeats ends the encounter,
		// which then closes the event instead of applying it.
		event, err := encounter.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: request.ActionID.String(), Spell: srd521.AcidArrowSpell, CasterID: pc.ID.String(), TargetID: target.ID.String(), Target: target.Name, DamageType: cast.Attack.DamageType})
		if err != nil {
			return nil, ErrActionRefresh
		}
		cast.Delayed = &event
	}
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: cast.Attack.DamageType, Amount: cast.Attack.Damage}, encounter)
	if err != nil {
		return nil, err
	}
	cast.Attack.Damage, cast.Attack.Resistance = taken, resisted
	encounter.SetHP(target.ID, hp)
	return cast, nil
}

func acidArrowNarrative(caster string, cast *srd521.AcidArrowReceipt) string {
	a := cast.Attack
	narrative := fmt.Sprintf("%s casts Acid Arrow at %s: %s (total %d), %d acid damage. One level 2 slot spent; %d remain.", caster, a.Target, a.Outcome, a.Total, a.Damage, cast.SlotsAfter)
	if note := a.RollNote(); note != "" {
		narrative += " " + note
	}
	narrative += srd521.ResistanceNote(a.Resistance)
	if cast.Delayed != nil {
		narrative += fmt.Sprintf(" 2d4 more acid damage waits for the end of %s's next turn.", a.Target)
	}
	return narrative
}

// settleDelayed resolves each delayed event whose turn has ended and, once
// the encounter is over, closes those still waiting.
func settleDelayed(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.DelayedDamage, error) {
	return encounter.SettleDelayed(func(event srd521.DelayedDamage) (srd521.DelayedDamage, error) {
		resolved, err := srd521.ResolveDelayedAcid(event, dice)
		if err != nil {
			return event, err
		}
		target, err := uuid.Parse(resolved.TargetID)
		if err != nil {
			return event, err
		}
		hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target, srd521.DamagePart{Type: resolved.DamageType, Amount: resolved.Damage}, encounter)
		if err != nil {
			return event, err
		}
		encounter.SetHP(target, hp)
		return resolved.Taking(taken, resisted), nil
	})
}

// PreviewAcidArrow prepares the acting character's Acid Arrow for the TUI.
func (e *Engine) PreviewAcidArrow(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	return e.previewSpellFixture(ctx, campaignID, game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AcidArrowSpell, SlotLevel: srd521.AcidArrowSlotLevel},
		`p.stats#>>'{srd521,class}'='wizard'`, "/acid-arrow")
}
