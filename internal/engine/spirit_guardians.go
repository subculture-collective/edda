package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EmanationTrigger is one server-resolved Spirit Guardians trigger: the
// creatures that one committed movement step, or one turn end, forces to save
// at the same moment. Nothing here is decoded from client input.
type EmanationTrigger struct {
	ActionID    uuid.UUID
	CasterID    uuid.UUID
	Kind        string
	Turn        srd521.TurnIdentity
	CreatureIDs []uuid.UUID
	// Now is the campaign time of the trigger.
	Now int
	// Encounter, when set, follows the damage its own creatures take.
	Encounter *combat.Encounter
}

// EmanationOutcome is what one trigger committed. Concentration and ZeroHP are
// the consequences for damaged characters.
type EmanationOutcome struct {
	Saves         []*srd521.EmanationReceipt
	Concentration []*srd521.EffectReceipt
	ZeroHP        []*srd521.ZeroHPReceipt
}

// emanationCreature is one saving creature as the transaction locked it.
type emanationCreature struct {
	srd521.EmanationCreature
	character bool
}

// readEmanationCreature locks one creature and reads its server-only save
// facts. It returns nil for a creature with no Hit Points left.
func readEmanationCreature(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, damageType string, encounter *combat.Encounter) (*emanationCreature, error) {
	var name string
	var hp int
	var alive bool
	var target, ruling []byte
	err := tx.QueryRow(ctx, `SELECT name,COALESCE(hp,0),alive,properties->'srd521_target',properties->'srd521_wisdom_save' FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, creatureID, campaignID).Scan(&name, &hp, &alive, &target, &ruling)
	if err == nil {
		if !alive || hp <= 0 {
			return nil, nil
		}
		if len(target) == 0 {
			if target, err = game.EncounterTargetProfile(encounter, creatureID); err != nil {
				return nil, err
			}
		}
		save, err := game.NPCWisdomSave(target, ruling, damageType)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrActionRefresh, name, err)
		}
		return &emanationCreature{EmanationCreature: srd521.EmanationCreature{ID: creatureID.String(), Name: name, WisdomSave: save}}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var level, maxHP, xp int
	var stats []byte
	err = tx.QueryRow(ctx, `SELECT name,hp,max_hp,level,experience,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, creatureID, campaignID).Scan(&name, &hp, &maxHP, &level, &xp, &stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrActionRefresh
	}
	if err != nil {
		return nil, err
	}
	if hp <= 0 {
		return nil, nil
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: unknown saving throws", ErrActionRefresh, name)
	}
	return &emanationCreature{EmanationCreature: srd521.EmanationCreature{ID: creatureID.String(), Name: name, WisdomSave: sheet.Saves["wisdom"].Value, Lucky: srd521.HasLuck(sheet)}, character: true}, nil
}

// ApplyEmanationTrigger is the trusted adapter that resolves one Spirit
// Guardians trigger inside the caller's transaction. It locks the caster and
// every affected creature, rolls one damage roll for all of them and a save
// for each, applies the damage with a damaged character's Concentration
// consequences, and records one row per cast, creature and turn. A cast that
// ended, a designated creature, the caster and a creature that already saved
// on this turn force nothing and roll nothing.
func ApplyEmanationTrigger(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, trigger EmanationTrigger, dice srd521.Dice) (*EmanationOutcome, error) {
	outcome := &EmanationOutcome{}
	if trigger.ActionID == uuid.Nil || !trigger.Turn.Valid() {
		return nil, fmt.Errorf("a Spirit Guardians trigger needs its action and turn identity")
	}
	var stats []byte
	err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, trigger.CasterID, campaignID).Scan(&stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConcentrationCaster
	}
	if err != nil {
		return nil, err
	}
	cast := game.LiveSpiritGuardians(stats, trigger.Now)
	if cast == nil {
		return outcome, nil
	}
	ids := make([]string, len(trigger.CreatureIDs))
	for i, id := range trigger.CreatureIDs {
		ids[i] = id.String()
	}
	saved, err := game.EmanationSaved(ctx, tx, cast.ID, trigger.Turn)
	if err != nil {
		return nil, err
	}
	// Creatures are locked in one order, whatever order the trigger names.
	due := srd521.EmanationTargets(cast, trigger.CasterID.String(), trigger.Turn, ids, saved)
	slices.Sort(due)
	creatures := []srd521.EmanationCreature{}
	characters := map[string]bool{}
	for _, raw := range due {
		id := uuid.MustParse(raw)
		creature, err := readEmanationCreature(ctx, tx, campaignID, id, cast.SpiritGuardians.DamageType, trigger.Encounter)
		if err != nil {
			return nil, err
		}
		if creature == nil {
			continue
		}
		if creature.Bless, err = rollBlessCast(ctx, tx, campaignID, id, trigger.Encounter); err != nil {
			return nil, err
		}
		wards := areaSaver{}
		if err := wardSave(ctx, tx, campaignID, id, "wisdom", trigger.Encounter, &wards); err != nil {
			return nil, err
		}
		creature.Advantage = wards.Notes
		characters[raw] = creature.character
		creatures = append(creatures, creature.EmanationCreature)
	}
	saves, err := srd521.ResolveEmanationSaves(cast, trigger.CasterID.String(), trigger.Turn, trigger.Kind, creatures, dice)
	if err != nil {
		return nil, err
	}
	for _, save := range saves {
		creature := uuid.MustParse(save.CreatureID)
		part := srd521.DamagePart{Type: save.DamageType, Amount: save.Damage}
		inEncounter := trigger.Encounter != nil && slices.ContainsFunc(trigger.Encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == creature })
		if characters[save.CreatureID] {
			var follows *combat.Encounter
			if inEncounter {
				follows = trigger.Encounter
			}
			source := fmt.Sprintf("spirit-guardians:%s:%d:%s", cast.ID, trigger.Turn.Sequence, save.CreatureID)
			damaged, err := damagePlayer(ctx, tx, campaignID, creature, part, false, source, follows, dice)
			if err != nil {
				return nil, err
			}
			save.Damage, save.Resistance = damaged.Taken, damaged.Resistance
			outcome.Concentration = append(outcome.Concentration, damaged.Concentration...)
			if damaged.ZeroHP != nil {
				outcome.ZeroHP = append(outcome.ZeroHP, damaged.ZeroHP)
			}
		} else {
			hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, creature, part, trigger.Encounter)
			if err != nil {
				return nil, err
			}
			save.Damage, save.Resistance = taken, resisted
			if inEncounter {
				trigger.Encounter.SetHP(creature, hp)
			}
		}
		// The record keeps the damage the creature took.
		record, err := json.Marshal(save)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO emanation_saves(cast_id,creature_id,encounter_id,turn_sequence,round,turn_owner_id,action_id,record) VALUES($1::uuid,$2,$3::uuid,$4,$5,$6::uuid,$7,$8)`, cast.ID, creature, trigger.Turn.EncounterID, trigger.Turn.Sequence, trigger.Turn.Round, trigger.Turn.OwnerID, trigger.ActionID, record); err != nil {
			return nil, err
		}
		outcome.Saves = append(outcome.Saves, save.PublicReceipt())
	}
	return outcome, nil
}

// emanationRun resolves Spirit Guardians through one confirmation and collects
// what it committed.
type emanationRun struct {
	oilMembership        *game.OilSquareRuling
	oilTicks             []srd521.OilSquareDamageReceipt
	tx                   pgx.Tx
	campaignID, actionID uuid.UUID
	dice                 srd521.Dice

	saves []*srd521.EmanationReceipt
	// areaSaves and areaNotes are what a Circle zone or Sleep forced.
	suffocationTicks []*srd521.SuffocationReceipt
	burningTicks     []*srd521.BurningTickReceipt
	areaSaves        []*srd521.AreaSaveReceipt
	areaNotes        []string
	// toldNotes and toldSaves are how many of them areaNarrative has told.
	toldNotes, toldSaves int
	speeds               []*srd521.SpeedReceipt
	concentration        []*srd521.EffectReceipt
	stenchSaves          []ghastStenchReceipt
	mummyGlareSaves      []mummyGlareReceipt
	lifeDrains           []*srd521.LifeDrainReceipt
	creatureActions      []creatureActionReceipt
	// stone are the walls of stone that their casters concentrated on when the
	// action began.
	stone []game.StoneCast
	// blown is how much farther away the wind has pushed the creature whose turn is
	// ending, in feet.
	blown int
	// halved names the cast that halved the active creature's Speed at some
	// point of the movement now resolving, or is empty.
	halved string
}

func (r *emanationRun) now(ctx context.Context, encounter *combat.Encounter) (int, error) {
	if now, ok := encounter.RollClock(); ok {
		return now, nil
	}
	return game.ReadSpellClock(ctx, r.tx, r.campaignID)
}

// refresh ends the Emanation with its caster's Concentration or duration. Call
// it only between movement steps: it records membership without any entry.
func (r *emanationRun) refresh(ctx context.Context, encounter *combat.Encounter) error {
	if encounter == nil {
		return nil
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	return game.RefreshEmanation(ctx, r.tx, r.campaignID, encounter, now)
}

// resolve commits one trigger of the turn in progress and returns how many
// saves it forced.
func (r *emanationRun) resolve(ctx context.Context, encounter *combat.Encounter, kind string, creatures []uuid.UUID) (int, error) {
	if len(creatures) == 0 {
		return 0, nil
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return 0, err
	}
	outcome, err := ApplyEmanationTrigger(ctx, r.tx, r.campaignID, EmanationTrigger{ActionID: r.actionID, CasterID: encounter.Emanation.CasterID, Kind: kind, Turn: encounter.TurnIdentity(), CreatureIDs: creatures, Now: now, Encounter: encounter}, r.dice)
	if err != nil {
		return 0, err
	}
	r.saves = append(r.saves, outcome.Saves...)
	r.concentration = append(r.concentration, outcome.Concentration...)
	return len(outcome.Saves), nil
}

// stepped follows one committed 5-foot step: it records the new membership
// and forces the save of each creature the step brought inside.
func (r *emanationRun) stepped(ctx context.Context, encounter *combat.Encounter, kind string) error {
	if activeEncounter(encounter) && encounter.OilSquare != nil && !encounter.Active().Player {
		return fmt.Errorf("Oil square needs an authoritative NPC movement ruling")
	}
	if err := r.thorns(ctx, encounter); err != nil {
		return err
	}
	if encounter.Emanation == nil {
		return nil
	}
	// The identity must be read before damage can complete the encounter.
	entered, err := encounter.SyncEmanationMembership()
	if err != nil {
		return ErrActionRefresh
	}
	r.noteSpeed(encounter)
	_, err = r.resolve(ctx, encounter, kind, entered)
	return err
}

// endTurn resolves the active creature's save for ending its turn inside, then
// advances. A save that would share this moment with another effect on the
// same creature has no supported order, so the whole action is refused.
func (r *emanationRun) endTurn(ctx context.Context, encounter *combat.Encounter) error {
	if err := r.leavesPhantasm(ctx, encounter); err != nil {
		return err
	}
	if label := encounter.TakeBarred(); label != "" {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("The %s holds %s back.", label, encounter.Active().Name))
	}
	if encounter.Status == "active" && encounter.Emanation != nil {
		if err := r.refresh(ctx, encounter); err != nil {
			return err
		}
	}
	r.recordSpeed(encounter)
	if encounter.Status == "active" && encounter.Emanation != nil {
		creature := encounter.Active().ID
		inside, err := encounter.InsideEmanation(creature)
		if err != nil {
			return ErrActionRefresh
		}
		if inside {
			pending := slices.ContainsFunc(encounter.PendingAtTurnEnd(creature), func(event srd521.DelayedDamage) bool {
				return event.DueRound == encounter.Round && event.DueTurn == encounter.Turn
			})
			forced, err := r.resolve(ctx, encounter, srd521.TriggerTurnEnd, []uuid.UUID{creature})
			if err != nil {
				return err
			}
			if forced > 0 && pending {
				return ErrActionRefresh
			}
		}
	}
	if err := r.areaTurnEnd(ctx, encounter); err != nil {
		return err
	}
	if err := r.blink(ctx, encounter); err != nil {
		return err
	}
	if err := r.releaseInk(ctx, encounter); err != nil {
		return err
	}
	encounter.Advance()
	r.turnStarts(encounter)
	r.halved = ""
	return r.areaTurnStart(ctx, encounter)
}

func (r *emanationRun) noteSpeed(encounter *combat.Encounter) {
	if encounter.Status == "active" {
		if halved, err := encounter.Halved(encounter.Active().ID); err == nil && halved {
			// An isolated Cleric's Emanation, or a class caster's zone.
			if encounter.Emanation != nil {
				r.halved = encounter.Emanation.CastID
			} else if encounter.Zone != nil {
				r.halved = encounter.Zone.CastID
			}
		}
	}
}

// recordSpeed saves the movement account of a creature whose Speed the
// Emanation halved during the movement just resolved.
func (r *emanationRun) recordSpeed(encounter *combat.Encounter) {
	castID := r.halved
	if castID == "" || encounter.Status != "active" {
		return
	}
	r.halved = ""
	creature := encounter.Active()
	base := encounter.BaseSpeed()
	speeds := map[string]int{}
	switch {
	case encounter.Beast != nil:
		if m, err := encounter.Beast.Pinned(); err == nil {
			speeds = maps.Clone(m.Speeds)
		}
	case encounter.Bandit != nil:
		if m, _, err := encounter.Bandit.Record(); err == nil {
			speeds = maps.Clone(m.Speeds)
		}
	}
	speeds["walk"] = base
	halved, err := encounter.Halved(creature.ID)
	if err != nil {
		return
	}
	left := encounter.Budget.Movement
	if got, err := encounter.MovementLeft(); err == nil {
		left = got
	}
	value := srd521.SpeedValue(base, halved)
	receipt := &srd521.SpeedReceipt{RulesVersion: "srd-5.2.1", CastID: castID, CreatureID: creature.ID.String(), Creature: creature.Name, Halved: halved, BaseSpeed: base, Speed: value, Speeds: srd521.ProjectSpeeds(speeds, halved), Moved: encounter.Budget.Moved, Left: max(0, left),
		SourceIDs: []string{"srd-5.2.1:content/spells/spirit-guardians", srd521.SwitchingSpeedAdaptationSource}}
	state := "outside the Emanation"
	switch {
	case halved:
		state = "inside the Emanation"
	case encounter.Emanation == nil && (encounter.Zone == nil || !encounter.Zone.Rule().Halves):
		state = "no longer affected, as Spirit Guardians has ended"
	}
	receipt.Reason = fmt.Sprintf("%s is %s; its Speed is %d (base %d): %d feet moved this turn, %d feet of movement left.", creature.Name, state, value.Value, base, receipt.Moved, receipt.Left)
	r.speeds = append(r.speeds, receipt)
}

// finishWithdrawal consumes the pending NPC movement once, then ends its turn
// and returns control to the player. A changed or unclear path, or too little
// movement, cancels the step rather than guessing. A creature that Dissonant
// Whispers makes flee does so on the player's turn, which goes on.
func (r *emanationRun) finishWithdrawal(ctx context.Context, encounter *combat.Encounter) error {
	if encounter.WhispersPending() {
		id := encounter.Reaction.Pending.TargetID
		encounter.Reaction.Pending = nil
		if encounter.Living(id) {
			r.areaNotes = append(r.areaNotes, actorName(encounter, id)+" "+fleeWords(encounter, id)+".")
		}
		return nil
	}
	// A Command Flee keeps moving away as far as its movement allows.
	flee := encounter.Reaction.Pending != nil && encounter.Reaction.Pending.Flee
	encounter.Reaction.Pending = nil
	if encounter.Status != "active" {
		return nil
	}
	if flee && encounter.Budget.Commanded == combat.TurnEffectEyebitePanicked {
		if _, err := r.eyebiteFlight(ctx, encounter, true); err != nil {
			return err
		}
		return r.endTurn(ctx, encounter)
	}
	if flee && encounter.Budget.Commanded == weaponFetch {
		// Its turn goes on when it could go after the weapon.
		encounter.Budget.Commanded = ""
		if moved, err := r.fetchOn(ctx, encounter); err != nil || moved {
			return err
		}
		return r.endTurn(ctx, encounter)
	}
	if flee && encounter.Budget.Commanded == srd521.CompelAside {
		if err := r.aside(ctx, r.tx, encounter, true); err != nil {
			return err
		}
		return r.compulsionRepeat(ctx, encounter)
	}
	r.noteSpeed(encounter)
	// Retaining position is safe when the step is refused.
	for first := true; first || flee; first = false {
		if encounter.Status != "active" || encounter.Spend(encounter.Active().ID, combat.EncounterRetreat) != nil {
			break
		}
		if err := r.stepped(ctx, encounter, srd521.TriggerCreatureEnters); err != nil {
			return err
		}
	}
	// Compulsion takes only the creature's movement: its turn goes on.
	if flee && srd521.Compels(encounter.Budget.Commanded) {
		return r.compulsionRepeat(ctx, encounter)
	}
	return r.endTurn(ctx, encounter)
}

// narrative joins the reasons of the saves with, or without, the turn end.
func (r *emanationRun) narrative(turnEnd bool) string {
	var parts []string
	for _, save := range r.saves {
		if (save.Trigger == srd521.TriggerTurnEnd) == turnEnd {
			parts = append(parts, save.Reason)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " " + strings.Join(parts, " ")
}

// PreviewSpiritGuardians prepares, for the trusted TUI, the acting
// character's Spirit Guardians cast, or its movement and turn end in the active
// encounter. Only an explicitly entitled caster has them. Designation stays a
// separate explicit selection.
func (e *Engine) PreviewSpiritGuardians(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	const entitled = `p.stats#>'{srd521,casting,spirit_guardians,isolated_entitlement}'='true'::jsonb`
	casters, _, err := e.ownerActors(ctx, campaignID, entitled)
	if err != nil {
		return nil, err
	}
	refused := &game.ActionPreview{Reason: "Spirit Guardians is not available: this character can’t cast it."}
	if len(casters) == 0 {
		return refused, nil
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(casters, func(a Actor) bool { return a.ID == pc.ID }) {
		hint, err := e.otherActorHint(ctx, campaignID, pc.ID, entitled, guardiansCommand(intent))
		if err != nil {
			return nil, err
		}
		refused.Reason += hint
		return refused, nil
	}
	prepared, err := e.previewActorAction(ctx, campaignID, intent)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// guardiansCommand is the TUI command that previews intent.
func guardiansCommand(intent game.ActionIntent) string {
	switch {
	case intent.EntryID == srd521.SpiritGuardiansIncludeCaster:
		return "/spirit-guardians include-self"
	case intent.Kind == srd521.SpellCast:
		return fmt.Sprintf("/spirit-guardians %d", intent.SlotLevel)
	case intent.Kind == combat.EncounterDecline:
		return "/guardians decline"
	}
	return "/guardians " + strings.TrimPrefix(intent.Kind, "combat-")
}
