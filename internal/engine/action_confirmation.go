package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PreparedAction confirms supported checks and explicitly prepared fixture actions.
// No modifiers, DC, advantage, resource amounts or disclosure flags are accepted.
type PreparedAction struct {
	ActionID         uuid.UUID         `json:"action_id"`
	ExpectedRevision string            `json:"expected_revision"`
	Intent           game.ActionIntent `json:"intent"`
	TargetID         uuid.UUID         `json:"target_id,omitempty"`
	// TargetIDs are the explicit recipients of a spell that takes several.
	TargetIDs []uuid.UUID `json:"target_ids,omitempty"`
	// PrayerHitDice is an optional maximum spend per selected owned recipient.
	PrayerHitDice map[uuid.UUID]int `json:"prayer_hit_dice,omitempty"`
}

// ErrActionRefresh requires a fresh preview before another confirmation.
var ErrActionRefresh = errors.New("action changed or unavailable; refresh its preview")

type actionDice struct{}

func (actionDice) Intn(n int) int { return rand.IntN(n) }

// WithActionDice supplies deterministic dice for mechanical fixtures.
func WithActionDice(dice srd521.Dice) Option { return func(e *Engine) { e.actionDice = dice } }

// confirmAction is ConfirmAction under the campaign's turn lock. window keeps the
// action's dice and stops it at a failed save that waits for a choice.
func (e *Engine) confirmAction(ctx context.Context, campaignID uuid.UUID, request PreparedAction, window *saveWindow) (*TurnResult, error) {
	tx, err := e.turnDB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer rollbackTurnTx(tx)
	// The damage below records each creature it reduces to 0 Hit Points, for
	// Dark One's Blessing.
	ctx, kills := withKillTracking(ctx)
	ctx, inspired := withInspirationNotes(ctx)
	identity, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	input := game.PreparedInputPrefix + string(identity)
	var savedCampaign uuid.UUID
	var savedInput, status string
	var data []byte
	err = tx.QueryRow(ctx, `SELECT campaign_id,player_input,status,final_result FROM turn_attempts WHERE id=$1`, db.ToPgUUID(request.ActionID)).Scan(&savedCampaign, &savedInput, &status, &data)
	if err == nil {
		if savedCampaign != campaignID || savedInput != input {
			return nil, ErrActionIDConflict
		}
		if status != "completed" {
			return nil, ErrTurnRecoveryRequired
		}
		var result TurnResult
		if err := json.Unmarshal(data, &result); err != nil {
			return nil, err
		}
		return &result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts WHERE campaign_id=$1 AND status IN ('pending_mechanics','pending_narration'))`, db.ToPgUUID(campaignID)).Scan(&pending); err != nil {
		return nil, err
	}
	if pending {
		return nil, ErrTurnRecoveryRequired
	}
	campaign, pc, err := game.ReadActionSnapshot(ctx, tx, campaignID, request.Intent.ActorID, uuid.Nil, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrActionRefresh
	}
	if err != nil {
		return nil, err
	}
	// A choice on a failed save goes on with the action the save held.
	waiting, err := srd521.DecodeHeldSave(pc.Stats)
	if err != nil {
		return nil, err
	}
	if waiting != nil && request.Intent.Kind == srd521.FailedSaveChoice {
		choice, err := game.PrepareStoredAction(ctx, tx, campaign, pc, request.Intent, true)
		if err != nil {
			return nil, err
		}
		if !choice.Preview.Available || choice.Preview.ExpectedRevision != request.ExpectedRevision {
			return nil, ErrActionRefresh
		}
		if err := window.resume(waiting, request); err != nil {
			return nil, err
		}
		window.request.ActionID, request = request.ActionID, window.request
		request.ActionID = window.request.ActionID
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-'`+srd521.HeldSaveKey+`' WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
			return nil, err
		}
		if campaign, pc, err = game.ReadActionSnapshot(ctx, tx, campaignID, request.Intent.ActorID, uuid.Nil, true); err != nil {
			return nil, err
		}
	}
	if request.Intent.ItemID != uuid.Nil {
		pc.Stats = srd521.WithItemCaster(pc.Stats)
	}
	began, err := game.ReadSpellClock(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	stone, err := game.ReadStone(ctx, tx, campaignID, began)
	if err != nil {
		return nil, err
	}
	shifted, err := game.ReadShifted(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	jars, err := game.ReadJars(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	prepared, err := game.PrepareStoredAction(ctx, tx, campaign, pc, request.Intent, true)
	if err == nil && slices.ContainsFunc(append(slices.Clone(request.TargetIDs), request.TargetID), prepared.Apart) {
		return nil, ErrActionRefresh
	}
	if err != nil {
		return nil, err
	}
	preview := prepared.Preview
	moving := request.Intent.Kind == combat.EncounterMove || request.Intent.Kind == combat.EncounterJump || request.Intent.Kind == combat.EncounterApproach || request.Intent.Kind == combat.EncounterRetreat
	terrainStep := moving && request.Intent.Kind != combat.EncounterJump && prepared.Encounter != nil && prepared.Encounter.Difficult(pc.ID)
	wasProne := moving && prepared.Encounter != nil && prepared.Encounter.Active().IsProne()
	if !preview.Available || (!window.resumed && preview.ExpectedRevision != request.ExpectedRevision) {
		return nil, ErrActionRefresh
	}
	// Superior Hunter's Prey can follow a spell that damages the marked
	// creature; the cast itself resolves from the entry without it.
	var spellPrey *spellPreyFollow
	if request.Intent.Kind == srd521.SpellCast {
		var chosen string
		request.Intent.EntryID, chosen = srd521.SplitSuperiorPrey(request.Intent.EntryID)
		preview.Intent.EntryID = request.Intent.EntryID
		if spellPrey, err = beforeSpellPrey(ctx, tx, campaignID, pc, prepared, chosen); err != nil {
			return nil, err
		}
	}
	// Only prepared targets can cross the confirmation boundary. Every
	// recipient is validated here, before any write.
	isBless := request.Intent.Kind == srd521.SpellCast && srd521.IsBlessEntry(request.Intent.EntryID)
	var recipients []string
	// A class caster's Spirit Guardians is a cohort cast; this is the older
	// isolated Cleric's.
	isGuardians := game.IsSpiritGuardiansCast(request.Intent) && !prepared.IsCohortCast()
	var designated []string
	if len(request.PrayerHitDice) != 0 && (prepared.Cohort == nil || prepared.Cohort.Spell.ID != srd521.PrayerOfHealingSpell) {
		return nil, ErrActionRefresh
	}
	var cohortTargets []game.CohortTarget
	if prepared.IsCohortCast() {
		var ok bool
		if cohortTargets, ok = prepared.Cohort.Select(request.TargetID, request.TargetIDs); !ok {
			return nil, ErrActionRefresh
		}
	} else if isBless {
		var ok bool
		if recipients, ok = prepared.BlessRecipients(request.TargetIDs); !ok || request.TargetID != uuid.Nil {
			return nil, ErrActionRefresh
		}
	} else if isGuardians {
		// The designation is zero or more of the offered known creatures,
		// chosen only with this cast.
		var ok bool
		if designated, ok = prepared.Designations(request.TargetIDs); !ok || request.TargetID != uuid.Nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterChannelDivinity || request.Intent.Kind == combat.EncounterPresence || request.Intent.Kind == combat.EncounterLandsAid {
		// Channel Divinity's and Intimidating Presence's creatures are checked
		// against the preparation when the effect resolves.
	} else if len(request.TargetIDs) != 0 {
		return nil, ErrActionRefresh
	} else if request.Intent.Kind == srd521.OilDouse {
		if prepared.OilDouse.Target(request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if isAcidArrow(request.Intent) {
		if preparedTarget(prepared, request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.SpellCast || request.Intent.Kind == srd521.SavingThrow || request.Intent.Kind == srd521.ConsumableUse {
		if game.IsLightIntent(request.Intent) {
			if prepared.LightObject(request.TargetID) == nil {
				return nil, ErrActionRefresh
			}
		} else if request.TargetID != pc.ID && !((request.Intent.Kind == srd521.ConsumableUse || (request.Intent.Kind == srd521.SpellCast && (request.Intent.EntryID == "cure-wounds" || request.Intent.EntryID == "shield-of-faith"))) && prepared.HealingTarget(request.TargetID) != nil) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == game.DismissJump {
		if len(prepared.JumpCasts[request.TargetID]) == 0 {
			return nil, ErrActionRefresh
		}
	} else if prepared.Item.NamesTarget() {
		if !slices.ContainsFunc(preview.Targets, func(t game.ActionTarget) bool { return t.ID == request.TargetID && t.UnavailableReason == "" }) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterFamiliarAttack {
		// The target is a foe that the familiar can attack from where it is.
		if !slices.ContainsFunc(preview.Targets, func(t game.ActionTarget) bool { return t.ID == request.TargetID }) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterHelp || request.Intent.Kind == combat.EncounterGaze && request.Intent.EntryID == combat.GazeLink {
		if !slices.ContainsFunc(preview.Targets, func(t game.ActionTarget) bool { return t.ID == request.TargetID }) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterOrderFamiliar && request.TargetID != uuid.Nil {
		// An order to help may name the foe.
		if !slices.ContainsFunc(preview.Targets, func(t game.ActionTarget) bool { return t.ID == request.TargetID }) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.AllyAid {
		// The target is the prepared ally who helps, never the player.
		if prepared.HealingTarget(request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.FirstAid {
		if prepared.FirstAidTarget(request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.BardicInspirationGive {
		// The recipient is a prepared creature of the player, never the Bard.
		if prepared.InspirationTarget(request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.TravelHour {
		if prepared.TravelOption(request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.TradeSell {
		if prepared.Economy.Sale(request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterLayOnHands {
		// Lay On Hands touches the Paladin itself or an ally.
		if request.TargetID != uuid.Nil && request.TargetID != pc.ID && (prepared.Scene() == nil || !slices.ContainsFunc(prepared.Scene().Actors, func(a combat.EncounterActor) bool { return a.ID == request.TargetID && prepared.Scene().CanHeal(a) })) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterEndPalm {
		// Only a detonation names a target: the creature under the vibrations.
		detonate := request.Intent.EntryID == srd521.PalmDetonateEntry || request.Intent.EntryID == srd521.PalmDetonateAttackEntry
		if detonate != (request.TargetID != uuid.Nil) || detonate && prepared.Palm == nil && preparedTarget(prepared, request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterGiantBoon {
		// The benefit names the creature that was hit.
		if preparedTarget(prepared, request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == srd521.WarlockBookAction && request.Intent.EntryID == srd521.BookWrite {
		// The target writes its name.
		if !prepared.CanWriteInBook(request.TargetID) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterDash && request.TargetID != uuid.Nil {
		// Only paid Step of the Wind carries a willing ally along.
		monk, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil || request.Intent.EntryID != srd521.StepOfTheWindFocusEntry || srd521.StepPassengerReason(monk) != "" || prepared.Encounter == nil || prepared.Encounter.PassengerReason(request.TargetID) != "" {
			return nil, ErrActionRefresh
		}
	} else if aimsMove(request.Intent.Kind) && request.TargetID != uuid.Nil {
		// A move may name the foe it goes toward or away from.
		if prepared.Encounter == nil || !prepared.Encounter.Multi() || !prepared.Encounter.Living(request.TargetID) {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind == combat.EncounterWildShape {
		// Only a form's attack names a target.
		attack := game.SpendKind(request.Intent) == combat.EncounterWildShapeAttack
		if attack != (request.TargetID != uuid.Nil) || attack && preparedTarget(prepared, request.TargetID) == nil {
			return nil, ErrActionRefresh
		}
	} else if request.Intent.Kind != srd521.MartialAttack && request.Intent.Kind != combat.EncounterStart && request.Intent.Kind != combat.EncounterReact && request.Intent.Kind != combat.EncounterUnarmed && request.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	var inCombat bool
	if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT COALESCE(call->'Result'->'combat_state'->>'status','active')='active' FROM session_logs l CROSS JOIN LATERAL jsonb_array_elements(COALESCE(l.tool_calls,'[]'::jsonb)) WITH ORDINALITY AS t(call,position) WHERE l.campaign_id=$1 AND call->'Result' ? 'combat_state' ORDER BY l.turn_number DESC,position DESC LIMIT 1),false)`, db.ToPgUUID(campaignID)).Scan(&inCombat); err != nil {
		return nil, err
	}
	if inCombat {
		return nil, ErrActionRefresh
	}
	// A coin action, a load or a workday reads no sheet value, so none of them
	// needs a supported build.
	var sheet *srd521.CharacterSheet
	if !srd521.IsEconomy(request.Intent.Kind) && !srd521.IsTransport(request.Intent.Kind) && request.Intent.Kind != srd521.BackpackStore && !srd521.IsCrafting(request.Intent.Kind) {
		if sheet, err = srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
			return nil, ErrActionRefresh
		}
		if err := game.ApplyFaithAC(ctx, tx, campaignID, pc.ID, prepared.Clock, sheet); err != nil {
			return nil, err
		}
		// An active Innate Sorcery raises the spell save DC and gives spell
		// attacks Advantage (srd521.SpellSaveDC), read at the action's clock.
		var innate struct {
			Build *srd521.Build `json:"srd521"`
		}
		if json.Unmarshal(pc.Stats, &innate) == nil {
			srd521.ApplyInnateSorcery(innate.Build, sheet, prepared.Clock)
		}
		ctx = withPhysicalPenetration(ctx, sheet)
	}
	dice := e.actionDice
	if dice == nil {
		dice = actionDice{}
	}
	window.dice, window.ctx, window.tx, window.campaign, window.actor = dice, ctx, tx, campaignID, pc.ID
	for _, target := range cohortTargets {
		if target.HearingNPC != uuid.Nil {
			window.unseen = target.HearingNPC
		}
	}
	luck := &luckDice{Dice: window, self: pc.Name}
	dice = luck
	// Damage to a Zombie rolls its Undead Fortitude save with these dice.
	ctx = withFortitudeDice(ctx, dice)
	label := preview.Intent.Ability
	if preview.Intent.Skill != "" {
		label = preview.Intent.Skill
	}
	var iceReceipts []slipperyIceReceipt
	var fixtureResolution *srd521.CheckResolution
	// metabolism is the Uncanny Metabolism an encounter start used.
	var metabolism *srd521.UncannyMetabolismReceipt
	// heroicCheck is an ordinary sheet check whose d20 Heroic Inspiration may
	// reroll immediately.
	var heroicCheck *srd521.CheckReceipt
	var glibnessCheck *srd521.CheckReceipt
	glibnessID := request.ActionID
	var receipt any
	// superior is Superior Inspiration's recovery on this Initiative roll.
	var superior *srd521.SuperiorInspirationReceipt
	tool := "srd_check"
	narrative := ""
	encounter := prepared.Encounter
	window.fight = func() *combat.Encounter { return encounter }
	passageCost := 0
	// freedInstance is the restraint Freedom of Movement's escape just left.
	var freedInstance *srd521.ConditionInstance
	// opportunity is the foe's Opportunity Attack the player's retreat
	// provoked, with the Concentration saves its damage caused; held says the
	// hit left the player unable to make the step; waits says that the player
	// may answer the hit first.
	var opportunity *srd521.AttackReceipt
	var opportunityEffects []*srd521.EffectReceipt
	// warded is what Sanctuary made of that attack.
	warded, held, waits := "", false, false
	// leaving says that the player answers such an attack's hit, on its own turn.
	leaving := encounter != nil && encounter.LeavingPending()
	// A Counterspell decision spends nothing new: the casting time was spent
	// when the attempt started.
	// With several foes, the player's attack or move acts on the foe it names.
	if encounter != nil && encounter.Status == "active" && encounter.Multi() && encounter.Active().ID == pc.ID && request.TargetID != uuid.Nil && (request.Intent.Kind == srd521.MartialAttack || request.Intent.Kind == combat.EncounterUnarmed || request.Intent.Kind == combat.EncounterWildShape || aimsMove(request.Intent.Kind)) {
		if !encounter.Living(request.TargetID) || encounter.Aim(request.TargetID) != nil {
			return nil, ErrActionRefresh
		}
		if request.Intent.Kind == combat.EncounterApproach {
			encounter.AimPast()
			if prepared.Passage, err = encounter.Passage(); err != nil {
				return nil, ErrActionRefresh
			}
		}
	}
	// While Alert's Initiative Swap window is open, only its answer is taken.
	if encounter != nil && encounter.AlertSwap != (request.Intent.Kind == combat.EncounterAlertSwap) {
		return nil, ErrActionRefresh
	}
	if encounter != nil && request.Intent.Kind != combat.EncounterChampionCriticalMove && request.Intent.Kind != combat.EncounterGiantBoon && !encounter.GiantPaused() {
		encounter.ClearChampionCriticalMove(request.ActionID)
		// A choice on a roll already made belongs to the action before it.
		if request.Intent.Kind != combat.EncounterRollChoice && request.Intent.Kind != combat.EncounterDamageChoice {
			encounter.ClearGiantHits(request.ActionID)
		}
	}
	if encounter != nil && encounter.Status == "active" && request.Intent.Kind != combat.EncounterGiantBoon && request.Intent.Kind != combat.EncounterStonesEndurance && request.Intent.Kind != combat.EncounterStormsThunder && request.Intent.Kind != combat.EncounterChampionCriticalMove && request.Intent.Kind != combat.EncounterAlertSwap && request.Intent.Kind != combat.EncounterReact && request.Intent.Kind != combat.EncounterDecline && request.Intent.Kind != combat.EncounterDeflect && request.Intent.Kind != combat.EncounterUncannyDodge && request.Intent.Kind != combat.EncounterHellishRebuke && request.Intent.Kind != combat.EncounterHuntersDefense && request.Intent.Kind != combat.EncounterShield && request.Intent.Kind != combat.EncounterCounterspell && request.Intent.Kind != combat.EncounterCuttingWords && request.Intent.Kind != srd521.CountercharmAction && request.Intent.Kind != combat.EncounterFate && request.Intent.Kind != combat.EncounterFamiliarWard && request.Intent.Kind != srd521.EndConcentration && request.Intent.Kind != srd521.SeemingDismiss && request.Intent.Kind != srd521.TempHPChoice && request.Intent.Kind != srd521.HeroicWarrior && request.Intent.Kind != srd521.FailedSaveChoice && !srd521.IsCounterspell(request.Intent.Kind) {
		var spendErr error
		if prepared.Passage != nil {
			if passageCost, spendErr = encounter.PassageCost(); spendErr != nil {
				return nil, ErrActionRefresh
			}
		}
		bonusBefore, swapBefore := encounter.Budget.BonusAction, encounter.Budget.WeaponSwap
		if request.Intent.Kind == srd521.SpellCast {
			spendErr = prepared.SpendCast(encounter, pc.ID, request.Intent)
		} else if request.Intent.Kind == combat.EncounterEscape && request.Intent.Skill == srd521.FreeEscapeSkill {
			var held srd521.ConditionInstance
			if held, spendErr = encounter.SpendFreeEscape(pc.ID); spendErr == nil {
				freedInstance = &held
			}
		} else if foe := encounter.Provoker(); request.Intent.Kind == combat.EncounterRetreat && foe != nil {
			// Only a legal step provokes: it is checked on a copy first. The
			// foe's attack comes before the step.
			trial := *encounter
			trial.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
			if spendErr = trial.Spend(pc.ID, combat.EncounterRetreat); spendErr == nil {
				var err error
				var lost bool
				if warded, lost, err = sanctuaryHolds(ctx, tx, campaignID, encounter, dice, foe, playerActor(encounter)); err != nil {
					return nil, err
				}
				if lost {
					encounter.SpendFoeReaction(foe.ID)
				} else if opportunity, opportunityEffects, err = opportunityAttack(ctx, tx, campaignID, encounter, dice, foe); err != nil {
					return nil, err
				}
				// A hit that leaves the player unable to move ends the step
				// where it stands. One the player may answer comes before the step,
				// which it can still make afterward.
				waits = encounter.LeavingPending()
				held = waits || encounter.Spend(pc.ID, combat.EncounterRetreat) != nil
			}
		} else {
			spendErr = encounter.Spend(pc.ID, prepared.SpendKind(request.Intent))
		}
		if spendErr != nil {
			return nil, ErrActionRefresh
		}
		// Drawing the weapon was this attack's own swap, unless the attack
		// before it still had one to give. A Thrown weapon needs none.
		if _, options, ok := srd521.ParseWeaponEntry(request.Intent.EntryID); ok && prepared.Drawn && !options.Throw {
			encounter.Budget.WeaponSwap = encounter.Budget.WeaponSwap && swapBefore
		}
		// Fleet Step: a Bonus Action other than Step of the Wind lets Step of
		// the Wind follow at once.
		if sheet != nil && srd521.HasFeature(sheet, srd521.FeatureFleetStep) {
			encounter.OpenFleetStep(bonusBefore, prepared.SpendKind(request.Intent))
		}
		// A Verbal spell ends Hide's Invisible condition.
		if request.Intent.Kind == srd521.SpellCast && srd521.SpellNeedsVerbal(sheet, request.Intent.EntryID) {
			encounter.EndHide(srd521.HideEndVerbal)
		}
	}
	// resume continues an NPC action that waited on the player's Reaction.
	var resume *npcResume
	emanation := &emanationRun{tx: tx, campaignID: campaignID, actionID: request.ActionID, dice: dice, oilMembership: prepared.OilMembership, stone: stone}
	initialRound, initialTurn, initialExtra := 0, 0, 0
	// untouched is what the others are while time stands still for them.
	var untouched map[uuid.UUID]string
	oilDistance, oilMoved := -1, -1
	if encounter != nil && encounter.OilSquare != nil && encounter.Space != nil && encounter.Space.DistanceFeet != nil {
		oilDistance, oilMoved = *encounter.Space.DistanceFeet, encounter.Budget.Moved
	}
	if encounter != nil {
		initialRound, initialTurn, initialExtra = encounter.Round, encounter.Turn, encounter.Extra
		untouched = encounter.Untouched()
		// Whoever comes back from a Blink picks the space before anything else.
		encounter.Budget.Returned = false
		encounter.SetClock(prepared.Clock)
	}
	startedActive := encounter != nil && encounter.Status == "active"
	if startedActive && sheet != nil {
		sheet.Seared = encounter.Seared(pc.ID)
	}
	raging := encounter != nil && encounter.PlayerRage() != nil
	// A zone, Sleep or hail follows the caster's Concentration and rulings.
	if startedActive && request.Intent.Kind != combat.EncounterStart {
		if err := emanation.syncAreas(ctx, encounter); err != nil {
			return nil, err
		}
	}
	if encounter != nil && !held && moving && prepared.MovementRuling != nil && prepared.MovementRuling.Ice != "" {
		if pc.CurrentLocationID == nil {
			return nil, ErrActionRefresh
		}
		due, err := encounter.CompleteIceStep(pc.ID, *pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		if due {
			r, err := resolveSlipperyIce(ctx, tx, campaignID, encounter, "first-entry", dice)
			if err != nil {
				return nil, err
			}
			iceReceipts = append(iceReceipts, r)
		}
	}
	// The caster's own step moves the Emanation with it.
	if encounter != nil && !held && moving {
		if err := emanation.stepped(ctx, encounter, srd521.TriggerEmanationMoved); err != nil {
			return nil, err
		}
	}
	if request.Intent.Kind == combat.EncounterStart {
		var target *game.MartialTarget
		for i := range prepared.Targets {
			if prepared.Targets[i].ID == request.TargetID {
				target = &prepared.Targets[i]
				break
			}
		}
		if target == nil {
			return nil, ErrActionRefresh
		}
		// Every other legal member of the target's declared group joins.
		sunlit, err := game.Sunlit(ctx, tx, campaignID, pc.ID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		nimbus, err := game.NimbusFeet(ctx, tx, campaignID, pc.ID, nil, prepared.Clock)
		if err != nil {
			return nil, err
		}
		foes := []combat.FoeStart{}
		for _, t := range append([]game.MartialTarget{*target}, prepared.Targets...) {
			if len(foes) > 0 && (t.ID == target.ID || t.Group == "" || t.Group != target.Group) {
				continue
			}
			foe, err := encounterFoe(t)
			if err != nil {
				return nil, ErrActionRefresh
			}
			if err := charmByGeas(ctx, tx, campaignID, t, &foe.Actor, prepared.Clock); err != nil {
				return nil, err
			}
			foe.Actor.Sunlit = slices.Contains(sunlit, t.ID) || nimbus > 0 && t.Space.DistanceFeet != nil && *t.Space.DistanceFeet <= nimbus
			foes = append(foes, foe)
		}
		// So does every legal ally of the group, after the foes, and every
		// creature the player summoned and controls.
		allies := 0
		var companions []combat.EncounterActor
		for _, t := range prepared.Allies {
			if t.Summon == nil && (target.Group == "" || t.Group != target.Group) {
				continue
			}
			ally, err := encounterFoe(t)
			if err != nil {
				return nil, ErrActionRefresh
			}
			ally.Actor.Ally = true
			// A steed, an animated object or a creature made of one shares your
			// Initiative instead of rolling its own.
			if t.Summon != nil && t.Summon.SharesInitiative() {
				companions = append(companions, companionActor(ally))
				continue
			}
			foes, allies = append(foes, ally), allies+1
		}
		// The encounter takes ownership of the conditions saved outside it (for
		// example Prone after a fall) until the encounter completes.
		conditions := game.ReadConditions(pc.Stats)
		// A live Invisibility gives Advantage on Initiative too; it is read
		// from its caster's Concentration, never saved on the actor.
		initiative := conditions
		invisible, err := game.SpellInvisibility(ctx, tx, campaignID, pc.ID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		if invisible != "" {
			initiative.Instances = append(slices.Clone(initiative.Instances), srd521.SpellInvisibleInstance(invisible))
		}
		advantage, disadvantage := srd521.InitiativeCircumstances(sheet, initiative)
		me, err := fighter(ctx, tx, campaignID, pc, sheet, prepared.Clock)
		if err != nil {
			return nil, err
		}
		me.Conditions, me.InitiativeDisadvantage = conditions, disadvantage
		// A derived Speed, such as Fast Movement's, becomes the turn's movement.
		encounter, err = combat.NewEncounterWith(me, foes, sheet.Defenses["initiative"].Value, dice, advantage...)
		if err != nil {
			return nil, err
		}
		encounter.Submerge(game.FightWater(slices.Concat(prepared.Targets, prepared.Allies)))
		encounter.Swim(pc.ID, swimFeet(sheet, pc.Stats, pc.ID, prepared.Clock))
		if a := encounterActor(encounter, pc.ID); a.InitiativeRoll != nil {
			a.InitiativeRoll.SourceIDs = append(a.InitiativeRoll.SourceIDs, sheet.HinderedBy("dexterity", "")...)
		}
		if item, has := sheet.ItemAdvantage(srd521.AdvantageInitiative); has {
			if a := encounterActor(encounter, pc.ID); a.InitiativeRoll != nil {
				a.InitiativeRoll.SourceIDs = append(a.InitiativeRoll.SourceIDs, item.SourceID)
			}
		}
		// Every admitted creature that joined, on either side, not only the
		// chosen one.
		for _, t := range slices.Concat(prepared.Targets, prepared.Allies) {
			if t.BanditAdmission != nil && encounterActor(encounter, t.ID) != nil {
				if err := initializeAdmittedBandit(ctx, tx, campaignID, pc.ID, encounter, &t); err != nil {
					return nil, err
				}
			}
		}
		for _, companion := range slices.Backward(companions) {
			encounter.JoinAlly(companion)
		}
		if err := materializePrismaticIndigo(ctx, tx, campaignID, encounter, dice); err != nil {
			return nil, err
		}
		if err := materializeKnockOuts(ctx, tx, campaignID, encounter, dice); err != nil {
			return nil, err
		}
		if err := materializeHeld(ctx, tx, campaignID, encounter, dice); err != nil {
			return nil, err
		}
		if err := wakeSleepers(ctx, tx, campaignID, encounter); err != nil {
			return nil, err
		}
		if err := materializeHail(ctx, tx, campaignID, encounter); err != nil {
			return nil, err
		}
		if err := materializeWards(ctx, tx, campaignID, encounter, dice); err != nil {
			return nil, err
		}
		if !conditions.IsZero() {
			if err := saveConditions(ctx, tx, campaignID, pc.ID, game.Conditions{}); err != nil {
				return nil, err
			}
		}
		if srd521.HasThiefsReflexes(sheet) {
			encounter.GrantReflexes()
		}
		// Alert's Initiative Swap waits between the roll and the first turn.
		if srd521.HasFeat(sheet, srd521.FeatAlert) {
			encounter.OpenAlertSwap()
		}
		// Rolling Initiative is the event Superior Inspiration answers.
		if superior, err = resolveSuperiorInspiration(ctx, tx, campaignID, pc, sheet); err != nil {
			return nil, err
		}
		startedActive = true
		// A Spirit Guardians still held from an earlier encounter applies to
		// this one; starting inside it is not an entry.
		if err := game.RefreshEmanation(ctx, tx, campaignID, encounter, prepared.Clock); err != nil {
			return nil, err
		}
		label = "Initiative"
		tool = "srd_encounter"
		narrative = "Initiative rolled for the two-actor encounter." + initiativeNote(encounter)
		if encounter.Multi() {
			narrative = fmt.Sprintf("Initiative rolled for the encounter with %d foes.", len(foes)-allies) + initiativeNote(encounter) + turnOrderNote(encounter)
			if allies > 0 {
				narrative = fmt.Sprintf("Initiative rolled for the encounter with %d %s and %d %s.", len(foes)-allies, map[bool]string{true: "foe", false: "foes"}[len(foes)-allies == 1], allies, map[bool]string{true: "ally", false: "allies"}[allies == 1]) + initiativeNote(encounter) + turnOrderNote(encounter)
			}
		}
		if err := game.BindEncounterWeather(ctx, tx, campaignID, encounter); err != nil {
			return nil, err
		}
		if encounter.Reflexes != nil {
			narrative += fmt.Sprintf(" Thief's Reflexes: you take a second turn this round, at Initiative %d.", encounterActor(encounter, pc.ID).Initiative-srd521.ThiefReflexesOffset)
		}
		if encounter.AlertSwap {
			narrative += " Alert: before the first turn, swap your Initiative with a willing ally or keep the rolled order."
		}
		if superior != nil && superior.Regained > 0 {
			narrative += fmt.Sprintf(" Superior Inspiration: %d Bardic Inspiration %s regained (%d now).", superior.Regained, map[bool]string{true: "use", false: "uses"}[superior.Regained == 1], superior.UsesAfter)
		}
		recovery, err := recoverOnInitiative(ctx, tx, campaignID, pc, sheet, request.Intent.EntryID)
		if err != nil {
			return nil, err
		}
		if recovery != nil {
			receipt = recovery
			if r := recovery.Rage; r != nil {
				narrative += fmt.Sprintf(" Persistent Rage: regained all spent Rage uses (%d to %d); not again until a Long Rest.", r.Before, r.After)
			}
			if recovery.WildShape != nil {
				narrative += " Archdruid: no Wild Shape use was left, so you regain one."
			}
			if f := recovery.Focus; f != nil {
				narrative += fmt.Sprintf(" Perfect Focus: Focus Points regained from %d to %d.", f.Before, f.After)
			}
			if recovery.Fate != nil {
				narrative += " Improve Fate: its use is regained as you roll Initiative."
			}
		}
		if request.Intent.EntryID == srd521.UncannyMetabolismEntry {
			if metabolism, err = resolveMetabolism(ctx, tx, campaignID, pc, sheet, encounter, dice); err != nil {
				return nil, err
			}
			narrative += fmt.Sprintf(" Uncanny Metabolism: d%d rolled %d %+d (Monk level), regaining %d HP (%d to %d), and Focus Points %d to %d.", metabolism.Sides, metabolism.Die, metabolism.MonkLevel, metabolism.Healing, metabolism.HPBefore, metabolism.HPAfter, metabolism.FocusBefore, metabolism.FocusAfter)
			if reason := sheet.NoHealing(); reason != "" {
				narrative += " " + reason
			}
		}
	} else if request.Intent.Kind == combat.EncounterStand && !startedActive {
		standing := game.ReadConditions(pc.Stats)
		if !standing.IsProne() {
			return nil, ErrActionRefresh
		}
		standing.EndProne()
		if err := saveConditions(ctx, tx, campaignID, pc.ID, standing); err != nil {
			return nil, err
		}
		receipt = map[string]any{"rules_version": "srd-5.2.1", "condition": "prone", "before": true, "after": false, "source_ids": preview.SourceIDs}
		tool, label = "srd_condition", "Stand up"
		narrative = "Stood up from Prone outside an encounter; no movement budget is tracked there."
	} else if request.Intent.Kind == srd521.DeathSave {
		// Outside encounters there is no turn order: each confirmed save stands
		// for the start of one 6-second turn, and Stable recovery for its hours.
		// A character an older build left at 0 HP without Unconscious first
		// gains it, which rolls nothing and takes no time.
		save, err := repairUnconscious(ctx, tx, campaignID, pc.ID, nil, dice)
		if err != nil {
			return nil, err
		}
		if save == nil {
			if save, err = rollDeathSave(ctx, tx, campaignID, pc.ID, nil, dice); err != nil {
				return nil, err
			}
			if save == nil {
				return nil, ErrActionRefresh
			}
			save.TimeBefore, save.TimeAfter = prepared.Clock, prepared.Clock+6
			if save.Event == srd521.ZeroHPStableRecovery {
				save.TimeAfter = prepared.Clock + 3600*save.RecoveryHours
			}
			if err := saveSpellClock(ctx, tx, campaignID, save.TimeAfter); err != nil {
				return nil, err
			}
		}
		receipt, tool, label = save, "srd_death_save", "Death saving throw"
		narrative = save.Reason
	} else if request.Intent.Kind == srd521.AllyAid {
		aid, err := resolveAllyAid(ctx, tx, campaignID, pc, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = aid, "srd_death_save", "Ally aid"
		narrative = aid.Reason
	} else if request.Intent.Kind == srd521.SaveDamageResolve {
		saved, err := resolveDeclaredSaveDamage(ctx, tx, campaignID, pc.ID, request.ActionID, pc.Stats, request.Intent.EntryID, prepared, sheet, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = saved, "srd_save_damage", "Saving throw against damage"
		narrative = saved.Narrative(pc.Name)
	} else if request.Intent.Kind == srd521.FailedSaveChoice {
		saved, err := resolveFailedSave(ctx, tx, campaignID, pc.ID, prepared, sheet, request.Intent.EntryID, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = saved, "srd_save_damage", "Failed saving throw"
		narrative = saved.Narrative(pc.Name)
	} else if request.Intent.Kind == srd521.FallResolve {
		fallReceipt, err := resolveDeclaredFall(ctx, tx, campaignID, pc.ID, pc.HP, pc.Stats, prepared.Fall, request.Intent.Skill, sheet, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = fallReceipt, "srd_fall", "Fall"
		narrative = fallNarrative(pc.Name, fallReceipt)
	} else if request.Intent.Kind == combat.EncounterExtinguish {
		ended, err := confirmExtinguish(ctx, tx, campaignID, pc, encounter)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = ended, "srd_burning_hazard", "Extinguish Burning"
		narrative = "Spent one action to drop Prone and roll, extinguishing the Burning hazard. Independent fire effects remain."
	} else if request.Intent.Kind == combat.EncounterEndTurn || request.Intent.Kind == combat.EncounterMove || request.Intent.Kind == combat.EncounterJump || request.Intent.Kind == combat.EncounterDash || request.Intent.Kind == combat.EncounterDodge || request.Intent.Kind == combat.EncounterHide || request.Intent.Kind == combat.EncounterEscape || request.Intent.Kind == combat.EncounterApproach || request.Intent.Kind == combat.EncounterRetreat || request.Intent.Kind == combat.EncounterMount || request.Intent.Kind == combat.EncounterDropProne || request.Intent.Kind == combat.EncounterStand || request.Intent.Kind == combat.EncounterDisengage {
		if encounter == nil || encounter.Status != "active" {
			return nil, ErrActionRefresh
		}
		tool = "srd_encounter"
		label = request.Intent.Kind
		narrative = "Spent 5 feet of movement without changing distance."
		if prepared.LongJump != nil {
			jump, text, err := resolveLongJump(pc, sheet, encounter, prepared, dice)
			if err != nil {
				return nil, err
			}
			receipt, narrative = jump, text
		} else if request.Intent.Kind == combat.EncounterJump {
			narrative = fmt.Sprintf("Jumped %s feet, spending %d feet of movement.", request.Intent.EntryID, srd521.JumpMovementFeet)
			receipt = map[string]any{"rules_version": "srd-5.2.1", "jump_feet": request.Intent.EntryID, "movement_spent": srd521.JumpMovementFeet, "source_ids": preview.SourceIDs}
		}
		if request.Intent.Kind == combat.EncounterMove && wasProne {
			cost := preview.Costs[0].Amount
			receipt = map[string]any{"rules_version": "srd-5.2.1", "condition": "prone", "movement_spent": cost, "source_ids": preview.SourceIDs}
			narrative = fmt.Sprintf("Crawled 5 feet for %d feet of movement without changing distance.", cost)
		}
		if request.Intent.Kind == combat.EncounterApproach || request.Intent.Kind == combat.EncounterRetreat {
			narrative = fmt.Sprintf("Moved 5 feet; target distance is now %d feet.", *encounter.Space.DistanceFeet)
		}
		if pass := prepared.Passage; pass != nil {
			narrative = fmt.Sprintf("Halfling Nimbleness: moved %d feet through %s's space for %d feet of movement and ended beyond it. %s is now %d feet away.", pass.Feet, pass.Creature, passageCost, pass.Foe, *encounter.Space.DistanceFeet)
			receipt = map[string]any{"rules_version": "srd-5.2.1", "feature": srd521.TraitHalflingNimbleness, "movement_spent": passageCost, "source_ids": preview.SourceIDs}
		} else if !held && terrainStep {
			cost := preview.Costs[0].Amount
			if request.Intent.Kind == combat.EncounterMove && !wasProne {
				narrative = fmt.Sprintf("Moved 5 feet through Difficult Terrain for %d feet of movement without changing distance.", cost)
			} else if request.Intent.Kind != combat.EncounterMove {
				narrative += fmt.Sprintf(" Spent %d feet of movement in Difficult Terrain.", cost)
			}
			if !wasProne || request.Intent.Kind != combat.EncounterMove {
				receipt = map[string]any{"rules_version": "srd-5.2.1", "movement_spent": cost, "source_ids": preview.SourceIDs}
			}
		}
		if opportunity != nil || waits || warded != "" {
			after := make([]int, len(opportunityEffects))
			for i := range after {
				after[i] = 1
			}
			name := encounter.FocusFoe().Name
			lead := fmt.Sprintf("Leaving its reach provokes an Opportunity Attack: %s spends its Reaction.", name)
			if warded != "" {
				lead += " " + warded
			}
			if opportunity != nil {
				lead += npcTurnNarrative([]*srd521.AttackReceipt{opportunity}, opportunityEffects, after)
			}
			if waits {
				narrative = lead + " You haven't moved yet."
			} else if held {
				narrative = lead + " You can't move, so you stay where you are."
			} else {
				narrative = lead + " " + narrative
			}
		}
		if !held && (request.Intent.Kind == combat.EncounterApproach || request.Intent.Kind == combat.EncounterRetreat) {
			step := prepared.MovementRuling.StepFeet()
			if prepared.Passage != nil {
				step = prepared.Passage.Feet
			}
			if request.Intent.Kind == combat.EncounterApproach {
				step = -step
			}
			if err := shiftCantripPoints(ctx, tx, campaignID, pc.ID, pc.Stats, step); err != nil {
				return nil, err
			}
		}
		if !held && moving && prepared.MovementRuling != nil {
			if prepared.MovementRuling.Mode == "walk" {
				if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_movement_step',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
					return nil, err
				}
			} else {
				// The saved encounter movement revision now consumes the special
				// step. Retain the old ruling to fail closed rather than assume
				// the next step is ordinary walking. The GM may declare walk.

				cost := preview.Costs[0].Amount
				narrative = fmt.Sprintf("Moved %d feet by %s for %d feet of movement.", prepared.MovementRuling.StepFeet(), prepared.MovementRuling.Mode, cost)
				receipt = map[string]any{"rules_version": "srd-5.2.1", "movement_mode": prepared.MovementRuling.Mode, "movement_spent": cost, "source_ids": preview.SourceIDs}
			}
		}
		if request.Intent.Kind == combat.EncounterDisengage {
			narrative = "Disengage: your movement provokes no Opportunity Attacks for the rest of this turn."
			switch request.Intent.EntryID {
			case srd521.ConjureWoodlandBeingsSpell:
				narrative = "Conjure Woodland Beings: Disengage with a Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn."
			case combat.CunningActionEntry:
				narrative = game.CunningName(pc.Stats, prepared.Clock, request.Intent) + ": Disengage with a Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn."
			case srd521.PatientDefenseEntry:
				narrative = "Patient Defense: Disengage with a Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn."
			case srd521.PatientDefenseFocusEntry:
				// The Bonus Action, Disengage and Dodge were spent above.
				focus := newFocusLedger(ctx, tx, campaignID, pc.ID, sheet)
				if err := focus.spend(1); err != nil {
					return nil, err
				}
				sources := []string{srd521.PatientDefenseSource, combat.DisengageSource, combat.DodgeSource}
				receipt = map[string]any{"rules_version": "srd-5.2.1", "feature": srd521.PatientDefenseFocusEntry, "focus": focus.spent(), "source_ids": sources}
				narrative = fmt.Sprintf("Patient Defense (1 Focus Point, %d left): Disengage and Dodge with a Bonus Action. Your movement provokes no Opportunity Attacks for the rest of this turn, and attack rolls against you have Disadvantage until the start of your next turn.", focus.left)
				if srd521.PatientDefenseGivesTempHP(sheet) {
					// Heightened Focus: two Martial Arts dice of Temporary Hit
					// Points. A Monk that already has a pool chooses which to keep.
					sides, rolls, total := srd521.RollPatientDefenseDice(sheet, dice)
					grant, err := grantTempHP(ctx, tx, campaignID, pc.ID, total, srd521.PatientDefenseTempHPSources()[0], prepared.Clock)
					if err != nil {
						return nil, err
					}
					sources = append(sources, srd521.PatientDefenseTempHPSources()...)
					receipt = map[string]any{"rules_version": "srd-5.2.1", "feature": srd521.PatientDefenseFocusEntry, "focus": focus.spent(), "source_ids": sources, "heightened_focus": srd521.PatientDefenseTempHPReceipt{Sides: sides, Rolls: rolls, Total: total, TempHP: grant}}
					narrative += fmt.Sprintf(" Heightened Focus: 2d%d (%d + %d) = %d Temporary Hit Points. %s %s.", sides, rolls[0], rolls[1], total, pc.Name, tempHPOutcome(grant))
				}
			}
		}
		if request.Intent.Kind == combat.EncounterDash {
			narrative = fmt.Sprintf("Dash: %d feet added to this turn's movement.", encounter.BaseSpeed())
			switch request.Intent.EntryID {
			case combat.CunningActionEntry:
				narrative = fmt.Sprintf("Cunning Action: Dash with a Bonus Action; %d feet added to this turn's movement.", encounter.BaseSpeed())
			case srd521.StepOfTheWindEntry:
				narrative = fmt.Sprintf("Step of the Wind: Dash with a Bonus Action; %d feet added to this turn's movement.", encounter.BaseSpeed())
			case srd521.ExpeditiousRetreatEntry:
				narrative = fmt.Sprintf("Expeditious Retreat: Dash with a Bonus Action; %d feet added to this turn's movement.", encounter.BaseSpeed())
			case srd521.AdrenalineRushEntry:
				if receipt, narrative, err = resolveAdrenalineRush(ctx, tx, campaignID, pc, sheet, encounter, prepared.Clock); err != nil {
					return nil, err
				}
			case srd521.StepOfTheWindFocusEntry:
				// The Bonus Action, Disengage and Dash were spent above.
				focus := newFocusLedger(ctx, tx, campaignID, pc.ID, sheet)
				if err := focus.spend(1); err != nil {
					return nil, err
				}
				receipt = map[string]any{"rules_version": "srd-5.2.1", "feature": srd521.StepOfTheWindFocusEntry, "focus": focus.spent(), "source_ids": []string{srd521.StepOfTheWindSource, combat.DisengageSource}}
				narrative = fmt.Sprintf("Step of the Wind (1 Focus Point, %d left): Disengage and Dash with a Bonus Action; %d feet added to this turn's movement, and your movement provokes no Opportunity Attacks for the rest of this turn. Your jump distance is doubled this turn.", focus.left, encounter.BaseSpeed())
				if request.TargetID != uuid.Nil {
					// The willing creature moves with the Monk until the turn
					// ends; its movement provokes no Opportunity Attacks.
					encounter.StartPassenger(request.TargetID)
					name := ""
					for _, a := range encounter.Actors {
						if a.ID == request.TargetID {
							name = a.Name
						}
					}
					receipt = map[string]any{"rules_version": "srd-5.2.1", "feature": srd521.StepOfTheWindFocusEntry, "focus": focus.spent(), "passenger": request.TargetID.String(), "source_ids": []string{srd521.StepOfTheWindSource, combat.DisengageSource}}
					narrative += fmt.Sprintf(" %s rides along until the turn ends, and its movement provokes no Opportunity Attacks.", name)
				}
			}
		}
		if request.Intent.Kind == combat.EncounterDodge {
			narrative = "Dodge: until the start of your next turn, attack rolls against you from an attacker you can see have Disadvantage."
		}
		if request.Intent.Kind == combat.EncounterHide {
			hide, err := resolveHide(encounter, sheet, dice)
			if err != nil {
				return nil, err
			}
			receipt, label, narrative = hide, "Hide", hide.narrative()
			if !hide.Hidden {
				opened, err := openCheckWindow(pc, sheet, encounter, combat.RollWindow{Action: combat.RollHide}, hide.Check, prepared.Clock)
				if err != nil {
					return nil, err
				}
				if opened {
					narrative = fmt.Sprintf("Hide: Dexterity (Stealth) %d against DC %d fails. Choose a feature that acts on the failed check, or accept it.", hide.Check.Total, srd521.HideDC)
				}
			}
			if request.Intent.EntryID == combat.CunningActionEntry {
				narrative = game.CunningName(pc.Stats, prepared.Clock, request.Intent) + ": Hide with a Bonus Action. " + narrative
			}
		}
		if request.Intent.Kind == combat.EncounterMount {
			narrative = preview.Options[0]
			receipt = map[string]any{"rules_version": "srd-5.2.1", "choice": request.Intent.EntryID, "costs": preview.Costs, "source_ids": preview.SourceIDs}
		}
		if request.Intent.Kind == combat.EncounterDropProne {
			narrative = "Dropped Prone without spending an action or movement."
			receipt = map[string]any{"rules_version": "srd-5.2.1", "condition": "prone", "after": true, "movement_spent": 0, "source_ids": preview.SourceIDs}
		}
		if request.Intent.Kind == combat.EncounterStand {
			receipt = map[string]any{"rules_version": "srd-5.2.1", "condition": "prone", "after": false, "movement_spent": encounter.StandCost(), "source_ids": preview.SourceIDs}
			narrative = fmt.Sprintf("Stood up from Prone; %d feet of movement remain.", encounter.Budget.Movement)
		}
		if request.Intent.Kind == combat.EncounterEscape {
			escape, err := resolveEscape(encounter, sheet, request.Intent.Skill, request.Intent.Ability, freedInstance, dice)
			if err != nil {
				return nil, err
			}
			receipt, label = escape, "Escape grapple"
			narrative = escapeNarrative(escape.Grapple, escape.Escaped)
			waiting := false
			if !escape.Escaped && request.Intent.Skill != srd521.FreeEscapeSkill {
				if waiting, err = openCheckWindow(pc, sheet, encounter, combat.RollWindow{Action: combat.RollEscape, Grapple: escape.Grapple}, escape.Check, prepared.Clock); err != nil {
					return nil, err
				}
			}
			switch {
			case waiting:
				narrative = fmt.Sprintf("Escape attempt: your check (total %d) fails. Choose a feature that acts on the failed check, or accept it; you stay held until then.", escape.Check.Total)
			case request.Intent.Skill == srd521.FreeEscapeSkill:
				narrative = "Freedom of Movement: you spend 5 feet of movement and escape the nonmagical restraint automatically."
			}
		}
		if request.Intent.Kind == combat.EncounterEndTurn {
			narrative = "Player turn ended."
			if request.Intent.EntryID != "" {
				// Self-Restoration happens as the Monk's own turn ends, before
				// the next creature acts.
				active := encounter.Active()
				if !active.Player || active.ID != pc.ID {
					return nil, ErrActionRefresh
				}
				restored, err := srd521.ResolveSelfRestoration(sheet, active.Conditions, request.Intent.EntryID)
				if err != nil {
					return nil, ErrActionRefresh
				}
				active.Conditions = restored.After
				receipt, label = restored, "Self-Restoration"
				narrative = fmt.Sprintf("Self-Restoration: you remove the %s condition from yourself. Player turn ended.", request.Intent.EntryID)
			}
			if err := emanation.endTurn(ctx, encounter); err != nil {
				return nil, err
			}
		}
	} else if request.Intent.Kind == combat.EncounterSteadyAim {
		// The Bonus Action, the Advantage and the Speed of 0 were spent above.
		if encounter == nil || !srd521.HasFeature(sheet, srd521.FeatureSteadyAim) {
			return nil, ErrActionRefresh
		}
		tool, label = "srd_encounter", "Steady Aim"
		narrative = "Steady Aim with a Bonus Action: your next attack roll this turn has Advantage, and your Speed is 0 until the end of this turn."
	} else if request.Intent.Kind == combat.EncounterCommandUndead {
		// The Bonus Action was spent above; a spoken order has none.
		source, command, ok := srd521.UndeadCommand(request.Intent.EntryID)
		spell, _ := srd521.CohortSpellByID(source)
		commanded := game.CommandableSummons(encounter, pc.ID, source)
		if !ok || len(commanded) == 0 {
			return nil, ErrActionRefresh
		}
		ids, names := []uuid.UUID{}, []string{}
		for _, a := range commanded {
			ids, names = append(ids, a.ID), append(names, a.Name)
		}
		encounter.Command(ids, command)
		tool, label = "srd_encounter", spell.Label+" command"
		what := "goes to the nearest foe and attacks it on each of its turns"
		if command == srd521.SummonCommandDodge {
			what = "takes the Dodge action on each of its turns"
		}
		how := "With a Bonus Action you command"
		if srd521.SpokenOrder(source) {
			how = "You order"
		}
		narrative = fmt.Sprintf("%s %s: until the task is done, each %s.", how, strings.Join(names, ", "), what)
	} else if request.Intent.Kind == combat.EncounterCommandFamiliar {
		// The Bonus Action was spent above.
		familiar := game.InvestedFamiliar(encounter, pc.ID)
		if familiar == nil {
			return nil, ErrActionRefresh
		}
		attack, _, err := game.CommandedAttack(encounter, familiar, request.Intent.EntryID)
		if err != nil {
			return nil, ErrActionRefresh
		}
		encounter.Command([]uuid.UUID{familiar.ID}, request.Intent.EntryID)
		tool, label = "srd_encounter", "Familiar command"
		narrative = fmt.Sprintf("With a Bonus Action you command %s to take the Attack action: on its next turn it makes %s (%s damage).", familiar.Name, game.AttackCount(attack), attack.DamageType)
	} else if request.Intent.Kind == combat.EncounterOrderFamiliar {
		familiar := game.PlayersFamiliar(encounter, pc.ID)
		if familiar == nil {
			return nil, ErrActionRefresh
		}
		command := game.FamiliarOrderCommand(request.Intent.EntryID)
		encounter.Command([]uuid.UUID{familiar.ID}, command)
		what := "takes the Dodge action"
		if order := encounterActor(encounter, familiar.ID).Foe.Summon.Order(); order != nil {
			what = order.What
		} else if command != "" {
			return nil, ErrActionRefresh
		}
		tool, label = "srd_encounter", "Familiar's order"
		narrative = fmt.Sprintf("You tell %s what to do: on its next turn it %s.", familiar.Name, what)
		if srd521.FamiliarStands(command) {
			encounter.OrderBeside(familiar.ID, command, request.TargetID)
			foe, does := "a foe", "takes the Help action against %s"
			if request.TargetID != uuid.Nil {
				foe = actorName(encounter, request.TargetID)
			}
			if command == srd521.FamiliarStay {
				does = "stays beside %s and takes the Dodge action"
			}
			narrative = fmt.Sprintf("You tell %s what to do: on its turns it "+does+", until you tell it something else.", familiar.Name, foe)
		}
	} else if request.Intent.Kind == combat.EncounterHelp {
		if encounter == nil || encounter.Help(request.TargetID) != nil {
			return nil, ErrActionRefresh
		}
		tool, label = "srd_encounter", "Help"
		narrative = fmt.Sprintf("Help: you distract %s. The next attack roll against it by one of your allies has Advantage, until the start of your next turn.", actorName(encounter, request.TargetID))
	} else if request.Intent.Kind == combat.EncounterGaze {
		if encounter == nil || encounter.Link(request.TargetID) != nil {
			return nil, ErrActionRefresh
		}
		linked := encounter.LinkedTo().Name
		tool, label = "srd_encounter", "Gaze of Two Minds"
		narrative = fmt.Sprintf("Gaze of Two Minds: you touch %s and perceive through its senses until the end of your next turn.", linked)
		if request.Intent.EntryID == combat.GazeKeep {
			narrative = fmt.Sprintf("Gaze of Two Minds: you keep perceiving through %s until the end of your next turn.", linked)
		}
	} else if request.Intent.Kind == combat.EncounterFamiliarAttack {
		// The attack of the Attack action was spent above.
		attacks, told, err := familiarExchange(ctx, tx, campaignID, pc, sheet, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = attacks[0], "srd_encounter", "Pact of the Chain", told
	} else if request.Intent.Kind == combat.EncounterFamiliarWard {
		if encounter == nil || encounter.SpendFamiliarWard() != nil {
			return nil, ErrActionRefresh
		}
		pendingHit := encounter.Reaction.Pending.FamiliarWard
		resume = &npcResume{ward: pendingHit, resist: true}
		encounter.Reaction.Pending = nil
		tool, label = "srd_encounter", "Investment of the Chain Master"
		narrative = "Investment of the Chain Master: your familiar has Resistance to the damage of that hit. One reaction spent."
	} else if request.Intent.Kind == srd521.CountercharmAction {
		rolled, told, err := emanation.resolveCountercharm(ctx, encounter, sheet)
		if err != nil {
			return nil, err
		}
		resume = &npcResume{over: true}
		receipt, tool, label, narrative = rolled, "srd_countercharm", "Countercharm", told+soundsOff(encounter)
	} else if request.Intent.Kind == combat.EncounterWholeness {
		healed, err := resolveWholeness(ctx, tx, campaignID, pc, sheet, prepared.Scene(), dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = healed, "srd_encounter", "Wholeness of Body"
		narrative = fmt.Sprintf("Wholeness of Body with a Bonus Action: d%d rolled %d %+d (Wisdom), regaining %d HP (%d to %d). %d uses remain until a Long Rest.", healed.Sides, healed.Die, healed.Wisdom, healed.Healing, healed.HPBefore, healed.HPAfter, healed.UsesAfter)
	} else if request.Intent.Kind == combat.EncounterLayOnHands {
		laid, err := resolveLayOnHands(ctx, tx, campaignID, pc, sheet, prepared, prepared.Scene(), request.Intent.EntryID, request.TargetID, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = laid, "srd_encounter", "Lay On Hands"
		narrative = fmt.Sprintf("Lay On Hands with a Bonus Action: you spend %d pool points (%d to %d left) and regain %d HP (%d to %d).", laid.Spent, laid.PoolBefore, laid.PoolAfter, laid.Healing, laid.HPBefore, laid.HPAfter)
		if laid.TargetID != pc.ID.String() {
			narrative = fmt.Sprintf("Lay On Hands with a Bonus Action on %s: you spend %d pool points (%d to %d left).", laid.Target, laid.Spent, laid.PoolBefore, laid.PoolAfter)
			if laid.Outcome != "" {
				narrative = fmt.Sprintf("%s %s %s.", narrative, laid.Target, strings.TrimSuffix(laid.Outcome, "."))
			}
		}
		if laid.RemovedPoison {
			narrative += fmt.Sprintf(" The Poisoned condition is removed for %d of those points, which heal nothing.", srd521.PoisonedRemovalCost)
		}
		if n := len(laid.RestoringEnded); n > 0 {
			narrative += fmt.Sprintf(" Restoring Touch ends %d condition instance(s) for %d points each, which heal nothing.", n, srd521.RestoringTouchCost)
		}
	} else if request.Intent.Kind == combat.EncounterChannelDivinity {
		channel, narration, err := resolveChannelDivinity(ctx, tx, campaignID, pc, sheet, prepared, prepared.Scene(), request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = channel, "srd_encounter", "Channel Divinity", narration
	} else if request.Intent.Kind == combat.EncounterSleight {
		sleight, narration, err := resolveSleight(ctx, tx, campaignID, pc, sheet, encounter, prepared, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = sleight, "srd_encounter", prepared.Sleight.Task.Label, narration
	} else if request.Intent.Kind == combat.EncounterLandsAid {
		aid, narration, err := resolveLandsAid(ctx, tx, campaignID, pc, sheet, prepared, prepared.Scene(), request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = aid, "srd_encounter", "Land's Aid", narration
	} else if request.Intent.Kind == combat.EncounterSanctuary || request.Intent.Kind == combat.EncounterSanctuaryMove {
		cube, narration, err := resolveSanctuary(ctx, tx, campaignID, pc, sheet, prepared, encounter, request)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = cube, "srd_encounter", "Nature's Sanctuary", narration
	} else if request.Intent.Kind == combat.EncounterPresence {
		presence, narration, err := resolveIntimidatingPresence(ctx, tx, campaignID, pc, sheet, prepared, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = presence, "srd_encounter", "Intimidating Presence", narration
	} else if request.Intent.Kind == combat.EncounterHolyNimbus {
		nimbus, narration, err := resolveHolyNimbus(ctx, tx, campaignID, pc, sheet, prepared.Scene(), request.Intent.EntryID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = nimbus, "srd_encounter", "Holy Nimbus", narration
	} else if request.Intent.Kind == combat.EncounterSuperior {
		superior, err := resolveSuperior(ctx, tx, campaignID, pc, sheet, encounter)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = superior, "srd_encounter", "Superior Defense"
		narrative = fmt.Sprintf("Superior Defense: you spend 3 Focus Points (%d to %d) and have Resistance to every damage type except Force for 1 minute, until round %d, or until you are Incapacitated.", superior.FocusBefore, superior.FocusAfter, superior.EndsRound)
	} else if request.Intent.Kind == combat.EncounterStandDown {
		if !encounter.AtPeace() {
			return nil, ErrActionRefresh
		}
		encounter.StandDown()
		tool, label, narrative = "srd_encounter", "End the fight", "Nobody left standing fights you. The fight is over."
	} else if request.Intent.Kind == combat.EncounterEndPalm {
		var ended *srd521.PalmReceipt
		var err error
		if request.Intent.EntryID == "" {
			ended, err = endPalm(ctx, tx, campaignID, pc, sheet, prepared.Clock)
			narrative = ""
		} else {
			ended, narrative, err = detonatePalm(ctx, tx, campaignID, pc, sheet, prepared, request, encounter, dice)
		}
		if err != nil {
			return nil, err
		}
		receipt, tool, label = ended, "srd_encounter", "Quivering Palm"
		if narrative == "" {
			narrative = fmt.Sprintf("You end the vibrations in %s. It takes no action and does no damage.", ended.Target)
		}
	} else if request.Intent.Kind == combat.EncounterInnateSorcery {
		innate, err := resolveInnateSorcery(ctx, tx, campaignID, pc, sheet, prepared.Scene(), prepared.Clock)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = innate, "srd_encounter", "Innate Sorcery"
		narrative = fmt.Sprintf("Innate Sorcery with a Bonus Action: %d of %d uses remain. It lasts 1 minute, until campaign second %d. No concentration is needed.", innate.UsesAfter, innate.UsesBefore, innate.EndsAt)
		if innate.PointsSpent > 0 {
			narrative = fmt.Sprintf("Sorcery Incarnate: you spend %d Sorcery Points and a Bonus Action to activate Innate Sorcery. It lasts 1 minute, until campaign second %d. No concentration is needed.", innate.PointsSpent, innate.EndsAt)
		}
	} else if prepared.Gaze != nil {
		gaze, err := confirmGaze(ctx, tx, campaignID, pc, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = gaze, "srd_encounter", "Gaze of Two Minds"
		narrative = gaze.Outcome
	} else if request.Intent.Kind == combat.EncounterNaturesVeil {
		veil, err := resolveNaturesVeil(ctx, tx, campaignID, pc, sheet, encounter)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = veil, "srd_encounter", "Nature's Veil"
		narrative = fmt.Sprintf("Nature's Veil with a Bonus Action: %d of %d uses remain. You have the Invisible condition until the end of your next turn (round %d). It hides nothing else; a creature that perceives you another way still sees you.", veil.UsesAfter, veil.UsesBefore, veil.EndsRound)
	} else if request.Intent.Kind == combat.EncounterBlinkSteps {
		tp, ok := game.ReadTeleport(pc.Stats, pc.CurrentLocationID)
		if !ok {
			return nil, ErrActionRefresh
		}
		where, moved, err := teleportTo(ctx, tx, campaignID, pc, encounter, tp, dice)
		if err != nil {
			return nil, err
		}
		// The ruling is spent with the teleport.
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_teleport',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
			return nil, err
		}
		receipt, tool, label = srd521.BlinkStepsReceipt(tp.Distance, encounter.DistanceTo(encounter.FocusFoe().ID)), "srd_encounter", "Blink Steps"
		narrative = fmt.Sprintf("Blink Steps: you teleport %d feet to the ruled unoccupied space; no Opportunity Attack is provoked, and %s.", tp.Distance, where)
		if !moved {
			receipt, narrative = srd521.BlinkStepsReceipt(0, encounter.DistanceTo(encounter.FocusFoe().ID)), "Blink Steps: you "+where+"."
		}
	} else if request.Intent.Kind == combat.EncounterCloudsJaunt {
		jaunt, text, err := confirmCloudsJaunt(ctx, tx, campaignID, pc, sheet, encounter, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = jaunt, "srd_encounter", "Cloud's Jaunt", text
	} else if request.Intent.Kind == combat.EncounterLargeForm {
		form, text, err := confirmLargeForm(ctx, tx, campaignID, pc, sheet, encounter, request.Intent.EntryID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = form, "srd_encounter", "Large Form", text
	} else if request.Intent.Kind == combat.EncounterGiantBoon {
		paused := encounter.GiantPaused()
		boon, text, err := confirmGiantBoon(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		if paused {
			next, note, err := emanation.resumePausedHit(ctx, encounter)
			if err != nil {
				return nil, err
			}
			resume, text = next, text+note
		}
		receipt, tool, label, narrative = boon, "srd_encounter", boon.Name, text
	} else if request.Intent.Kind == combat.EncounterNightSpirit {
		// The activation's Bonus Action was spent before the condition is
		// given, so it can't end itself.
		if !encounter.MergeWithShadows() {
			return nil, ErrActionRefresh
		}
		receipt, tool, label = srd521.NightSpiritReceipt(), "srd_encounter", "Merge with Shadows"
		narrative = "Merge with Shadows with a Bonus Action: you have the Invisible condition until you take another action, Bonus Action or Reaction."
	} else if request.Intent.Kind == combat.EncounterBreathWeapon {
		breath, narration, err := resolveBreathWeapon(ctx, tx, campaignID, pc, sheet, prepared, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = breath, "srd_encounter", "Breath Weapon", narration
	} else if request.Intent.Kind == combat.EncounterDraconicFlight {
		flight, narration, err := resolveDraconicFlight(ctx, tx, campaignID, pc, sheet, request.Intent.EntryID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = flight, "srd_encounter", "Draconic Flight", narration
	} else if request.Intent.Kind == combat.EncounterDragonWings {
		wings, err := resolveDragonWings(ctx, tx, campaignID, pc, sheet, prepared.Scene(), request.Intent.EntryID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = wings, "srd_encounter", "Dragon Wings"
		switch request.Intent.EntryID {
		case srd521.DragonWingsDismissEntry:
			narrative = "You dismiss your Dragon Wings with no action. The use stays spent, and your Speed returns to your walking Speed."
		case srd521.DragonWingsRestoreEntry:
			narrative = fmt.Sprintf("You spend %d Sorcery Points with no action to restore your Dragon Wings use.", wings.PointsSpent)
		default:
			narrative = fmt.Sprintf("Dragon Wings with a Bonus Action: a %d-foot Fly Speed for 1 hour, until campaign second %d.", wings.FlySpeedFeet, wings.EndsAt)
			if !prepared.Scene().Gathered() {
				narrative += fmt.Sprintf(" Your Speed this encounter is %d feet.", wings.FlySpeedFeet)
			}
		}
	} else if game.IsFormAttack(request.Intent) {
		reaction := request.Intent.Kind == combat.EncounterReact
		if reaction {
			if encounter.Reaction.Pending.TargetID != request.TargetID {
				return nil, ErrActionRefresh
			}
			if err := encounter.SpendReaction(); err != nil {
				return nil, ErrActionRefresh
			}
		}
		attack, err := confirmFormAttack(ctx, tx, campaignID, pc, prepared, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = attack, "srd_encounter", attack.Action
		narrative = attack.Effect
		if reaction {
			narrative = "Opportunity attack. " + attack.Effect + " One reaction spent; it recovers at the start of your next turn."
			if err := emanation.finishWithdrawal(ctx, encounter); err != nil {
				return nil, err
			}
		}
	} else if request.Intent.Kind == combat.EncounterWildShape {
		shape, err := resolveWildShape(ctx, tx, campaignID, pc, sheet, encounter, request.Intent.EntryID, prepared.Clock)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = shape, "srd_encounter", "Wild Shape", wildShapeNarrative(shape, pc.Level)
	} else if request.Intent.Kind == combat.EncounterRage {
		rage, err := resolveRage(ctx, tx, campaignID, pc, sheet, encounter, request.ActionID, request.Intent.EntryID)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = rage, "srd_encounter", "Rage"
		narrative = fmt.Sprintf("Rage entered with a Bonus Action: %d of %d Rage uses remain. It lasts until the end of your next turn (round %d).", rage.UsesAfter, rage.UsesBefore, rage.LastsUntil)
		if r := encounter.PlayerRage(); r != nil && r.Persistent {
			narrative = fmt.Sprintf("Rage entered with a Bonus Action: %d of %d Rage uses remain. Persistent Rage: it lasts 10 minutes, through round %d, without being extended, and ends early only if you have the Unconscious condition.", rage.UsesAfter, rage.UsesBefore, rage.LastsUntil)
		}
		if rage.PounceFeet > 0 {
			narrative += fmt.Sprintf(" Instinctive Pounce: you moved %d feet toward your foe; the distance is now %d feet.", rage.PounceFeet, *encounter.Space.DistanceFeet)
		}
		if rage.Mode == "extend" {
			narrative = fmt.Sprintf("Rage extended with a Bonus Action until the end of your next turn (round %d); no Rage use spent.", rage.LastsUntil)
		}
	} else if request.Intent.Kind == combat.EncounterSecondWind {
		wind, err := resolveSecondWind(ctx, tx, campaignID, pc, sheet, prepared.Scene(), request.Intent.EntryID, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = wind, "srd_encounter", "Second Wind"
		narrative = fmt.Sprintf("Second Wind with a Bonus Action: rolled %d + %d, regained %d HP (%d to %d). %d Second Wind uses remain.", wind.Die, wind.FighterLevel, wind.Healing, wind.HPBefore, wind.HPAfter, wind.UsesAfter)
		if reason := sheet.NoHealing(); reason != "" {
			narrative += " " + reason
		}
		if wind.ShiftFeet > 0 {
			narrative += fmt.Sprintf(" Tactical Shift: you moved %d feet %s your foe without provoking Opportunity Attacks; the distance is now %d feet.", wind.ShiftFeet, wind.ShiftDirection, *encounter.Space.DistanceFeet)
		}
	} else if request.Intent.Kind == srd521.FirstAid {
		aid, text, err := resolveFirstAid(ctx, tx, campaignID, pc, sheet, prepared, request.TargetID, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = aid, "srd_encounter", "First aid", text
	} else if request.Intent.Kind == srd521.BardicInspirationGive {
		given, err := resolveBardicInspiration(ctx, tx, campaignID, pc, sheet, prepared, request.TargetID)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = given, "srd_encounter", "Bardic Inspiration"
		narrative = fmt.Sprintf("Bardic Inspiration with a Bonus Action: %s holds a d%d for one hour, until campaign second %d. %d Bardic Inspiration uses remain.", given.Target, given.Die, given.ExpiresAt, given.UsesAfter)
	} else if request.Intent.Kind == srd521.SpeciesAction {
		done, err := confirmSpeciesAction(ctx, tx, campaignID, pc, sheet, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = done, "srd_encounter", "Species trait", done.Reason
	} else if request.Intent.Kind == srd521.EndGaseousForm {
		ended, err := leaveMist(ctx, tx, campaignID, pc, prepared, request.ActionID)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = ended, "srd_encounter", "End Gaseous Form", ended.Reason
	} else if request.Intent.Kind == srd521.WindWalkTurn {
		turned, err := turnWindWalk(ctx, tx, campaignID, pc, prepared, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = turned, "srd_encounter", "Wind Walk", turned.Reason
	} else if request.Intent.Kind == srd521.EndAnimalShape {
		ended, err := leaveAnimalShape(ctx, tx, campaignID, pc, prepared)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = ended, "srd_encounter", "End Animal Shapes", ended.Reason
	} else if request.Intent.Kind == srd521.TirelessKind {
		tireless, err := confirmTireless(ctx, tx, campaignID, pc, sheet, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = tireless, "srd_encounter", "Tireless"
		narrative = fmt.Sprintf("Tireless with a Magic action: 1d8 (%d) %+d. You %s. %d Tireless uses remain.", tireless.Die, tireless.Wisdom, tempHPOutcome(tireless.TempHP), tireless.UsesAfter)
	} else if request.Intent.Kind == srd521.TempHPChoice {
		choice, err := confirmTempHPChoice(ctx, tx, campaignID, pc, request.Intent.EntryID)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = choice, "srd_temp_hp_choice", "Temporary Hit Points"
		if choice.Kept == srd521.KeptNew {
			narrative = fmt.Sprintf("Temporary Hit Points: you take the %d new ones, replacing your %d. Pools never add together.", choice.Offered, choice.Held)
		} else {
			narrative = fmt.Sprintf("Temporary Hit Points: you keep your %d and let the %d new ones go. Pools never add together.", choice.Held, choice.Offered)
		}
	} else if request.Intent.Kind == srd521.FlexibleToPoints || request.Intent.Kind == srd521.FlexibleToSlot {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		flexible, err := srd521.UseFlexibleCasting(&envelope.Build, sheet, request.Intent.Kind, request.Intent.SlotLevel)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
			return nil, err
		}
		receipt, tool, label = flexible, "srd_encounter", "Flexible Casting"
		if flexible.Kind == srd521.FlexibleToPoints {
			narrative = fmt.Sprintf("Flexible Casting, no action: a level %d spell slot expended (%d left of that level) for Sorcery Points (%d now). It is not a spell, so no cast is counted.", flexible.SlotLevel, flexible.SlotsAfter, flexible.PointsAfter)
		} else {
			narrative = fmt.Sprintf("Flexible Casting with a Bonus Action: %d Sorcery Points spent (%d left) to create a level %d spell slot (%d of that level now). It vanishes when you finish a Long Rest.", flexible.PointsBefore-flexible.PointsAfter, flexible.PointsAfter, flexible.SlotLevel, flexible.SlotsAfter)
		}
	} else if game.IsWildResurgence(request.Intent.Kind) {
		converted, err := resolveWildResurgence(ctx, tx, campaignID, pc, request.Intent.Kind, request.Intent.SlotLevel)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = converted, "srd_encounter", "Wild Resurgence"
		switch converted.Kind {
		case srd521.WildResurgenceUse:
			narrative = fmt.Sprintf("Wild Resurgence, no action: a level %d spell slot expended (%d left) and a Wild Shape use regained (%d now). It is not a spell, so no cast is counted.", converted.SlotLevel, converted.SlotsAfter, converted.UsesAfter)
		case srd521.WildResurgenceSlot:
			narrative = fmt.Sprintf("Wild Resurgence, no action: a Wild Shape use expended (%d left) for a level 1 spell slot (%d of that level now). It is gone when you finish a Long Rest, and you can't do this again until then.", converted.UsesAfter, converted.SlotsAfter)
			label = "Wild Resurgence"
		default:
			label = "Nature Magician"
			narrative = fmt.Sprintf("Nature Magician, no action: %d Wild Shape uses converted (%d left) into a level %d spell slot (%d of that level now). It is gone when you finish a Long Rest, and you can't do this again until then.", converted.UsesConverted, converted.UsesAfter, converted.SlotLevel, converted.SlotsAfter)
		}
	} else if request.Intent.Kind == srd521.FeatureMagicalCunning {
		rite, err := resolveMagicalCunning(ctx, tx, campaignID, pc)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = rite, "srd_encounter", "Magical Cunning"
		narrative = fmt.Sprintf("Magical Cunning: after a 1-minute rite, %d expended level %d Pact Magic slots return (%d of %d now). You can't perform the rite again until you finish a Long Rest.", rite.Regained, rite.SlotLevel, rite.SlotsAfter, rite.SlotsMaximum)
	} else if request.Intent.Kind == srd521.FeaturePactOfTheBlade {
		bond, err := resolvePactBlade(ctx, tx, campaignID, pc, request.Intent.EntryID)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = bond, "srd_encounter", "Pact of the Blade", bond.Narrative()
	} else if request.Intent.Kind == srd521.WarlockBookAction {
		page, err := resolveWarlockBook(ctx, tx, campaignID, pc, request.Intent.EntryID, request.TargetID)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = page, "srd_encounter", "Gift of the Protectors"
		if page.Action == srd521.BookWrite {
			narrative = fmt.Sprintf("Gift of the Protectors: with your permission %s is written on the page of your Book of Shadows (%d of %d names).", page.Name, len(page.Names), page.Capacity)
		} else {
			narrative = fmt.Sprintf("Gift of the Protectors: as a Magic action you touch %s on the page and erase it (%d of %d names left).", page.Name, len(page.Names), page.Capacity)
		}
	} else if request.Intent.Kind == srd521.FontOfInspirationUse {
		font, err := resolveFontOfInspiration(ctx, tx, campaignID, pc, sheet, request.Intent.SlotLevel)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = font, "srd_encounter", "Font of Inspiration"
		narrative = fmt.Sprintf("Font of Inspiration, no action: a level %d spell slot expended (%d left) and a Bardic Inspiration use regained (%d now). It is not a spell, so no cast is counted.", font.SlotLevel, font.SlotsAfter, font.UsesAfter)
	} else if request.Intent.Kind == combat.EncounterChampionCriticalMove {
		if encounter == nil || encounter.CriticalMove == nil || !srd521.HasRemarkableAthlete(sheet) {
			return nil, ErrActionRefresh
		}
		trigger, withdrawal := encounter.CriticalMove.ActionID, encounter.CriticalMove.Withdrawal
		feet, direction, err := encounter.ConsumeChampionCriticalMove(request.Intent.EntryID)
		if err != nil {
			return nil, ErrActionRefresh
		}
		receipt = map[string]any{"rules_version": "srd-5.2.1", "feature": srd521.RemarkableAthlete, "feet": feet, "direction": direction, "trigger_action_id": trigger.String(), "source_ids": []string{srd521.ChampionCriticalMoveSource}}
		tool, label = "srd_encounter", "Remarkable Athlete"
		if feet == 0 {
			narrative = "Remarkable Athlete is declined. Your Critical Hit movement window closes."
		} else {
			if direction == srd521.TacticalShiftAway {
				direction = "away from"
			}
			narrative = fmt.Sprintf("Remarkable Athlete: immediately after your Critical Hit, you move %d feet %s your foe without provoking Opportunity Attacks. Your movement remains %d feet.", feet, direction, encounter.Budget.Movement)
		}
		if withdrawal {
			next, note, err := emanation.resumePausedHit(ctx, encounter)
			if err != nil {
				return nil, err
			}
			resume, narrative = next, narrative+note
		}
	} else if request.Intent.Kind == srd521.ActionSurge {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		var surge *srd521.ActionSurgeReceipt
		var err error
		if srd521.HasFeature(sheet, srd521.ActionSurge) {
			// The isolated Fighter counts its spent uses.
			if surge, err = srd521.UseFixtureActionSurge(&envelope.Build, sheet); err != nil {
				return nil, ErrActionRefresh
			}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,action_surge_spent}',to_jsonb($3::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID, envelope.Build.Features.ActionSurgeSpent); err != nil {
				return nil, err
			}
		} else {
			if surge, err = srd521.UseActionSurge(&envelope.Build); err != nil {
				return nil, ErrActionRefresh
			}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,action_surge_spent}','true'::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
				return nil, err
			}
		}
		receipt, tool, label = surge, "srd_action_surge", "Action Surge"
		narrative = "Action Surge saved: one additional Action this turn, except Magic. Bonus Action, Reaction and movement unchanged."
	} else if request.Intent.Kind == srd521.MartialAttack || request.Intent.Kind == combat.EncounterReact {
		target := preparedTarget(prepared, request.TargetID)
		if target == nil {
			return nil, ErrActionRefresh
		}
		// damaged is the hit Berserker Retaliation answers, if it is one.
		var damaged *combat.DamagedTrigger
		if request.Intent.Kind == combat.EncounterReact {
			if encounter.Reaction.Pending.TargetID != request.TargetID {
				return nil, ErrActionRefresh
			}
			damaged = encounter.Reaction.Pending.Damaged
			if damaged != nil {
				weapons, err := game.RetaliationWeapons(ctx, tx, campaignID, pc.ID)
				if err != nil {
					return nil, err
				}
				weapon, _ := game.ReactionWeapon(request.Intent.EntryID)
				id, err := uuid.Parse(weapon)
				if err != nil || !slices.Contains(weapons, id) {
					return nil, ErrActionRefresh
				}
			}
			if err := encounter.SpendReaction(); err != nil {
				return nil, ErrActionRefresh
			}
		}
		var scroll *srd521.ScrollReceipt
		if prepared.Scroll != nil {
			if scroll, err = readTrueStrikeScroll(ctx, tx, campaignID, pc, sheet, encounter, prepared.Scroll, dice); err != nil {
				return nil, err
			}
		}
		attack, text, err := confirmWeaponAttack(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, target, dice)
		if err != nil {
			return nil, err
		}
		attack.Scroll = scroll
		receipt = attack
		tool = "srd_attack"
		label = srd521.WeaponBaseLabel(attack.Weapon)
		narrative = text + ""
		if _, options, _ := srd521.ParseWeaponEntry(request.Intent.EntryID); options.TrueStrike != "" {
			label = "True Strike"
			narrative = text + " True Strike: one Magic action, no Attack action."
			if scroll != nil {
				narrative += " Cast from a Spell Scroll, which is used up."
				attack.SourceIDs = append(attack.SourceIDs, scroll.SourceIDs...)
			}
		}
		if kind := game.SpendKind(request.Intent); kind == combat.EncounterLightAttack || kind == combat.EncounterNickAttack || kind == combat.EncounterSpeedAttack {
			narrative = text
		}
		if request.Intent.Kind == combat.EncounterReact && damaged != nil {
			// The creature's action resumes after the attack.
			narrative = "Retaliation. " + text + " One reaction spent; it recovers at the start of your next turn."
			attack.SourceIDs = append(attack.SourceIDs, srd521.RetaliationSource)
			if !encounter.GiantPaused() {
				resume = &npcResume{index: damaged.Index}
				encounter.Reaction.Pending = nil
			}
		} else if request.Intent.Kind == combat.EncounterReact && encounter.CriticalMove == nil && encounter.GiantPaused() {
			narrative = "Opportunity attack. " + text + " One reaction spent; it recovers at the start of your next turn."
		} else if request.Intent.Kind == combat.EncounterReact && encounter.CriticalMove == nil {
			narrative = "Opportunity attack. " + text + " One reaction spent; it recovers at the start of your next turn."
			if err := emanation.finishWithdrawal(ctx, encounter); err != nil {
				return nil, err
			}
		} else if request.Intent.Kind == combat.EncounterReact {
			narrative = "Opportunity attack. " + text + " Remarkable Athlete now pauses the withdrawal for its immediate Critical Hit movement choice."
		}
	} else if request.Intent.Kind == combat.EncounterDamageChoice {
		// The player's Savage Attacker choice: the chosen roll becomes the
		// hit's weapon dice and the rest of the attack resolves.
		attack, text, err := resolveSavageChoice(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = attack, "srd_attack", srd521.WeaponBaseLabel(attack.Weapon)
		narrative = text + " Savage Attacker is spent for this turn."
	} else if request.Intent.Kind == combat.EncounterRollChoice {
		// The player's choice on its own failed roll: the feature applies,
		// then the roll's outcome.
		rolled, rolledTool, rolledLabel, text, err := resolveRollChoice(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = rolled, rolledTool, rolledLabel, text
	} else if request.Intent.Kind == combat.EncounterUnarmed {
		strike, err := confirmUnarmed(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = strike, "srd_encounter", "Unarmed Strike"
		narrative = strike.Effect
	} else if request.Intent.Kind == combat.EncounterHellishRebuke {
		rebuke, text, next, err := confirmHellishRebuke(ctx, tx, campaignID, pc, prepared.Scroll, sheet, encounter, request, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		resume = &npcResume{index: next}
		receipt, tool, label, narrative = rebuke, "srd_encounter", "Hellish Rebuke", text
	} else if request.Intent.Kind == combat.EncounterHuntersDefense {
		defense, next, err := confirmHuntersDefense(ctx, tx, campaignID, pc, sheet, encounter)
		if err != nil {
			return nil, err
		}
		resume = &npcResume{index: next}
		receipt, tool, label = defense, "srd_encounter", "Superior Hunter's Defense"
		narrative = fmt.Sprintf("Superior Hunter's Defense: you have Resistance to %s damage until the end of this turn. The %d damage you took is halved to %d and you regain %d Hit Points. One reaction spent; it recovers at the start of your next turn.", defense.DamageType, defense.Taken, defense.After, defense.Restored)
	} else if request.Intent.Kind == combat.EncounterShield {
		var shield *srd521.CohortCastReceipt
		var text string
		var next *npcResume
		var err error
		if encounter.FoeSpellPending() {
			shield, text, next, err = emanation.confirmSpellShield(ctx, pc, prepared.Scroll, sheet, encounter, request, prepared.Clock)
		} else {
			shield, text, next, err = confirmShield(ctx, tx, campaignID, pc, prepared.Scroll, sheet, encounter, request, prepared.Clock, dice)
		}
		if err != nil {
			return nil, err
		}
		resume = next
		receipt, tool, label, narrative = shield, "srd_encounter", "Shield", text
	} else if request.Intent.Kind == combat.EncounterCounterspell {
		counter, text, next, err := emanation.confirmCounterspell(ctx, pc, prepared.Scroll, sheet, encounter, request, prepared.Clock)
		if err != nil {
			return nil, err
		}
		resume = next
		receipt, tool, label, narrative = counter, "srd_encounter", "Counterspell", text
	} else if request.Intent.Kind == combat.EncounterStonesEndurance {
		stone, text, next, err := confirmStonesEndurance(ctx, tx, campaignID, pc, sheet, encounter, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		resume = next
		receipt, tool, label, narrative = stone, "srd_encounter", "Stone's Endurance", text
	} else if request.Intent.Kind == combat.EncounterStormsThunder {
		thunder, text, next, err := confirmStormsThunder(ctx, tx, campaignID, pc, sheet, encounter, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		resume = &npcResume{index: next}
		receipt, tool, label, narrative = thunder, "srd_encounter", "Storm's Thunder", text
	} else if request.Intent.Kind == combat.EncounterUncannyDodge {
		if encounter == nil || !encounter.UncannyDodgePending() {
			return nil, ErrActionRefresh
		}
		pendingHit := encounter.Reaction.Pending.Deflect
		if !srd521.CanUncannyDodge(sheet, pendingHit.Attack, encounter.PlayerSeesFoe()) || encounter.SpendDeflect() != nil {
			return nil, ErrActionRefresh
		}
		halved := srd521.ApplyUncannyDodge(pendingHit.Attack)
		resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index}
		encounter.Reaction.Pending = nil
		receipt, tool, label = halved, "srd_encounter", "Uncanny Dodge"
		narrative = fmt.Sprintf("Uncanny Dodge: the hit's damage is halved from %d to %d, before any Resistance. One reaction spent.", halved.Before, halved.After)
	} else if request.Intent.Kind == combat.EncounterDeflect {
		if encounter == nil || !encounter.DeflectPending() || encounter.UncannyDodgePending() {
			return nil, ErrActionRefresh
		}
		if err := encounter.SpendDeflect(); err != nil {
			return nil, ErrActionRefresh
		}
		pendingHit := encounter.Reaction.Pending.Deflect
		deflect, err := srd521.ResolveDeflect(sheet, pendingHit.Attack, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index}
		encounter.Reaction.Pending = nil
		receipt, tool, label = deflect, "srd_encounter", "Deflect Attacks"
		narrative = fmt.Sprintf("Deflect Attacks: d10 %d %+d (Dexterity) %+d (Monk level) = %d; the damage drops from %d to %d. One reaction spent.", deflect.Die, deflect.Dexterity, deflect.MonkLevel, deflect.Reduction, deflect.DamageBefore, deflect.DamageAfter)
		if request.Intent.EntryID == srd521.RedirectEntry {
			text, err := resolveRedirect(ctx, tx, campaignID, sheet, encounter, deflect, pendingHit.Attack, newFocusLedger(ctx, tx, campaignID, pc.ID, sheet), dice)
			if err != nil {
				return nil, err
			}
			narrative += text
		}
	} else if request.Intent.Kind == combat.EncounterAlertSwap {
		swap, err := resolveAlertSwap(encounter, request.Intent.EntryID)
		if err != nil {
			return nil, ErrActionRefresh
		}
		receipt, tool, label = swap, "srd_encounter", "Alert Initiative Swap"
		narrative = swap.narrative()
	} else if request.Intent.Kind == combat.EncounterFate {
		if encounter == nil || !encounter.FatePending() || request.Intent.EntryID != srd521.FatePenalty {
			return nil, ErrActionRefresh
		}
		pendingHit := encounter.Reaction.Pending.Fate
		build, err := bardBuild(pc)
		if err != nil {
			return nil, ErrActionRefresh
		}
		fate, err := srd521.ResolveFateAttack(build, sheet, pendingHit.Attack, pendingHit.ArmorClass, encounter.Space.DistanceFeet, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=`+spendFate+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID); err != nil {
			return nil, err
		}
		// A hit turned into a miss knocks nothing Prone.
		undoProne(encounter, pendingHit.Attack)
		resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index, fated: true, ac: pendingHit.ArmorClass}
		encounter.Reaction.Pending = nil
		receipt, tool, label = fate, "srd_encounter", "Improve Fate"
		narrative = strings.TrimSpace(fate.Note()) + " Your Improve Fate use is spent until you roll Initiative or finish a Short or Long Rest."
		if fate.OutcomeBefore == fate.OutcomeAfter {
			narrative += " The attack still hits."
		}
	} else if request.Intent.Kind == combat.EncounterCuttingWords {
		if encounter == nil || !encounter.CuttingWordsPending() || encounter.SpendCuttingWords() != nil {
			return nil, ErrActionRefresh
		}
		pendingHit := encounter.Reaction.Pending.CuttingWords
		build, err := bardBuild(pc)
		if err != nil {
			return nil, ErrActionRefresh
		}
		words, err := srd521.ResolveCuttingWords(build, sheet, pendingHit.Attack, pendingHit.ArmorClass, request.Intent.EntryID, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, build.Features.InspirationSpent, pc.ID, campaignID); err != nil {
			return nil, err
		}
		// A hit turned into a miss knocks nothing Prone.
		undoProne(encounter, pendingHit.Attack)
		resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index}
		encounter.Reaction.Pending = nil
		receipt, tool, label = words, "srd_encounter", "Cutting Words"
		narrative = fmt.Sprintf("Cutting Words: d%d rolled %d; the %s drops from %d to %d. One reaction and one Bardic Inspiration use spent (%d remain).", words.DieSides, words.Die, words.Roll, words.Before, words.After, words.UsesAfter)
		if words.Roll == srd521.CuttingWordsAttack && words.OutcomeBefore != words.OutcomeAfter {
			narrative += " The attack misses."
		}
	} else if request.Intent.Kind == combat.EncounterDecline {
		tool = "srd_encounter"
		label = "Decline reaction"
		if encounter.GiantPaused() {
			encounter.GiantHits = nil
			next, note, err := emanation.resumePausedHit(ctx, encounter)
			if err != nil {
				return nil, err
			}
			label = "Decline Giant Ancestry"
			resume, narrative = next, "Your Giant Ancestry use is kept."+note
		} else if encounter.FatePending() {
			pendingHit := encounter.Reaction.Pending.Fate
			resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index, fated: true, ac: pendingHit.ArmorClass}
			encounter.Reaction.Pending = nil
			label = "Decline Improve Fate"
			narrative = "Improve Fate declined. Its use is kept; the waiting hit goes on."
		} else if encounter.FamiliarWardPending() {
			resume = &npcResume{ward: encounter.Reaction.Pending.FamiliarWard}
			encounter.Reaction.Pending = nil
			narrative = "Resistance for your familiar declined. No reaction spent; the waiting hit resolves."
		} else if encounter.CharmPending() {
			var err error
			if narrative, err = emanation.declineCountercharm(ctx, encounter); err != nil {
				return nil, err
			}
			resume = &npcResume{over: true}
		} else if encounter.DamagedPending() {
			resume = &npcResume{index: encounter.Reaction.Pending.Damaged.Index}
			encounter.Reaction.Pending = nil
			narrative = "Reaction to the damage declined. No reaction spent; the creature's turn resumes."
		} else if encounter.CuttingWordsPending() {
			pendingHit := encounter.Reaction.Pending.CuttingWords
			resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index}
			encounter.Reaction.Pending = nil
			narrative = "Cutting Words declined. No reaction spent; the waiting hit resolves."
		} else if encounter.ShieldPending() {
			pendingHit := encounter.Reaction.Pending.Shield
			resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index}
			encounter.Reaction.Pending = nil
			narrative = "Shield declined. No reaction or spell slot spent; the waiting hit resolves."
		} else if encounter.FoeSpellPending() {
			var err error
			if narrative, resume, err = emanation.declineFoeSpell(ctx, encounter); err != nil {
				return nil, err
			}
		} else if encounter.DeflectPending() {
			pendingHit := encounter.Reaction.Pending.Deflect
			resume = &npcResume{attack: pendingHit.Attack, index: pendingHit.Index}
			narrative = "Deflect Attacks declined. No reaction spent; the waiting hit resolves."
			if encounter.UncannyDodgePending() {
				narrative = "Uncanny Dodge declined. No reaction spent; the waiting hit resolves."
			} else if encounter.StonesEndurancePending() {
				narrative = "Stone's Endurance declined. No reaction spent; the waiting hit resolves."
			}
			encounter.Reaction.Pending = nil
		} else {
			narrative = "Opportunity attack declined. No reaction spent; the NPC withdrawal resumes."
			if err := emanation.finishWithdrawal(ctx, encounter); err != nil {
				return nil, err
			}
		}
	} else if request.Intent.Kind == srd521.AmmoStoreAction || request.Intent.Kind == srd521.AmmoRecoverAction {
		receipt, narrative, err = confirmAmmoAction(ctx, tx, campaignID, pc.ID, prepared)
		if err != nil {
			return nil, err
		}
		tool, label = "srd_ammunition", "Ammunition"
	} else if prepared.Hands != nil {
		if receipt, narrative, err = confirmHands(ctx, tx, campaignID, pc, prepared); err != nil {
			return nil, err
		}
		tool, label = "srd_equipment", prepared.Hands.Name
	} else if prepared.Worn != nil {
		if receipt, narrative, err = confirmWorn(ctx, tx, campaignID, pc, prepared); err != nil {
			return nil, err
		}
		tool, label = "srd_equipment", prepared.Equipment.Name
	} else if srd521.IsEquipment(request.Intent.Kind) {
		if prepared.Equipment == nil || prepared.Build == nil {
			return nil, ErrActionRefresh
		}
		equipment := prepared.Equipment
		tag, err := tx.Exec(ctx, `UPDATE items SET equipped=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND equipped=$5 AND quantity=1`, equipment.EquippedAfter, equipment.ItemID, campaignID, pc.ID, equipment.EquippedBefore)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		// Update only the authoritative equipment fields, preserving unknown metadata.
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}',to_jsonb($1::text)),'{srd521,shield}',to_jsonb($2::boolean)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, prepared.Build.Armor, prepared.Build.Shield, pc.ID, campaignID); err != nil {
			return nil, err
		}
		// Donning armor ends Mage Armor; taking the armor off again doesn't
		// bring it back.
		if prepared.Build.Armor != "none" {
			if err := endMageArmor(ctx, tx, campaignID, pc.ID); err != nil {
				return nil, err
			}
		}
		if equipment.Expired != nil {
			if err := saveCaster(ctx, tx, campaignID, pc.ID, prepared.Build, pc.HP); err != nil {
				return nil, err
			}
		}
		if err := saveSpellClock(ctx, tx, campaignID, equipment.TimeAfter); err != nil {
			return nil, err
		}
		what := cmp.Or(equipment.Name, equipment.Equipment)
		receipt, tool, label = equipment, "srd_equipment", what
		narrative = fmt.Sprintf("%s %s saved; AC %d to %d; campaign time advanced %d seconds.", request.Intent.Kind, what, equipment.ACBefore, equipment.ACAfter, equipment.TimeAfter-equipment.TimeBefore)
		if equipment.SpeedAfter != 0 {
			narrative += fmt.Sprintf(" Speed %d to %d feet.", equipment.SpeedBefore, equipment.SpeedAfter)
		}
		if equipment.Expired != nil {
			narrative += " " + equipment.Expired.ExpiryNote()
		}
	} else if srd521.IsCreationChoice(request.Intent.Kind) {
		choice, err := confirmCreationChoice(ctx, tx, campaignID, pc, prepared, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = choice, "srd_creation_choice", "Creation choice"
		narrative = choice.Reason
	} else if request.Intent.Kind == srd521.HeroicWarrior {
		r, err := confirmHeroicWarrior(ctx, tx, campaignID, pc.ID, prepared.HeroicWarrior, request.Intent, encounter)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = r, "srd_heroic_warrior", "Heroic Warrior", r.Reason
	} else if request.Intent.Kind == srd521.HeroicInspiration {
		held, err := srd521.DecodeHeroicInspiration(pc.Stats)
		if err != nil || prepared.Heroic == nil {
			return nil, ErrActionRefresh
		}
		r, err := srd521.ResolveHeroicInspiration(*prepared.Heroic, held, srd521.HasLuck(sheet), request.Intent.EntryID, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		// Either choice ends the window; only a use spends the flag.
		if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=(stats-'srd521_heroic_window')||jsonb_build_object('srd521_heroic_inspiration',$1::boolean),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, r.HeldAfter, pc.ID, campaignID); err != nil {
			return nil, err
		}
		receipt, tool, label = r, "srd_heroic_inspiration", "Heroic Inspiration"
		glibnessCheck = &r.Final
		if id, e := uuid.Parse(r.CheckID); e == nil {
			glibnessID = id
		}
		if r.Choice == srd521.HeroicDecline {
			narrative = fmt.Sprintf("Heroic Inspiration declined: the d20 stays %d (total %d). Nothing spent.", r.OriginalDie, r.Final.Total)
		} else {
			narrative = fmt.Sprintf("Heroic Inspiration spent: the d20 %d is rerolled and the new face %d counts (total %d to %d).", r.OriginalDie, r.ReplacementDie, r.Original.Total, r.Final.Total)
		}
	} else if request.Intent.Kind == srd521.TacticalMind {
		w := prepared.Tactical
		if w == nil {
			return nil, ErrActionRefresh
		}
		r, err := srd521.ResolveTacticalMind(w.Base, w.DC, prepared.Build.SecondWind, request.Intent.EntryID, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		r.CheckID = w.CheckID.String()
		if _, err = tx.Exec(ctx, `UPDATE tactical_mind_windows SET resolved=true WHERE actor_id=$1`, pc.ID); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,second_wind}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2`, r.SecondWindAfter, pc.ID); err != nil {
			return nil, err
		}
		receipt, tool, label = r, "srd_tactical_mind", "Tactical Mind"
		narrative = fmt.Sprintf("Tactical Mind: %s; saved check total %d, d10 %d, total %d. Second Wind %d to %d. Original roll and narration retained.", r.Outcome, r.Base.Total, r.Die, r.Total, r.SecondWindBefore, r.SecondWindAfter)
	} else if request.Intent.Kind == srd521.AdvanceLevel {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		// A first Fighter or Cleric record moves onto the class record first.
		upgraded, changed, err := srd521.UpgradeLegacyRecord(pc.Stats, pc.Level)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if changed {
			if err := guarded(ctx, tx, `UPDATE player_characters SET stats=$1::jsonb WHERE id=$2 AND campaign_id=$3`, upgraded, pc.ID, campaignID); err != nil {
				return nil, err
			}
			pc.Stats = upgraded
			if sheet, err = srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
				return nil, ErrActionRefresh
			}
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		hp, err := srd521.BindAdvancementChoice(&envelope.Build, pc.Level, request.Intent.EntryID)
		if err != nil {
			return nil, ErrActionRefresh
		}
		advancement, err := srd521.Advance(&envelope.Build, sheet, pc.Level, hp, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		// Save only the fields owned by this transition. Unknown build and
		// feature metadata must survive advancement.
		patch := map[string]any{"advancement": envelope.Build.Advancement, "hit_dice": envelope.Build.HitDice}
		if prior := envelope.Build.PriorAdvancements; len(prior) > 0 {
			patch["prior_advancements"] = prior
		}
		if advancement.WizardChoices != "" && advancement.Entered == "" && advancement.Raised == "" {
			b := &envelope.Build
			patch["expertise"] = b.Expertise
			if err := saveSpellbook(ctx, tx, campaignID, pc.ID, b.Features.Spellbook); err != nil {
				return nil, err
			}
			if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}',to_jsonb($1::text)) WHERE id=$2 AND campaign_id=$3`, b.Features.Subclass, pc.ID, campaignID); err != nil {
				return nil, err
			}
		}
		if advancement.Entered == "" && advancement.Raised == "" && (advancement.BardChoices != "" || advancement.WarlockChoices != "" || advancement.ClericChoices != "" || advancement.SorcererChoices != "" || advancement.Class == "druid" && advancement.ClassChoices != "") {
			b := &envelope.Build
			f := b.Features
			// Merge only the changed choices. Keep the existing concentration,
			// spent ledger and unknown feature, casting and cohort metadata.
			var changes map[string]any
			switch advancement.Class {
			case "cleric":
				changes = map[string]any{
					"subclass": f.Subclass, "blessed_strikes": f.BlessedStrikes,
					"cleric_cantrip_replaced_at": f.ClericCantripReplacedAt,
				}
			case "sorcerer":
				changes = map[string]any{
					"subclass": f.Subclass, "draconic_hp": f.DraconicHP,
					"metamagic": f.Metamagic, "elemental_affinity": f.ElementalAffinity,
					"sorcerer_cantrip_replaced_at": f.SorcererCantripReplacedAt,
					"sorcerer_spell_replaced_at":   f.SorcererSpellReplacedAt,
				}
			case "warlock":
				// Empty values are written too: replacing Pact of the Blade
				// or Gift of the Protectors clears its weapon or page.
				changes = map[string]any{
					"subclass": f.Subclass, "invocations": f.Invocations, "mystic_arcanum": f.MysticArcanum,
					"pact_weapon": f.PactWeapon, "pact_magic": f.PactMagic, "book_names": f.BookNames,
					"invocation_replaced_at": f.InvocationReplacedAt, "cantrip_replaced_at": f.CantripReplacedAt,
					"spell_replaced_at": f.SpellReplacedAt, "arcanum_replaced_at": f.ArcanumReplacedAt,
				}
				// A replaced Magic Initiate lesson takes its feat with it.
				if f.InvocationReplacedAt == advancement.LevelAfter {
					changes["feats"] = append([]srd521.SelectedFeat{}, f.Feats...)
				}
			case "druid":
				changes = map[string]any{"subclass": f.Subclass, "druid_cantrip_replaced_at": f.DruidCantripReplacedAt}
				if f.ElementalFury != "" {
					changes["elemental_fury"] = f.ElementalFury
				}
				if len(f.KnownForms) > 0 {
					changes["known_forms"] = f.KnownForms
				}
			case "bard":
				patch["expertise"] = b.Expertise
				changes = map[string]any{
					"subclass": f.Subclass, "lore_skills": f.LoreSkills, "discoveries": f.Discoveries,
					"bard_cantrip_replaced_at": f.BardCantripReplacedAt, "bard_spell_replaced_at": f.BardSpellReplacedAt,
					"bard_discovery_replaced_at": f.BardDiscoveryReplacedAt,
				}
			}
			features, err := json.Marshal(changes)
			if err != nil {
				return nil, err
			}
			spells, err := json.Marshal(b.Casting.SpellCohort.Spells)
			if err != nil {
				return nil, err
			}
			if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(
				jsonb_set(stats,'{srd521,features}',(stats#>'{srd521,features}')||$1::jsonb),
				'{srd521,casting,spell_cohort,spells}',$2::jsonb) WHERE id=$3 AND campaign_id=$4`, features, spells, pc.ID, campaignID); err != nil {
				return nil, err
			}
		}
		if advancement.Class == "ranger" && advancement.Entered == "" && advancement.Raised == "" && advancement.ClassChoices != "" {
			if err := saveRangerAdvancement(ctx, tx, campaignID, pc.ID, &envelope.Build, patch); err != nil {
				return nil, err
			}
		}
		if f := envelope.Build.Features; f != nil && f.FighterChoices != nil {
			choices, err := json.Marshal(f.FighterChoices)
			if err != nil {
				return nil, err
			}
			// Remove the staged decisions while preserving unrelated feature metadata.
			if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(
				CASE WHEN $1::text='' THEN stats ELSE jsonb_set(stats,'{srd521,features,subclass}',to_jsonb($1::text)) END,
				'{srd521,features,fighter_choices}',
				((stats#>'{srd521,features,fighter_choices}') - 'champion' - 'replacement' - 'next_mastery') || $2::jsonb)
				WHERE id=$3 AND campaign_id=$4`, f.Subclass, choices, pc.ID, campaignID); err != nil {
				return nil, err
			}
		}
		if f := envelope.Build.Features; advancement.Class == "barbarian" && advancement.ClassLevel > 0 && advancement.Entered == "" && advancement.Raised == "" {
			patch["skills"] = envelope.Build.Skills
			choices, err := json.Marshal(f.BarbarianChoices)
			if err != nil {
				return nil, err
			}
			// Remove the staged decision while preserving unrelated feature metadata.
			if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(
				CASE WHEN $1::text='' THEN stats ELSE jsonb_set(stats,'{srd521,features,subclass}',to_jsonb($1::text)) END,
				'{srd521,features,barbarian_choices}',
				((stats#>'{srd521,features,barbarian_choices}') - 'berserker') || $2::jsonb)
				WHERE id=$3 AND campaign_id=$4`, f.Subclass, choices, pc.ID, campaignID); err != nil {
				return nil, err
			}
		}
		build, err := json.Marshal(patch)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET level=$1,max_hp=$2,stats=jsonb_set(stats,'{srd521}',(stats->'srd521') || $3::jsonb),updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5`, advancement.LevelAfter, advancement.MaxHPAfter, build, pc.ID, campaignID); err != nil {
			return nil, err
		}
		receipt, tool, label = advancement, "srd_advancement", advancement.Label()
		if advancement.Entered != "" {
			narrative = fmt.Sprintf("%s saved: %s HP choice, d%d value %d, maximum HP %d to %d. Current HP unchanged. Proficiency Bonus +%d from the character level; later-class proficiencies and level 1 features only.", label, advancement.Choice, srd521.MulticlassHitDie(advancement.Entered), advancement.Die, advancement.MaxHPBefore, advancement.MaxHPAfter, srd521.ProficiencyBonus(advancement.LevelAfter))
		} else if advancement.Raised != "" {
			narrative = fmt.Sprintf("%s saved: %s HP choice, d%d value %d, maximum HP %d to %d. Current HP unchanged. Proficiency Bonus +%d from the character level; features follow each class's own level.", label, advancement.Choice, srd521.MulticlassHitDie(advancement.Raised), advancement.Die, advancement.MaxHPBefore, advancement.MaxHPAfter, srd521.ProficiencyBonus(advancement.LevelAfter))
		} else if advancement.Class == "" {
			narrative = fmt.Sprintf("Fighter level 2 saved: %s HP choice, d10 value %d, maximum HP %d to %d. Current HP unchanged. Defense and weapon mastery choices retained. Action Surge available on your encounter turn; Tactical Mind supports a saved failed check of Easy Strength (Athletics), DC 10.", advancement.Choice, advancement.Die, advancement.MaxHPBefore, advancement.MaxHPAfter)
		} else if advancement.Class == "barbarian" && advancement.ClassLevel == 0 {
			narrative = fmt.Sprintf("%s saved: %s HP choice, d12 value %d, maximum HP %d to %d. Current HP unchanged. Proficiency Bonus +3; Fast Movement derived from the new level.", label, advancement.Choice, advancement.Die, advancement.MaxHPBefore, advancement.MaxHPAfter)
		} else {
			narrative = fmt.Sprintf("%s saved: %s HP choice, d%d value %d, maximum HP %d to %d. Current HP unchanged. Proficiency Bonus +%d; features and resources derived from the new level.", label, advancement.Choice, srd521.AdvancementHitDie(advancement.Class), advancement.Die, advancement.MaxHPBefore, advancement.MaxHPAfter, srd521.ProficiencyBonus(advancement.LevelAfter))
		}
		if advancement.WizardChoices != "" {
			narrative += " Wizard spellbook and prepared spells updated."
		}
		if advancement.ClericChoices != "" {
			narrative += " " + advancement.ClericChoices
		}
		if advancement.SorcererChoices != "" {
			narrative += " " + advancement.SorcererChoices
		}
		if advancement.WarlockChoices != "" {
			narrative += " " + advancement.WarlockChoices
		}
		if advancement.BardChoices != "" {
			narrative += " " + advancement.BardChoices
		}
		if advancement.ClassChoices != "" {
			narrative += " " + advancement.ClassChoices
		}
		if advancement.FighterChoices != "" {
			narrative += " " + advancement.FighterChoices
		}
	} else if prepared.Item != nil && prepared.Item.MissileLevel > 0 {
		wand, err := confirmMissileWand(ctx, tx, campaignID, pc, prepared, sheet, cohortTargets, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label, narrative = wand, "srd_missile_wand", "Wand of Magic Missiles", wand.Reason
	} else if prepared.IsCohortCast() {
		cast, err := confirmSpellCohort(game.CastingFrom(ctx, request.Intent.CastFrom), tx, campaignID, pc, prepared, sheet, cohortTargets, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		if err := encounter.LookBack(); err != nil {
			return nil, err
		}
		if from := request.Intent.CastFrom; from != uuid.Nil {
			if err := game.SettleCastFrom(ctx, tx, campaignID, pc.ID, from); err != nil {
				return nil, err
			}
		}
		// An answer about one casting is spent with it.
		if key := game.SpentScene(prepared.Cohort.Spell.ID, prepared.Cohort.Choice); key != "" && !failedScroll(cast) {
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-$3::text WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID, key); err != nil {
				return nil, err
			}
		}
		receipt, tool, label = cast, "srd_spell_cohort", cast.Label
		narrative = cast.Reason
	} else if request.Intent.Kind == srd521.DetectMagicStudy || (request.Intent.Kind == srd521.SpellCast && request.Intent.EntryID == srd521.DetectMagicID) {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		var effect *srd521.DetectMagicReceipt
		if request.Intent.Kind == srd521.DetectMagicStudy {
			effect, err = srd521.StudyDetectMagic(&envelope.Build, sheet, prepared.Magic, prepared.Clock)
		} else {
			effect, err = srd521.CastDetectMagic(&envelope.Build, sheet, prepared.Magic, request.ActionID.String(), prepared.Clock)
		}
		if err != nil {
			return nil, ErrActionRefresh
		}
		if request.Intent.Kind == srd521.SpellCast {
			// Saves the spent feat use and replaced concentration, and unlinks any
			// Shield of Faith recipient of the replaced cast, in this transaction.
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
			// Without a ruling by hand the storyteller says what the caster senses.
			if !effect.Presence && pc.CurrentLocationID != nil {
				if err := game.AddStoryMagic(ctx, tx, campaignID, pc.ID, prepared.Clock, game.StoryMagic{Cast: request.ActionID, Spell: srd521.DetectMagicID, Slot: 1, Location: *pc.CurrentLocationID, At: prepared.Clock, Told: &game.ToldRecord{}}); err != nil {
					return nil, err
				}
			}
		}
		receipt, tool, label = effect, "srd_detect_magic", "Detect Magic"
		narrative = effect.Reason
		if request.Intent.Kind == srd521.SpellCast {
			narrative += fmt.Sprintf(" Magic Initiate uses %d to %d; slots unchanged at %d.", effect.FeatUsesBefore, effect.FeatUsesAfter, effect.SlotsAfter)
		}
	} else if srd521.IsEconomy(request.Intent.Kind) {
		coins, err := confirmEconomy(ctx, tx, campaignID, pc, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = coins, "srd_coins", economyLabels[request.Intent.Kind]
		narrative = prepared.Economy.Narrative
	} else if srd521.IsCrafting(request.Intent.Kind) {
		work, err := confirmCraftWorkday(ctx, tx, campaignID, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = work, "srd_crafting", "Crafting workday"
		narrative = prepared.Work.Narrative
	} else if request.Intent.Kind == srd521.BackpackStore {
		packed, err := confirmBackpack(ctx, tx, campaignID, pc.ID, prepared)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = packed, "srd_backpack", "Backpack"
		narrative = packed.Reason
	} else if srd521.IsTransport(request.Intent.Kind) {
		load, err := confirmTransport(ctx, tx, campaignID, prepared)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = load, "srd_transport", transportLabels[request.Intent.Kind]
		narrative = prepared.Load.Narrative
	} else if request.Intent.Kind == srd521.OpenDoor {
		door, err := confirmOpenDoor(ctx, tx, campaignID, prepared)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = door, "srd_door", "Open door"
		narrative = door.Reason
	} else if request.Intent.Kind == srd521.DeepWaterSwimHour {
		swim, err := confirmSwimHour(ctx, tx, campaignID, pc, prepared, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = swim, "srd_deep_water", "Swim hour"
		narrative = swim.Reason
	} else if request.Intent.Kind == srd521.TravelHour {
		travel, err := confirmTravel(ctx, tx, campaignID, pc, prepared, request, sheet, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = travel, "srd_travel", "Travel"
		narrative = travel.Reason
	} else if request.Intent.Kind == game.DismissJump {
		if err := dismissJump(ctx, tx, campaignID, pc.ID, request.TargetID, prepared.JumpCasts[request.TargetID]); err != nil {
			return nil, err
		}
		tool, label, narrative = "srd_jump", "Dismiss Jump", "Dismissed Jump for all recipients without spending an action."
		receipt = map[string]any{"rules_version": "srd-5.2.1", "kind": game.DismissJump, "cast_id": request.TargetID, "source_ids": preview.SourceIDs}
	} else if game.IsLightIntent(request.Intent) {
		light, err := confirmLight(ctx, tx, campaignID, pc, sheet, prepared, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = light, "srd_light", "Light"
		narrative = light.Reason
	} else if isAcidArrow(request.Intent) {
		cast, err := confirmAcidArrow(ctx, tx, campaignID, pc, prepared, sheet, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = cast, "srd_acid_arrow", "Acid Arrow"
		narrative = acidArrowNarrative(pc.Name, cast) + offerChampionMove(encounter, sheet, request, request.TargetID, &cast.Attack, &cast.Attack.SourceIDs)
		if cast.Attack.Outcome != "miss" && cast.Attack.Damage > 0 {
			narrative += offerGiantHit(encounter, pc.Stats, sheet, request.ActionID, request.TargetID, nil, cast.Attack.Outcome == "critical-hit", prepared.Clock)
		}
	} else if isBless {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		srd521.BindClassCasting(&envelope.Build, sheet, request.Intent.EntryID)
		cast := srd521.BlessCast{SlotLevel: request.Intent.SlotLevel, ActionID: request.ActionID.String(), Recipients: recipients, HolySymbol: prepared.HolySymbol, Now: prepared.Clock}
		for _, id := range request.TargetIDs {
			cast.RecipientIDs = append(cast.RecipientIDs, id.String())
		}
		var scroll *srd521.ScrollReceipt
		paid := ""
		if prepared.Scroll != nil {
			if scroll, paid, err = readItemCasting(ctx, tx, campaignID, pc, &envelope.Build, sheet, encounter, prepared.Scroll, dice); err != nil {
				return nil, err
			}
			cast.SlotLevel, cast.Item = prepared.Scroll.Casting.Level, prepared.Scroll.Casting
		}
		if scroll != nil && !scroll.Cast {
			failed := srd521.FailedScrollCast(&envelope.Build, sheet, request.Intent.EntryID, scroll, prepared.Clock)
			receipt, tool, label, narrative = failed, "srd_spell_cohort", failed.Label, failed.Reason
		} else {
			effect, err := srd521.CastBless(&envelope.Build, sheet, cast)
			if err != nil {
				return nil, ErrActionRefresh
			}
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
			effect.Scroll = scroll
			effect.Reason += paid
			receipt, tool, label = effect, "srd_effect", "Bless"
			narrative = fmt.Sprintf("%s Slots %d to %d.", effect.Reason, effect.SlotsBefore, effect.SlotsAfter)
			if prepared.Scroll != nil {
				narrative = effect.Reason
			}
		}
	} else if isGuardians {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		cast := srd521.SpiritGuardiansInput{ActionID: request.ActionID.String(), CasterID: pc.ID.String(), SlotLevel: request.Intent.SlotLevel, Designated: designated, Now: prepared.Clock}
		for _, id := range request.TargetIDs {
			cast.DesignatedIDs = append(cast.DesignatedIDs, id.String())
		}
		effect, err := srd521.CastSpiritGuardians(&envelope.Build, sheet, cast)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
			return nil, err
		}
		receipt, tool, label = effect, "srd_effect", "Spirit Guardians"
		narrative = fmt.Sprintf("%s Level %d slots %d to %d.", effect.Reason, request.Intent.SlotLevel, effect.SlotsBefore, effect.SlotsAfter)
	} else if srd521.IsWeaponMasteryChoice(request.Intent.Kind) {
		change, err := saveWeaponMastery(ctx, tx, campaignID, pc, sheet, request.Intent.Kind, request.Intent.EntryID, false)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = change, "srd_ranger_mastery", srd521.MasteryLabel(request.Intent.Kind)
		if request.Intent.Kind == srd521.FighterMasteryChoice {
			tool = "srd_fighter_mastery"
		}
		narrative = "Mastered weapon kinds: " + strings.Join(change.After, " and ") + "."
	} else if request.Intent.Kind == srd521.HunterChoice {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		change, err := srd521.ApplyHunterChoice(&envelope.Build, sheet, request.Intent.EntryID, false)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
			return nil, err
		}
		receipt, tool, label = change, "srd_hunter_choice", "Hunter option"
		narrative = "Hunter option chosen: " + change.After + "."
	} else if srd521.IsLifecycle(request.Intent.Kind) || (request.Intent.Kind == srd521.SpellCast && request.Intent.EntryID == "shield-of-faith") {
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
			return nil, err
		}
		entry := request.Intent.EntryID
		if request.Intent.Kind == srd521.LongRest && (entry == srd521.ResourcefulRest || entry == srd521.ResourcefulShare) {
			entry = ""
		}
		var mastery string
		entry, mastery, _ = srd521.SplitRangerMasteryRest(entry)
		var hunter string
		entry, hunter, _ = srd521.SplitHunterRest(entry)
		var gravity *srd521.AreaCast
		if request.Intent.Kind == srd521.EndConcentration && !activeEncounter(encounter) {
			gravity = game.LiveGravity(envelope.Build.Casting, prepared.Clock)
		}
		effect, err := srd521.Lifecycle(&envelope.Build, sheet, request.Intent.Kind, entry, request.ActionID.String(), prepared.Clock, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if hunter != "" {
			if effect.Recharge == nil {
				return nil, ErrActionRefresh
			}
			change, err := srd521.ApplyHunterChoice(&envelope.Build, sheet, hunter, true)
			if err != nil {
				return nil, ErrActionRefresh
			}
			effect.HunterChoice = &change
			effect.Reason += " Hunter option replaced: " + change.Before + " → " + change.After + "."
			effect.SourceIDs = append(effect.SourceIDs, change.Source)
		}
		if request.Intent.Kind == srd521.SpellCast && request.TargetID != pc.ID {
			envelope.Build.Casting.Concentration.RecipientID = request.TargetID.String()
			effect.Reason = "Shield of Faith on selected known creature; +2 AC once; one level 1 slot and Bonus Action."
		}
		if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, effect.HPAfter); err != nil {
			return nil, err
		}
		if gravity != nil {
			falls, hp, err := gravityReturns(ctx, tx, campaignID, pc, gravity, prepared.Clock, dice)
			if err != nil {
				return nil, err
			}
			effect.Reason += falls
			effect.HPAfter = hp
		}
		if mastery != "" {
			if effect.Recharge == nil || effect.Recharge.Event != srd521.LongRestCompleted {
				return nil, ErrActionRefresh
			}
			change, err := saveWeaponMastery(ctx, tx, campaignID, pc, sheet, "", mastery, true)
			if err != nil {
				return nil, err
			}
			effect.Reason += " Mastered weapon kinds: " + strings.Join(change.After, " and ") + "."
			effect.SourceIDs = append(effect.SourceIDs, change.Source)
			effect.WeaponMastery = change.After
		}
		if effect.Recharge != nil && effect.Recharge.Event == srd521.LongRestCompleted && srd521.HasResourceful(pc.Stats) {
			gained, err := applyResourceful(ctx, tx, campaignID, pc, prepared.ResourcefulRecipient)
			if err != nil {
				return nil, err
			}
			effect.Reason += gained
		}
		if effect.Recharge != nil && effect.Recharge.Event == srd521.LongRestCompleted {
			if err := restSteedBonus(ctx, tx, campaignID, pc.ID); err != nil {
				return nil, err
			}
		}
		// A completed Long Rest ends every pool of Temporary Hit Points.
		if effect.TempHPRemoved, err = clearTempHPOnLongRest(ctx, tx, campaignID, pc.ID, effect); err != nil {
			return nil, err
		}
		if err := endWildCompanionOnLongRest(ctx, tx, campaignID, pc.ID, effect); err != nil {
			return nil, err
		}
		if err := restoreAfterLongRest(ctx, tx, campaignID, pc.ID, effect); err != nil {
			return nil, err
		}
		if err := restCompany(ctx, tx, campaignID, pc.ID, effect); err != nil {
			return nil, err
		}
		if effect.Recharge != nil && effect.Recharge.Event == srd521.LongRestCompleted {
			if ended, err := endContactIncapacitation(ctx, tx, campaignID, pc.ID, nil); err != nil {
				return nil, err
			} else if ended {
				effect.Reason += " Contact Other Plane incapacitation ends."
			}
		}
		// A completed Long Rest, or Tireless on a Short Rest, removes one
		// Exhaustion level.
		if effect.Exhaustion, err = recoverExhaustionOnRest(ctx, tx, campaignID, pc.ID, sheet, effect); err != nil {
			return nil, err
		}
		if effect.RaiseDead, err = recoverRaiseDeadPenaltyOnRest(ctx, tx, campaignID, pc.ID, effect); err != nil {
			return nil, err
		}
		if effect.TimeAfter != effect.TimeBefore {
			if err := saveSpellClock(ctx, tx, campaignID, effect.TimeAfter); err != nil {
				return nil, err
			}
		}
		receipt = effect
		tool = "srd_effect"
		label = request.Intent.Kind
		narrative = effect.Reason
		if effect.Recharge != nil {
			narrative += fmt.Sprintf(" Time advanced %d seconds; HP %d to %d; Hit Dice %d to %d.", effect.TimeAfter-effect.TimeBefore, effect.HPBefore, effect.HPAfter, effect.HitDiceBefore, effect.HitDiceAfter)
			if effect.Rage != nil {
				narrative += fmt.Sprintf(" Rage uses %d to %d.", effect.Rage.Before, effect.Rage.After)
			}
			for _, c := range effect.Recovered {
				narrative += fmt.Sprintf(" %s %d to %d.", c.Label, c.Before, c.After)
			}
			if effect.Focus != nil {
				narrative += fmt.Sprintf(" Focus Points %d to %d.", effect.Focus.Before, effect.Focus.After)
			}
			if effect.Wholeness != nil {
				narrative += fmt.Sprintf(" Wholeness of Body uses %d to %d.", effect.Wholeness.Before, effect.Wholeness.After)
			}
			if effect.TempHPRemoved > 0 {
				narrative += fmt.Sprintf(" %d Temporary Hit Points ended.", effect.TempHPRemoved)
			}
			if x := effect.Exhaustion; x != nil {
				narrative += fmt.Sprintf(" Exhaustion level %d to %d.", x.Before, x.After)
			}
			if x := effect.RaiseDead; x != nil {
				narrative += fmt.Sprintf(" Raise Dead penalty %d to %d.", x.Before, x.After)
			}
		} else {
			narrative += fmt.Sprintf(" Time advanced %d seconds; HP %d to %d; slots %d to %d; Hit Dice %d to %d.", effect.TimeAfter-effect.TimeBefore, effect.HPBefore, effect.HPAfter, effect.SlotsBefore, effect.SlotsAfter, effect.HitDiceBefore, effect.HitDiceAfter)
		}
	} else if srd521.IsCounterspell(request.Intent.Kind) {
		attempt, err := resolvePendingCast(ctx, tx, campaignID, pc, prepared, sheet, encounter, request.Intent.Kind, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = attempt, "srd_counterspell", "Counterspell"
		narrative = attempt.Reason
	} else if request.Intent.Kind == srd521.SpellCast && prepared.Counterspell != nil && request.TargetID == pc.ID {
		attempt, err := beginPendingCast(ctx, tx, campaignID, pc, prepared, sheet, encounter, request)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = attempt, "srd_counterspell", "Cure Wounds"
		narrative = attempt.Reason
	} else if request.Intent.Kind == srd521.SpellCast {
		target := prepared.HealingTarget(request.TargetID)
		hp, maxHP, targetName := pc.HP, pc.MaxHP, pc.Name
		if target != nil {
			hp, maxHP, targetName = target.HP, target.MaxHP, target.Name
		}
		healee := pc.ID
		if target != nil {
			healee = target.ID
		}
		healDice, err := beaconDice(ctx, tx, campaignID, healee, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		cast, err := srd521.ResolveCureWoundsTarget(sheet, hp, maxHP, healDice)
		if err != nil {
			return nil, err
		}
		casterHP := pc.HP
		if target == nil {
			casterHP = cast.HPAfter
		} else {
			if _, err := tx.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, cast.HPAfter, target.ID, campaignID); err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,casting,slots}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, casterHP, cast.SlotsAfter, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
			return nil, err
		}
		cast.TargetID, cast.Target = request.TargetID.String(), targetName
		if encounter != nil && encounter.Status == "active" {
			encounter.SetHP(pc.ID, casterHP)
		}
		receipt = cast
		tool = "srd_spell"
		label = "Cure Wounds"
		narrativeTarget := "self"
		if target != nil {
			narrativeTarget = targetName
		}
		narrative = fmt.Sprintf("%s casts Cure Wounds on %s using a level 1 slot: regains %d HP (%d to %d). Magic action recorded; %d level 1 slots remain.", pc.Name, narrativeTarget, cast.Healing, cast.HPBefore, cast.HPAfter, cast.SlotsAfter)
	} else if request.Intent.Kind == srd521.OilDouse {
		oil, err := confirmOilDouse(ctx, tx, campaignID, pc, prepared, encounter, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = oil, "srd_oil", "Oil dousing"
		narrative = oil.Reason
	} else if srd521.IsItemActivation(request.Intent.Kind) {
		item, err := confirmItemActivation(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt, tool, label = item, "srd_item", item.Item
		narrative = item.Reason
		if item.Whistle != nil {
			narrative += soundsOff(encounter)
		}
	} else if request.Intent.Kind == srd521.ConsumableUse {
		target := prepared.HealingTarget(request.TargetID)
		hp, maxHP, targetName := pc.HP, pc.MaxHP, pc.Name
		if target != nil {
			hp, maxHP, targetName = target.HP, target.MaxHP, target.Name
		}
		healee := pc.ID
		if target != nil {
			healee = target.ID
		}
		healDice, err := beaconDice(ctx, tx, campaignID, healee, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		healing, err := srd521.ResolveHealingPotion(prepared.Potion, hp, maxHP, healDice)
		if err != nil {
			return nil, err
		}
		itemID, err := uuid.Parse(request.Intent.EntryID)
		if err != nil {
			return nil, ErrActionRefresh
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>0`, db.ToPgUUID(itemID), db.ToPgUUID(campaignID), db.ToPgUUID(pc.ID), prepared.Quantity)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		if target != nil {
			if _, err := tx.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, healing.HPAfter, target.ID, campaignID); err != nil {
				return nil, err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, healing.HPAfter, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
				return nil, err
			}
		}
		healing.ItemID = itemID.String()
		healing.TargetID = request.TargetID.String()
		healing.Target = targetName
		healing.QuantityBefore = prepared.Quantity
		healing.QuantityAfter = prepared.Quantity - 1
		if target == nil && encounter != nil && encounter.Status == "active" {
			encounter.SetHP(pc.ID, healing.HPAfter)
		}
		receipt = healing
		tool = "srd_consumable"
		label = healing.Item
		narrative = fmt.Sprintf("%s drinks a %s: regains %d HP (%d to %d). One potion consumed; %d remain. Bonus action recorded; a supported encounter tracks its turn budget.", pc.Name, healing.Item, healing.Healing, healing.HPBefore, healing.HPAfter, healing.QuantityAfter)
		if target != nil {
			narrative = fmt.Sprintf("%s administers a %s to %s: regains %d HP (%d to %d). One potion consumed; %d remain. Bonus Action recorded.", pc.Name, healing.Item, targetName, healing.Healing, healing.HPBefore, healing.HPAfter, healing.QuantityAfter)
		}
	} else if request.Intent.Kind == srd521.AbilityCheck && request.Intent.EntryID == game.EasyAthleticsEntry {
		guidance, err := game.GuidanceCastID(ctx, tx, campaignID, pc.ID, "athletics", prepared.Clock)
		if err != nil {
			return nil, err
		}
		enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaignID, pc.ID, "strength", prepared.Clock)
		if err != nil {
			return nil, err
		}
		champion := srd521.HasRemarkableAthlete(sheet)
		var checkConditions *srd521.Conditions
		// The level 2 fixture keeps its own Tactical Mind window (#339).
		tester := ""
		if champion {
			known := game.ReadConditions(pc.Stats)
			checkConditions, tester = &known, pc.ID.String()
		}
		resolution, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Tester: tester, Ability: "strength", Skill: "athletics", Guidance: guidance, Enhanced: enhanced, Conditions: checkConditions}, srd521.Difficulty{Value: game.EasyAthleticsDC, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		if !champion {
			fixtureResolution = resolution
		}
		check := resolution.PlayerReceipt()
		receipt = check
		label = "Easy Strength (Athletics)"
		narrative = fmt.Sprintf("Easy Strength (Athletics), DC 10: total %d: %s. No scene effect or time cost applied.", check.Total, check.Outcome)
		if champion {
			narrative += " Remarkable Athlete granted Advantage; Disadvantage cancels it."
		} else if !fixtureResolution.Success() {
			narrative += " Inspect Tactical Mind to explicitly use or decline; no d10 rolled or Second Wind spent."
		}
	} else if prepared.SeemingObservation != nil {
		checked, err := confirmSeemingInspection(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt = checked
		tool = "srd_illusion_interaction"
		label = "Inspect one apparent body"
		narrative = checked.OutcomeText
	} else if prepared.SeemingDismiss != nil {
		ended, err := confirmSeemingDismiss(ctx, tx, campaignID, pc, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt = ended
		tool = "srd_illusion_dismissal"
		label = "Dismiss Seeming"
		narrative = "Your chosen Seeming casting ends; no action or slot is spent."
	} else if prepared.DisguiseObservation != nil && prepared.DisguiseObservation.Touch {
		touched, err := confirmDisguiseTouch(ctx, tx, campaignID, pc, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt = touched
		tool = "srd_illusion_interaction"
		label = "Inspect apparent body"
		narrative = touched.OutcomeText
	} else if prepared.DisguiseObservation != nil {
		check, err := confirmDisguiseStudy(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt = check
		label = "Study observed appearance"
		narrative = check.OutcomeText
	} else if prepared.TerrainDiscovery != nil {
		studied, err := confirmTerrainDiscovery(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt = studied
		tool = "srd_illusion_interaction"
		label = "Examine observed natural terrain"
		narrative = studied.OutcomeText
	} else if prepared.MajorObservation != nil && prepared.MajorObservation.Touch {
		touched, err := confirmMajorImageTouch(ctx, tx, campaignID, pc, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt = touched
		tool = "srd_illusion_interaction"
		label = "Interact with observed depiction"
		narrative = touched.OutcomeText
	} else if prepared.MajorObservation != nil {
		check, err := confirmMajorImageStudy(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt = check
		label = "Study observed depiction"
		narrative = check.OutcomeText
	} else if prepared.ProgrammedDiscovery != nil {
		found, err := confirmProgrammedDiscovery(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt = found
		tool = "srd_illusion_interaction"
		label = "Inspect programmed image"
		narrative = found.OutcomeText
	} else if prepared.IllusionStudy != nil && prepared.IllusionStudy.Touch {
		touched, err := confirmIllusionTouch(ctx, tx, campaignID, pc, prepared, request)
		if err != nil {
			return nil, err
		}
		receipt = touched
		tool = "srd_illusion_interaction"
		label = "Interact with a visible object"
		narrative = touched.OutcomeText
	} else if prepared.IllusionStudy != nil {
		check, err := confirmIllusionStudy(ctx, tx, campaignID, pc, sheet, prepared, request, dice)
		if err != nil {
			return nil, err
		}
		receipt = check
		label = "Study an audible sound"
		narrative = "You study the sound. " + check.OutcomeText
	} else if _, ok := game.SightPerceptionTarget(request.Intent.EntryID); ok && request.Intent.Kind == srd521.AbilityCheck {
		if prepared.Sight == nil || len(preview.Targets) != 1 {
			return nil, ErrActionRefresh
		}
		guidance, err := game.GuidanceCastID(ctx, tx, campaignID, pc.ID, "perception", prepared.Clock)
		if err != nil {
			return nil, err
		}
		enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaignID, pc.ID, "wisdom", prepared.Clock)
		if err != nil {
			return nil, err
		}
		resolution, err := srd521.ResolveCheck(sheet, srd521.Check{Kind: srd521.AbilityCheck, Ability: "wisdom", Skill: "perception", Senses: srd521.CheckSenses{Sight: true}, Guidance: guidance, Enhanced: enhanced, Disadvantage: prepared.Sight.Circumstance == combat.SightDisadvantage, Precipitation: prepared.SceneWeather.CheckMode()}, srd521.Difficulty{}, dice)
		if err != nil {
			return nil, err
		}
		check := resolution.PlayerReceipt()
		receipt = check
		label = "Sight-based Wisdom (Perception)"
		narrative = fmt.Sprintf("Sight-based Wisdom (Perception) check on %s recorded (%s light, %s obscurement; %s): total %d. The outcome needs a GM ruling; no scene effect or time cost has been applied.", preview.Targets[0].Label, prepared.Sight.Light, prepared.Sight.Obscurement, check.Mode, check.Total)
	} else {
		var bless string
		if preview.Intent.Kind == srd521.SavingThrow {
			if bless, err = game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock); err != nil {
				return nil, err
			}
		}
		// Checks run outside encounters, where the actor's stats hold its
		// conditions. The preview already refused unreadable ones.
		conditions, err := srd521.DecodeConditions(pc.Stats)
		if err != nil {
			return nil, ErrActionRefresh
		}
		guidance, err := game.GuidanceCastID(ctx, tx, campaignID, pc.ID, preview.Intent.Skill, prepared.Clock)
		if err != nil {
			return nil, err
		}
		enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaignID, pc.ID, preview.Intent.Ability, prepared.Clock)
		if err != nil {
			return nil, err
		}
		pack := false
		if preview.Intent.Kind == srd521.SavingThrow && preview.Intent.Ability == "strength" {
			cast, err := game.PackStrengthCast(ctx, tx, campaignID, pc.ID, prepared.Clock, encounter)
			if err != nil {
				return nil, err
			}
			pack = cast != ""
		}
		roll := srd521.Check{Kind: preview.Intent.Kind, Ability: preview.Intent.Ability, Skill: preview.Intent.Skill}
		if prepared.Ruled != nil {
			roll = *prepared.Ruled
		}
		roll.SpectralPack, roll.Bless, roll.Burst, roll.Guidance, roll.Enhanced, roll.Conditions = pack, bless, prepared.Burst != nil, guidance, enhanced, &conditions
		if roll.Kind == srd521.AbilityCheck && roll.Skill == "perception" {
			roll.Disadvantage = srd521.DecodeMelded(pc.Stats, prepared.Clock) != nil
			roll.Precipitation = prepared.SceneWeather.CheckMode()
		}
		asked, err := game.ReadAskedCheck(ctx, tx, campaignID)
		if err != nil {
			return nil, err
		}
		// The player is told whether the roll the story asked for succeeded, so a
		// feature may answer its failure. Glibness has its own choice first.
		var difficulty srd521.Difficulty
		forStory := asked.AnsweredBy(pc.ID, roll.Kind, roll.Ability, roll.Skill)
		answers := forStory && (roll.Ability != "charisma" || game.ReadGlibness(pc.Stats, prepared.Clock) == nil)
		if answers {
			difficulty.Value = asked.DC
			roll.Saver, roll.Tester = pc.ID.String(), pc.ID.String()
		}
		resolution, err := srd521.ResolveCheck(sheet, roll, difficulty, dice)
		if err != nil {
			return nil, err
		}
		check := resolution.PlayerReceipt()
		if check.Burst > 0 {
			if err := spendBurst(ctx, tx, campaignID, prepared.Burst); err != nil {
				return nil, err
			}
		}
		receipt = check
		if !answers || resolution.Success() && check.Answered == nil && check.RollChoice == nil {
			// Heroic Inspiration was already among the choices on a failure.
			heroicCheck = &check
		}
		glibnessCheck = &check
		narrative = fmt.Sprintf("%s %s recorded: total %d. The outcome needs a GM ruling; no scene effect or time cost has been applied.", label, preview.Intent.Kind, check.Total)
		if forStory {
			narrative = fmt.Sprintf("%s %s recorded: total %d. This is the roll the story asked for. Continue the story to find out what happens.", label, preview.Intent.Kind, check.Total)
		}
		if check.AutomaticFailure != "" {
			narrative = fmt.Sprintf("%s %s recorded with no roll: %s. No scene effect or time cost has been applied.", label, preview.Intent.Kind, check.AutomaticFailure)
		}
		for _, source := range check.AdvantageFrom {
			narrative += fmt.Sprintf(" Advantage from %s.", source)
		}
		if prepared.Ruled != nil {
			for _, reason := range prepared.Ruled.Ruling.Disadvantage {
				narrative += fmt.Sprintf(" Disadvantage from %s.", reason)
			}
		}
		if check.Burst > 0 {
			narrative += fmt.Sprintf(" Burst of Ingenuity added %d.", check.Burst)
		}
		if check.Bless != nil {
			narrative += fmt.Sprintf(" Bless added %d (1d4).", check.Bless.Die)
		}
		if check.Guidance != nil {
			narrative += fmt.Sprintf(" Guidance added %d (1d4).", check.Guidance.Die)
		}
		if _, ok := srd521.GlibnessKept(check); ok && game.ReadGlibness(pc.Stats, prepared.Clock) != nil {
			narrative += " Glibness: choose to keep or replace this roll before another action."
		}
	}
	// A cohort cast pays this with its other costs.
	if !prepared.IsCohortCast() && !failedScroll(receipt) {
		cost, said, err := strain(ctx, tx, campaignID, pc, encounter, request.ActionID, prepared.CastLevels(request.Intent), dice)
		if err != nil {
			return nil, err
		}
		if cost != nil {
			narrative += " " + wishStress + " " + said
		}
	}
	// A pending Cure Wounds spends time now but records its cast on resolution.
	if encounter != nil && encounter.Status == "active" && encounter.Active().ID == pc.ID && prepared.LeveledCastAttempt(request.Intent) {
		pendingCast := prepared.Counterspell != nil && request.TargetID == pc.ID && request.Intent.Kind == srd521.SpellCast
		if !pendingCast && !failedScroll(receipt) {
			encounter.Budget.LeveledCast = true
		}
	}
	// Invisibility ends on its target right after it attacks, deals damage or
	// casts a spell: after this action, which kept its benefit.
	castFromItem := prepared.Item != nil && prepared.IsCohortCast()
	ordinaryReveal := castFromItem || endsInvisibility(request.Intent) && !failedScroll(receipt) || dealtDamageWithoutRoll(receipt)
	if ordinaryReveal {
		ended, err := endSanctuary(ctx, tx, campaignID, pc.ID, request.ActionID)
		if err != nil {
			return nil, err
		}
		if ended {
			narrative += " Your Sanctuary ends."
		}
	}
	var revealSpells []string
	if ordinaryReveal {
		revealSpells = append(revealSpells, srd521.InvisibilitySpell)
	}
	if revealsMislead(request.Intent, receipt, ordinaryReveal) {
		revealSpells = append(revealSpells, srd521.MisleadSpell)
	}
	if len(revealSpells) != 0 {
		if err := endInvisibilityOn(ctx, tx, campaignID, pc.ID, request.ActionID, revealSpells); err != nil {
			return nil, err
		}
		if err := game.MarkSpellInvisible(ctx, tx, campaignID, encounter); err != nil {
			return nil, err
		}
	}
	payload := map[string]any{"receipt": receipt}
	if spellPrey != nil {
		note, used, err := spellPrey.follow(ctx, tx, campaignID, encounter, dice)
		if err != nil {
			return nil, err
		}
		narrative += note
		if used != nil {
			payload["superior_hunters_prey"] = used
		}
	}
	if superior != nil {
		payload["superior_inspiration"] = superior
	}
	if metabolism != nil {
		payload["uncanny_metabolism"] = metabolism
	}
	if prepared.Sight != nil {
		payload["sight"] = prepared.Sight
	}
	if request.Intent.Kind == combat.EncounterReact || request.Intent.Kind == combat.EncounterDeflect || request.Intent.Kind == combat.EncounterUncannyDodge || request.Intent.Kind == combat.EncounterCuttingWords || request.Intent.Kind == combat.EncounterHellishRebuke || request.Intent.Kind == combat.EncounterHuntersDefense || request.Intent.Kind == combat.EncounterShield || request.Intent.Kind == combat.EncounterCounterspell || request.Intent.Kind == combat.EncounterFamiliarWard || request.Intent.Kind == srd521.CountercharmAction || request.Intent.Kind == combat.EncounterStonesEndurance || request.Intent.Kind == combat.EncounterStormsThunder {
		payload["reaction_cost"] = 1
	}
	if request.Intent.Kind == combat.EncounterDecline {
		payload["reaction_cost"] = 0
	}
	var heroicWarriorTurn *srd521.TurnIdentity
	if encounter != nil {
		// The action may have started or ended the Emanation.
		if err := emanation.refresh(ctx, encounter); err != nil {
			return nil, err
		}
		// Movement a feature granted outside a step still crosses Spike Growth.
		if err := emanation.thorns(ctx, encounter); err != nil {
			return nil, err
		}
		if err := emanation.syncAreas(ctx, encounter); err != nil {
			return nil, err
		}
		// Stench and standing areas see whoever actually begins the first turn,
		// before an automatic NPC action and after an optional Alert initiative
		// swap.
		if request.Intent.Kind == combat.EncounterStart || request.Intent.Kind == combat.EncounterAlertSwap {
			if err := emanation.ghastStenchTurnStart(ctx, encounter); err != nil {
				return nil, err
			}
			if err := emanation.zoneTurnStart(ctx, encounter); err != nil {
				return nil, err
			}
			if err := emanation.phantasmTurn(ctx, encounter); err != nil {
				return nil, err
			}
		}
		// The player's action may have broken a foe's Invisibility.
		if err := emanation.settleFoeInvisibility(ctx, encounter); err != nil {
			return nil, err
		}
		if request.Intent.Kind != combat.EncounterEndTurn {
			if touched := encounter.TimeResumes(untouched); touched != "" {
				emanation.areaNotes = append(emanation.areaNotes, "Time Stop ends: what you did affects "+touched+".")
			}
		}
		// The hit that met the player's step is settled now that it is answered, and
		// the player's turn goes on.
		if leaving && resume != nil {
			foe := encounter.FocusFoe()
			if resume.attack != nil {
				if opportunity, opportunityEffects, err = opportunityHit(ctx, tx, campaignID, encounter, dice, foe, resume, false); err != nil {
					return nil, err
				}
				if opportunity != nil {
					narrative += npcTurnNarrative([]*srd521.AttackReceipt{opportunity}, opportunityEffects, slices.Repeat([]int{1}, len(opportunityEffects)))
				}
			}
			resume = nil
			if activeEncounter(encounter) && !encounter.LeavingPending() && !encounter.HitPaused() && encounter.Living(foe.ID) && !playerActor(encounter).IsIncapacitated() {
				narrative += " You haven't moved yet. Moving away from " + foe.Name + " now provokes nothing more: its Reaction is spent."
			}
		}
		// What happens as the player's own turn ends comes before the next turns.
		narrative += emanation.areaNarrative()
		npcReceipts, concentrationReceipts, concentrationAfter, npcNarrative, moved, err := resolveEncounterNPCs(ctx, tx, campaignID, encounter, dice, emanation, resume)
		if err != nil {
			return nil, err
		}
		if err := emanation.settleFoeInvisibility(ctx, encounter); err != nil {
			return nil, err
		}
		// Damage due at the end of a turn that just ended resolves before the
		// next turn starts.
		delayed, err := settleDelayed(ctx, tx, campaignID, encounter, dice)
		if err != nil {
			return nil, err
		}
		// This is the new own turn, not an ordinary action in its budget.
		// The former turn's delayed effects have settled; an open Alert swap
		// postpones the first turn. Rally runs before any 0 HP Death Save.
		var rally *srd521.HeroicRallyReceipt
		anotherTurn := encounter.Round != initialRound || encounter.Turn != initialTurn || encounter.Extra != initialExtra
		newTurn := anotherTurn ||
			request.Intent.Kind == combat.EncounterStart || request.Intent.Kind == combat.EncounterAlertSwap
		if encounter.Status == "active" && !encounter.AlertSwap && newTurn && encounter.Active().Player {
			// Covers the initial or swapped-in own turn; the normal area
			// turn-start hook already settled later turns. LastTick dedups.
			if err := emanation.burningTurnStart(ctx, encounter); err != nil {
				return nil, err
			}
		}
		if encounter.Status == "active" && !encounter.AlertSwap && newTurn && encounter.Active().Player && encounter.IceStart() {
			r, err := resolveSlipperyIce(ctx, tx, campaignID, encounter, "turn-start", dice)
			if err != nil {
				return nil, err
			}
			iceReceipts = append(iceReceipts, r)
		}
		if encounter.Status == "active" && !encounter.AlertSwap && newTurn && encounter.Active().Player {
			if rally, err = heroicRallyOnTurnStart(ctx, tx, campaignID, encounter); err != nil {
				return nil, err
			}
			if rally != nil {
				payload["heroic_rally"] = rally
			}
			if encounter.Active().ID == pc.ID && srd521.HasHeroicWarrior(sheet) {
				turn := encounter.TurnIdentity()
				heroicWarriorTurn = &turn
			}
		}
		// A player turn that starts at 0 HP starts with a Death Saving Throw.
		// A character an older build left without Unconscious gains it first.
		var deathSave, repair *srd521.ZeroHPReceipt
		if encounter.Status == "active" && encounter.Active().Player && anotherTurn {
			if repair, err = repairUnconscious(ctx, tx, campaignID, encounter.Active().ID, encounter, dice); err != nil {
				return nil, err
			}
			if deathSave, err = rollDeathSave(ctx, tx, campaignID, encounter.Active().ID, encounter, dice); err != nil {
				return nil, err
			}
		}
		// A death at the start of this turn can end the encounter and with it
		// any damage still waiting for a turn to end.
		closed, err := settleDelayed(ctx, tx, campaignID, encounter, dice)
		if err != nil {
			return nil, err
		}
		if len(iceReceipts) > 0 {
			payload["slippery_ice"] = iceReceipts
			for _, r := range iceReceipts {
				narrative += fmt.Sprintf(" Slippery ice (%s): Dexterity DC 10 %s; Prone: %t.", r.Trigger, r.Check.Outcome, r.Prone)
			}
		}
		narrative += moved
		if encounter.CastsFrom() != uuid.Nil {
			return nil, fmt.Errorf("the fight is still measured from a linked creature's space")
		}
		payload["encounter"] = encounter
		if spells := encounter.FoeSpells(); len(spells) > 0 {
			payload["foe_spells"] = spells
		}
		if repair != nil {
			payload["unconscious_repair"] = repair
		}
		if deathSave != nil {
			payload["death_save"] = deathSave
		}
		stung := 0
		if startedActive {
			if err := outOfHost(ctx, tx, campaignID, jars, encounter); err != nil {
				return nil, err
			}
		}
		if startedActive && encounter.Status != "active" {
			// The completed encounter hands the player's conditions back to the actor.
			kept, err := carryHeld(ctx, tx, campaignID, pc.CurrentLocationID, encounter, dice)
			if err != nil {
				return nil, err
			}
			if err := carryWards(ctx, tx, campaignID, encounter); err != nil {
				return nil, err
			}
			encounter.EndSpellConditions()
			leaveGrounds(encounter)
			closeGhastStench(encounter)
			var woken bool
			if stung, woken = encounter.SettleStung(); woken {
				narrative += " An ally wakes you."
			}
			for _, actor := range encounter.Actors {
				if actor.Player {
					actor.Instances = append(slices.Clone(actor.Instances), kept...)
				}
				if actor.Player && !actor.Conditions.IsZero() {
					if err := saveConditions(ctx, tx, campaignID, actor.ID, actor.Conditions); err != nil {
						return nil, err
					}
				}
			}
		}
		// The Opportunity Attack the player's step provoked comes first.
		if opportunity != nil {
			npcReceipts = append([]*srd521.AttackReceipt{opportunity}, npcReceipts...)
			shifted := make([]int, len(opportunityEffects), len(opportunityEffects)+len(concentrationAfter))
			for i := range shifted {
				shifted[i] = 1
			}
			for _, n := range concentrationAfter {
				shifted = append(shifted, n+1)
			}
			concentrationReceipts, concentrationAfter = append(opportunityEffects, concentrationReceipts...), shifted
		}
		concentrationReceipts = append(concentrationReceipts, emanation.concentration...)
		payload["npc_receipts"] = npcReceipts
		payload["concentration_receipts"] = concentrationReceipts
		payload["concentration_after_attack"] = concentrationAfter
		// The narrative follows the order of the resolution events: each attack
		// and its saves, the 0 HP receipts, then an expiry from the clock.
		narrative += emanation.narrative(false)
		for _, speed := range emanation.speeds {
			narrative += " " + speed.Reason
		}
		for _, name := range encounter.NPCStood() {
			narrative += " " + name + " stands up from Prone."
		}
		narrative += npcNarrative
		narrative += emanation.narrative(true)
		for _, event := range delayed {
			narrative += " " + event.Reason
		}
		if rally != nil {
			narrative += " " + rally.Reason
		}
		if repair != nil {
			narrative += " " + repair.Reason
		}
		if deathSave != nil {
			narrative += " " + deathSave.Reason
		}
		for _, event := range closed {
			narrative += " " + event.Reason
		}
		if delayed = append(delayed, closed...); len(delayed) > 0 {
			payload["delayed_damage"] = delayed
		}
		if initialRound > 0 && encounter.Round > initialRound {
			// One complete ordinary combat round advances six seconds.
			now := prepared.Clock + 6*(encounter.Round-initialRound)
			if err := saveSpellClock(ctx, tx, campaignID, now); err != nil {
				return nil, err
			}
			var stats []byte
			var hp int
			if err := tx.QueryRow(ctx, `SELECT stats,hp FROM player_characters WHERE id=$1`, pc.ID).Scan(&stats, &hp); err != nil {
				return nil, err
			}
			var envelope struct {
				Build srd521.Build `json:"srd521"`
			}
			if err := json.Unmarshal(stats, &envelope); err != nil {
				return nil, err
			}
			if c := envelope.Build.Casting; c != nil && c.Concentration != nil && c.Concentration.ExpiresAt <= now {
				expiry := &srd521.EffectReceipt{RulesVersion: "srd-5.2.1", Kind: "concentration-expired", Reason: c.Concentration.ExpiryNote(), Before: c.Concentration, TimeBefore: prepared.Clock, TimeAfter: now, HPBefore: hp, HPAfter: hp, SlotsBefore: c.SlotsLeft(), SlotsAfter: c.SlotsLeft(), HitDiceBefore: envelope.Build.HitDice, HitDiceAfter: envelope.Build.HitDice, SourceIDs: []string{"srd-5.2.1:content/spells/" + c.Concentration.Spell}}
				if activeEncounter(encounter) {
					// The fight plays what the spell leaves behind.
					expiry.Reason = srd521.ConcentrationLabel(c.Concentration.Spell) + " expired."
				}
				c.Concentration = nil
				if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, hp); err != nil {
					return nil, err
				}
				concentrationReceipts = append(concentrationReceipts, expiry)
				payload["concentration_receipts"] = concentrationReceipts
				narrative += " " + expiry.Reason
			}
			narrative += expireLargeForm(encounter, stats, now)
		}
		// With nobody left to wake the player, the Sting's hour passes.
		if stung > 0 {
			now, err := game.ReadSpellClock(ctx, tx, campaignID)
			if err != nil {
				return nil, err
			}
			if stung > now {
				if err := saveSpellClock(ctx, tx, campaignID, stung); err != nil {
					return nil, err
				}
				narrative += " With no one to wake you, you sleep until the Sting's hour has passed."
			}
		}
		if startedActive && encounter.Status != "active" {
			if err := finishWindWalk(ctx, tx, campaignID, pc.ID); err != nil {
				return nil, err
			}
		}
		// A duration that ended with the round also ends the Emanation.
		if err := emanation.refresh(ctx, encounter); err != nil {
			return nil, err
		}
		if err := emanation.thorns(ctx, encounter); err != nil {
			return nil, err
		}
		if err := emanation.syncAreas(ctx, encounter); err != nil {
			return nil, err
		}
		if len(emanation.suffocationTicks) > 0 {
			payload["suffocation_ticks"] = emanation.suffocationTicks
		}
		if activeEncounter(encounter) && encounter.OilSquare != nil {
			if !encounter.OilSquareFixture() || oilDistance >= 0 && (encounter.Space.DistanceFeet == nil || *encounter.Space.DistanceFeet != oilDistance || encounter.Round == initialRound && encounter.Turn == initialTurn && request.Intent.Kind != combat.EncounterMove && encounter.Budget.Moved != oilMoved) {
				return nil, fmt.Errorf("Oil square movement requires a new actual occupancy ruling")
			}
		}
		if len(emanation.oilTicks) > 0 {
			payload["oil_square_damage"] = emanation.oilTicks
			for _, tick := range emanation.oilTicks {
				narrative += " " + tick.Reason
			}
		}
		if len(emanation.burningTicks) > 0 {
			payload["burning_ticks"] = emanation.burningTicks
		}
		if len(emanation.areaSaves) > 0 {
			payload["spell_area_saves"] = emanation.areaSaves
		}
		if len(emanation.stenchSaves) > 0 {
			payload["ghast_stench_saves"] = emanation.stenchSaves
		}
		if len(emanation.mummyGlareSaves) > 0 {
			payload["mummy_glare_saves"] = emanation.mummyGlareSaves
		}
		if len(emanation.lifeDrains) > 0 {
			payload["life_drains"] = emanation.lifeDrains
		}
		if len(emanation.creatureActions) > 0 {
			payload["creature_actions"] = emanation.creatureActions
		}
		narrative += emanation.areaNarrative()
		if len(emanation.saves) > 0 {
			payload["emanation_saves"] = emanation.saves
		}
		if len(emanation.speeds) > 0 {
			payload["emanation_speeds"] = emanation.speeds
		}
		if raging && encounter.PlayerRage() == nil && encounter.RageEnded != "" {
			narrative += " Your Rage ended: " + encounter.RageEnded + "."
		}
		if encounter.HitPaused() {
			// The Reaction is spent; the hit's own text names the choice.
		} else if encounter.DamagedPending() {
			d := encounter.Reaction.Pending.Damaged
			var answers []string
			if d.Thunder {
				answers = append(answers, "Storm's Thunder")
			}
			if d.Rebuke {
				answers = append(answers, "Hellish Rebuke")
			}
			if d.Retaliate {
				answers = append(answers, "Retaliation")
			}
			if d.Defense {
				answers = append(answers, "Superior Hunter's Defense")
			}
			narrative += fmt.Sprintf(" You took %d %s damage from %s. Answer it with %s, or decline; no reaction has been spent.", d.Taken, d.Attack.DamageType, encounter.Striker().Name, strings.Join(answers, " or "))
		} else if encounter.DeflectPending() {
			a := encounter.Reaction.Pending.Deflect.Attack
			feature := "Deflect Attacks"
			if encounter.UncannyDodgePending() {
				feature = "Uncanny Dodge"
			} else if encounter.StonesEndurancePending() {
				feature = "Stone's Endurance"
			}
			narrative += fmt.Sprintf(" %s: %s (d20 %d + %d = %d), %d %s damage is waiting. Use %s or decline it; no damage has been applied and no reaction spent.", a.Weapon, a.Outcome, a.Die, a.Modifier.Value, a.Total, a.Damage, a.DamageType, feature)
		} else if encounter.FatePending() {
			a := encounter.Reaction.Pending.Fate.Attack
			narrative += fmt.Sprintf(" %s: %s (d20 %d + %d = %d), %d %s damage is waiting. Use Improve Fate or decline it; no damage has been applied and nothing is spent.", a.Weapon, a.Outcome, a.Die, a.Modifier.Value, a.Total, a.Damage, a.DamageType)
		} else if encounter.FamiliarWardPending() {
			a := encounter.Reaction.Pending.FamiliarWard.Attack
			narrative += fmt.Sprintf(" %s: %s on %s (d20 %d + %d = %d), %d %s damage is waiting. Give your familiar Resistance or decline; no damage has been applied and no reaction spent.", a.Weapon, a.Outcome, a.Target, a.Die, a.Modifier.Value, a.Total, a.Damage, a.DamageType)
		} else if encounter.CharmPending() {
			c := encounter.Reaction.Pending.Charm
			narrative += fmt.Sprintf(" You failed the save, and %s would give you the %s condition. Use Countercharm to roll it again with Advantage, or decline; no reaction has been spent.", c.Effect, capitalWord(c.Condition))
		} else if encounter.CuttingWordsPending() {
			a := encounter.Reaction.Pending.CuttingWords.Attack
			narrative += fmt.Sprintf(" %s: %s (d20 %d + %d = %d), %d %s damage is waiting. Use Cutting Words or decline it; no damage has been applied and no reaction spent.", a.Weapon, a.Outcome, a.Die, a.Modifier.Value, a.Total, a.Damage, a.DamageType)
		} else if encounter.ShieldPending() {
			a := encounter.Reaction.Pending.Shield.Attack
			narrative += fmt.Sprintf(" %s: %s (d20 %d + %d = %d), %d %s damage is waiting. Cast Shield or decline it; no damage has been applied and no reaction or slot spent.", a.Weapon, a.Outcome, a.Die, a.Modifier.Value, a.Total, a.Damage, a.DamageType)
		} else if encounter.FoeSpellPending() {
			waiting := encounter.Reaction.Pending.FoeSpell
			narrative += fmt.Sprintf(" %s is %s. Cast %s or decline; the spell has not taken effect and no reaction or slot is spent.", encounter.Active().Name, waiting.Casting(), waiting.Answers())
		} else if encounter.Reaction.Pending != nil && encounter.CriticalMove == nil {
			narrative += " A visible foe is about to leave your reach. Choose an opportunity attack or decline; no reaction has been spent."
		}
		again := ""
		if encounter.SecondTurn() {
			again = ", second turn (Thief's Reflexes)"
		}
		narrative += fmt.Sprintf(" Round %d; %s%s. Action: %t; bonus action: %t; movement: %d feet; encounter %s.", encounter.Round, encounter.Active().Name, again, encounter.Budget.Action, encounter.Budget.BonusAction, encounter.Budget.Movement, encounter.Status)
		if mount := encounter.Ridden(); mount != nil {
			narrative += fmt.Sprintf(" %s has %d feet of movement left.", mount.Name, encounter.Mount.Budget.Movement)
		}
		if encounter.Budget.Attacks > 0 && encounter.Status == "active" {
			narrative += fmt.Sprintf(" Attacks left in this Attack action: %d.", encounter.Budget.Attacks)
		}
	}
	if sheet != nil {
		blessing, err := applyDarkOnesBlessing(ctx, tx, campaignID, pc.ID, sheet, encounter, kills, prepared.Clock)
		if err != nil {
			return nil, err
		}
		if blessing != nil {
			payload["dark_ones_blessing"] = blessing
			narrative += " Dark One's Blessing: your character " + tempHPOutcome(blessing.TempHP) + "."
		}
	}
	narrative += *inspired
	// Companions that a page of the Book of Shadows kept from dropping.
	if saved := encounter.Protected(); len(saved) > 0 {
		payload["protected"] = saved
		for _, id := range saved {
			narrative += fmt.Sprintf(" Gift of the Protectors: %s's name is on the page, so it drops to 1 Hit Point instead of 0. The page works again after its Warlock's next Long Rest.", actorName(encounter, id))
		}
	}
	// An Undead Fortitude save the damage of this action called for.
	if saves := encounter.Fortitudes(); len(saves) > 0 {
		payload["foe_fortitude"] = saves
		for _, save := range saves {
			narrative += save.Note()
		}
	}
	// The clock or healing of this action may have ended a knock-out.
	woken, err := SettleKnockOuts(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	for _, name := range woken {
		narrative += " " + name + " is no longer Unconscious and stays Prone."
	}
	if len(stone) > 0 {
		now, err := game.ReadSpellClock(ctx, tx, campaignID)
		if err != nil {
			return nil, err
		}
		if err := game.KeepStone(ctx, tx, campaignID, stone, now); err != nil {
			return nil, err
		}
	}
	// So may the damage of this action have ended a charm outside the fight.
	freed, err := settleHeld(ctx, tx, campaignID, encounter, func(id uuid.UUID) bool {
		return prepared.Cohort != nil && prepared.Cohort.Spell.ID != srd521.ModifyMemorySpell && (request.TargetID == id || slices.Contains(request.TargetIDs, id))
	}, dice)
	if err != nil {
		return nil, err
	}
	narrative += freed
	// A different authoritative encounter ends the previous opportunity to
	// search, even on rows its participants never spend again.
	if encounter != nil && encounter.ID != uuid.Nil {
		if _, err := tx.Exec(ctx, `UPDATE items SET properties=properties-'`+game.ExpendedKey+`'-'`+srd521.AmmoEncounterKey+`'-'`+srd521.AmmoLocationKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties ? '`+srd521.AmmoEncounterKey+`' AND properties->>'`+srd521.AmmoEncounterKey+`'<>$2`, campaignID, encounter.ID.String()); err != nil {
			return nil, err
		}
	}
	// The day a Mummy's curse takes its toll for may be over.
	tolls, err := payCurses(ctx, tx, campaignID, encounter, dice)
	if err != nil {
		return nil, err
	}
	if len(tolls) > 0 {
		payload["mummy_curse"] = tolls
		narrative += tollNotes(tolls)
	}
	// A body that died with another's soul in it.
	own := uuid.Nil
	if prepared.Cohort != nil && prepared.Cohort.Spell.ID == srd521.MagicJarSpell {
		own = pc.ID
	}
	souls, err := settleHosts(ctx, tx, campaignID, jars, own, encounter, startedActive, dice)
	if err != nil {
		return nil, err
	}
	narrative += souls
	_, home, err := settleAstral(ctx, tx, campaignID, encounter, dice)
	if err != nil {
		return nil, err
	}
	narrative += home
	// What this action did may have ended a Polymorph. A creature that dropped has its
	// own shape again before its Experience Points are counted.
	if err := settleShapes(ctx, tx, campaignID, encounter); err != nil {
		return nil, err
	}
	if startedActive && encounter != nil && encounter.Status != "active" {
		if err := syncShapes(ctx, tx, campaignID, encounter, prepared.Clock); err != nil {
			return nil, err
		}
	}
	over, err := shapesOver(ctx, tx, campaignID, shifted)
	if err != nil {
		return nil, err
	}
	narrative += over
	if over, err = wildShapeOver(ctx, tx, campaignID, encounter, game.WornShape(pc.Stats, prepared.Clock)); err != nil {
		return nil, err
	}
	narrative += over
	// The end of the encounter hands back thrown weapons and legacy ammunition.

	if startedActive && encounter != nil && encounter.Status != "active" {
		recovered, err := recoverWeaponGear(ctx, tx, campaignID, encounter)
		if err != nil {
			return nil, err
		}
		switch {
		case recovered && encounter.Departed:
			narrative += " What you threw stays behind where you fought."
		case recovered:
			narrative += " You pick up your thrown weapons and recover any legacy unbound ammunition."
		}
		award, err := awardExperience(ctx, tx, campaignID, encounter)
		if err != nil {
			return nil, err
		}
		if award != nil {
			payload["experience_award"] = award
			narrative += fmt.Sprintf(" You earn %d XP.", award.XP)
		}
	}
	if prepared.MissileClock != nil {
		dawns, err := passDawns(ctx, tx, campaignID, prepared.MissileClock, dice)
		if err != nil {
			return nil, err
		}
		if len(dawns.Recharges) > 0 && (prepared.Cohort == nil || prepared.Cohort.Spell.ID != srd521.IdentifySpell) {
			payload["missile_recharges"] = dawns.Recharges
			narrative += dawns.Regained
		}
		if len(dawns.Beards) > 0 {
			payload["beards"] = dawns.Beards
			narrative += dawns.Note
		}
		regenerated, err := regenerate(ctx, tx, campaignID, encounter, dice)
		if err != nil {
			return nil, err
		}
		if len(regenerated) > 0 {
			payload["regeneration"] = regenerated
			for _, r := range regenerated {
				narrative += r.Note()
			}
		}
	}
	released, err := settleQuelled(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	narrative += released
	maximums, err := settleItemMaximums(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	if len(maximums) > 0 {
		payload["item_maximums"] = maximums
		for _, m := range maximums {
			narrative += m.Note()
		}
	}
	ended, err := settleWornPowers(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	narrative += ended
	if ended, err = settleDisguiseHats(ctx, tx, campaignID); err != nil {
		return nil, err
	}
	narrative += ended
	if ended, err = game.SettleContingency(ctx, tx, campaignID); err != nil {
		return nil, err
	}
	narrative += ended
	objects, err := settleFleeting(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	if objects != "" {
		narrative += " " + objects
	}
	if !activeEncounter(encounter) {
		burst, err := settleGlobes(ctx, tx, campaignID, dice)
		if err != nil {
			return nil, err
		}
		if burst != "" {
			if souls, err = settleHosts(ctx, tx, campaignID, nil, uuid.Nil, nil, false, dice); err != nil {
				return nil, err
			}
			burst += souls
		}
		narrative += burst
	}
	risen, err := raiseTheSlain(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	if risen != "" {
		narrative += " " + risen
	}
	walked, err := settleWindWalk(ctx, tx, campaignID, pc, prepared.Clock, encounter)
	if err != nil {
		return nil, err
	}
	narrative += walked
	if err := settleFlight(ctx, tx, campaignID, pc.ID, sheet, encounter); err != nil {
		return nil, err
	}
	if prepared.Cohort != nil && prepared.Cohort.Spell.ID == srd521.IdentifySpell {
		r, ok := receipt.(*srd521.CohortCastReceipt)
		if !ok {
			return nil, ErrActionRefresh
		}
		identified, err := prepared.Cohort.Identified(ctx, tx, campaignID, pc.ID, request.TargetID, r.TimeAfter)
		if err != nil {
			return nil, err
		}
		if identified == nil {
			return nil, ErrActionRefresh
		}
		if err := game.MarkBookReader(ctx, tx, campaignID, request.TargetID, pc.ID); err != nil {
			return nil, err
		}
		r.Identified = identified
		r.Results = append(r.Results, srd521.CohortResult{TargetID: request.TargetID.String(), Target: identified.Name, Outcome: identified.Learned()})
		r.Reason += " " + identified.Summary()
		narrative += " " + identified.Summary()
	}
	var privateSnapshot []byte
	// Keep private associations out of history.
	if encounter != nil && len(encounter.PrivateMocked) > 0 {
		var err error
		privateSnapshot, err = json.Marshal(encounter)
		if err != nil {
			return nil, err
		}
		delete(payload, "encounter")
	}
	for _, target := range cohortTargets {
		if target.HearingNPC == uuid.Nil {
			continue
		}
		if request.Intent.Kind != srd521.SpellCast || prepared.Cohort == nil || prepared.Cohort.Spell.ID != srd521.ViciousMockerySpell || encounter == nil {
			return nil, ErrActionRefresh
		}
		var err error
		privateSnapshot, err = json.Marshal(encounter)
		if err != nil {
			return nil, err
		}
		delete(payload, "encounter")
	}
	// A condition or Speed change committed here may end a flight.
	var fighting *combat.Encounter
	if startedActive || activeEncounter(encounter) {
		fighting = encounter
	}
	fall, err := startFlyingFall(ctx, tx, campaignID, pc.ID, fighting)
	if err != nil {
		return nil, err
	}
	if fall != nil {
		payload["flying_fall"] = fall
		narrative += fall.note()
	}
	if len(luck.rerolls) > 0 {
		payload["luck"] = luck.rerolls
		narrative += luck.note()
	}
	if saves := window.saves(0); len(saves) > 0 {
		payload["answered_saves"] = saves
	}
	narrative += window.notes()
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	// The raw private binding must never cross the result/history boundary.
	for _, target := range cohortTargets {
		if target.HearingNPC == uuid.Nil {
			continue
		}
		if strings.Contains(string(encoded), target.HearingNPC.String()) || strings.Contains(narrative, target.HearingNPC.String()) {
			return nil, ErrActionRefresh
		}
		if a := encounterActor(encounter, target.HearingNPC); a != nil && a.Name != "" {
			quoted, _ := json.Marshal(a.Name)
			if strings.Contains(string(encoded), string(quoted)) || strings.Contains(narrative, a.Name) {
				return nil, ErrActionRefresh
			}
		}
	}
	var turn int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0)+1 FROM session_logs WHERE campaign_id=$1`, db.ToPgUUID(campaignID)).Scan(&turn); err != nil {
		return nil, err
	}
	if heroicWarriorTurn != nil && encounter != nil && encounter.Status == "active" {
		opened, err := openHeroicWarrior(ctx, tx, campaignID, pc.ID, *heroicWarriorTurn, turn)
		if err != nil {
			return nil, err
		}
		if opened {
			narrative += " Heroic Warrior is available before your next action."
		}
	}
	result := &TurnResult{ActionID: request.ActionID, TurnNumber: turn, Narrative: narrative, AppliedToolCalls: []AppliedToolCall{{Tool: tool, Result: encoded}}}
	if len(privateSnapshot) > 0 {
		result.CombatActive = encounter.Status == "active"
	}
	resultData, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	calls, err := marshalAppliedToolCalls(result.AppliedToolCalls)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO turn_attempts(id,campaign_id,turn_number,player_input,status,calls,final_narrative,final_result) VALUES($1,$2,$3,$4,'completed',$5,$6,$7)`, db.ToPgUUID(request.ActionID), db.ToPgUUID(campaignID), turn, input, calls, result.Narrative, resultData); err != nil {
		return nil, err
	}
	historyNarrative, historyCalls := result.Narrative, calls
	if prepared.Item != nil && prepared.Item.HeldSummons != nil && !prepared.Item.HeldSummons.Returns() {
		historyNarrative = "A marked sapphire was crushed. Its findings are in the private action receipt."
		historyCalls, err = marshalAppliedToolCalls([]AppliedToolCall{{Tool: tool, Result: nil}})
		if err != nil {
			return nil, err
		}
	}
	// What the storyteller plays is part of the story, unlike a ruling by hand.
	told := prepared.Cohort != nil && prepared.Cohort.Story != nil && prepared.Cohort.Story.Spell.Told
	// The spell receipt can identify a controlled object or a private scene.
	reduceReceipt, _ := receipt.(*srd521.CohortCastReceipt)
	privateReduce := reduceReceipt != nil && reduceReceipt.ReduceSave != nil
	privateScene := privateReduce || prepared.Cohort != nil && (prepared.Cohort.MageHand != nil || prepared.Cohort.DancingLights != nil || prepared.Cohort.ArcaneEye != nil)
	// Offering a private image does not redact a different chosen target.
	// A selected image's identity belongs only to its authorized action receipt.
	privateDispelDepiction := prepared.Cohort != nil && prepared.Cohort.Spell.ID == srd521.DispelMagicLow &&
		len(cohortTargets) == 1 && cohortTargets[0].DispelDepiction != nil
	if prepared.Cohort != nil && !told && (privateScene || privateDispelDepiction || prepared.Cohort.Spell.ID == srd521.MagicAuraSpell || prepared.Cohort.Spell.ID == srd521.TeleportCircleSpell && !srd521.StoryUse(prepared.Cohort.Choice) || prepared.Cohort.Spell.ID == srd521.CommuneNatureSpell || prepared.Cohort.Spell.ID == srd521.HallucinatoryTerrainSpell || prepared.Cohort.Spell.ID == srd521.ClairvoyanceSpell || prepared.Cohort.Spell.ID == srd521.MisleadSpell || prepared.Cohort.Spell.ID == srd521.ProgrammedIllusionSpell || prepared.Cohort.Spell.ID == srd521.IllusoryScriptSpell || prepared.Cohort.Spell.ID == srd521.LegendLoreSpell || prepared.Cohort.Spell.ID == srd521.IdentifySpell || prepared.Cohort.Spell.ID == srd521.ContactOtherPlaneSpell || prepared.Cohort.Spell.ID == srd521.SpeakDeadSpell || prepared.Cohort.Spell.ID == srd521.InstantSummonsSpell || prepared.Cohort.Spell.ID == srd521.MagicMouthSpell || prepared.Cohort.Spell.ID == srd521.ScryingSpell || (prepared.Cohort.SurfaceThought != nil || prepared.Cohort.Message != nil || prepared.Cohort.Sending != nil)) {
		historyNarrative = prepared.Cohort.Spell.Label + " confirmed. Its findings are available only in the private action receipt."
		var state json.RawMessage
		// The encounter is reloaded from session history. Keep its normal
		// authoritative budget, not the private spell receipt.
		if (privateScene || privateDispelDepiction || prepared.Cohort.Spell.ID == srd521.MisleadSpell || prepared.Cohort.Scrying != nil && prepared.Cohort.Scrying.Sensor != nil || prepared.Cohort.Clairvoyance != nil || prepared.Cohort.SurfaceThought != nil || prepared.Cohort.Message != nil || prepared.Cohort.Sending != nil || prepared.Cohort.Choice == srd521.MagicMouthTrigger) && encounter != nil && len(privateSnapshot) == 0 {
			state, err = json.Marshal(map[string]any{"encounter": encounter})
			if err != nil {
				return nil, err
			}
		}
		historyCalls, err = marshalAppliedToolCalls([]AppliedToolCall{{Tool: tool, Result: state}})
		if err != nil {
			return nil, err
		}
	}
	// The public encounter projection must remain intact, but the selected
	// physical berry UUID belongs only to the holder's private action receipt.
	if prepared.Item != nil && prepared.Item.Goodberry != nil {
		private, ok := receipt.(*srd521.ItemReceipt)
		if !ok || private.Goodberry == nil {
			return nil, ErrActionRefresh
		}
		public := *private
		public.ItemID = ""
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &fields); err != nil {
			return nil, err
		}
		raw, err := json.Marshal(&public)
		if err != nil {
			return nil, err
		}
		fields["receipt"] = raw
		safe, err := json.Marshal(fields)
		if err != nil {
			return nil, err
		}
		historyCalls, err = marshalAppliedToolCalls([]AppliedToolCall{{Tool: tool, Result: safe}})
		if err != nil {
			return nil, err
		}
	}
	if prepared.Gaze != nil || prepared.SeemingObservation != nil || prepared.SeemingDismiss != nil {
		historyNarrative = "A private visual source action was confirmed."
		var state json.RawMessage
		if encounter != nil && len(privateSnapshot) == 0 {
			state, err = json.Marshal(map[string]any{"encounter": encounter})
			if err != nil {
				return nil, err
			}
		}
		historyCalls, err = marshalAppliedToolCalls([]AppliedToolCall{{Tool: tool, Result: state}})
		if err != nil {
			return nil, err
		}
	}
	if prepared.ProgrammedDiscovery != nil || prepared.TerrainDiscovery != nil || prepared.DisguiseObservation != nil || prepared.MajorObservation != nil || prepared.IllusionStudy != nil || (prepared.Cohort != nil && !told && (prepared.Cohort.Spell.ID == srd521.SeemingSpell || prepared.Cohort.Spell.ID == srd521.DisguiseSelfSpell || prepared.Cohort.Spell.ID == srd521.MinorIllusionSpell || srd521.DepictionSpell(prepared.Cohort.Spell.ID))) {
		historyNarrative = "A private sound action was confirmed."
		historyCalls, err = marshalAppliedToolCalls([]AppliedToolCall{{Tool: tool, Result: nil}})
		if err != nil {
			return nil, err
		}
	}
	if request.Intent.Kind == srd521.DeepWaterSwimHour {
		historyNarrative = "A declared continuous swimming hour was completed."
		// The actor's own private receipt remains in turn_attempts and their
		// authoritative ledger, not in the public history.
		historyCalls, err = marshalAppliedToolCalls([]AppliedToolCall{{Tool: "srd_deep_water", Result: json.RawMessage(`{}`)}})
		if err != nil {
			return nil, err
		}
	}
	if err := db.ExpireCastingEffects(ctx, tx, campaignID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) VALUES($1,$2,$3,'game_action',$4,$5)`, db.ToPgUUID(campaignID), turn, "Confirm "+label+" "+preview.Intent.Kind, historyNarrative, historyCalls); err != nil {
		return nil, err
	}
	if len(privateSnapshot) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO srd521_private_encounter_snapshots(campaign_id,turn_number,action_id,actor_id,state) VALUES($1,$2,$3,$4,$5::jsonb)`, campaignID, turn, request.ActionID, pc.ID, privateSnapshot); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE campaigns SET updated_at=clock_timestamp() WHERE id=$1`, db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	if glibnessCheck != nil && pc.UserID != uuid.Nil && pc.UserID == campaign.CreatedBy {
		if err := openGlibnessCheck(ctx, tx, campaignID, pc, glibnessID, turn, *glibnessCheck); err != nil {
			return nil, err
		}
	}
	if heroicCheck != nil && pc.UserID != uuid.Nil && pc.UserID == campaign.CreatedBy {
		role := srd521.HeroicAbilityCheck
		if preview.Intent.Kind == srd521.SavingThrow {
			role = srd521.HeroicSavingThrow
		}
		held, err := srd521.DecodeHeroicInspiration(pc.Stats)
		if err != nil {
			return nil, err
		}
		// The window is bound to this roll's own history turn, so any later
		// confirmed action ends it.
		if w, ok := srd521.OpenHeroicWindow(held, request.ActionID.String(), turn, role, *heroicCheck); ok {
			window, err := json.Marshal(w)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_heroic_window}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, window, pc.ID, campaignID); err != nil {
				return nil, err
			}
		}
	}
	if fixtureResolution != nil && !fixtureResolution.Success() {
		// Snapshot after all final history/campaign writes, under the same transaction
		// and locks: the opening revision must match the next fresh preparation.
		currentCampaign, currentPC, err := game.ReadActionSnapshot(ctx, tx, campaignID, pc.ID, uuid.Nil, true)
		if err != nil {
			return nil, err
		}
		if err := game.OpenTacticalMindWindow(ctx, tx, currentCampaign, currentPC, request.ActionID, fixtureResolution, game.EasyAthleticsDC); err != nil {
			return nil, err
		}
	}
	if window.waits != nil {
		return nil, errSaveWaits
	}
	if err := window.keepSpent(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

// PreviewActionSurge exposes the same read-only preparation to the trusted TUI.
// It needs the acting character's own encounter turn.
func (e *Engine) PreviewActionSurge(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	encounter, err := game.ReadEncounter(ctx, e.baseDB, campaignID)
	if err != nil {
		return nil, err
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if turn := encounter.Active().ID; pc.ID != turn {
		// turn is a UUID, so it is safe inside the condition.
		hint, err := e.otherActorHint(ctx, campaignID, pc.ID, "p.id='"+turn.String()+"'", "/action-surge")
		if err != nil {
			return nil, err
		}
		return &game.ActionPreview{Reason: "It is not this character's encounter turn." + hint}, nil
	}
	prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.ActionSurge})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewTacticalMind restores only the acting character's saved window for the
// trusted TUI.
func (e *Engine) PreviewTacticalMind(ctx context.Context, campaignID uuid.UUID, choice string) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var open bool
	if err := e.baseDB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tactical_mind_windows WHERE campaign_id=$1 AND actor_id=$2 AND NOT resolved)`, campaignID, pc.ID).Scan(&open); err != nil {
		return nil, err
	}
	if !open {
		command := "/tactical-mind"
		if choice == "decline" {
			command = "/decline-tactical-mind"
		}
		hint, err := e.otherActorHint(ctx, campaignID, pc.ID, `EXISTS(SELECT 1 FROM tactical_mind_windows w WHERE w.campaign_id=c.id AND w.actor_id=p.id AND NOT w.resolved)`, command)
		if err != nil {
			return nil, err
		}
		if hint == "" {
			return nil, ErrActionRefresh
		}
		return &game.ActionPreview{Reason: "This character has no open Tactical Mind choice." + hint}, nil
	}
	prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.TacticalMind, EntryID: choice})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewEasyAthletics prepares Edda's fixed DC 10 fixture for the acting
// character for the trusted TUI.
func (e *Engine) PreviewEasyAthletics(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.AbilityCheck, EntryID: game.EasyAthleticsEntry})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewFaithAction prepares an explicitly selected owned existing caster for
// the TUI. Recipient selection remains a separate explicit confirmation step.
func (e *Engine) PreviewFaithAction(ctx context.Context, campaignID, actorID uuid.UUID, end bool) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, p, err := game.ReadActionSnapshot(ctx, e.baseDB, campaignID, actorID, uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	if c.CreatedBy == uuid.Nil || p.UserID != c.CreatedBy {
		return nil, ErrActionRefresh
	}
	intent := game.ActionIntent{ActorID: actorID, Kind: srd521.SpellCast, EntryID: "shield-of-faith", SlotLevel: 1}
	if end {
		intent = game.ActionIntent{ActorID: actorID, Kind: srd521.EndConcentration}
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, p, intent, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
