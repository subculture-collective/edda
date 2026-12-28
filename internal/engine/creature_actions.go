package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The special actions of the familiar creatures as roster foes
// (docs/familiar-creature-actions.md).

// creatureActionReceipt is the public account of one special action. It names
// no creature ID, immunity record or private fact about the target.
type creatureActionReceipt struct {
	Action string `json:"action"`
	Actor  string `json:"actor"`
	// Target is the foe that a familiar used it on.
	Target  string           `json:"target,omitempty"`
	Outcome string           `json:"outcome"`
	Source  string           `json:"source"`
	Save    *srd521.SaveRoll `json:"save,omitempty"`
	// Damage is what the player took, after its Resistances.
	Damage     int                       `json:"damage,omitempty"`
	DamageDice []int                     `json:"damage_dice,omitempty"`
	Resistance *srd521.ResistanceReceipt `json:"resistance,omitempty"`
	ZeroHP     *srd521.ZeroHPReceipt     `json:"zero_hp,omitempty"`
	// Healing is the potion a companion drank, and Spell the Healing Word it cast.
	Healing *srd521.HealingReceipt  `json:"healing,omitempty"`
	Spell   *srd521.FoeSpellReceipt `json:"spell,omitempty"`
}

// foeSpecial takes the focused roster foe's special action when it has one
// this turn and reports that it did. It walks into range first.
func (r *emanationRun) foeSpecial(ctx context.Context, e *combat.Encounter) (bool, error) {
	_, action, err := e.FoeSpecial()
	if err != nil || action == "" {
		return false, err
	}
	if err := e.SpendFoeSpecial(); err != nil {
		return false, ErrActionRefresh
	}
	foe := encounterActor(e, e.Active().ID)
	player := playerActor(e)
	if foe == nil || player == nil {
		return false, ErrActionRefresh
	}
	receipt := creatureActionReceipt{Actor: foe.Name, Action: action}
	switch action {
	case srd521.FoeSting:
		err = r.foeSting(ctx, e, foe, player, &receipt)
	case srd521.FoeTacticScare:
		err = r.foeScare(ctx, e, foe, player, &receipt)
	case srd521.FoeTacticHeartSight:
		err = r.foeHeartSight(ctx, e, foe, player, &receipt)
	case srd521.FoeTacticInvisibility:
		err = r.foeInvisibility(ctx, e, foe, &receipt)
	case srd521.FoeShapeShift:
		err = r.foeShapeShift(ctx, e, foe, &receipt)
	default:
		err = ErrActionRefresh
	}
	if err != nil {
		return false, err
	}
	r.creatureActions = append(r.creatureActions, receipt)
	// Casting on itself or changing shape leaves the foe's movement, which it
	// spends closing in.
	if (action == srd521.FoeTacticInvisibility || action == srd521.FoeShapeShift) && e.Status == "active" {
		if _, _, err := e.Approach(5); err != nil {
			return false, err
		}
	}
	return true, nil
}

func playerActor(e *combat.Encounter) *combat.EncounterActor {
	for i := range e.Actors {
		if e.Actors[i].Player {
			return &e.Actors[i]
		}
	}
	return nil
}

// foeSting is the Pseudodragon's Sting: a Constitution save against Poison
// damage and an hour of Poisoned, with Unconscious on a failure by 5 or more.
func (r *emanationRun) foeSting(ctx context.Context, e *combat.Encounter, foe, player *combat.EncounterActor, receipt *creatureActionReceipt) error {
	receipt.Source = srd521.PseudodragonStingSource
	now, err := r.now(ctx, e)
	if err != nil {
		return err
	}
	saver, err := saverForFacts(ctx, r.tx, r.campaignID, foe.ID, player.ID, "constitution", "none", srd521.StingDC, e, nil)
	if err != nil {
		return err
	}
	saver.notSpell().against(srd521.ConditionPoisoned)
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	receipt.Save = &save
	// Dealing damage ends the stinger's own Invisibility.
	e.RevealFoe(foe.ID)
	poisoned, unconscious := srd521.StingOutcome(save)
	if !poisoned {
		receipt.Outcome = "success"
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s stings. Constitution saving throw %d against DC %d%s succeeds.", foe.Name, save.Total, save.DC, saver.from()))
		return nil
	}
	watch := watchRoll(e, player.ID)
	remember := func() error {
		return watch.noteSave(ctx, r.tx, r.campaignID, e, foe.ID, "Sting", "constitution", save)
	}
	amount, dice, err := srd521.StingDamage(*e.Foe, r.dice)
	if err != nil {
		return ErrActionRefresh
	}
	damage, err := damagePlayerHit(ctx, r.tx, r.campaignID, player.ID, srd521.DamagePart{Type: "poison", Amount: amount}, nil, false, "npc-sting", e, r.dice)
	if err != nil {
		return err
	}
	receipt.Damage, receipt.DamageDice, receipt.Resistance, receipt.ZeroHP = damage.Taken, dice, damage.Resistance, damage.ZeroHP
	r.concentration = append(r.concentration, damage.Concentration...)
	note := fmt.Sprintf("%s stings. Constitution saving throw %d against DC %d%s fails: %d Poison damage.%s", foe.Name, save.Total, save.DC, saver.from(), damage.Taken, srd521.ResistanceNote(damage.Resistance))
	for _, effect := range damage.Concentration {
		note += " " + effect.Reason
	}
	if damage.ZeroHP != nil {
		note += " " + damage.ZeroHP.Reason
	}
	receipt.Outcome = "damage"
	if damage.ZeroHP != nil && damage.ZeroHP.After.Dead {
		r.areaNotes = append(r.areaNotes, note)
		return remember()
	}
	poison, sleep := srd521.StingInstances(uuid.NewString(), now+srd521.StingPoisonSeconds)
	applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, player.ID, e, poison, r.dice)
	if err != nil {
		return err
	}
	// Unconscious lasts only while the Sting's Poisoned does.
	if !applied.Applied {
		receipt.Outcome = "immune-to-condition"
		r.areaNotes = append(r.areaNotes, note+" You are immune to Poisoned.")
		return remember()
	}
	receipt.Outcome = "poisoned"
	note += " You are Poisoned for 1 hour."
	if actor := encounterActor(e, player.ID); unconscious && actor != nil {
		// An Unconscious creature is Prone, and stays so when the condition ends.
		wasProne := actor.Prone
		actor.Prone = true
		applied, err = ApplyConditionInstance(ctx, r.tx, r.campaignID, player.ID, e, sleep, r.dice)
		if err != nil {
			return err
		}
		if applied.Applied {
			receipt.Outcome = "unconscious"
			note += " The failure by 5 or more also leaves you Unconscious until you take damage or a creature wakes you."
		} else {
			actor.Prone = wasProne
		}
	}
	r.areaNotes = append(r.areaNotes, note)
	return remember()
}

// spendDaily records on a creature when it spent the 1/Day use that key names.
func (r *emanationRun) spendDaily(ctx context.Context, creature uuid.UUID, key string, now int) error {
	raw, err := json.Marshal(map[string]int{"spent_at": now})
	if err != nil {
		return err
	}
	_, err = r.tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, key, raw, creature, r.campaignID)
	return err
}

// releaseInk has every Octopus beside its enemy, whose turn ends, release its ink and
// swim away (docs/underwater-combat.md).
func (r *emanationRun) releaseInk(ctx context.Context, e *combat.Encounter) error {
	for _, id := range e.InkDue() {
		now, err := r.now(ctx, e)
		if err != nil {
			return err
		}
		feet := e.ReleaseInk(id)
		if err := r.spendDaily(ctx, id, srd521.InkKey, now); err != nil {
			return err
		}
		r.areaNotes = append(r.areaNotes, game.InkNote(encounterActor(e, id).Name, feet))
	}
	return nil
}

// foeScare is the Quasit's Scare, once until it completes a Long Rest. The
// Frightened creature repeats the save at the end of each of its turns, and
// succeeds after 1 minute.
func (r *emanationRun) foeScare(ctx context.Context, e *combat.Encounter, foe, player *combat.EncounterActor, receipt *creatureActionReceipt) error {
	receipt.Source = srd521.QuasitScareSource
	now, err := r.now(ctx, e)
	if err != nil {
		return err
	}
	foe.SpentUses = append(foe.SpentUses, srd521.FoeTacticScare)
	if err := r.spendDaily(ctx, foe.ID, srd521.ScareKey, now); err != nil {
		return err
	}
	saver, err := saverForFacts(ctx, r.tx, r.campaignID, foe.ID, player.ID, "wisdom", "none", srd521.ScareDC, e, nil)
	if err != nil {
		return err
	}
	saver.notSpell().against(srd521.ConditionFrightened)
	save, err := saver.Save.Roll(r.dice)
	if err != nil {
		return err
	}
	receipt.Save = &save
	note := fmt.Sprintf("%s uses Scare. Wisdom saving throw %d against DC %d%s", foe.Name, save.Total, save.DC, saver.from())
	waits, err := r.offerCountercharm(ctx, e, foe.ID, saver, save, scareAction, srd521.ConditionFrightened, srd521.QuasitScareSource)
	if err != nil {
		return err
	}
	if waits {
		receipt.Outcome = waitsForCountercharm
		r.areaNotes = append(r.areaNotes, note+". Failure.")
		return nil
	}
	watch := watchRoll(e, player.ID)
	outcome, more, err := r.settleScare(ctx, e, foe, player, save.Success)
	if err != nil {
		return err
	}
	receipt.Outcome = outcome
	r.areaNotes = append(r.areaNotes, note+"."+more)
	return watch.noteSave(ctx, r.tx, r.campaignID, e, foe.ID, scareAction, "wisdom", save)
}

const scareAction = "Scare"

// settleScare is what a save against Scare comes to, and how the turn tells it.
func (r *emanationRun) settleScare(ctx context.Context, e *combat.Encounter, foe, player *combat.EncounterActor, success bool) (outcome, note string, err error) {
	if success {
		return "success", " Success.", nil
	}
	cast := "scare:" + uuid.NewString()
	instance := srd521.ConditionInstance{ID: cast, Condition: srd521.ConditionFrightened, Source: srd521.QuasitScareSource, Creator: foe.ID.String()}
	applied, err := ApplyConditionInstance(ctx, r.tx, r.campaignID, player.ID, e, instance, r.dice)
	if err != nil {
		return "", "", err
	}
	if !applied.Applied {
		return "immune-to-condition", " Failure, but you are immune to Frightened.", nil
	}
	e.StartAffliction(combat.Affliction{CastID: cast, Spell: scareAction, CasterID: foe.ID, TargetID: player.ID, InstanceID: instance.ID, Source: instance.Source, Ability: "wisdom", DC: srd521.ScareDC}, srd521.EncounterRoundsPerMinute)
	return "frightened", " Failure: you are Frightened. You repeat the save at the end of each of your turns, and it ends after 1 minute.", nil
}

// foeHeartSight is the Sprite's Heart Sight, once an encounter. What the
// Sprite learns is saved on the Sprite alone; the receipt and the narrative
// carry only the saving throw.
func (r *emanationRun) foeHeartSight(ctx context.Context, e *combat.Encounter, foe, player *combat.EncounterActor, receipt *creatureActionReceipt) error {
	receipt.Source = srd521.SpriteHeartSightSource
	now, err := r.now(ctx, e)
	if err != nil {
		return err
	}
	foe.SpentUses = append(foe.SpentUses, srd521.FoeTacticHeartSight)
	saver, err := saverForFacts(ctx, r.tx, r.campaignID, foe.ID, player.ID, "charisma", "none", srd521.HeartSightDC, e, nil)
	if err != nil {
		return err
	}
	// A character is a Humanoid, so it rolls.
	save, err := srd521.HeartSightSave(saver.notSpell().Save, "humanoid").Roll(r.dice)
	if err != nil {
		return err
	}
	receipt.Save = &save
	note := fmt.Sprintf("%s looks into your heart. Charisma saving throw %d against DC %d", foe.Name, save.Total, save.DC)
	if save.Success {
		receipt.Outcome = "success"
		r.areaNotes = append(r.areaNotes, note+" succeeds.")
		return nil
	}
	var stats []byte
	if err := r.tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, r.campaignID).Scan(&stats); err != nil {
		return err
	}
	// A Ring of Mind Shielding hides the wearer's thoughts and alignment.
	_, shield := srd521.WornRing(stats, srd521.RingOfMindShieldingID, now)
	alignment := srd521.KnownAlignment(stats)
	if shield != "" {
		alignment = srd521.AlignmentUnknown
	}
	raw, err := json.Marshal(srd521.HeartSightKnowledge{TargetID: player.ID.String(), Alignment: alignment, Emotion: srd521.AlignmentUnknown})
	if err != nil {
		return err
	}
	if _, err := r.tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.HeartSightKey, raw, foe.ID, r.campaignID); err != nil {
		return err
	}
	receipt.Outcome = "failure"
	if shield != "" {
		r.areaNotes = append(r.areaNotes, note+" fails, but your "+shield+" keeps your alignment from it.")
		return nil
	}
	r.areaNotes = append(r.areaNotes, note+" fails: it reads your emotions and alignment.")
	return nil
}

// foeInvisibility casts the Invisibility spell on the foe itself.
func (r *emanationRun) foeInvisibility(ctx context.Context, e *combat.Encounter, foe *combat.EncounterActor, receipt *creatureActionReceipt) error {
	receipt.Source = srd521.SourceID(srd521.InvisibilitySpell)
	now, err := r.now(ctx, e)
	if err != nil {
		return err
	}
	cast, err := srd521.FoeInvisibility(*e.Foe, uuid.NewString(), foe.ID.String(), foe.ID.String(), now)
	if err != nil {
		return ErrActionRefresh
	}
	foe.FoeInvisibility, foe.FoeInvisibilityHits = cast, nil
	receipt.Outcome = "invisible"
	r.areaNotes = append(r.areaNotes, foe.Name+" casts Invisibility on itself.")
	return nil
}

// foeShapeShift puts an Imp or a Quasit in the form its tactic names. The form is saved
// on the creature, so a later encounter finds it as it was left.
func (r *emanationRun) foeShapeShift(ctx context.Context, e *combat.Encounter, foe *combat.EncounterActor, receipt *creatureActionReceipt) error {
	receipt.Source = srd521.ShapeShiftSource(e.Foe.Slug)
	form := srd521.ShapeShiftForm(e.NPCTactic)
	if err := e.ShapeShiftFoe(form); err != nil {
		return ErrActionRefresh
	}
	receipt.Outcome = form
	_, speed, _ := srd521.ShiftFormSpeed(e.Foe.Slug, form)
	if err := saveForm(ctx, r.tx, r.campaignID, foe.ID, form); err != nil {
		return err
	}
	if form == srd521.FoeTrueForm {
		r.areaNotes = append(r.areaNotes, foe.Name+" returns to its true form.")
		return nil
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s takes the form of a %s (%s).", foe.Name, form, speed))
	return nil
}

// saveForm saves on a creature the form of its Shape-Shift that it has now, so a later
// encounter finds it as it was left.
func saveForm(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, form string) error {
	if form == srd521.FoeTrueForm {
		_, err := ownForm(ctx, tx, campaign, id)
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,foe,form}',to_jsonb($1::text)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, form, id, campaign)
	return err
}

// ownForm saves that a creature has its true form, and reports whether another was saved.
func ownForm(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=properties#-'{srd521_target,foe,form}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties#>'{srd521_target,foe,form}' IS NOT NULL`, id, campaignID)
	return tag.RowsAffected() > 0, err
}

// settleFoeInvisibility ends a foe's Invisibility that its time, its state or
// damage has broken: each instance of damage forces a Constitution save to
// keep Concentration.
func (r *emanationRun) settleFoeInvisibility(ctx context.Context, e *combat.Encounter) error {
	if !activeEncounter(e) {
		return nil
	}
	for i := range e.Actors {
		foe := &e.Actors[i]
		if foe.FoeInvisibility == nil {
			continue
		}
		now, err := r.now(ctx, e)
		if err != nil {
			return err
		}
		if foe.HP <= 0 {
			e.RevealFoe(foe.ID)
			continue
		}
		if foe.IsIncapacitated() || now >= foe.FoeInvisibility.ExpiresAt {
			e.RevealFoe(foe.ID)
			r.areaNotes = append(r.areaNotes, foe.Name+"'s Invisibility ends.")
			continue
		}
		hits := foe.FoeInvisibilityHits
		foe.FoeInvisibilityHits = nil
		if len(hits) == 0 {
			continue
		}
		record := e.RosterOf(foe.ID)
		if record == nil {
			return ErrActionRefresh
		}
		stat, err := record.Record()
		if err != nil {
			return ErrActionRefresh
		}
		for _, damage := range hits {
			saver, err := saverForFacts(ctx, r.tx, r.campaignID, foe.ID, foe.ID, "constitution", "none", srd521.DamageConcentrationDC(damage), e,
				&game.CreatureFacts{ID: foe.ID, Name: foe.Name, HP: foe.HP, Defense: &game.SpellDefense{Constitution: stat.Abilities["con"].Save}})
			if err != nil {
				return err
			}
			save, err := saver.Save.Roll(r.dice)
			if err != nil {
				return err
			}
			if !save.Success {
				e.RevealFoe(foe.ID)
				r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s loses Concentration and is visible again.", foe.Name))
				break
			}
		}
	}
	return nil
}

// applySpriteBow gives a settled Enchanting Bow hit its Charmed condition,
// which lasts until the start of the Sprite's next turn. It forces no save.
func applySpriteBow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, e *combat.Encounter, source, target uuid.UUID, action string, attack *srd521.AttackReceipt, dice srd521.Dice) error {
	if action != srd521.SpriteEnchantingBow || attack == nil || (attack.Outcome != "hit" && attack.Outcome != "critical-hit") ||
		attackRedirected(attack) || attack.TargetID != target.String() || !activeEncounter(e) {
		return nil
	}
	profile := e.RosterOf(source)
	actor := encounterActor(e, target)
	if profile == nil || profile.Slug != srd521.FoeSprite || actor == nil || (!actor.Player && actor.HP <= 0) {
		return nil
	}
	if ward, err := mindWard(ctx, tx, campaignID, e, source, target, srd521.ConditionCharmed); err != nil || ward != "" {
		if err == nil {
			attack.Condition = srd521.SpriteBowImmune
		}
		return err
	}
	instance := srd521.ConditionInstance{ID: "enchanting-bow:" + uuid.NewString(), Source: srd521.SpriteBowSource, Condition: srd521.ConditionCharmed, Creator: source.String()}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, target, e, instance, dice)
	if err != nil {
		return err
	}
	attack.SourceIDs = append(attack.SourceIDs, srd521.SpriteBowSource)
	if !applied.Applied {
		attack.Condition = srd521.SpriteBowImmune
		return nil
	}
	e.AddTimed(combat.TimedCondition{HolderID: target, InstanceID: instance.ID, Source: instance.Source, EndsOn: source, AtStart: true})
	attack.Condition = srd521.SpriteBowCharmed
	return nil
}
