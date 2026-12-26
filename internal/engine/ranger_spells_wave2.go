package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmWave2 commits the second wave of Ranger spells' effects in the cast's
// transaction. Their effects on the caster's saved state (the flame, a
// concentration's recipients) are already in the caster's saved build.
func confirmWave2(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	plan := prepared.Cohort
	spell, first := plan.Spell, targets[0]
	result := func(t game.CohortTarget, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch spell.ID {
	case srd521.DruidcraftSpell:
		outcome, ok := srd521.DruidcraftOutcome(plan.Choice, plan.Weather)
		if !ok {
			return ErrActionRefresh
		}
		result(first, outcome)
	case srd521.ElementalismSpell:
		outcome, ok := srd521.ElementalismOutcome(plan.Choice)
		if !ok {
			return ErrActionRefresh
		}
		result(first, outcome)
	case srd521.ProduceFlameSpell:
		switch plan.Choice {
		case "":
			result(first, "a flame appears in your hand for 10 minutes, shedding "+srd521.FlameLight+". Casting it again ends it; you can dismiss it with no action")
		case srd521.CohortExtinguish:
			result(first, "your flame is dismissed")
		case srd521.FlameAttack:
			_, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, first, encounter, request, r, dice)
			return err
		default:
			return ErrActionRefresh
		}
	case srd521.ProtectionFromEnergySpell:
		result(first, fmt.Sprintf("has Resistance to %s damage for up to 1 hour", plan.Choice))
	case srd521.AnimalMessengerSpell:
		return confirmMessenger(ctx, tx, campaignID, pc, sheet, plan, first, request, r, dice)
	case srd521.MeldStoneSpell:
		return confirmMeld(ctx, tx, campaignID, pc, plan, first, encounter, request, r, dice)
	case srd521.PlantGrowthSpell:
		return confirmPlantGrowth(ctx, tx, campaignID, pc, plan, targets, request, r)
	case srd521.SpeakWithPlantsSpell:
		if srd521.PlantTerrainChoice(plan.Choice) {
			return confirmPlantTerrain(ctx, tx, campaignID, pc, plan, targets, r)
		}
		if pc.CurrentLocationID != nil {
			speech := srd521.PlantSpeech{CastID: request.ActionID.String(), LocationID: pc.CurrentLocationID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.PlantSpeechSeconds}
			if err := savePlantSpeech(ctx, tx, campaignID, pc.ID, speech); err != nil {
				return err
			}
		}
		outcome := "the plants in a 30-foot Emanation around you can talk with you for 10 minutes; they follow simple commands and cannot move or uproot, and they tell nothing of the past day"
		if len(plan.PlantEvents) > 0 {
			outcome = "the plants in a 30-foot Emanation around you can talk with you for 10 minutes; they follow simple commands and cannot move or uproot. From the past day they tell:"
			for _, e := range plan.PlantEvents {
				outcome += fmt.Sprintf(" %d hours ago, %s;", e.HoursAgo, e.Event)
			}
			outcome = strings.TrimSuffix(outcome, ";")
		}
		result(first, outcome)
	case srd521.LocateAnimalsOrPlants:
		label := "The closest " + srd521.LocateKind(plan.Choice)
		if plan.Found == nil {
			r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: "none is sensed within 5 miles"})
			break
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: fmt.Sprintf("is %d feet away, to the %s", plan.Found.DistanceFeet, plan.Found.Direction)})
	default:
		return ErrActionRefresh
	}
	return nil
}

// confirmPlantGrowth saves the overgrown areas the caster chose, or the crops
// an 8-hour casting enriched.
func confirmPlantGrowth(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	location := pc.CurrentLocationID.String()
	var stored struct {
		Overgrowth []srd521.Overgrowth   `json:"srd521_overgrowth"`
		Crops      []srd521.EnrichedCrop `json:"srd521_enriched_crops"`
	}
	if err := json.Unmarshal(pc.Stats, &stored); err != nil {
		return err
	}
	key, value := srd521.OvergrowthKey, any(nil)
	if plan.Choice == srd521.PlantEnrichment {
		crops := stored.Crops
		for _, c := range plan.Plants.Crops {
			var fresh bool
			crops, fresh = srd521.Enrich(crops, request.ActionID.String(), c.ID.String(), location, c.Name, c.Pounds, r.TimeAfter)
			outcome := "was already enriched this year and gains nothing more"
			if fresh {
				outcome = fmt.Sprintf("is enriched for 365 days: a harvest yields %d pounds of food in place of %d", c.Pounds*srd521.EnrichedHarvest, c.Pounds)
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: c.ID.String(), Target: c.Name, Outcome: outcome})
		}
		key, value = srd521.EnrichedKey, crops
	} else {
		grown := srd521.Overgrowth{CastID: request.ActionID.String(), LocationID: location}
		for _, t := range targets {
			grown.Areas, grown.Names = append(grown.Areas, t.ID.String()), append(grown.Names, t.Name)
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "grows thick: each foot through it costs 4 feet of movement"})
		}
		value = append(stored.Overgrowth, grown)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1]::text[],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, key, string(encoded), pc.ID, campaignID)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return err
}

// confirmMeld merges the caster with its stone, steps it out, or throws it
// out of a ruined one.
func confirmMeld(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, self game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: self.ID.String(), Target: self.Name, Outcome: outcome})
	}
	if plan.Stone == nil || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	if !srd521.MeldChoice(plan.Choice) {
		merged, err := json.Marshal(srd521.MeldedStone{CastID: request.ActionID.String(), LocationID: pc.CurrentLocationID.String(), StoneID: plan.Stone.ID.String(), Name: plan.Stone.Name, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.MeldSeconds})
		if err != nil {
			return err
		}
		result("merges with " + plan.Stone.Name + " for up to 8 hours, unseen by nonmagical senses")
		_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1]::text[],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.MeldedKey, string(merged), pc.ID, campaignID)
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-$1::text,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, srd521.MeldedKey, pc.ID, campaignID); err != nil {
		return err
	}
	if plan.Choice == srd521.MeldLeave {
		result("steps out of " + plan.Stone.Name + " where it entered; the spell ends")
		return nil
	}
	count, total := srd521.StoneExpulsion(plan.Stone.State, plan.Stone.Fits)
	rolled := ""
	if count > 0 {
		faces := make([]string, 0, count)
		for range count {
			face := dice.Intn(6) + 1
			total += face
			faces = append(faces, strconv.Itoa(face))
		}
		rolled = fmt.Sprintf(" (6d6: %s)", strings.Join(faces, ", "))
	}
	var follows *combat.Encounter
	if activeEncounter(encounter) {
		follows = encounter
	}
	if _, err := damagePlayer(ctx, tx, campaignID, pc.ID, srd521.DamagePart{Type: "force", Amount: total}, false, srd521.MeldStoneSpell+":"+request.ActionID.String(), follows, dice); err != nil {
		return err
	}
	prone := srd521.ConditionInstance{ID: "meld-into-stone:" + request.ActionID.String(), Condition: srd521.ConditionProne, Source: srd521.SourceID(srd521.MeldStoneSpell)}
	if actor := encounterActor(follows, pc.ID); actor != nil {
		if !actor.IsProne() {
			after, err := actor.WithInstance(prone)
			if err != nil {
				return err
			}
			actor.Conditions = after
		}
	} else {
		var stats []byte
		if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID).Scan(&stats); err != nil {
			return err
		}
		conditions, err := srd521.DecodeConditions(stats)
		if err != nil {
			return err
		}
		if !conditions.IsProne() {
			if conditions, err = conditions.WithInstance(prone); err != nil {
				return err
			}
			if err := saveConditions(ctx, tx, campaignID, pc.ID, conditions); err != nil {
				return err
			}
		}
	}
	result(fmt.Sprintf("is expelled from %s into %s and lands Prone, taking %d Force damage%s", plan.Stone.Name, plan.Stone.Exit, total, rolled))
	return nil
}

// confirmMessenger sends a Beast that fails its save on its errand, or settles
// the journeys that have ended.
func confirmMessenger(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Messenger == nil {
		return ErrActionRefresh
	}
	journeys := game.ReadMessengers(pc.Stats)
	move := func(beast, location string) error {
		_, err := tx.Exec(ctx, `UPDATE npcs SET location_id=NULLIF($1,'')::uuid,updated_at=clock_timestamp() WHERE id=$2::uuid AND campaign_id=$3`, location, beast, campaignID)
		return err
	}
	save := func() error {
		encoded, err := json.Marshal(journeys)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1]::text[],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.MessengersKey, string(encoded), pc.ID, campaignID)
		return err
	}
	if plan.Choice == srd521.MessengerJourney {
		for _, s := range plan.Messenger.Settled {
			i := slices.IndexFunc(journeys, func(j srd521.Messenger) bool { return j.CastID == s.Journey.CastID })
			if i < 0 {
				return ErrActionRefresh
			}
			journeys[i].Status = s.Status
			// The caster learns where the Beast is bound, never who heard it.
			location, outcome := s.Journey.DestinationID, "has reached "+s.Journey.Destination+"; you aren't told who heard it"
			if s.Status == srd521.MessengerLost {
				location, outcome = s.Journey.OriginID, "loses the message as the spell ends, and returns to where you cast it"
			} else if _, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_messenger_heard}',jsonb_build_object('cast_id',$1::text,'message',$2::text)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, s.Journey.CastID, s.Journey.Message, s.Recipient, campaignID); err != nil {
				return err
			}
			if err := move(s.Journey.BeastID, location); err != nil {
				return err
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: s.Journey.BeastID, Target: s.Journey.Beast, Outcome: outcome})
		}
		return save()
	}
	i := slices.IndexFunc(plan.Messenger.Beasts, func(b game.MessengerBeast) bool { return b.ID == first.ID })
	if i < 0 {
		return ErrActionRefresh
	}
	beast := plan.Messenger.Beasts[i]
	// A Beast above Challenge Rating 0 succeeds without a roll the caster sees.
	accepted := false
	if beast.ChallengeRating == 0 {
		accepted = dice.Intn(20)+1+beast.Save < srd521.SpellSaveDC(sheet)
	}
	outcome := "succeeds on its Charisma saving throw; no message is sent"
	if accepted {
		errand := plan.Messenger.Errand
		errand.CastID, errand.BeastID, errand.Beast, errand.Flies = request.ActionID.String(), first.ID.String(), first.Name, beast.Flies
		errand.StartedAt, errand.ExpiresAt = r.TimeAfter, r.TimeAfter+srd521.MessengerSeconds(r.SlotLevel)
		journeys = append(journeys, errand)
		if err := move(errand.BeastID, ""); err != nil {
			return err
		}
		if err := save(); err != nil {
			return err
		}
		outcome = "fails its Charisma saving throw and sets off for " + errand.Destination + " with your message"
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: first.ID.String(), Target: first.Name, Outcome: outcome})
	return nil
}

func savePlantSpeech(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, speech srd521.PlantSpeech) error {
	encoded, err := json.Marshal(speech)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$1]::text[],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.PlantSpeechKey, string(encoded), actorID, campaignID)
	return err
}

// confirmPlantTerrain parts or tangles the chosen plants for as long as the
// live Speak with Plants lasts.
func confirmPlantTerrain(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, r *srd521.CohortCastReceipt) error {
	if plan.Speech == nil {
		return ErrActionRefresh
	}
	speech := *plan.Speech
	for _, t := range targets {
		id := t.ID.String()
		// The later request replaces the earlier one for the same plants.
		speech.Parted = slices.DeleteFunc(slices.Clone(speech.Parted), func(v string) bool { return v == id })
		speech.Tangled = slices.DeleteFunc(slices.Clone(speech.Tangled), func(v string) bool { return v == id })
		outcome := "tangle into Difficult Terrain until the spell ends"
		if plan.Choice == srd521.PlantsPart {
			speech.Parted, outcome = append(speech.Parted, id), "part, and the ground is ordinary until the spell ends"
		} else {
			speech.Tangled = append(speech.Tangled, id)
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: id, Target: t.Name, Outcome: outcome})
	}
	return savePlantSpeech(ctx, tx, campaignID, pc.ID, speech)
}
