package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PreviewTravel prepares one hour of travel at pace for the acting character
// for the TUI. The destinations and their route facts come from the
// preview.
func (e *Engine) PreviewTravel(ctx context.Context, campaignID uuid.UUID, pace string) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaignID, game.ActionIntent{Kind: srd521.TravelHour, EntryID: pace})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// confirmTravel moves the actor along one prepared route and advances the
// campaign clock once, under the caller's locks and transaction. Durable
// expiries (Light, concentration) keep their absolute seconds; concentration
// that has ended by the arrival second is removed, as a wait or rest does.
func confirmTravel(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, request PreparedAction, sheet *srd521.CharacterSheet, dice srd521.Dice) (*srd521.TravelReceipt, error) {
	option := prepared.TravelOption(request.TargetID)
	if option == nil || pc.CurrentLocationID == nil {
		return nil, ErrActionRefresh
	}
	day, err := game.ReadTravelDay(pc.Stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	plan := option.Plan
	before := day.TravelledOn(prepared.Clock)
	burdenBefore := day.BurdenOn(prepared.Clock)
	after := prepared.Clock + plan.Seconds
	if prepared.TravelParty == nil && !game.SoloTravelWithinAllowance(day, prepared.Clock, plan.Seconds) {
		return nil, ErrActionRefresh
	}
	var check *srd521.CheckReceipt
	if option.Roll != nil {
		if option.CheckSheet != nil {
			sheet = option.CheckSheet
		}
		roll := *option.Roll
		roll.Tester = roll.Roller
		resolution, err := srd521.ResolveCheck(sheet, roll, srd521.Difficulty{Value: plan.CheckDC, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		public := resolution.PlayerReceipt()
		check = &public
	}
	var forageReceipt *srd521.ForageReceipt
	if option.Forage != nil {
		if check == nil {
			return nil, ErrActionRefresh
		}
		// Both outcomes exhaust this GM-declared opportunity. A fresh GM
		// declaration gets a fresh id. All changes share the travel tx.
		tag, err := tx.Exec(ctx, `UPDATE location_connections SET srd521_route=srd521_route-'forest_check'-'forage_rations'-'forage_declaration' WHERE id=$1 AND campaign_id=$2 AND srd521_route->>'forage_declaration'=$3`, option.RouteID, campaign, option.Forage.Declaration.String())
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		forageReceipt = &srd521.ForageReceipt{}
		if check.Outcome == "success" {
			_, err := tx.Exec(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,'Rations','misc','common',$3,jsonb_build_object('srd521_id','rations','srd521_acquisition',jsonb_build_object('kind','foraging','receipt',$4::text)))`, campaign, pc.ID, option.Forage.Rations, request.ActionID.String())
			if err != nil {
				return nil, err
			}
			forageReceipt.RationsGranted = option.Forage.Rations
		}
	}
	var from string
	if err := tx.QueryRow(ctx, `SELECT name FROM locations WHERE id=$1 AND campaign_id=$2`, *pc.CurrentLocationID, campaign).Scan(&from); err != nil {
		return nil, err
	}
	members := prepared.TravelMembers
	if prepared.TravelParty == nil {
		members = []game.TravelPartyMember{{Character: pc, Day: day}}
	}
	var expired *srd521.Concentration
	var ownSaves []srd521.ExtendedTravelSave
	dayAfter := before + plan.Seconds
	burdenAfter := burdenBefore + plan.Seconds
	ownAltitudeMultiplier := 0
	for _, member := range members {
		m := member.Character
		spent := member.Day.TravelledOn(prepared.Clock)
		if m.CurrentLocationID == nil || *m.CurrentLocationID != *pc.CurrentLocationID {
			return nil, ErrActionRefresh
		}
		next := &srd521.TravelDay{Day: prepared.Clock/86400 + 1, Seconds: spent + plan.Seconds}
		var altitude *game.AltitudeResidence
		if prepared.TravelParty == nil {
			split := game.SoloTravelSplitsMidnight(prepared.Clock, plan.Seconds)
			if !split && next.Seconds > srd521.TravelDaySeconds {
				return nil, ErrActionRefresh
			}
			// If a previously enrolled actor leaves the party, retain the
			// private history rather than overwriting it with a legacy row.
			if split || member.Day != nil && (len(member.Day.Previous) > 0 || len(member.Day.Saves) > 0 || member.Day.AltitudeSeconds > 0) {
				var pending []srd521.TravelBoundary
				next, pending, err = srd521.AdvanceTravel(member.Day, prepared.Clock, plan.Seconds)
				if err != nil || len(pending) != 0 || next.Validate() != nil {
					return nil, ErrActionRefresh
				}
				dayAfter = next.TravelledOn(after)
				burdenAfter = next.BurdenOn(after)
			}
		} else {
			var advance *game.TravelAdvance
			for i := range option.Advances {
				if option.Advances[i].Actor == m.ID {
					advance = &option.Advances[i]
					break
				}
			}
			if advance == nil || advance.Next == nil {
				return nil, ErrActionRefresh
			}
			next = advance.Next
			altitude = advance.Altitude
			if m.ID == pc.ID && altitude != nil {
				ownAltitudeMultiplier = advance.Multiplier
			}
			for _, pending := range advance.Saves {
				b := pending.Boundary
				check := pending.Check
				check.Saver, check.SaveAgainst = m.ID.String(), "a long day of travel"
				resolution, err := srd521.ResolveCheck(pending.Sheet, check, srd521.Difficulty{Value: b.DC, PlayerKnown: true, OutcomeKnown: true}, dice)
				if err != nil {
					return nil, err
				}
				save := srd521.ExtendedTravelSave{TravelBoundary: b, Check: resolution.PlayerReceipt()}
				if !resolution.Success() {
					gain := srd521.ExhaustionLevel{ID: fmt.Sprintf("extended-travel:%s:%d:%d", m.ID, b.Day, b.Hour), Source: srd521.ExtendedTravelSource}
					save.Exhaustion, err = GainExhaustion(ctx, tx, campaign, m.ID, nil, gain, b.At)
					if err != nil {
						return nil, err
					}
					if save.Exhaustion.Replay || save.Exhaustion.Died {
						return nil, ErrActionRefresh
					}
				}
				if err := next.AttachTravelSave(save); err != nil {
					return nil, err
				}
				if m.ID == pc.ID {
					ownSaves = append(ownSaves, save)
				}
			}
			if err := next.Validate(); err != nil {
				return nil, err
			}
			if m.ID == pc.ID {
				dayAfter = next.TravelledOn(after)
				burdenAfter = next.BurdenOn(after)
			}
		}
		record, err := json.Marshal(next)
		if err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET current_location_id=$1,stats=jsonb_set(jsonb_set(stats - ARRAY['srd521_story_here','srd521_mage_hand','srd521_mage_hand_ruling','srd521_dancing_lights','srd521_dancing_lights_offset','srd521_dancing_lights_ruling'],'{srd521_travel}',$2::jsonb),'{srd521_travel_visits}',COALESCE(stats->'srd521_travel_visits','{}'::jsonb) || jsonb_build_object($1::uuid::text,true)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4 AND current_location_id=$5`, option.ToID, record, m.ID, campaign, *pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		if err := game.LeaveWalls(ctx, tx, campaign, m.ID); err != nil {
			return nil, err
		}
		if altitude != nil {
			// The location trigger cleared the prior record. Only this
			// actual same-altitude route may carry its continuous proof.
			arrival := *altitude
			arrival.Location = option.ToID
			raw, err := json.Marshal(arrival)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_altitude_residence}',$1::jsonb) WHERE id=$2 AND campaign_id=$3 AND current_location_id=$4`, raw, m.ID, campaign, option.ToID); err != nil {
				return nil, err
			}
		}
		var envelope struct {
			Build srd521.Build `json:"srd521"`
		}
		if err := json.Unmarshal(m.Stats, &envelope); err != nil {
			return nil, err
		}
		if c := envelope.Build.Casting; c != nil && c.Concentration != nil && c.Concentration.ExpiresAt <= after {
			if m.ID == pc.ID {
				expired = c.Concentration
			}
			c.Concentration = nil
			if err := saveCaster(ctx, tx, campaign, m.ID, &envelope.Build, m.HP); err != nil {
				return nil, err
			}
		}
	}
	if plan.Mounted {
		if prepared.TravelParty == nil || len(prepared.TravelMounts) != len(members) || plan.Seconds != 3600 {
			return nil, ErrActionRefresh
		}
		for _, b := range prepared.TravelMounts {
			if b.RestID == nil || b.RestEnd == nil {
				return nil, ErrActionRefresh
			}
			// The physically bound living mount arrives with its rider. The actual
			// rest event remains historical, while its active proof is consumed once.
			tag, err := tx.Exec(ctx, `UPDATE npcs SET location_id=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND location_id=$4 AND alive AND hp>0`, option.ToID, b.Horse, campaign, *pc.CurrentLocationID)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrActionRefresh
			}
			tag, err = tx.Exec(ctx, `UPDATE srd521_travel_mount_bindings SET revision=$1,last_rest_id=NULL,last_rest_end=NULL WHERE id=$2 AND campaign_id=$3 AND actor_id=$4 AND revision=$5 AND last_rest_id=$6 AND last_rest_end=$7`, uuid.New(), b.ID, campaign, b.Actor, b.Revision, *b.RestID, *b.RestEnd)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, ErrActionRefresh
			}
			// Private immutable source use receipt: no hidden mount IDs in public route history.
			used := map[string]any{"kind": "mounted-use", "binding_id": b.ID, "horse_id": b.Horse, "spent_rest_id": *b.RestID, "travel_action_id": request.ActionID, "from_location_id": *pc.CurrentLocationID, "to_location_id": option.ToID, "time_before": prepared.Clock, "time_after": after}
			raw, err := json.Marshal(used)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO srd521_travel_mount_events(event_id,campaign_id,actor_id,request_hash,receipt) VALUES($1,$2,$3,$4,$5)`, uuid.New(), campaign, b.Actor, "mounted-use:"+request.ActionID.String()+":"+b.RestID.String(), raw); err != nil {
				return nil, err
			}
		}
	}
	if party := prepared.TravelParty; party != nil {
		tag, err := tx.Exec(ctx, `UPDATE srd521_travel_parties SET location_id=$1,revision=$2 WHERE campaign_id=$3 AND location_id=$4 AND revision=$5`, option.ToID, uuid.New(), campaign, party.Location, party.Revision)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE locations SET player_visited=true,player_known=true,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, option.ToID, campaign); err != nil {
		return nil, err
	}
	if err := saveSpellClock(ctx, tx, campaign, after); err != nil {
		return nil, err
	}
	travellers := make([]uuid.UUID, len(members))
	for i, m := range members {
		travellers[i] = m.Character.ID
	}
	if err := game.MoveSummons(ctx, tx, campaign, *pc.CurrentLocationID, option.ToID, travellers); err != nil {
		return nil, err
	}
	receipt := &srd521.TravelReceipt{Check: check, RulesVersion: "srd-5.2.1", Kind: srd521.TravelHour, RouteID: option.RouteID.String(), FromID: pc.CurrentLocationID.String(), From: from, ToID: option.ToID.String(), To: option.To, Plan: *plan, TimeBefore: prepared.Clock, TimeAfter: after, DayTravelBefore: before, DayTravelAfter: dayAfter, SourceIDs: srd521.TravelSourceIDs()}
	receipt.Foraging = forageReceipt
	if plan.Mounted {
		receipt.MountedMountCount = len(prepared.TravelMounts)
		receipt.SourceIDs = append(receipt.SourceIDs, game.MountSource, game.MountRestSource, srd521.RidingHorseID)
	}
	receipt.Expired = expired
	if plan.AltitudeFeet != nil {
		receipt.AltitudeMultiplier = ownAltitudeMultiplier
		receipt.DayBurdenBefore = burdenBefore
		receipt.DayBurdenAfter = burdenAfter
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.HighAltitudeSource)
	} else if day != nil && day.AltitudeSeconds > 0 {
		receipt.DayBurdenBefore = burdenBefore
		receipt.DayBurdenAfter = burdenAfter
	}
	if plan.SpecialHours != 0 {
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.SpecialTravelSource, srd521.RidingHorseID, "srd-5.2.1:character/feature/druid/wild-shape")
		if plan.TerrainException {
			receipt.SourceIDs = append(receipt.SourceIDs, srd521.SourceID(srd521.FreedomOfMovementSpell))
		}
	}
	receipt.ExtendedTravel = option.Extended
	receipt.ExtendedSaves = ownSaves
	if option.Extended {
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.ExtendedTravelSource)
	}
	if forageReceipt != nil {
		receipt.SourceIDs = append(receipt.SourceIDs, srd521.PCCarrySource, srd521.EquipmentIdentityForSlug("rations"))
	}
	road := "no road"
	if plan.GoodRoad {
		road = "a good road"
	}
	receipt.Reason = fmt.Sprintf("Travelled %.2f miles from %s to %s at a %s pace (%s terrain, %s): %d min %02d s; campaign time advanced once. Pace effect while travelling: %s. ", float64(plan.DistanceFeet)/5280, from, option.To, plan.Pace, plan.Terrain, road, plan.Seconds/60, plan.Seconds%60, strings.Join(plan.Effects, "; "))
	if receipt.AltitudeMultiplier > 0 {
		receipt.Reason += fmt.Sprintf("Declared elevation %d feet: your altitude burden was %d times actual travel duration (%d minutes charged). ", *plan.AltitudeFeet, receipt.AltitudeMultiplier, plan.Seconds*receipt.AltitudeMultiplier/60)
	}
	if plan.SpecialHours != 0 {
		receipt.Reason += fmt.Sprintf("Sustained Speed %d feet, %.1f mph normal rate; exact %d-hour leg. ", plan.SpecialSpeed, plan.SpecialMPH, plan.SpecialHours)
		if plan.TerrainException {
			receipt.Reason += "Difficult Terrain did not slow this leg. "
		}
		if slices.ContainsFunc(prepared.TravelMembers, func(m game.TravelPartyMember) bool {
			return m.Character.ID == pc.ID && m.Special != nil && m.Special.EndsAt == after
		}) {
			receipt.Reason += "Your Wild Shape ended upon arrival. "
		}
	}
	if plan.Mounted {
		receipt.Reason += fmt.Sprintf("All %d actual living mounts moved with their riders and spent their completed rest proof; another increased pace hour requires actual mount rest. ", receipt.MountedMountCount)
	}
	if prepared.TravelParty != nil {
		receipt.Reason += fmt.Sprintf("All %d enrolled travellers moved together. ", len(members))
	}
	if check != nil {
		ability := "Wisdom"
		if check.Ability == "dexterity" {
			ability = "Dexterity"
		}
		receipt.Reason += fmt.Sprintf("%s, %s (%s) %d against DC %d, %s.", plan.CheckLabel, ability, check.Skill, check.Total, plan.CheckDC, check.Outcome)
	} else if option.Extended {
		receipt.Reason += "No declared departure check."
	} else {
		receipt.Reason += "No checks were made during the segment."
	}
	if option.Extended {
		if len(ownSaves) == 0 {
			receipt.Reason += " Your travel time did not reach an extra-hour saving throw this segment."
		}
		for _, s := range ownSaves {
			receipt.Reason += fmt.Sprintf(" Your travel hour %d Constitution save: %d against DC %d, %s.", s.Hour, s.Check.Total, s.DC, s.Check.Outcome)
			if s.Exhaustion != nil {
				receipt.Reason += fmt.Sprintf(" Exhaustion %d → %d.", s.Exhaustion.Before, s.Exhaustion.After)
			}
		}
		receipt.Reason += " Other enrolled travellers' individual save receipts are private."
	}
	if receipt.Expired != nil {
		receipt.Reason += " " + receipt.Expired.ExpiryNote()
	}
	if forageReceipt != nil {
		if forageReceipt.RationsGranted > 0 {
			receipt.Reason += fmt.Sprintf(" Foraging granted %d ration units.", forageReceipt.RationsGranted)
		} else {
			receipt.Reason += " No ration yield found."
		}
	}
	return receipt, nil
}
