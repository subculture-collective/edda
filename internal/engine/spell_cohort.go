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

// confirmSpellCohort commits one cohort cast in the confirmation transaction:
// the slot, casting time and concentration first, then each target's effect.
func confirmSpellCohort(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.CohortCastReceipt, error) {
	plan := prepared.Cohort
	if plan.DragonBreathCastID != "" {
		return confirmDragonBreathRecipient(ctx, tx, campaignID, pc, plan, encounter, request, prepared.Clock, dice)
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	srd521.BindClassCasting(&envelope.Build, sheet, request.Intent.EntryID)
	// A scroll is read first: a failed check uses it up and casts nothing. A
	// charged item pays its charges, and the caster's own Wish its spell slot below.
	var scroll *srd521.ScrollReceipt
	var charges *srd521.SpellItemUse
	var item *srd521.ItemCasting
	if plan.Item != nil && (plan.Item.Casting.Contingent || plan.Item.Own()) {
		item = plan.Item.Casting
	} else if plan.Item.Charged() {
		var err error
		if charges, err = useSpellItem(ctx, tx, campaignID, pc, sheet, encounter, plan.Item, dice); err != nil {
			return nil, err
		}
		if charges.Wild {
			return pullsWild(ctx, tx, campaignID, pc, &envelope.Build, sheet, plan, encounter, request, charges, prepared.Clock, dice)
		}
		if charges.Torn() {
			return srd521.TornItemCast(&envelope.Build, sheet, request.Intent.EntryID, charges, prepared.Clock), nil
		}
		item = plan.Item.Casting
	} else if plan.Item != nil {
		var err error
		if scroll, err = readCastScroll(ctx, tx, campaignID, pc, sheet, encounter, plan.Item, dice); err != nil {
			return nil, err
		}
		if !scroll.Cast {
			return srd521.FailedScrollCast(&envelope.Build, sheet, request.Intent.EntryID, scroll, prepared.Clock), nil
		}
		item = plan.Item.Casting
	}
	srd521.BindItemCasting(&envelope.Build, sheet, request.Intent.EntryID, item)
	srd521.InitiateCastSheet(sheet, &envelope.Build, request.Intent.EntryID)
	if plan.Choice == srd521.CohortEnd {
		conditions, err := srd521.DecodeConditions(pc.Stats)
		if a := encounterActor(encounter, pc.ID); encounter != nil && encounter.Status == "active" && a != nil && a.Player {
			conditions, err = a.Conditions, nil
		}
		if err != nil || envelope.Build.Casting == nil || envelope.Build.Casting.SpellCohort == nil || srd521.WardingBondDismissal(envelope.Build.Casting.SpellCohort.Bond, pc.ID.String(), conditions.IsIncapacitated(), prepared.Clock) != "" {
			return nil, ErrActionRefresh
		}
	}
	if plan.Choice == srd521.CohortExtinguish {
		conditions, err := srd521.DecodeConditions(pc.Stats)
		if err != nil || envelope.Build.Casting == nil || envelope.Build.Casting.SpellCohort == nil || srd521.FlameDismissal(envelope.Build.Casting.SpellCohort.Flame, pc.ID.String(), conditions.IsIncapacitated(), prepared.Clock) != "" {
			return nil, ErrActionRefresh
		}
	}
	if envelope.Build.Casting == nil || envelope.Build.Casting.SpellCohort == nil {
		return nil, ErrActionRefresh
	}
	// The locked preparation authorized this particular focus for this
	// cast only. Never save its equipment position as a fixture focus bit.
	usedFocus, hadFocus := plan.Focus.ID != uuid.Nil, envelope.Build.Casting.Focus
	if usedFocus || plan.SpeciesMaterial {
		envelope.Build.Casting.Focus = true
	}
	// Beginning a concentration cast stages auxiliary spell state as well as
	// paying its costs. A failed Somatic cast leaves those earlier effects live.
	priorArea := envelope.Build.Casting.SpellCohort.Area
	priorLocate := envelope.Build.Casting.SpellCohort.Locate
	// An image that a slot of level 4 or higher made permanent needs no Concentration.
	image := plan.MajorImageMove != nil && plan.MajorImageMove.Before.Permanent() && plan.MajorImageMove.Before.Live(nil, prepared.Clock)
	// Neither does a potion's spell, nor what an item does in the story.
	if plan.Story != nil && srd521.FollowUp(plan.Choice) && len(plan.Targets) > 0 {
		image = slices.ContainsFunc(plan.Story.Live, func(m game.StoryMagic) bool {
			return m.Cast == plan.Targets[0].ID && (m.Contract().Permanent(m.Slot) || m.Unheld || m.Contract().Open || srd521.IsToldItem(m.Spell))
		})
	}
	var r *srd521.CohortCastReceipt
	var err error
	if plan.Into != nil {
		r, err = srd521.BeginStoring(&envelope.Build, sheet, request.Intent.EntryID, request.Intent.SlotLevel, prepared.Clock)
	} else {
		r, err = srd521.BeginCohortCastWithImage(&envelope.Build, sheet, request.Intent.EntryID, request.Intent.SlotLevel, request.ActionID.String(), prepared.Clock, image)
	}
	envelope.Build.Casting.Focus = hadFocus
	if err != nil || len(targets) == 0 {
		return nil, ErrActionRefresh
	}
	if scroll != nil {
		r.Scroll = scroll
		r.SourceIDs = append(r.SourceIDs, scroll.SourceIDs...)
	}
	if charges != nil {
		r.Charges = charges
		r.SourceIDs = append(r.SourceIDs, item.Source, srd521.SpellsFromItemsSource)
	}
	if plan.FamiliarTouch != nil {
		if encounter == nil || encounter.Status != "active" {
			return nil, ErrActionRefresh
		}
		f := plan.FamiliarTouch
		spent := false
		for i := range encounter.Actors {
			a := &encounter.Actors[i]
			if a.ID == f.Ruling.Familiar && a.Ally && a.HP > 0 && a.Foe != nil && a.Foe.Summon != nil && a.Foe.Summon.Familiar() && a.Foe.Summon.CasterID == pc.ID.String() && !a.ReactionSpent && !a.IsIncapacitated() {
				a.ReactionSpent = true
				spent = true
			}
		}
		if !spent {
			return nil, ErrActionRefresh
		}
		r.SourceIDs = append(r.SourceIDs, srd521.FamiliarTouchSource)
		r.Reason += " Your familiar spent its own Reaction to deliver the touch."
	}
	if touch := plan.DeliverTouch(encounter, targets[0]); touch != "" {
		r.SourceIDs = append(r.SourceIDs, srd521.FamiliarTouchSource)
		r.Reason += touch
	}
	if usedFocus {
		r.SourceIDs = append(r.SourceIDs, plan.Focus.Source)
	}

	if r.Intervention, err = srd521.LockIntervention(&envelope.Build, item, dice); err != nil {
		return nil, ErrActionRefresh
	}
	r.Reason += r.Intervention.Note()
	// The Boon of Spell Recall's die comes before any die of the spell.
	if err := srd521.RecallSpellSlot(&envelope.Build, sheet, r, dice); err != nil {
		return nil, err
	}
	if plan.Story != nil && plan.Story.Ruling != nil && plan.Story.Ruling.Ward.StoredSlot > 0 {
		if err := srd521.SpendStoredSlot(&envelope.Build, sheet, plan.Story.Ruling.Ward.StoredSlot, r); err != nil {
			return nil, ErrActionRefresh
		}
	}
	// Metamagic's points are spent with the cast; the preview checked the turn.
	if m := plan.Metamagic; m != nil {
		printed, mode, _ := srd521.ParseCohortEntry(request.Intent.EntryID)
		spent, err := srd521.SpendMetamagicCast(&envelope.Build, sheet, srd521.MetamagicOptionNames(m.Picks), srd521.MetamagicCast{Spell: printed, Choice: mode, PaidSlot: request.Intent.SlotLevel, Waive: srd521.MetamagicWaiver(m.Picks), Transmutation: srd521.MetamagicTransmutation(m.Picks), OwnUnspentTurn: encounter != nil && encounter.Status == "active" && encounter.Active().ID == pc.ID && !encounter.Budget.ApotheosisUsed})
		if err != nil {
			return nil, ErrActionRefresh
		}
		m.Plan, m.Caster, r.Metamagic = spent, sheet, spent
		r.SourceIDs = append(r.SourceIDs, spent.SourceIDs...)
	}
	casting := envelope.Build.Casting
	fixture := casting.SpellCohort
	first := targets[0]
	spell, follow := plan.Spell, srd521.FollowUp(plan.Choice)
	// A Slowed caster's spell with a Somatic component fails 25 percent of the
	// time: its gestures are too slow. The slot, action and components are
	// spent either way; a failed spell starts and ends nothing.
	var slow *srd521.SlowCastReceipt
	if spell.NeedsComponents(plan.Choice) && activeEncounter(encounter) && encounter.Slowed(pc.ID) {
		rolled, err := srd521.RollSlowCast(spell.Somatic && !plan.Metamagic.Has("subtle-spell"), dice)
		if err != nil {
			return nil, err
		}
		slow, r.SlowCast = &rolled, &rolled
		r.SourceIDs = append(r.SourceIDs, rolled.SourceIDs...)
		if rolled.Failed {
			casting.Concentration, fixture.Area, fixture.Locate = r.Before, priorArea, priorLocate
			if plan.Material != nil && spell.ComponentNeed().Consumed {
				if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
					return nil, err
				}
			}
		}
	}
	// Who is immune to the spell is left out of it. A new casting that then reaches nobody
	// ends there, and its Concentration with it.
	nobody := false
	if plan.Into != nil && (slow == nil || !slow.Failed) {
		// The item takes the spell, so it reaches nobody now.
		nobody = true
		if err := storeSpell(ctx, tx, campaignID, pc.ID, plan, sheet, r); err != nil {
			return nil, err
		}
	} else if slow == nil || !slow.Failed {
		if targets, nobody, err = shutOut(ctx, tx, campaignID, pc.ID, plan, targets, prepared.Clock, r); err != nil {
			return nil, err
		}
		if nobody {
			if !follow {
				casting.Concentration, fixture.Area = nil, nil
			}
			if plan.Material != nil && spell.ComponentNeed().Consumed {
				if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
					return nil, err
				}
			}
		} else if len(targets) > 0 {
			first = targets[0]
		}
	}
	// priorCasts is how many times an Augury or Divination was cast since the
	// caster's last Long Rest, before this casting.
	resizeResisted, resizeFrom := false, ""
	priorCasts := 0
	// A casting that takes longer than an action broke the caster's Concentration as it
	// began, not when it ended.
	if broke := r.Before; !follow && broke != nil && broke.ExpiresAt > prepared.Clock && r.TimeAfter != prepared.Clock && (casting.Concentration == nil || casting.Concentration.ID != broke.ID) {
		if err := breaksOff(ctx, tx, campaignID, pc.ID, &envelope.Build, broke); err != nil {
			return nil, err
		}
		if _, err := db.SettlePolymorphs(ctx, tx, campaignID, prepared.Clock); err != nil {
			return nil, err
		}
		if err := game.DropStone(ctx, tx, campaignID, pc.ID, broke, prepared.Clock); err != nil {
			return nil, err
		}
		if plan.Story != nil {
			plan.Story.Live = slices.DeleteFunc(slices.Clone(plan.Story.Live), func(m game.StoryMagic) bool { return m.Cast.String() == broke.ID })
		}
	}
	// Moving Hunter's Mark keeps its cast, duration and concentration.
	if plan.Choice == srd521.CohortMove {
		casting.Concentration.RecipientIDs = []string{first.ID.String()}
	}
	// A failed casting cannot establish, replace, or remove any spell effect.
	// These parts of a successful cast live in the caster's own saved state.
	if !follow && !nobody && (slow == nil || !slow.Failed) {
		switch spell.ID {
		case srd521.EnthrallSpell:
			for _, t := range targets {
				rec := srd521.EnthrallSaveReceipt{TargetID: t.ID.String()}
				creature := t.Kind == "creature"
				if creature && encounter != nil && encounter.Status == "active" {
					a := encounterActor(encounter, t.ID)
					if a == nil || a.Player || a.Ally {
						return nil, ErrActionRefresh
					}
					rec.Success, rec.Automatic = true, true
				} else if creature || t.Kind == "character" {
					saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", "none", srd521.SpellSaveDC(sheet), encounter)
					if err != nil {
						return nil, err
					}
					if saver.Character == creature {
						return nil, ErrActionRefresh
					}
					roll, err := saver.Save.Roll(dice)
					if err != nil {
						return nil, err
					}
					rec.Success, rec.Dice = roll.Success, roll.Dice
				} else {
					return nil, ErrActionRefresh
				}
				outcome := "Wisdom save succeeds; no effect."
				if rec.Automatic {
					outcome = "Automatically succeeds because it is fighting you or your companions."
				}
				if !rec.Success {
					casting.Concentration.RecipientIDs = append(casting.Concentration.RecipientIDs, t.ID.String())
					outcome = "Wisdom save fails: -10 to Wisdom (Perception) checks and Passive Perception while you concentrate."
				}
				r.EnthrallSaves = append(r.EnthrallSaves, rec)
				r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
			}
		case srd521.SpiritGuardiansSpell:
			if plan.Choice == srd521.GuardiansSpare {
				for _, t := range targets {
					fixture.Area.Spared = append(fixture.Area.Spared, t.ID.String())
				}
			}
		case srd521.CallLightningSpell:
			if fixture.Area != nil && plan.Choice != srd521.CohortRepeat {
				fixture.Area.Storm = plan.Storm
			}
		case srd521.GuidanceSpell, srd521.ResistanceSpell:
			casting.Concentration.RecipientIDs = []string{first.ID.String()}
		case srd521.ShieldOfFaithSpell:
			if first.ID != pc.ID {
				casting.Concentration.RecipientID = first.ID.String()
			}
		case srd521.HuntersMarkSpell, srd521.HexSpell:
			casting.Concentration.RecipientIDs = []string{first.ID.String()}
		case srd521.PassWithoutTrace:
			// The caster is always in its own aura, chosen or not.
			casting.Concentration.RecipientIDs = []string{pc.ID.String()}
			for _, t := range targets {
				if t.ID != pc.ID {
					casting.Concentration.RecipientIDs = append(casting.Concentration.RecipientIDs, t.ID.String())
				}
			}
		case srd521.AlarmSpell:
			ruled := plan.Area
			if ruled == nil || ruled.Ruling.Size == nil {
				return nil, ErrActionRefresh
			}
			excluded := []string{}
			for _, c := range ruled.Creatures {
				excluded = append(excluded, c.ID.String())
			}
			fixture.Alarms = srd521.AddAlarm(fixture.Alarms, srd521.AlarmWard{CastID: request.ActionID.String(), Mode: srd521.AlarmMode(plan.Choice), SizeFeet: *ruled.Ruling.Size, Excluded: excluded, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.AlarmSeconds}, r.TimeAfter)
		case srd521.DaylightSpell:
			if plan.Daylight == nil || plan.Daylight.Ruling == nil || pc.CurrentLocationID == nil {
				return nil, ErrActionRefresh
			}
			object := ""
			if id := plan.Daylight.Ruling.Object; id != nil {
				object = id.String()
			}
			fixture.Daylight = &srd521.DaylightEffect{CastID: request.ActionID.String(), LocationID: pc.CurrentLocationID.String(), ObjectID: object, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.DaylightSeconds}
			if plan.Daylight.Darkness != "" {
				casting.Concentration, fixture.Area = nil, nil
			}
		case srd521.FreezingSphereSpell:
			if plan.Choice == srd521.HoldGlobe {
				if pc.CurrentLocationID == nil {
					return nil, ErrActionRefresh
				}
				fixture.Globe = srd521.NewGlobe(request.ActionID.String(), pc.ID.String(), pc.Name, pc.CurrentLocationID.String(), r.SlotLevel, srd521.SpellSaveDC(sheet), r.TimeAfter)
			}
		case srd521.ProduceFlameSpell:
			// A new flame ends the caster's earlier one.
			if plan.Choice == "" {
				fixture.Flame = &srd521.FlameEffect{CastID: request.ActionID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.ProduceFlameSeconds}
			}
		case srd521.MisleadSpell, srd521.EnhanceAbilitySpell, srd521.StoneskinSpell, srd521.ProtectionFromEnergySpell, srd521.InvisibilitySpell, srd521.GreaterInvisibilitySpell, srd521.FlySpell, srd521.GaseousFormSpell, srd521.SpiderClimbSpell, srd521.ProtectionFromEvilAndGoodSpell, srd521.AlterSelfSpell, srd521.BeaconOfHopeSpell, srd521.HolyAuraSpell:
			for _, t := range targets {
				casting.Concentration.RecipientIDs = append(casting.Concentration.RecipientIDs, t.ID.String())
			}
		case srd521.EnlargeReduceSpell:
			if plan.Story != nil {
				break // The storyteller plays an object.
			}
			if len(targets) != 1 {
				return nil, ErrActionRefresh
			}
			if first.ResizeUnwilling {
				saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, first.ID, "constitution", first.Cover, srd521.SpellSaveDC(sheet), encounter)
				if err != nil {
					return nil, err
				}
				if first.ID == pc.ID || !saver.Character && saver.Defense == nil {
					return nil, ErrActionRefresh
				}
				saved, err := saver.Save.Roll(dice)
				if err != nil {
					return nil, err
				}
				if saver.Character { // A creature's numbers stay secret.
					r.ReduceSave = &saved
				}
				resizeResisted, resizeFrom = saved.Success, saver.from()
			}
			if resizeResisted {
				casting.Concentration = nil
			} else {
				casting.Concentration.RecipientIDs = []string{first.ID.String()}
			}
		case srd521.DragonsBreathSpell:
			// The selected willing character owns the later Magic action.
			if plan.Choice != srd521.CohortRepeat {
				casting.Concentration.RecipientIDs = []string{first.ID.String()}
			}
		case srd521.WardingBondSpell:
			// A new cast on either connected creature ends the earlier bond.
			ids := []string{pc.ID.String(), first.ID.String()}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,spell_cohort,warding_bond}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND id<>$2 AND stats#>'{srd521,casting,spell_cohort,warding_bond}' IS NOT NULL AND (id=$3 OR stats#>>'{srd521,casting,spell_cohort,warding_bond,target_id}'=ANY($4))`, campaignID, pc.ID, first.ID, ids); err != nil {
				return nil, err
			}
			fixture.Bond = &srd521.WardingBondLink{CastID: request.ActionID.String(), TargetID: first.ID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.WardingBondDurationSeconds}
		case srd521.AugurySpell, srd521.DivinationSpell, srd521.CommuneSpell:
			var rest *int
			if envelope.Build.Features != nil {
				rest = envelope.Build.Features.LastLongRest
			}
			priorCasts = fixture.Divinations.Prior(spell.ID, rest)
			fixture.Divinations = fixture.Divinations.Record(spell.ID, rest)
		case srd521.PrestidigitationSpell, srd521.ThaumaturgySpell:
			if _, lasting, seconds, ok := srd521.PrestidigitationOutcome(plan.Choice); ok && lasting {
				room := srd521.PrestidigitationRoom(fixture.Prestidigitation, plan.Choice, r.TimeAfter)
				if spell.ID == srd521.ThaumaturgySpell {
					room = srd521.ThaumaturgyRoom(fixture.Prestidigitation, plan.Choice, r.TimeAfter)
				}
				if room != "" {
					return nil, ErrActionRefresh
				}
				extended := r.Metamagic.ExtendsSpell(spell.ID) && spell.ID == srd521.PrestidigitationSpell
				if extended {
					seconds = srd521.ExtendedPrestidigitationSeconds(plan.Choice)
				}
				fixture.Prestidigitation = srd521.AddPrestidigitation(fixture.Prestidigitation, srd521.PrestidigitationEffect{Extended: extended, CastID: request.ActionID.String(), Kind: plan.Choice, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + seconds}, r.TimeAfter)
			}
		case srd521.ResilientSphereSpell:
			enclosed, err := sphereAdmission(ctx, tx, campaignID, pc, first, encounter, sheet, dice)
			if err != nil {
				return nil, err
			}
			outcome := "succeeds on its Dexterity save; not enclosed"
			if enclosed {
				casting.Concentration.RecipientIDs = []string{first.ID.String()}
				outcome = "enclosed in the sphere while this Concentration lasts (up to one minute)"
			} else {
				// The new cast ends old Concentration even when its target saves.
				casting.Concentration = nil
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: first.Name, TargetID: first.ID.String(), Outcome: outcome})
		case srd521.PolymorphSpell, srd521.TruePolymorphSpell:
			turned, err := polymorphTakes(ctx, tx, campaignID, pc, &envelope.Build, r.Before, first, encounter, sheet, dice)
			if err != nil {
				return nil, err
			}
			switch {
			case !turned:
				casting.Concentration = nil
				r.Results = append(r.Results, srd521.CohortResult{Target: first.Name, TargetID: first.ID.String(), Outcome: "succeeds on its Wisdom save and keeps its shape"})
			case spell.ID == srd521.PolymorphSpell:
				casting.Concentration.RecipientIDs = []string{first.ID.String()}
			}
		case srd521.LocateCreatureSpell, srd521.LocateObjectSpell:
			if plan.Story != nil {
				fixture.Locate = nil
				break
			}
			fixture.Locate = &srd521.LocateSearch{ObjectID: first.ID.String(), Creature: spell.ID == srd521.LocateCreatureSpell}
			if kind, nearest := strings.CutPrefix(plan.Choice, "nearest-"); nearest {
				fixture.Locate.ObjectID, fixture.Locate.Kind = "", kind
			}
		}
	}
	// The Evoker's features and Elemental Affinity change what this cast rolls. A
	// spell that failed used none of them.
	backlash := 0
	if spell.NeedsComponents(plan.Choice) && (slow == nil || !slow.Failed) {
		if plan.Power != nil {
			ids, names := plan.Power.IDs()
			srd521.NoteSculpted(r, ids, names)
			if fixture.Area != nil && fixture.Area.CastID == request.ActionID.String() {
				fixture.Area.Sculpted = ids
			}
		}
		// A waiting bead keeps what Metamagic did to its cast.
		if m := plan.Metamagic; m != nil && spell.ID == srd521.DelayedBlastSpell && fixture.Area != nil {
			fixture.Area.Careful = m.Targets("careful-spell")
			if t := srd521.TransmutedDamageType(m.Plan, "fire"); t != "fire" {
				fixture.Area.Type = t
			}
		}
		overchannel := plan.Power != nil && plan.Power.Overchannel
		if overchannel {
			var err error
			if backlash, err = srd521.SpendOverchannel(&envelope.Build, r); err != nil {
				return nil, ErrActionRefresh
			}
		}
		var metamagic *srd521.MetamagicPlan
		if plan.Metamagic != nil {
			metamagic = plan.Metamagic.Plan
		}
		dice = srd521.PowerSpell(&envelope.Build, sheet, spell, metamagic, overchannel, dice)
	} else if srd521.BeadChoice(plan.Choice) || plan.Choice == srd521.ThrowGlobe {
		// The damage of a bead or a held globe is rolled now, after the cast.
		dice = srd521.PowerSpell(&envelope.Build, sheet, spell, nil, false, dice)
	}
	if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
		return nil, err
	}
	r.After = casting.Concentration
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	exec := func(sql string, args ...any) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		return err
	}
	switch {
	case nobody:
	case spell.ID == srd521.EnthrallSpell: // admission and recipient links were committed above.

	case slow != nil && slow.Failed:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Casting", Outcome: fmt.Sprintf("Slow: your gestures are too slow (d100 %d, %d or less fails); the spell fails and nothing is refunded", slow.Percent, srd521.SlowSomaticFailurePercent)})
	case plan.Story != nil && plan.Story.Spell.Told:
		if err := confirmStory(ctx, tx, campaignID, pc, &envelope.Build, plan, first, encounter, request, r, srd521.SpellSaveDC(sheet), dice); err != nil {
			return nil, err
		}
		if plan.Story.Told != nil && plan.Story.Told.Over {
			casting.Concentration, r.After = nil, nil
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
		}
	case plan.Spheres != nil:
		over, err := confirmSpheres(ctx, tx, campaignID, pc, plan, targets, encounter, request, r, srd521.SpellSaveDC(sheet), dice)
		if err != nil {
			return nil, err
		}
		if over {
			casting.Concentration, r.After = nil, nil
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
		}
	case spell.ID == srd521.DaylightSpell:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Daylight", Outcome: plan.Daylight.Outcome()})
		if plan.Daylight.Dazzles {
			told, err := dazzlesRobe(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, encounter, srd521.DaylightSpell, r.TimeAfter, dice)
			if err != nil {
				return nil, err
			}
			r.SourceIDs = append(r.SourceIDs, srd521.RobeOfEyesSource)
			r.Results = append(r.Results, srd521.CohortResult{Target: "Robe of Eyes", Outcome: told})
		}
		if plan.Daylight.Darkness != "" {
			if encounter != nil && encounter.Zone != nil && encounter.Zone.CastID == plan.Daylight.Darkness {
				endZone(encounter)
			}
			r.SourceIDs = append(r.SourceIDs, srd521.SourceID(srd521.DarknessSpell))
			r.Results = append(r.Results, srd521.CohortResult{Target: "Daylight", Outcome: fmt.Sprintf("your Darkness (level %d slot) is dispelled", plan.Daylight.DarknessSlot)})
		}
	case spell.ID == srd521.GeasSpell:
		if err := confirmGeas(ctx, tx, campaignID, pc, plan.Geas, first, sheet, encounter, r, request, dice); err != nil {
			return nil, err
		}
	case srd521.DominateOrder(plan.Choice):
		if err := confirmDominateOrder(ctx, tx, campaignID, encounter, pc.ID, plan.Choice, targets, r, dice); err != nil {
			return nil, err
		}
	case srd521.Compels(plan.Choice):
		if !activeEncounter(encounter) || r.After == nil {
			return nil, ErrActionRefresh
		}
		if err := confirmCompulsion(encounter, pc.ID, plan.Choice, r.After.ID, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.EyebiteSpell && plan.Choice == srd521.CohortShake:
		if r.After == nil || len(targets) != 1 {
			return nil, ErrActionRefresh
		}
		sleep := encounter.EyebiteSleeper(r.After.ID, first.ID)
		if sleep == nil || encounter.EndAffliction(first.ID, sleep.CastID) == nil {
			return nil, ErrActionRefresh
		}
		result(first, "shaken awake, ending this Eyebite's Unconscious condition")
	case plan.Choice == srd521.CohortEnd:
		r.Results = append(r.Results, srd521.CohortResult{Target: "Warding Bond", Outcome: "dismissed"})
	case spell.ID == srd521.DispelMagicLow:
		var dispelErr error
		if first.DispelDepiction != nil {
			dispelErr = confirmDispelDepiction(ctx, tx, campaignID, pc.ID, first, sheet, r, dice)
		} else {
			dispelErr = confirmDispelLow(ctx, tx, campaignID, first, plan.DispelLinks[first.ID], plan.Ongoing[first.ID], encounter, pc.ID.String(), sheet, r, dice)
		}
		if dispelErr != nil {
			return nil, dispelErr
		}
	case spell.ID == srd521.EnsnaringStrikeSpell:
		dc := srd521.SpellSaveDC(sheet)
		ended, err := confirmEnsnaringStrike(ctx, tx, campaignID, pc, first, encounter, request, r, dc, dice)
		if err != nil {
			return nil, err
		}
		if ended {
			// The vines shriveled, or the creature can't be held: the spell
			// ends at once, with its Concentration.
			casting.Concentration, r.After = nil, nil
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
		}
	case spell.ID == srd521.ShillelaghSpell:
		// Casting it again ends the caster's earlier Shillelagh.
		if _, err := tx.Exec(ctx, `UPDATE items SET properties=properties-'`+srd521.ShillelaghKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties#>>'{`+srd521.ShillelaghKey+`,caster_id}'=$2`, campaignID, pc.ID.String()); err != nil {
			return nil, err
		}
		effect, err := json.Marshal(srd521.ShillelaghEffect{CastID: request.ActionID.String(), CasterID: pc.ID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.ShillelaghSeconds})
		if err != nil {
			return nil, err
		}
		if err := exec(`UPDATE items SET properties=jsonb_set(properties,'{`+srd521.ShillelaghKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND item_type='weapon' AND equipped`, effect, first.ID, campaignID, pc.ID); err != nil {
			return nil, err
		}
		dice, sides := srd521.ShillelaghDie(plan.Level)
		result(first, fmt.Sprintf("uses your spellcasting ability for its melee attack and damage rolls (when it is higher than Strength) and deals %dd%d in place of its damage die, as Force damage if you choose, for 1 minute", dice, sides))
	case spell.ID == srd521.FindSteedSpell:
		if err := confirmSteed(ctx, tx, campaignID, pc, plan, first, sheet, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.AnimateObjectsSpell:
		if err := confirmAnimatedObjects(ctx, tx, campaignID, pc, plan, sheet, encounter, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.GiantInsectSpell:
		if err := confirmGiantInsect(ctx, tx, campaignID, pc, plan, sheet, encounter, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.GuardianOfFaithSpell:
		if err := confirmGuardian(ctx, tx, campaignID, pc, request, sheet.Spellcasting.Item, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.FindFamiliarSpell:
		if err := confirmFamiliar(ctx, tx, campaignID, pc, plan, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.SummonDragonSpell:
		if err := confirmSummonDragon(ctx, tx, campaignID, pc, plan, sheet, encounter, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.KnockSpell:
		if err := confirmKnock(ctx, tx, campaignID, plan.Item, first, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.AnimateDeadSpell || spell.ID == srd521.CreateUndeadSpell:
		if err := confirmRaising(ctx, tx, campaignID, pc, plan, targets, request, r); err != nil {
			return nil, err
		}
	case srd521.IsCoverage3Spell(spell.ID) || srd521.IsCoverage6SelfSpell(spell.ID):
		if err := confirmCoverage3(pc, plan, targets, encounter, request, r); err != nil {
			return nil, err
		}
	case srd521.IsCoverage4Spell(spell.ID):
		if err := confirmCoverage4(ctx, tx, campaignID, pc, prepared, sheet, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case srd521.BeadChoice(plan.Choice):
		if err := confirmBead(ctx, tx, campaignID, pc, &envelope.Build, sheet, plan, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case plan.Choice == srd521.HoldGlobe || srd521.GlobeUse(plan.Choice):
		if err := confirmGlobe(ctx, tx, campaignID, pc, &envelope.Build, plan, first, encounter, r, dice); err != nil {
			return nil, err
		}
	case plan.Choice == srd521.NextTurn:
		if err := confirmNextTurn(ctx, tx, campaignID, pc, sheet, plan, encounter, r, dice); err != nil {
			return nil, err
		}
	case srd521.MovesArea(plan.Choice):
		if err := confirmAreaMove(ctx, tx, campaignID, pc, sheet, plan, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case srd521.ConjuredChoice(plan.Choice):
		if err := confirmConjured(encounter, plan, first, r); err != nil {
			return nil, err
		}
	case spell.ID != srd521.MessageSpell && srd521.IsRangerSpell(spell.ID):
		if err := confirmRanger(ctx, tx, campaignID, pc, prepared, sheet, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case resizeResisted:
		result(first, fmt.Sprintf("%s%s; %s has no effect", saveWord(true, "constitution"), resizeFrom, map[bool]string{true: "Reduce", false: "Enlarge"}[plan.Choice == srd521.ReduceChoice]))
	case srd521.IsListSelfSpell(spell.ID):
		result(game.CohortTarget{ID: pc.ID, Name: pc.Name}, guardiansOutcome(pc, encounter))
		if plan.Choice == srd521.GuardiansSpare {
			for _, t := range targets {
				result(t, "is spared: the spirits leave it alone")
			}
		}
	case srd521.IsBuffSpell(spell.ID) && plan.Story == nil:
		if err := confirmBuff(ctx, tx, campaignID, pc, plan, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ClairvoyanceSpell:
		if err := confirmClairvoyance(ctx, tx, campaignID, pc, plan, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ArcaneEyeSpell:
		if err := confirmArcaneEye(ctx, tx, campaignID, pc.ID, plan, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ScryingSpell && plan.Choice == srd521.ScryingLocationChoice:
		if err := confirmScryingLocation(ctx, tx, campaignID, pc, plan, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ScryingSpell && plan.Choice == srd521.ScryingObserve:
		if err := confirmScryingObservation(plan, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ScryingSpell:
		ended, err := confirmScryingSave(ctx, tx, campaignID, pc, plan, request, sheet, r, dice)
		if err != nil {
			return nil, err
		}
		if ended {
			casting.Concentration, r.After = nil, nil
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
		}
	case spell.ID == srd521.SeemingSpell:
		if err := confirmSeeming(ctx, tx, campaignID, pc, plan, targets, request, sheet, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.DisguiseSelfSpell:
		if err := confirmDisguiseSelf(ctx, tx, campaignID, pc, plan, request, sheet, r); err != nil {
			return nil, err
		}
	case srd521.DepictionSpell(spell.ID):
		if err := confirmMajorImage(ctx, tx, campaignID, pc, plan, request, sheet, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.DancingLightsSpell:
		if err := confirmDancingLights(ctx, tx, campaignID, pc, plan, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.MageHandSpell:
		if err := confirmMageHand(ctx, tx, campaignID, pc, plan, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.MinorIllusionSpell:
		if err := confirmMinorIllusion(ctx, tx, campaignID, pc, plan, request, sheet, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ArcaneHandSpell:
		if err := confirmArcaneHand(ctx, tx, campaignID, pc, sheet, plan, first, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.HallucinatoryTerrainSpell:
		if err := confirmHallucinatoryTerrain(ctx, tx, campaignID, pc, plan, first, request, sheet, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.EyebiteSpell:
		if err := confirmEyebite(ctx, tx, campaignID, pc, &envelope.Build, sheet, plan, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.DreamSpell && !srd521.StoryUse(plan.Choice):
		if err := confirmDream(ctx, tx, campaignID, pc, plan, encounter, request.ActionID, r, srd521.SpellSaveDC(sheet), dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.WishSpell:
		if err := confirmWish(ctx, tx, campaignID, pc, plan, targets, encounter, casting, request.ActionID, r, dice); err != nil {
			return nil, err
		}
	case plan.Story != nil && plan.Story.Lift != nil:
		ended, err := confirmLift(ctx, tx, campaignID, pc, plan, first, encounter, request, r, srd521.SpellSaveDC(sheet), dice)
		if err != nil {
			return nil, err
		}
		if ended {
			casting.Concentration, r.After = nil, nil
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
		}
	case plan.Story != nil:
		if err := confirmStory(ctx, tx, campaignID, pc, &envelope.Build, plan, first, encounter, request, r, srd521.SpellSaveDC(sheet), dice); err != nil {
			return nil, err
		}
	case srd521.IsArcaneUtility(spell.ID):
		if err := confirmUtility(ctx, tx, campaignID, pc, plan, targets, request, r, priorCasts, dice, sheet); err != nil {
			return nil, err
		}
	case srd521.IsCircleSpell(spell.ID):
		if err := confirmCircle(ctx, tx, campaignID, pc, prepared, sheet, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
		if err := strikeEnds(ctx, tx, campaignID, pc, plan, encounter, request, r, dice); err != nil {
			return nil, err
		}
		if plan.HoldsNobody && spell.Concentration > 0 {
			casting.Concentration, r.After = nil, nil
			if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
				return nil, err
			}
		}
	case spell.ID == srd521.DetectMagicID:
		outcome := "no magic the GM has recorded is sensed within 30 feet; this does not establish that none is present"
		if len(srd521.SensedDetectMagic(prepared.Magic)) > 0 {
			outcome = "recorded magic is sensed within 30 feet; study visible auras with a Magic action"
		}
		result(first, outcome)
	case spell.ID == srd521.SendingSpell:
		if plan.Sending == nil {
			return nil, ErrActionRefresh
		}
		stage := *plan.Sending
		if plan.Choice == srd521.MessageReadReply {
			if stage.Last == nil || !game.ValidSending(stage.Last.Reply) {
				return nil, ErrActionRefresh
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Private reply", Outcome: stage.Last.Reply})
			break
		}
		if stage.Contact == nil || !stage.Contact.Valid() || first.ID != stage.Contact.Recipient || !game.ValidSending(stage.Draft) {
			return nil, ErrActionRefresh
		}
		if stage.Blocks[first.ID].Active(r.TimeAfter) {
			stage.Draft = ""
			if err := saveSpellEnvelope(ctx, tx, campaignID, pc.ID, game.SendingStateKey, stage); err != nil {
				return nil, err
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Private delivery", Outcome: "Sending failed. The recipient has blocked your Sending spells."})
			break
		}
		face, arrives, err := srd521.SendingArrival(*stage.Contact.SamePlane, dice)
		if err != nil {
			return nil, err
		}
		if face != 0 {
			r.Dice, r.Total = []int{face}, face
		}
		if !arrives {
			stage.Draft = ""
			if err := saveSpellEnvelope(ctx, tx, campaignID, pc.ID, game.SendingStateKey, stage); err != nil {
				return nil, err
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Private delivery", Outcome: "Sending did not reach the recipient."})
			break
		}
		var lastTurn int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(turn_number),0) FROM session_logs WHERE campaign_id=$1`, campaignID).Scan(&lastTurn); err != nil {
			return nil, err
		}
		stage.Last = &game.SendingDelivery{Turn: lastTurn + 1, MessageDelivery: game.MessageDelivery{Cast: request.ActionID, Recipient: first.ID, Scene: stage.Contact.Scene, SentAt: r.TimeAfter, ExpiresAt: r.TimeAfter + 1, Whisper: stage.Draft}, To: stage.Contact.To}
		if *stage.Contact.Recognizes {
			stage.Last.PerceivedSender = pc.Name
		}
		stage.Draft = ""
		if err := saveSpellEnvelope(ctx, tx, campaignID, pc.ID, game.SendingStateKey, stage); err != nil {
			return nil, err
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Private delivery", Outcome: "Sending delivered. The creature understands and can answer immediately."})
	case spell.ID == srd521.MessageSpell:
		if plan.Message == nil {
			return nil, ErrActionRefresh
		}
		stage := *plan.Message
		if plan.Choice == srd521.MessageReadReply {
			if stage.Last == nil || !game.ValidWhisper(stage.Last.Reply) {
				return nil, ErrActionRefresh
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Private reply", Outcome: stage.Last.Reply})
			break
		}
		if plan.Choice == srd521.MessageDismiss {
			if stage.Last == nil || r.TimeAfter >= stage.Last.ExpiresAt {
				return nil, ErrActionRefresh
			}
			stage.Last.ExpiresAt = r.TimeAfter
			if err := saveMessageState(ctx, tx, campaignID, pc.ID, stage); err != nil {
				return nil, err
			}
			r.Results = append(r.Results, srd521.CohortResult{Target: "Private delivery", Outcome: "Message is dismissed; no new reply can be sent."})
			break
		}

		if stage.Path == nil || first.ID != stage.Path.Recipient || !game.ValidWhisper(stage.Draft) {
			return nil, ErrActionRefresh
		}
		stage.Last = &game.MessageDelivery{Cast: request.ActionID, Recipient: first.ID, Scene: stage.Path.Scene, SentAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.MessageSeconds, Whisper: stage.Draft}
		stage.Draft = ""
		if err := saveMessageState(ctx, tx, campaignID, pc.ID, stage); err != nil {
			return nil, err
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Private delivery", Outcome: "Message delivered to the selected recipient; only they can reply within one round."})
	case spell.ID == srd521.MagicAuraSpell:
		if plan.MagicAura == nil || first.ID != plan.MagicAura.Touch.Target {
			return nil, ErrActionRefresh
		}
		next, err := srd521.RenewMagicAura(plan.MagicAura.Prior, request.ActionID.String(), plan.MagicAura.Mode, r.TimeAfter)
		if err != nil {
			return nil, ErrActionRefresh
		}
		next.FalseAura, next.Order = plan.MagicAura.FalseAura, plan.MagicAura.Order
		if plan.MagicAura.MaskType != "" {
			next.MaskType, next.MaskOrder = plan.MagicAura.MaskType, plan.MagicAura.MaskOrder
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		update := `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$3::text],COALESCE(properties->$3,'{}'::jsonb)||jsonb_build_object($4::text,$5::jsonb)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
		if plan.MagicAura.Player {
			update = `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],COALESCE(stats->$3,'{}'::jsonb)||jsonb_build_object($4::text,$5::jsonb)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
		}
		if err := exec(update, first.ID, campaignID, game.MagicAuraKey, pc.ID.String(), raw); err != nil {
			return nil, err
		}
		outcome := fmt.Sprintf("carries the illusion for 24 hours (consecutive casting day %d of %d)", next.Days, srd521.MagicAuraDays)
		if next.Permanent {
			outcome = "carries the illusion until dispelled"
		}
		result(first, outcome)
	case spell.ID == srd521.DetectThoughtsSpell:
		if plan.SurfaceThought != nil {
			if len(targets) != 1 || first.ID != plan.SurfaceThought.Alias {
				return nil, ErrActionRefresh
			}
			if plan.Choice == srd521.CohortProbeThoughts {
				if err := finishThoughtProbe(ctx, tx, campaignID, pc, sheet, plan, encounter, &envelope.Build, r, dice); err != nil {
					return nil, err
				}
			} else {
				if err := rememberThought(ctx, tx, campaignID, pc, plan, encounter, r); err != nil {
					return nil, err
				}
				r.Results = append(r.Results, srd521.CohortResult{Target: "Surface thought", Outcome: plan.SurfaceThought.Text})
			}
			break
		}
		if r.After == nil || r.After.Spell != spell.ID || pc.CurrentLocationID == nil {
			return nil, ErrActionRefresh
		}
		// Sensing shifts attention away from any creature.
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-$3 WHERE campaign_id=$1 AND id=$2`, campaignID, pc.ID, game.ThoughtAttentionKey); err != nil {
			return nil, err
		}
		contacts := game.ThoughtContacts{Cast: r.After.ID, Scene: *pc.CurrentLocationID}
		for _, f := range plan.Findings {
			contacts.Targets = append(contacts.Targets, f.ID)
		}
		raw, err := json.Marshal(contacts)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID, game.ThoughtContactsKey, raw); err != nil {
			return nil, err
		}
		// Presence only: no name, place or thought is disclosed.
		outcome := "no thoughts are sensed within 30 feet; this does not establish that none are present"
		if n := len(plan.Findings); n == 1 {
			outcome = "thoughts of a creature are sensed within 30 feet; their content is not read"
		} else if n > 1 {
			outcome = fmt.Sprintf("thoughts of %d creatures are sensed within 30 feet; their content is not read", n)
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Senses", Outcome: outcome})
	case spell.ID == srd521.DetectEvilGoodSpell || spell.ID == srd521.DetectPoisonSpell:
		for _, f := range plan.Findings {
			what := f.Facts.Subject
			if f.Facts.Sense == "hallow" {
				what = "an active Hallow"
			} else if spell.ID == srd521.DetectPoisonSpell {
				what += " (" + strings.ReplaceAll(f.Facts.Sense, "-", " ") + ")"
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: f.ID.String(), Target: f.Name, Outcome: fmt.Sprintf("%s, %d feet %s", what, *f.Facts.Distance, f.Facts.Direction)})
		}
		if len(plan.Findings) == 0 {
			r.Results = append(r.Results, srd521.CohortResult{Target: "Senses", Outcome: "nothing of that kind is sensed within 30 feet; this does not establish that none is present"})
		}
	case spell.ID == srd521.LocateCreatureSpell:
		search := fixture.Locate
		if search == nil || !search.Creature {
			return nil, ErrActionRefresh
		}
		found, ok := game.LocateCreatureResult(*search, plan.Objects)
		// A search by kind never names the creature it finds.
		label := "Nearest creature of type " + search.Kind
		if search.ObjectID != "" {
			label = "The named creature"
			if i := slices.IndexFunc(plan.Objects, func(o game.LocatedObject) bool { return o.ID.String() == search.ObjectID }); i >= 0 {
				label = plan.Objects[i].Name
			}
		}
		outcome := "nothing is sensed within 1,000 feet"
		if ok {
			outcome = "to the " + found.Facts.Direction
			if *found.Facts.Moving {
				outcome += ", moving " + found.Facts.Heading
			} else {
				outcome += ", not moving"
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: outcome})
	case spell.ID == srd521.LocateObjectSpell:
		search := fixture.Locate
		if search == nil {
			return nil, ErrActionRefresh
		}
		found, ok := game.LocateResult(*search, plan.Objects)
		// A search by kind never names the object it finds.
		label := "Nearest " + search.Kind
		if search.ObjectID != "" {
			label = "The named object"
			if i := slices.IndexFunc(plan.Objects, func(o game.LocatedObject) bool { return o.ID.String() == search.ObjectID }); i >= 0 {
				label = plan.Objects[i].Name
			}
		}
		outcome := "nothing is sensed within 1,000 feet"
		if ok {
			outcome = "to the " + found.Facts.Direction
			if *found.Facts.Moving {
				outcome += ", moving " + found.Facts.Heading
			} else {
				outcome += ", not moving"
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: outcome})
	case spell.ID == srd521.SacredFlameSpell:
		now := prepared.Clock
		flame, err := castSacredFlame(ctx, tx, campaignID, sheet, plan, first, srd521.SpellSaveDC(sheet), now, encounter, dice)
		if err != nil {
			return nil, err
		}
		var improved *srd521.CohortResult
		if flame.Damaged {
			r.Dice, r.Total = flame.Dice, flame.Total
			if flame.Potent {
				r.SourceIDs = append(r.SourceIDs, srd521.ClericPotentSource)
			}
			if flame.Halved {
				r.SourceIDs = append(r.SourceIDs, srd521.EvokerPotentAttackSource)
			}
			// Improved Blessed Strikes: a creature took damage from the
			// cantrip, so the Cleric's chosen option gives itself or one of its
			// characters Temporary Hit Points, once for the cast. A save that
			// stops the damage gives none, and nothing is added to a pool.
			if plan.Choice == srd521.CohortPotentSelf || plan.Choice == srd521.CohortPotentAlly {
				recipient := game.CohortTarget{ID: pc.ID, Name: pc.Name}
				if plan.Choice == srd521.CohortPotentAlly {
					if len(targets) != 2 || targets[1].Kind != "character" {
						return nil, ErrActionRefresh
					}
					recipient = targets[1]
				}
				amount := srd521.ImprovedPotentTempHP(sheet, spell)
				if flame.Taken > 0 && amount > 0 {
					grant, err := grantTempHP(ctx, tx, campaignID, recipient.ID, amount, srd521.ImprovedPotentSource, now)
					if err != nil {
						return nil, err
					}
					r.SourceIDs = append(r.SourceIDs, srd521.ImprovedPotentSource)
					improved = &srd521.CohortResult{TargetID: recipient.ID.String(), Target: recipient.Name, Outcome: tempHPOutcome(grant) + " (Improved Blessed Strikes: twice your Wisdom modifier)"}
				}
			}
		}
		result(first, flame.Outcome)
		if improved != nil {
			r.Results = append(r.Results, *improved)
		}
	case spell.ID == srd521.SpareTheDyingSpell:
		if err := saveDeathSaves(ctx, tx, campaignID, first.ID, srd521.DeathSaves{Stable: true}); err != nil {
			return nil, err
		}
		result(first, "is Stable at 0 Hit Points; no Hit Points regained")
	case spell.ID == srd521.AidSpell:
		bonus := srd521.AidBonus(r.SlotLevel)
		for _, t := range targets {
			var hp, maxHP int
			var stats []byte
			if err := tx.QueryRow(ctx, `SELECT hp,max_hp,stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&hp, &maxHP, &stats); err != nil {
				return nil, err
			}
			previous, err := srd521.DecodeAid(stats)
			if err != nil {
				return nil, ErrActionRefresh
			}
			next, gain := srd521.StackAid(previous, srd521.AidEffect{CastID: request.ActionID.String(), CasterID: pc.ID.String(), Bonus: bonus, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.AidDurationSeconds}, t.ID.String(), r.TimeAfter)
			if gain < 0 {
				return nil, ErrActionRefresh
			}
			effect, err := json.Marshal(next)
			if err != nil {
				return nil, err
			}
			if err := exec(`UPDATE player_characters SET hp=hp+$1,max_hp=max_hp+$1,stats=jsonb_set(stats,'{`+srd521.AidKey+`}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, gain, effect, t.ID, campaignID); err != nil {
				return nil, err
			}
			if encounter != nil && encounter.Status == "active" {
				encounter.SetHP(t.ID, hp+gain)
			}
			after, maximum := hp+gain, maxHP+gain
			outcome := fmt.Sprintf("Hit Point maximum %d to %d, current %d to %d, for 8 hours", maxHP, maximum, hp, after)
			if next.CastID != request.ActionID.String() {
				outcome = fmt.Sprintf("a stronger Aid already applies, so this one adds nothing now (Hit Points %d of %d); for its 8 hours it applies if that one ends first", hp, maxHP)
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome, HPBefore: &hp, HPAfter: &after})
		}
	case spell.ID == srd521.PowerWordHealSpell:
		if len(targets) > 1 {
			r.SourceIDs = append(r.SourceIDs, srd521.WordsOfCreationSource)
		}
		if err := confirmPowerWordHeal(ctx, tx, campaignID, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.PowerWordKillSpell:
		if len(targets) > 1 {
			r.SourceIDs = append(r.SourceIDs, srd521.WordsOfCreationSource)
		}
		for _, target := range targets {
			if err := confirmPowerWordKill(ctx, tx, campaignID, target, encounter, r, dice); err != nil {
				return nil, err
			}
		}
	case spell.ID == srd521.MassHealingWord || spell.ID == srd521.HealingWordSpell || spell.ID == srd521.MassCureWoundsSpell || spell.ID == srd521.CureWoundsSpell:
		roll := srd521.MassHealingWordRoll
		switch spell.ID {
		case srd521.HealingWordSpell:
			roll = srd521.HealingWordRoll
		case srd521.MassCureWoundsSpell:
			roll = srd521.MassCureWoundsRoll
		case srd521.CureWoundsSpell:
			roll = srd521.CureWoundsRoll
		}
		if r.Dice, r.Total, err = roll(r.SlotLevel, sheet.Spellcasting.Modifier.Value, srd521.HealingDice(sheet, dice)); err != nil {
			return nil, err
		}
		_, maximum, err := roll(r.SlotLevel, sheet.Spellcasting.Modifier.Value, srd521.BeaconDice(true, dice))
		if err != nil {
			return nil, err
		}
		if err := healSpellRecipients(ctx, tx, campaignID, pc, sheet, targets, r, encounter, dice, maximum, nil); err != nil {
			return nil, err
		}
	case srd521.IsWardSpell(spell.ID):
		if err := confirmWard(ctx, tx, campaignID, pc, plan, targets, encounter, request, r, srd521.SpellSaveDC(sheet), dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.BeaconOfHopeSpell:
		for _, t := range targets {
			result(t, "Advantage on Wisdom saving throws and Death Saving Throws, and maximum Hit Points from healing, while you concentrate (up to 1 minute)")
		}
	case spell.ID == srd521.PolymorphSpell:
		if r.After == nil {
			break // It saved.
		}
		outcome, err := polymorph(ctx, tx, campaignID, pc, &envelope.Build, first, r.After, item != nil && item.Mind, encounter, r.TimeAfter)
		if err != nil {
			return nil, err
		}
		result(first, outcome)
	case spell.ID == srd521.ResilientSphereSpell:
		// Admission and its optional save were bound to the saved concentration above.
		if err := encloseInSphere(ctx, tx, campaignID, pc, first, casting.Concentration, r, srd521.SpellSaveDC(sheet)); err != nil {
			return nil, err
		}
	case spell.ID == srd521.PrayerOfHealingSpell:
		for id, count := range request.PrayerHitDice {
			if count <= 0 || count > 20 || !slices.ContainsFunc(targets, func(t game.CohortTarget) bool {
				return t.ID == id && (t.Kind == "character" || t.Kind == "self") && count <= srd521.PrayerHitDiceAvailable(t.Raw)
			}) {
				return nil, ErrActionRefresh
			}
		}
		if r.Dice, r.Total, err = srd521.PrayerOfHealingRoll(r.SlotLevel, sheet.Spellcasting.Modifier.Value, srd521.HealingDice(sheet, dice)); err != nil {
			return nil, err
		}
		lock, err := json.Marshal(srd521.PrayerLock{CastID: request.ActionID.String()})
		if err != nil {
			return nil, err
		}
		_, maximum, err := srd521.PrayerOfHealingRoll(r.SlotLevel, sheet.Spellcasting.Modifier.Value, srd521.BeaconDice(true, dice))
		if err != nil {
			return nil, err
		}
		if err := healSpellRecipients(ctx, tx, campaignID, pc, sheet, targets, r, encounter, dice, maximum, func(t game.CohortTarget, entry *srd521.CohortResult) error {
			if err := exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.PrayerLockKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, lock, t.ID, campaignID); err != nil {
				return err
			}
			entry.Outcome += "; it can't benefit from Prayer of Healing again until its own Long Rest completes"
			benefit, err := prayerRestBenefit(ctx, tx, campaignID, t.ID, request.ActionID.String(), r.TimeAfter, request.PrayerHitDice[t.ID], dice)
			if err != nil {
				return err
			}
			if benefit != nil {
				entry.Outcome += "; " + benefit.Text
				r.SourceIDs = append(r.SourceIDs, benefit.SourceIDs...)
				if hitDice := benefit.HitDice; hitDice != nil {
					entry.HPAfter = &hitDice.HPAfter
					entry.PrayerHitDice = hitDice
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
	case srd521.IsRestorationSpell(spell.ID):
		if err := confirmRestoration(ctx, tx, campaignID, pc, sheet, plan, targets, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.RevivifySpell || spell.ID == srd521.RaiseDeadSpell:
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return nil, err
		}
		raising := spell.ID == srd521.RaiseDeadSpell
		consumed := "revives with 1 Hit Point; no missing body part is restored. One diamond consumed"
		cleared := `-'srd521_death'-'srd521_gentle_repose'-'` + srd521.SpeakDeadTargetKey + `'` + game.ClearedBody
		if raising {
			consumed = "returns to life with 1 Hit Point; its mortal wounds close, the poisons it died with are neutralized and no missing body part is restored. One diamond consumed"
			cleared += `-'` + srd521.ResurrectionKey + `'`
		}
		if first.Kind == "remains" {
			if err := exec(`UPDATE npcs SET alive=true,hp=1,properties=properties`+cleared+game.ClearedRemains+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND NOT alive`, first.ID, campaignID); err != nil {
				return nil, err
			}
			result(first, consumed)
			break
		}
		if err := exec(`UPDATE player_characters SET hp=1,stats=stats`+cleared+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521_death_saves,dead}'='true'::jsonb`, first.ID, campaignID); err != nil {
			return nil, err
		}
		if err := saveDeathSaves(ctx, tx, campaignID, first.ID, srd521.DeathSaves{}); err != nil {
			return nil, err
		}
		if _, err := ApplyConditionChange(ctx, tx, campaignID, first.ID, nil, srd521.ConditionChange{Condition: srd521.ConditionUnconscious}, dice); err != nil {
			return nil, err
		}
		// A creature that died with Exhaustion returns with one level fewer. A
		// ledger with only levels its sources keep can't be revived here.
		outcome := consumed
		exhaustion, removed, err := ReduceExhaustion(ctx, tx, campaignID, first.ID, nil, srd521.RevivifyExhaustionSource)
		if err != nil {
			return nil, err
		}
		if exhaustion.Before > 0 && !removed {
			return nil, ErrActionRefresh
		}
		if removed {
			outcome += fmt.Sprintf(". It returns with Exhaustion level %d, one fewer than it died with", exhaustion.After)
		}
		if raising {
			// The poisons it died with end, and the -4 penalty on every D20 Test
			// is bound to this one revival.
			if _, err := EndConditionsByEffect(ctx, tx, campaignID, first.ID, nil, srd521.ConditionEndEvent{Source: srd521.SourceID(srd521.RaiseDeadSpell), Conditions: []string{srd521.ConditionPoisoned}}); err != nil {
				return nil, err
			}
			penalty, err := json.Marshal(srd521.RaiseDeadPenalty{Penalty: srd521.RaiseDeadPenaltyInitial, CastID: request.ActionID.String()})
			if err != nil {
				return nil, err
			}
			if err := exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.RaiseDeadPenaltyKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, penalty, first.ID, campaignID); err != nil {
				return nil, err
			}
			outcome += ". It takes a -4 penalty on every D20 Test until its own completed Long Rests remove it, one for each"
		}
		before, after := 0, 1
		r.Results = append(r.Results, srd521.CohortResult{TargetID: first.ID.String(), Target: first.Name, Outcome: outcome, HPBefore: &before, HPAfter: &after})
	case spell.ID == srd521.ProtectionFromEvilAndGoodSpell:
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return nil, err
		}
		result(first, "is protected for up to 10 minutes while you concentrate: Aberrations, Celestials, Elementals, Fey, Fiends and Undead have Disadvantage on attack rolls against it and can't give it the Charmed or Frightened condition. One flask of Holy Water consumed")
	case srd521.DispelEvilUse(plan.Choice):
		outcome, err := dispelEvil(ctx, tx, campaignID, pc, plan, first, encounter, srd521.SpellSaveDC(sheet), dice)
		if err != nil {
			return nil, err
		}
		// Either function ends the spell, with its Concentration.
		casting.Concentration, r.After = nil, nil
		if err := saveCaster(ctx, tx, campaignID, pc.ID, &envelope.Build, pc.HP); err != nil {
			return nil, err
		}
		result(first, outcome+". Dispel Evil and Good ends")
	case spell.ID == srd521.DispelEvilAndGoodSpell:
		result(first, "is warded for up to 1 minute while you concentrate: Celestials, Elementals, Fey, Fiends and Undead have Disadvantage on attack rolls against you")
	case spell.ID == srd521.AuraOfLifeSpell:
		result(first, "emits a 30-foot Aura of Life while you concentrate, for up to 10 minutes")
	case spell.ID == srd521.HealSpell:
		if err := confirmHeal(ctx, tx, campaignID, pc, sheet, targets, r, encounter, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.DeathWardSpell:
		ward, err := json.Marshal(srd521.DeathWardEffect{CastID: request.ActionID.String(), CasterID: pc.ID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.DeathWardDurationSecond})
		if err != nil {
			return nil, err
		}
		if err := exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.DeathWardKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, ward, first.ID, campaignID); err != nil {
			return nil, err
		}
		result(first, "is warded for 8 hours: its first drop to 0 Hit Points leaves it at 1, or an instant death without damage is negated")
	case spell.ID == srd521.GreaterRestoration:
		if err := consumeMaterial(ctx, tx, campaignID, pc.ID, plan.Material); err != nil {
			return nil, err
		}
		var outcome string
		// In an encounter the caster's own actor holds its conditions and vitals.
		var enc *combat.Encounter
		if encounterActor(encounter, first.ID) != nil || encounterActor(encounter, first.Holder) != nil {
			enc = encounter
		}
		switch plan.Choice {
		case srd521.ConditionCharmed:
			if first.Kind == "creature" {
				// A creature keeps no Charmed condition outside encounters; its
				// Geas is what Charms it.
				if err := endGeas(ctx, tx, campaignID, first.ID); err != nil {
					return nil, err
				}
				outcome = "is freed from its Geas and no longer Charmed by it"
				break
			}
			ended, err := EndConditionsByEffect(ctx, tx, campaignID, first.ID, enc, srd521.ConditionEndEvent{Source: "srd-5.2.1:content/spells/greater-restoration", Conditions: []string{srd521.ConditionCharmed}})
			if err != nil {
				return nil, err
			}
			if len(ended.Ended) == 0 {
				return nil, ErrActionRefresh
			}
			outcome = "is no longer Charmed; other conditions remain"
		case srd521.GreaterRestorationMemory:
			if err := restoreMemory(ctx, tx, campaignID, first.ID); err != nil {
				return nil, err
			}
			outcome = "remembers what truly happened: what Modify Memory did is undone"
		case srd521.GreaterRestorationMind:
			if err := endBefuddlement(ctx, tx, campaignID, first.ID); err != nil {
				return nil, err
			}
			outcome = "is freed from its Befuddlement: it can cast spells and take the Magic action again"
		case srd521.ConditionPetrified:
			ended, err := EndConditionsByEffect(ctx, tx, campaignID, first.ID, enc, srd521.ConditionEndEvent{Source: "srd-5.2.1:content/spells/greater-restoration", Conditions: []string{srd521.ConditionPetrified}})
			if err != nil {
				return nil, err
			}
			if len(ended.Ended) == 0 {
				return nil, ErrActionRefresh
			}
			outcome = "is no longer Petrified; its Hit Points stay as they are and other conditions remain"
		case srd521.GreaterRestorationExhaustion:
			exhaustion, removed, err := ReduceExhaustion(ctx, tx, campaignID, first.ID, enc, srd521.GreaterRestorationExhaustionSource)
			if err != nil {
				return nil, err
			}
			if !removed {
				return nil, ErrActionRefresh
			}
			outcome = fmt.Sprintf("loses one Exhaustion level: %d to %d", exhaustion.Before, exhaustion.After)
		case srd521.RestoreHPMaximum:
			before, after, err := restoreHPMaximum(ctx, tx, campaignID, first.Holder, first.ID.String())
			if err != nil {
				return nil, err
			}
			if a := encounterActor(enc, first.Holder); a != nil {
				a.MaxHP = after
			}
			outcome = fmt.Sprintf("is restored: maximum %d to %d; current Hit Points do not change", before, after)
		case srd521.GreaterRestorationCurse:
			if first.Kind == "item" {
				if err := breakCursedAttunement(ctx, tx, campaignID, first.ID, first.Holder); err != nil {
					return nil, err
				}
				outcome = "is no longer attuned; the item keeps its curse, and other Attunements remain"
				break
			}
			ended, err := endCurses(ctx, tx, campaignID, first.Holder, enc, func(c srd521.Curse) bool { return c.ID == first.ID.String() })
			if err != nil {
				return nil, err
			}
			if len(ended) != 1 {
				return nil, ErrActionRefresh
			}
			outcome = "is freed from the " + curseWords(ended) + " curse; what it already took is not restored, and other curses remain"
		case srd521.GreaterRestorationAbility:
			restored, err := restoreAbilityScore(ctx, tx, campaignID, first.Holder, enc, first.Instance)
			if err != nil {
				return nil, err
			}
			outcome = fmt.Sprintf("regains %d %s; no other score changes and no Hit Points return", restored, srd521.AbilityLabel(first.Instance))
		default:
			return nil, ErrActionRefresh
		}
		target := first.ID
		if first.Holder != uuid.Nil {
			target = first.Holder
		}
		// Greater Restoration ends a Befuddlement whatever else it was cast for. A creature
		// that isn't a character holds no conditions of its own.
		if first.Kind == "creature" {
			mind, err := clearMind(ctx, tx, campaignID, first.ID, r.TimeAfter)
			if err != nil {
				return nil, err
			}
			outcome += mind
		} else if ended, err := endContactIncapacitation(ctx, tx, campaignID, target, encounter); err != nil {
			return nil, err
		} else if ended {
			outcome += "; the Contact Other Plane incapacitation ends"
		}
		result(first, outcome+". Diamond dust consumed")
	case spell.ID == srd521.RemoveCurseSpell:
		if err := confirmRemoveCurse(ctx, tx, campaignID, plan, first, encounter, casting, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.GentleReposeSpell:
		if plan.Item == nil {
			after := plan.Holding.Coins
			after.CP -= srd521.GentleReposeCopper
			written, err := game.WriteCoinHolding(ctx, tx, campaignID, pc.ID, plan.Holding, after)
			if err != nil {
				return nil, err
			}
			if !written {
				return nil, ErrActionRefresh
			}
		}
		interval, err := json.Marshal([]srd521.ReposeInterval{{CastID: request.ActionID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.GentleReposeSeconds}})
		if err != nil {
			return nil, err
		}
		if err := exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_gentle_repose}',COALESCE(properties->'srd521_gentle_repose','[]'::jsonb)||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND NOT alive`, interval, first.ID, campaignID); err != nil {
			return nil, err
		}
		result(first, "is preserved for 10 days: no decay, no becoming Undead, and these days do not count against a revival deadline. 2 Copper Pieces consumed")
	case spell.ID == srd521.MagicWeaponSpell:
		// Casting it again ends the caster's earlier Magic Weapon.
		if _, err := tx.Exec(ctx, `UPDATE items SET properties=properties-'srd521_magic_weapon',updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties#>>'{srd521_magic_weapon,caster_id}'=$2`, campaignID, pc.ID.String()); err != nil {
			return nil, err
		}
		bonus := srd521.MagicWeaponBonus(r.SlotLevel)
		duration := srd521.MagicWeaponDurationSeconds
		extended := r.Metamagic.ExtendsSpell(srd521.MagicWeaponSpell)
		if extended {
			duration = srd521.ExtendedOwnedSpellDuration(srd521.MagicWeaponSpell)
		}
		effect, err := json.Marshal(game.MagicWeaponEffect{Extended: extended, CastID: request.ActionID.String(), CasterID: pc.ID, Bonus: bonus, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + duration})
		if err != nil {
			return nil, err
		}
		if err := exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_magic_weapon}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, effect, first.ID, campaignID); err != nil {
			return nil, err
		}
		until := "1 hour"
		if extended {
			until = "2 hours"
		}
		result(first, fmt.Sprintf("is a magic weapon with +%d to attack and damage rolls for %s", bonus, until))
	case spell.ID == srd521.WardingBondSpell:
		result(first, "gains +1 AC and saving throws and Resistance to all damage while within 60 feet, for 1 hour; you take the same damage")
	case spell.ID == srd521.GuidanceSpell:
		result(first, fmt.Sprintf("adds 1d4 to %s checks for up to 1 minute", strings.ReplaceAll(plan.Choice, "-", " ")))
	case spell.ID == srd521.ResistanceSpell:
		result(first, fmt.Sprintf("reduces %s damage by 1d4 once per turn for up to 1 minute", plan.Choice))
	case spell.ID == srd521.ShieldOfFaithSpell:
		result(first, "gains +2 Armor Class for up to 10 minutes while Concentration lasts")
	case spell.ID == srd521.DivineSmiteSpell:
		if err := confirmDivineSmite(ctx, tx, campaignID, first, encounter, r, dice); err != nil {
			return nil, err
		}
		// Smite of Protection follows every Divine Smite, slotted or not.
		if srd521.HasFeature(sheet, srd521.FeatureSmiteOfProtection) {
			encounter.AddSmiteProtection(pc.ID, request.ActionID.String(), srd521.AuraRadius(srd521.PaladinLevel(sheet)))
			r.SourceIDs = append(r.SourceIDs, srd521.SmiteOfProtectionSource)
			r.Reason += " Smite of Protection: you and your allies in your aura have Half Cover until your next turn."
		}
	case spell.ID == srd521.SearingSmiteSpell:
		dc := srd521.SpellSaveDC(sheet)
		if err := confirmSearingSmite(ctx, tx, campaignID, pc, first, encounter, request, r, dc, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.HeroismSpell:
		if err := confirmHeroism(pc, sheet, targets, encounter, request, r); err != nil {
			return nil, err
		}
	case spell.ID == srd521.ShiningSmiteSpell:
		if err := confirmShiningSmite(ctx, tx, campaignID, pc, first, encounter, request, r, dice); err != nil {
			return nil, err
		}
	case spell.ID == srd521.DivineFavorSpell:
		effect, err := json.Marshal(srd521.DivineFavorEffect{CastID: request.ActionID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.DivineFavorDurationSeconds})
		if err != nil {
			return nil, err
		}
		// A new cast replaces the earlier one: the spell doesn't combine with itself.
		if err := exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.DivineFavorKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, effect, pc.ID, campaignID); err != nil {
			return nil, err
		}
		result(first, "your weapon attacks add 1d4 Radiant damage on a hit for 1 minute; an Unarmed Strike and a spell attack do not")
	case spell.ID == srd521.MendingSpell:
		if err := exec(`UPDATE items SET properties=properties-'srd521_damage',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties ? 'srd521_damage'`, first.ID, campaignID); err != nil {
			return nil, err
		}
		result(first, "has its one break or tear repaired; no magic is restored")
	default:
		return nil, ErrActionRefresh
	}
	if activeEncounter(encounter) {
		encounter.CastAt(request.ActionID.String(), r.SlotLevel)
	}
	// Aid raises Hit Points without restoring any.
	if spell.Level > 0 && spell.ID != srd521.AidSpell && !follow {
		if err := steedLifeBond(ctx, tx, campaignID, pc, encounter, r); err != nil {
			return nil, err
		}
	}
	srd521.NotePower(r, dice)
	if backlash > 0 {
		if err := overchannelBacklash(ctx, tx, campaignID, pc, encounter, request, r, backlash, dice); err != nil {
			return nil, err
		}
	}
	cost, said, err := strain(ctx, tx, campaignID, pc, encounter, request.ActionID, prepared.CastLevels(request.Intent), dice)
	if err != nil {
		return nil, err
	}
	if cost != nil {
		r.StressDamage = cost
		r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: wishStress, Outcome: said})
	}
	if m := plan.Metamagic; m != nil {
		if err := chargeSeeking(ctx, tx, campaignID, pc, m, r); err != nil {
			return nil, err
		}
		if m.Plan.Waived != "" && (m.Plan.Waived != "seeking-spell" || m.Seeking) {
			if encounter == nil || encounter.Active().ID != pc.ID || encounter.Budget.ApotheosisUsed {
				return nil, ErrActionRefresh
			}
			encounter.Budget.ApotheosisUsed = true
			r.Reason += " Arcane Apotheosis waived " + m.Plan.Waived + "."
		}
	}
	if slow != nil && slow.Somatic && !slow.Failed {
		r.Reason += fmt.Sprintf(" Slow: d100 %d; the cast goes through.", slow.Percent)
	}
	noteItemCast(plan, r)
	for _, entry := range r.Results {
		r.Reason += " " + entry.Target + ": " + strings.TrimSuffix(entry.Outcome, ".") + "."
	}
	// The clock moves last, so an effect it ends is removed from saved state.
	if r.TimeAfter != r.TimeBefore {
		if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// overchannelBacklash deals an Evoker the Necrotic damage of using Overchannel
// again before a Long Rest, once the spell has resolved.
func overchannelBacklash(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, count int, dice srd521.Dice) error {
	part, err := srd521.RollBacklash(count, r, dice)
	if err != nil {
		return err
	}
	h, err := damageAreaCharacter(ctx, tx, campaignID, pc.ID, []srd521.DamagePart{part}, srd521.OverchannelDamagePrefix+request.ActionID.String(), encounter, dice)
	if err != nil {
		return err
	}
	outcome := strings.TrimSpace(fmt.Sprintf("Overchannel deals you %d Necrotic damage (%dd12), past Resistance and Immunity.%s", h.Taken, count, h.Note))
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: pc.Name, Outcome: outcome})
	return nil
}

func confirmDragonBreathRecipient(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, clock int, dice srd521.Dice) (*srd521.CohortCastReceipt, error) {
	area, ok := srd521.AreaSpellByID(srd521.DragonsBreathSpell)
	if !ok || plan.Area == nil || plan.RepeatSlot < 2 || plan.BreathType == "" || plan.DragonBreathDC < 1 {
		return nil, ErrActionRefresh
	}
	r := &srd521.CohortCastReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.SpellCast, Spell: srd521.DragonsBreathSpell, Label: "Dragon's Breath", Choice: srd521.CohortRepeat, SlotLevel: 0, SlotsBefore: 0, SlotsAfter: 0, TimeBefore: clock, TimeAfter: clock, SourceIDs: []string{srd521.SourceID(srd521.DragonsBreathSpell)}}
	if err := confirmArea(ctx, tx, campaignID, pc, plan, area, encounter, request, r, plan.DragonBreathDC, 0, dice); err != nil {
		return nil, err
	}
	r.Reason = "Dragon's Breath: the recipient exhales with a Magic action; no spell slot is spent."
	return r, nil
}

// healCohortTarget restores up to total Hit Points to one living target, unless
// something keeps it from regaining them.
func healCohortTarget(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, total int, encounter *combat.Encounter, dice srd521.Dice) (srd521.CohortResult, error) {
	entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name}
	if t.Kind == "creature" {
		if copied, err := isSimulacrum(ctx, tx, campaignID, t); err != nil || copied {
			entry.Outcome = onlyRepaired
			return entry, err
		}
	}
	reason, err := cannotHeal(ctx, tx, campaignID, t.ID, encounter)
	if err != nil || reason != "" {
		entry.Outcome = reason
		return entry, err
	}
	return raiseCohortTarget(ctx, tx, campaignID, t, total, encounter, dice)
}

// raiseCohortTarget adds up to total Hit Points to one living target, whether or not it
// could regain them.
func raiseCohortTarget(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, total int, encounter *combat.Encounter, dice srd521.Dice) (srd521.CohortResult, error) {
	entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name}
	active := encounter != nil && encounter.Status == "active"
	// Another creature's Hit Points stay private.
	if t.Kind == "creature" {
		tag, err := tx.Exec(ctx, `UPDATE npcs SET hp=LEAST($1,hp+$2),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4 AND alive`, t.MaxHP, total, t.ID, campaignID)
		if err == nil && tag.RowsAffected() != 1 {
			err = ErrActionRefresh
		}
		if err != nil {
			return entry, err
		}
		if active {
			encounter.SetHP(t.ID, min(t.MaxHP, t.HP+total))
		}
		entry.Outcome = fmt.Sprintf("regains up to %d Hit Points", total)
		return entry, nil
	}
	var hp, maxHP int
	if err := tx.QueryRow(ctx, `SELECT hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaignID).Scan(&hp, &maxHP); err != nil {
		return entry, err
	}
	after := min(maxHP, hp+total)
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, after, t.ID, campaignID); err != nil {
		return entry, err
	}
	entry.Outcome, entry.HPBefore, entry.HPAfter = fmt.Sprintf("regains %d Hit Points (%d to %d)", after-hp, hp, after), &hp, &after
	if hp == 0 && after > 0 {
		if err := saveDeathSaves(ctx, tx, campaignID, t.ID, srd521.DeathSaves{}); err != nil {
			return entry, err
		}
		if _, err := ApplyConditionChange(ctx, tx, campaignID, t.ID, nil, srd521.ConditionChange{Condition: srd521.ConditionUnconscious}, dice); err != nil {
			return entry, err
		}
		entry.Outcome += "; Unconscious ends"
	}
	if active {
		encounter.SetHP(t.ID, after)
	}
	return entry, nil
}

// prayerRestBenefit gives one of the caster's characters Prayer of
// Healing's Short Rest benefit and saves its ledger with its current Hit
// Points. The row is locked.
func prayerRestBenefit(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, castID string, now, spend int, dice srd521.Dice) (*srd521.PrayerRestBenefit, error) {
	var stats []byte
	var level, hp, maxHP, xp int
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaignID).Scan(&stats, &level, &hp, &maxHP, &xp); err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		if spend != 0 {
			return nil, ErrActionRefresh
		}
		return nil, nil
	}
	sheet, err := srd521.Project(stats, level, hp, maxHP, xp)
	if err != nil {
		if spend != 0 {
			return nil, ErrActionRefresh
		}
		return nil, nil
	}
	benefit, err := srd521.ApplyPrayerRestBenefitWithDice(&envelope.Build, sheet, castID, now, spend, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if benefit == nil {
		return nil, nil
	}
	hpAfter := hp
	if benefit.HitDice != nil {
		hpAfter = benefit.HitDice.HPAfter
	}
	if err := saveCaster(ctx, tx, campaignID, id, &envelope.Build, hpAfter); err != nil {
		return nil, err
	}
	return benefit, nil
}

// healSpellRecipients restores a healing spell's one roll to each target; a
// target under Beacon of Hope regains maximum, the roll's largest result. A
// Life Domain Cleric's Disciple of Life adds 2 plus the slot's level to each
// creature a slot spell heals, and its Blessed Healer then restores the same
// to the Cleric once, when a slot spell restored Hit Points to at least one
// other creature. A cast with no slot gets neither.
func healSpellRecipients(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, targets []game.CohortTarget, r *srd521.CohortCastReceipt, encounter *combat.Encounter, dice srd521.Dice, maximum int, each func(game.CohortTarget, *srd521.CohortResult) error) error {
	slot := 0
	if r.SlotsAfter < r.SlotsBefore {
		slot = r.SlotLevel
	}
	extra := srd521.DiscipleOfLifeBonus(sheet, slot)
	others := 0
	for _, t := range targets {
		total := r.Total
		beacon, err := game.BeaconOfHopeCastID(ctx, tx, campaignID, t.ID, r.TimeAfter)
		if err != nil {
			return err
		}
		if beacon != "" {
			total = maximum
		}
		entry, err := healCohortTarget(ctx, tx, campaignID, t, total+extra, encounter, dice)
		if err != nil {
			return err
		}
		if beacon != "" && !unhealed(entry.Outcome) {
			entry.Outcome += "; Beacon of Hope gives the maximum"
		}
		restored := entry.HPAfter != nil && entry.HPBefore != nil && *entry.HPAfter > *entry.HPBefore
		if t.Kind == "creature" {
			restored = t.HP < t.MaxHP && !unhealed(entry.Outcome)
		}
		if extra > 0 && restored {
			entry.Outcome += fmt.Sprintf("; Disciple of Life adds %d", extra)
		}
		if each != nil {
			if err := each(t, &entry); err != nil {
				return err
			}
		}
		r.Results = append(r.Results, entry)
		if restored && t.ID != pc.ID {
			others++
		}
	}
	if heal := srd521.BlessedHealerBonus(sheet, slot, others); heal > 0 {
		entry, err := healCohortTarget(ctx, tx, campaignID, game.CohortTarget{ID: pc.ID, Kind: "character", Name: pc.Name}, heal, encounter, dice)
		if err != nil {
			return err
		}
		entry.Outcome = fmt.Sprintf("Blessed Healer: %s", entry.Outcome)
		r.Results = append(r.Results, entry)
	}
	return nil
}

// duplicates reports an entry, <spell>[:option], that names a spell a Wish can duplicate
// and not one of the Wish's own uses.
func duplicates(entry string) bool {
	spell, _, _ := strings.Cut(entry, ":")
	return srd521.WishDuplicates(spell)
}

// PreviewSpellCohort prepares a spell cohort cast for the acting character for
// the TUI. Targets stay a separate explicit selection.
func (e *Engine) PreviewSpellCohort(ctx context.Context, campaignID uuid.UUID, entry string, slot int) (*game.ActionPreview, error) {
	if scroll, ok := strings.CutPrefix(entry, "scroll:"); ok {
		// A caster casts the scroll's spell, with the options after its ID.
		scroll, options := scroll[:min(len(scroll), 36)], scroll[min(len(scroll), 36):]
		id, err := uuid.Parse(scroll)
		if err != nil || slot != 0 || e.baseDB == nil {
			return nil, ErrActionRefresh
		}
		_, pc, err := e.actingSnapshot(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		spells, err := game.ReadItemSpells(ctx, e.baseDB, pc, id)
		if err != nil {
			return nil, err
		}
		if len(spells) > 0 {
			entry := spells[0].ID + options
			if spells[0].ID == srd521.WishSpell && duplicates(strings.TrimPrefix(options, ":")) {
				entry = options[1:]
			}
			prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, ItemID: id})
			if err != nil {
				return nil, err
			}
			return prepared.Preview, nil
		}
		if options != "" {
			return nil, ErrActionRefresh
		}
		prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll})
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	if spell, ok := strings.CutPrefix(entry, srd521.WishSpell+":"); ok && duplicates(spell) {
		// The caster's own Wish duplicates a spell: wish:<spell>[:option].
		if slot != 0 && slot != srd521.WishLevel {
			return nil, ErrActionRefresh
		}
		_, pc, err := e.actingSnapshot(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		source := game.OwnWish(pc)
		if source == uuid.Nil {
			source = game.WishSource
		}
		prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.SpellCast, EntryID: spell, ItemID: source})
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	if item, ok := strings.CutPrefix(entry, "item:"); ok {
		// A charged item casts one of its spells: item:<id>:<spell>[:option].
		item, spell, found := strings.Cut(item, ":")
		id, err := uuid.Parse(item)
		if err != nil || !found || spell == "" {
			return nil, ErrActionRefresh
		}
		prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.SpellCast, EntryID: spell, ItemID: id, SlotLevel: slot})
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	if wand, ok := strings.CutPrefix(entry, "wand:"); ok {
		if slot != 0 {
			return nil, ErrActionRefresh
		}
		id, n, found := strings.Cut(wand, ":")
		if !found || strings.Contains(id, ":") {
			return nil, ErrActionRefresh
		}
		prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.ItemUse, EntryID: id + ":missiles-" + n})
		if err != nil {
			return nil, err
		}
		return prepared.Preview, nil
	}
	return e.previewSpellFixture(ctx, campaignID, game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot},
		`jsonb_typeof(p.stats#>'{srd521,casting,spell_cohort}')='object'`, "/spell")
}

// confirmDivineSmite deals the smite's Radiant damage to the creature the
// player's open window names, then closes the window. The window must still be
// open: the hit, the target and the turn are the server's own record.
func confirmDivineSmite(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, target game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if encounter == nil || encounter.Status != "active" {
		return ErrActionRefresh
	}
	window := encounter.SmiteWindowOpen()
	if window == nil || window.TargetID != target.ID || !srd521.SmiteTriggerKind(window.Kind) {
		return ErrActionRefresh
	}
	creatureType, err := game.MagicCreatureType(ctx, tx, campaignID, target.ID, game.ChannelCreatureType(encounter, target.ID))
	if err != nil {
		return err
	}
	smite, err := srd521.ResolveDivineSmite(r.SlotLevel, creatureType, dice)
	if err != nil {
		return ErrActionRefresh
	}
	r.Dice, r.Total = smite.Dice, smite.Damage
	hp, taken, resisted, err := damageCreature(ctx, tx, campaignID, target.ID, srd521.DamagePart{Type: "radiant", Amount: smite.Damage}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(target.ID, hp)
	encounter.CloseSmite()
	outcome := fmt.Sprintf("takes %d radiant damage (%dd8)", taken, len(smite.Dice))
	if smite.TypeBonus {
		outcome += ", including the extra die against a " + smite.CreatureType
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome + srd521.ResistanceNote(resisted)})
	return nil
}

// chargeSeeking spends Seeking Spell's point once it rerolled a miss, and
// words the Metamagic the cast used. Only the spent counter changes, so the
// effects' own writes to the caster stay.
func chargeSeeking(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, m *game.CohortMetamagic, r *srd521.CohortCastReceipt) error {
	if m.Seeking {
		cost := m.Plan.Cost("seeking-spell")
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,sorcery_points_spent}',to_jsonb(COALESCE((stats#>>'{srd521,features,sorcery_points_spent}')::int,0)+$1)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, cost, pc.ID, campaignID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		m.Plan.PointsAfter -= cost
	}
	var used []string
	for _, c := range m.Plan.Charges {
		if c.Option == "seeking-spell" && !m.Seeking {
			continue
		}
		used = append(used, fmt.Sprintf("%s (%d)", c.Option, c.Points))
	}
	if len(used) == 0 {
		r.Reason += fmt.Sprintf(" Metamagic: Seeking Spell was not needed; Sorcery Points %d.", m.Plan.PointsAfter)
		return nil
	}
	r.Reason += fmt.Sprintf(" Metamagic: %s; Sorcery Points %d to %d.", strings.Join(used, ", "), m.Plan.PointsBefore, m.Plan.PointsAfter)
	return nil
}
