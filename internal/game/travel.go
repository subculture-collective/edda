package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// TravelOption is one known destination reached by one connection from the
// actor's location, with the plan derived from its declared route facts.
type TravelOption struct {
	Forage     *ForagePlan `json:"-"`
	Roll       *srd521.Check
	CheckBonus int
	CheckSheet *srd521.CharacterSheet `json:"-"`
	Advances   []TravelAdvance        `json:"-"`
	Extended   bool                   `json:"-"`
	RouteID    uuid.UUID
	ToID       uuid.UUID
	To         string
	Plan       *srd521.TravelPlan
	Reason     string
}

// TravelOption returns only an available destination in this snapshot.
func (s *StoredAction) TravelOption(id uuid.UUID) *TravelOption {
	for i := range s.Travel {
		if s.Travel[i].ToID == id && s.Travel[i].Reason == "" && s.Travel[i].Plan != nil {
			return &s.Travel[i]
		}
	}
	return nil
}

// ReadTravelDay reads stats.srd521_travel. A missing record is no travel yet;
// a malformed one fails closed.
func ReadTravelDay(stats []byte) (*srd521.TravelDay, error) {
	var envelope struct {
		Travel *srd521.TravelDay `json:"srd521_travel"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	if t := envelope.Travel; t != nil && t.Validate() != nil {
		return nil, errors.New("invalid travel record")
	}
	return envelope.Travel, nil
}

type travelRow struct {
	RouteID uuid.UUID
	ToID    uuid.UUID
	To      string
	Facts   []byte
}

// readTravelRoutes lists connections from the actor's location to locations
// the player knows or has visited. Unknown destinations are never listed.
func readTravelRoutes(ctx context.Context, database statedb.DBTX, campaign, from uuid.UUID, lock bool) ([]travelRow, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE OF lc"
	}
	rows, err := database.Query(ctx, `SELECT lc.id,l.id,l.name,lc.srd521_route FROM location_connections lc JOIN locations l ON l.campaign_id=lc.campaign_id AND l.id=CASE WHEN lc.from_location_id=$2 THEN lc.to_location_id ELSE lc.from_location_id END WHERE lc.campaign_id=$1 AND (lc.from_location_id=$2 OR (lc.bidirectional AND lc.to_location_id=$2)) AND l.id<>$2 AND (l.player_known OR l.player_visited) ORDER BY l.id,lc.id`+locking, dbutil.ToPgtype(campaign), dbutil.ToPgtype(from))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []travelRow{}
	for rows.Next() {
		var row travelRow
		if err := rows.Scan(&row.RouteID, &row.ToID, &row.To, &row.Facts); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func travelLabel(option TravelOption) string {
	plan := option.Plan
	if plan == nil {
		return option.To
	}
	road := "no road"
	if plan.GoodRoad {
		road = "good road"
	}
	label := fmt.Sprintf("%s: %s (%d feet), %s, %s; maximum pace %s", option.To, travelMiles(plan.DistanceFeet), plan.DistanceFeet, plan.Terrain, road, plan.MaximumPace)
	if option.Reason == "" {
		label += fmt.Sprintf("; %s at a %s pace", travelDuration(plan.Seconds), plan.Pace)
	}
	if plan.AltitudeFeet != nil {
		label += fmt.Sprintf("; declared elevation %d feet", *plan.AltitudeFeet)
	}
	if plan.Scale != "" {
		label += fmt.Sprintf("; exact %s scale", plan.Scale)
	}
	if plan.Mounted {
		label += "; exact doubled mounted distance"
	}
	if plan.SpecialHours != 0 {
		label += fmt.Sprintf("; sustained Speed %d feet, %.1f mph normal rate; %d-hour leg", plan.SpecialSpeed, plan.SpecialMPH, plan.SpecialHours)
		if plan.TerrainException {
			label += "; full-leg Difficult Terrain exception"
		}
	}
	if option.Forage != nil {
		label += fmt.Sprintf(". Declared foraging yield: %d ration units if successful, within known carrying capacity.", option.Forage.Rations)
	}
	if option.Roll != nil {
		ability := "Wisdom"
		if option.Roll.Ability == "dexterity" {
			ability = "Dexterity"
		}
		label += fmt.Sprintf(". %s, %s (%s) %+d against DC %d", plan.CheckLabel, ability, plan.CheckSkill, option.CheckBonus, plan.CheckDC)
		if plan.Scale != "" {
			modifier := "no pace modifier"
			if option.Roll.Advantage {
				modifier = "pace Advantage"
			}
			if option.Roll.Disadvantage {
				modifier = "pace Disadvantage"
			}
			label += "; " + modifier + " before other applicable circumstances"
		}
		if option.Roll.Precipitation != "" {
			label += "; " + option.Roll.Precipitation + " imposes Disadvantage"
		}
		if option.Roll.Guidance != "" {
			label += " plus Guidance"
		}
		if option.Roll.Enhanced != "" {
			label += " with Enhance Ability"
		}
	}
	return label
}

func travelMiles(feet int) string {
	return fmt.Sprintf("%.2f miles", float64(feet)/5280)
}

func travelDuration(seconds int) string {
	return fmt.Sprintf("%d min %02d s", seconds/60, seconds%60)
}

// SoloTravelSplitsMidnight reports whether an ordinary solo leg reaches
// the next calendar day, independently of the traveler's earlier ledger.
func SoloTravelSplitsMidnight(now, seconds int) bool {
	return now/srd521.TravelCalendarSeconds != (now+seconds)/srd521.TravelCalendarSeconds
}

// SoloTravelWithinAllowance preserves the ordinary eight-hour cap. A solo
// boundary crossing charges only its departure portion to that day.
func SoloTravelWithinAllowance(day *srd521.TravelDay, now, seconds int) bool {
	if seconds <= 0 || seconds > 3600 {
		return false // Only ordinary at-most-one-hour legs are supported solo.
	}
	if SoloTravelSplitsMidnight(now, seconds) {
		beforeMidnight := srd521.TravelCalendarSeconds - now%srd521.TravelCalendarSeconds
		return day.BurdenOn(now)+beforeMidnight <= srd521.TravelDaySeconds &&
			seconds-beforeMidnight <= srd521.TravelDaySeconds
	}
	return day.BurdenOn(now)+seconds <= srd521.TravelDaySeconds
}

const travelDaySettlementReason = "Ask the GM to settle the tracked day before this route crosses midnight."

// travelDaySettlementRequired anticipates a campaign-day rollover under the
// protected food and water guards. Same-day writes are outside this preview
// check. The database remains authoritative at confirmation; this exposes no
// character identity, intake, or private receipt.
func travelDaySettlementRequired(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, departureDay, arrivalDay int) (bool, error) {
	var blocked bool
	err := db.QueryRow(ctx, `SELECT EXISTS (
	  SELECT 1 FROM player_characters p
	  CROSS JOIN (VALUES ('srd521_nutrition'),('srd521_water')) AS rules(state_key)
	  WHERE p.campaign_id=$1 AND p.status='active'
	    AND p.stats ? rules.state_key
	    AND COALESCE(p.stats#>>'{srd521_death_saves,dead}','false')<>'true'
	    AND (
	      $2::int<>$3::int+1
	      OR COALESCE(p.stats#>>ARRAY[rules.state_key,'last_day'],'')<>($2::int-1)::text
	      OR NOT EXISTS (
	        SELECT 1 FROM session_logs l
	        WHERE l.campaign_id=p.campaign_id AND l.input_type='meta'
	          AND l.tool_calls->0->>'Tool'='gm_nutrition_day'
	          AND l.tool_calls->0->'Arguments'->>'actor_id'=p.id::text
	          AND l.tool_calls->0->'Arguments'->>'day'=($2::int-1)::text
	          AND l.tool_calls->0->'Arguments'->>'closure_id'=p.stats#>>ARRAY[rules.state_key,'last_closure']
	      )
	    )
	)`, campaign, arrivalDay, departureDay).Scan(&blocked)
	return blocked, err
}

func prepareTravel(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Options = false, nil, []string{}
	p.Reason = "Choose a fast, normal or slow pace for one hour of travel."
	if strings.HasPrefix(intent.EntryID, "mounted:") {
		p.Reason = "Choose a pace for the explicitly enrolled mounted hour."
	}
	if strings.HasPrefix(intent.EntryID, "special:") {
		p.Reason = "Choose a pace for a declared sustained special movement leg."
	}
	if strings.HasPrefix(intent.EntryID, "extended:") {
		p.Reason = "Choose a pace for the explicitly enrolled Extended Travel route."
	}
	if strings.HasPrefix(intent.EntryID, "scaled:") {
		p.Reason = "Choose a fast, normal or slow pace for an explicitly scaled enrolled route."
	}
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Load != nil || intent.Craft != nil {
		return result, nil
	}
	if pc.CurrentLocationID == nil {
		p.Reason = "Travel needs a current location."
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	if held, err := EnclosedRefusal(ctx, database, campaign.ID, pc.ID, result.Clock); err != nil || held != "" {
		p.Reason = held
		return result, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	rows, err := readTravelRoutes(ctx, database, campaign.ID, *pc.CurrentLocationID, lock)
	if err != nil {
		return nil, err
	}

	if (encounter == nil || encounter.Status != "active") && slices.Contains(srd521.TravelPaces, intent.EntryID) && localRouteActor(campaign, pc) {
		party, err := ReadTravelParty(ctx, database, campaign.ID, lock)
		if err != nil {
			return nil, err
		}
		if party == nil {
			owned, err := readLocalRouteEdges(ctx, database, campaign, pc, lock)
			if err != nil {
				return nil, err
			}
			rows = append(rows, owned...)
		}
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, intent, result.Clock, encounter, rows})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("travel-v1:%x", sha256.Sum256(encoded))
	if encounter != nil && encounter.Status == "active" {
		p.Reason = "Travel is unavailable during an encounter."
		return result, nil
	}
	if _, pending, _ := readDeclaredFall(pc.Stats); pending {
		p.Reason = "Resolve the declared fall before travelling."
		return result, nil
	}
	if ReadConditions(pc.Stats).IsProne() {
		p.Reason = "Stand up from Prone before travelling."
		return result, nil
	}
	party, err := ReadTravelParty(ctx, database, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	if party != nil && slices.Contains(party.Members, pc.ID) {
		if party.Location != *pc.CurrentLocationID {
			p.Reason = "Refresh the enrolled party ruling."
			return result, nil
		}
		members, reason, err := ReadPartyMembers(ctx, database, campaign, party, result.Clock, lock)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			p.Reason = reason
			return result, nil
		}
		result.TravelParty, result.TravelMembers = party, members
		raw, err := json.Marshal([]any{p.ExpectedRevision, party, members})
		if err != nil {
			return nil, err
		}
		p.ExpectedRevision = fmt.Sprintf("party-v1:%x", sha256.Sum256(raw))
	}
	mounted := strings.HasPrefix(intent.EntryID, "mounted:")
	special := strings.HasPrefix(intent.EntryID, "special:")
	extended := strings.HasPrefix(intent.EntryID, "extended:")
	scaled := strings.HasPrefix(intent.EntryID, "scaled:")
	pace := intent.EntryID
	switch {
	case mounted:
		pace = strings.TrimPrefix(pace, "mounted:")
	case special:
		pace = strings.TrimPrefix(pace, "special:")
	case extended:
		pace = strings.TrimPrefix(pace, "extended:")
	case scaled:
		pace = strings.TrimPrefix(pace, "scaled:")
	}
	if special && result.TravelParty == nil {
		p.Reason = "Special movement requires an explicitly enrolled walking party."
		return result, nil
	}
	for _, member := range result.TravelMembers {
		if special && (member.Special == nil || member.Current <= 30) {
			p.Reason = "Every enrolled traveller needs a supported sustained high-Speed source."
			return result, nil
		}
		if !special && member.Special != nil {
			p.Reason = "This party's sustained movement requires the separate Special movement travel action."
			return result, nil
		}
	}
	if extended && strings.HasPrefix(strings.TrimPrefix(intent.EntryID, "extended:"), "scaled:") {
		p.Reason = "Extended Travel uses ordinary routes of at most one hour."
		return result, nil
	}
	if extended && result.TravelParty == nil {
		p.Reason = "Extended Travel requires an explicitly enrolled walking party."
		return result, nil
	}
	if scaled && result.TravelParty == nil {
		p.Reason = "Exact minute, hour and day scale require an explicitly enrolled walking travel party."
		return result, nil
	}
	if pace != srd521.PaceFast && pace != srd521.PaceNormal && pace != srd521.PaceSlow {
		return result, nil
	}
	if mounted {
		if result.TravelParty == nil || !MountRestBoundary(result.Clock) {
			p.Reason = "Mounted increased pace requires the enrolled party and one supported actual whole-hour clock interval."
			return result, nil
		}
		seen := map[uuid.UUID]bool{}
		facts := []any{p.ExpectedRevision}
		for _, m := range result.TravelMembers {
			if m.Special != nil || m.Current != m.Normal || m.Day.BurdenOn(result.Clock)+3600 > srd521.TravelDaySeconds {
				p.Reason = "A mounted hour needs stable healthy riders within the ordinary daily travel interval."
				return result, nil
			}
			mount, err := PrepareTravelMountPlan(ctx, database, campaign, m.Character, encounter, lock)
			if err != nil {
				return nil, err
			}
			if mount == nil || mount.Binding == nil || !mount.RestVerified || mount.Binding.RestID == nil || mount.Binding.RestEnd == nil || seen[mount.Binding.Horse] {
				p.Reason = "Every enrolled rider needs a distinct actual living bound Riding Horse with an unused completed mount rest."
				return result, nil
			}
			seen[mount.Binding.Horse] = true
			result.TravelMounts = append(result.TravelMounts, *mount.Binding)
			facts = append(facts, mount.Revision, *mount.Binding)
		}
		raw, err := json.Marshal(facts)
		if err != nil {
			return nil, err
		}
		p.ExpectedRevision = fmt.Sprintf("mounted-hour-v1:%x", sha256.Sum256(raw))
	}

	day, err := ReadTravelDay(pc.Stats)
	if err != nil {
		p.Reason = "This character's travel record is unreadable."
		return result, nil
	}
	travelled := day.BurdenOn(result.Clock)
	// All routes share one actor and departure time. Read each skill's
	// current modifiers once, even when many exits require the same check.
	type forestPreview struct {
		roll   *srd521.Check
		sheet  *srd521.CharacterSheet
		bonus  int
		reason string
	}
	checks := map[string]forestPreview{}
	daySettlement := make(map[int]bool)

	count := map[uuid.UUID]int{}
	for _, row := range rows {
		count[row.ToID]++
	}
	for _, row := range rows {
		option := TravelOption{RouteID: row.RouteID, ToID: row.ToID, To: row.To}
		var route srd521.TravelRoute
		parsed := len(row.Facts) > 0 && decodeTravelRoute(row.Facts, &route) == nil
		if parsed && (((route.Scale != "") != scaled) || ((route.SpecialHours != nil) != special)) {
			continue
		}
		if (scaled || special) && !parsed {
			continue
		}
		switch {
		case count[row.ToID] > 1:
			option.Reason = "More than one route leads there; the route is ambiguous."
		case len(row.Facts) == 0:
			option.Reason = "Route distance, terrain and road are not declared; travel time prose is not an SRD distance."
		case !parsed:
			option.Reason = "Route facts include unknown or malformed fields, such as client-supplied mount or vehicle facts, which are not supported."
		default:
			var plan *srd521.TravelPlan
			var err error
			if mounted {
				plan, err = srd521.PlanMountedHour(route, pace)
			} else if special {
				plan, err = prepareSpecialTravel(route, pace, result.TravelMembers, result.Clock)
			} else {
				plan, err = srd521.PlanTravel(route, pace)
			}
			if err == nil && route.Scale == srd521.TravelScaleDay && result.Clock%86400+plan.Seconds >= 86400 {
				err = fmt.Errorf("This scaled route would cross a campaign day boundary; split the trip or wait for the next day.")
			}
			forcedSlow := slices.ContainsFunc(result.TravelMembers, func(m TravelPartyMember) bool { return m.Current*2 <= m.Normal })
			if forcedSlow && plan != nil {
				plan.MaximumPace = srd521.PaceSlow
				if pace != srd521.PaceSlow {
					err = fmt.Errorf("An enrolled traveller is at half Speed or less; only a Slow pace is available.")
				}
			}
			if plan != nil {
				plan.AltitudeFeet = route.AltitudeFeet
			}
			option.Plan = plan
			if err != nil {
				option.Reason = err.Error()
				var unresolved srd521.TravelUnresolved
				if errors.As(err, &unresolved) {
					option.Plan = nil
				}
			} else if result.TravelParty == nil {
				r, readErr := ReadAltitudeResidence(pc.Stats)
				if readErr != nil || r != nil && r.Feet >= srd521.HighAltitudeFeet || plan.AltitudeFeet != nil {
					option.Reason = "Explicit altitude travel requires an enrolled walking party and current matching altitude declarations."
				} else if !SoloTravelWithinAllowance(day, result.Clock, plan.Seconds) {
					option.Reason = fmt.Sprintf("Travel beyond 8 hours a day requires Extended Travel saving throws, which are not supported; %s charged today.", travelDuration(travelled))
				}
			}

		}
		if option.Reason == "" && option.Plan.AltitudeFeet != nil && (special || scaled) {
			option.Reason = "Altitude is tracked only on ordinary declared routes. Split the journey into ordinary legs."
		}
		if option.Reason == "" && len(result.TravelMembers) > 0 {
			advances, fingerprint, reason, err := prepareTravelAdvances(ctx, database, campaign, result.TravelMembers, result.Clock, option.Plan, extended)
			if err != nil {
				return nil, err
			}
			option.Extended = extended
			option.Advances = advances
			option.Reason = reason
			if reason == "" && (extended || option.Plan.AltitudeFeet != nil) {
				p.ExpectedRevision = fmt.Sprintf("extended-travel-v1:%x", sha256.Sum256(append([]byte(p.ExpectedRevision+"|"), fingerprint...)))
			}
		}

		if option.Reason == "" && route.ForestCheck == "foraging" {
			if extended || special || scaled {
				option.Reason = "Foraging uses an ordinary declared route, not extended or special travel."
			} else {
				forage, reason, err := prepareForage(ctx, database, pc, route, result.Clock+option.Plan.Seconds, lock)
				if err != nil {
					return nil, err
				}
				option.Forage, option.Reason = forage, reason
				if forage != nil {
					encoded, err := json.Marshal([]any{p.ExpectedRevision, forage})
					if err != nil {
						return nil, err
					}
					p.ExpectedRevision = fmt.Sprintf("foraging-v1:%x", sha256.Sum256(encoded))
				}
			}
		}
		if option.Reason == "" && option.Plan.CheckSkill != "" {
			skill := option.Plan.CheckSkill
			key := skill
			if option.Forage != nil {
				key = "foraging:" + skill
			}
			if option.Plan.Scale != "" {
				key = "scaled:" + skill
			}
			info, seen := checks[key]
			if !seen {
				sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
				if err != nil {
					return nil, err
				}
				check := option.Plan.TravelRoll()
				if option.Plan.Scale != "" || option.Forage != nil {
					if err := ApplyRangerSpellEffects(ctx, database, campaign.ID, pc.ID, result.Clock, sheet); err != nil {
						return nil, err
					}
					info.sheet = sheet
				}
				if check.Skill == "perception" {
					weather, err := ReadScenePrecipitation(ctx, database, campaign.ID, pc.CurrentLocationID)
					if err != nil {
						return nil, err
					}
					check.Precipitation = weather.CheckMode()
				}
				conditions, err := srd521.DecodeConditions(pc.Stats)
				if err != nil {
					return nil, err
				}
				check.Conditions = &conditions
				check.Roller = pc.ID.String()
				if srd521.SelfCourage(sheet, &conditions) {
					conditions = srd521.SuppressFrightened(conditions)
				}
				_, _, _, conditionErr := srd521.ConditionCheck(srd521.Combatant{ID: check.Roller, Conditions: conditions}, check.Senses, nil)
				check.Guidance, err = GuidanceCastID(ctx, database, campaign.ID, pc.ID, check.Skill, result.Clock)
				if err != nil {
					return nil, err
				}
				check.Enhanced, err = EnhanceAbilityCastID(ctx, database, campaign.ID, pc.ID, check.Ability, result.Clock)
				if err != nil {
					return nil, err
				}
				modifier, _, err := srd521.CheckModifier(sheet, check)
				if conditionErr != nil || err != nil {
					info.reason = "The declared Wisdom check is unavailable."
				} else {
					info.roll = &check
					info.bonus = modifier.Value
					if option.Plan.Scale != "" || option.Forage != nil {
						raw, err := json.Marshal([]any{p.ExpectedRevision, check.Guidance, check.Enhanced, modifier})
						if err != nil {
							return nil, err
						}
						p.ExpectedRevision = fmt.Sprintf("pace-check-v1:%x", sha256.Sum256(raw))
					} else {
						p.ExpectedRevision = fmt.Sprintf("forest-v1:%x", sha256.Sum256([]byte(p.ExpectedRevision+"|"+check.Guidance+"|"+check.Enhanced)))
					}
				}
				checks[key] = info
			}
			option.Roll, option.CheckBonus, option.Reason, option.CheckSheet = info.roll, info.bonus, info.reason, info.sheet
			if option.Roll != nil && option.Roll.Precipitation != "" {
				option.Plan.Effects = append(option.Plan.Effects, "Whole-scene "+option.Roll.Precipitation+": Disadvantage on this Perception check")
			}
		}
		if option.Reason == "" {
			departureDay := result.Clock/srd521.TravelCalendarSeconds + 1
			arrivalDay := (result.Clock+option.Plan.Seconds)/srd521.TravelCalendarSeconds + 1
			if arrivalDay != departureDay {
				blocked, checked := daySettlement[arrivalDay]
				if !checked {
					blocked, err = travelDaySettlementRequired(ctx, database, campaign.ID, departureDay, arrivalDay)
					if err != nil {
						return nil, err
					}
					daySettlement[arrivalDay] = blocked
				}
				if blocked {
					option.Reason = travelDaySettlementReason
				}
			}
		}

		if containsTravel(result.Travel, row.ToID) {
			continue // An ambiguous destination is listed once.
		}
		result.Travel = append(result.Travel, option)
		p.Targets = append(p.Targets, ActionTarget{ID: option.ToID, Label: travelLabel(option) + option.altitudeLabel(pc.ID) + option.extendedLabel(pc.ID), UnavailableReason: option.Reason})
		if option.Reason == "" {
			p.Available = true
		}
	}
	if len(result.Travel) == 0 {
		p.Reason = "No known connected route leads from here."
		if scaled {
			p.Reason = "No exact scaled route is declared from here."
		}
		if special {
			p.Reason = "No special movement leg is declared from here."
		}
		return result, nil
	}
	if !p.Available {
		p.Reason = "No known route can be travelled within one hour at a " + pace + " pace."
		if scaled {
			p.Reason = "No declared route matches the selected pace and exact scale."
		}
		if special {
			p.Reason = "No declared special movement leg matches the sustained source, pace and exact duration."
		}
		if slices.ContainsFunc(result.Travel, func(option TravelOption) bool { return option.Reason == travelDaySettlementReason }) {
			p.Reason = travelDaySettlementReason
		}
		return result, nil
	}
	p.Reason = ""
	p.Options = []string{fmt.Sprintf("Travel one segment of at most one hour at a %s pace (%d miles an hour). Pace effect while travelling: %s. No unruled checks or environmental effects are inferred; declared altitude changes only how tiring the day is.", pace, srd521.TravelMilesPerHour(pace), strings.Join(srd521.TravelPaceEffects(pace), "; "))}
	if len(checks) > 0 {
		p.Options[0] = fmt.Sprintf("Travel at a %s pace. Roll only the selected route’s declared check at departure. The result is recorded for the GM. Either outcome takes you to the known destination. %s.", pace, strings.Join(srd521.TravelPaceEffects(pace), ". "))
	}
	if mounted {
		p.Options[0] = fmt.Sprintf("Travel exactly one whole hour at doubled %s mounted distance (%d miles) on distinct enrolled living bound Riding Horses. The ordinary terrain pace cap remains; every horse spends its actual prior completed rest proof and cannot use increased pace again until its next actual Short Rest. %s.", pace, 2*srd521.TravelMilesPerHour(pace), strings.Join(srd521.TravelPaceEffects(pace), "; "))
	}
	if special {
		p.Options[0] = "Travel on a declared whole-hour leg using every enrolled member's actual sustained Riding Horse Wild Shape walking Speed. The source must cover the entire interval. A full-interval Freedom of Movement may remove the terrain cap; no flight or temporary Speed boost is inferred. Normal miles per hour are Speed divided by ten; Fast and Slow fractions are rounded down in miles for the declared hours. " + strings.Join(srd521.TravelPaceEffects(pace), "; ") + "."
	}
	if extended {
		p.Options[0] = "Confirm this ordinary route of at most one hour as Extended Travel. Every enrolled traveller's own daily time and altitude are tracked separately. A completed hour beyond eight triggers an individual Constitution saving throw; failure adds one level of Exhaustion. Other travellers' saves are private. " + strings.Join(srd521.TravelPaceEffects(pace), "; ") + "."
	}
	if scaled {
		p.Options[0] = "Choose a known route at the declared minute, hour or day scale. One exact printed distance is covered at its matching pace. Any declared check occurs at departure during this travel only; no pace effect applies to unrelated checks. " + strings.Join(srd521.TravelPaceEffects(pace), "; ") + "."
	}
	if result.TravelParty != nil {
		p.Options = append(p.Options, fmt.Sprintf("Move all %d explicitly enrolled travellers together; other characters stay in place.", len(result.TravelMembers)))
	}
	p.CostStatus = "fixture-only"
	p.SourceIDs = srd521.TravelSourceIDs()
	if mounted {
		p.SourceIDs = append(p.SourceIDs, MountSource, MountRestSource, srd521.RidingHorseID)
	}
	if slices.ContainsFunc(result.Travel, func(o TravelOption) bool { return o.Forage != nil && o.Reason == "" }) {
		p.Options = append(p.Options, "The selected Forest Foraging declaration is a one-use DC 10 opportunity. Only success grants its exact ration yield; either outcome consumes the declaration and completes travel. Capacity is checked before any roll.")
		p.SourceIDs = append(p.SourceIDs, srd521.PCCarrySource, srd521.EquipmentIdentityForSlug("rations"))
	}
	for _, o := range result.Travel {
		if o.Reason == "" && o.Plan != nil && o.Plan.AltitudeFeet != nil {
			p.SourceIDs = append(p.SourceIDs, srd521.HighAltitudeSource)
			break
		}
	}
	if special {
		p.SourceIDs = append(p.SourceIDs, srd521.SpecialTravelSource, srd521.RidingHorseID, "srd-5.2.1:character/feature/druid/wild-shape")
	}
	return result, nil
}

// decodeTravelRoute rejects unknown fields so an undeclared mechanic, such as
// a mount, vehicle or flying party, is never silently ignored.
func decodeTravelRoute(data []byte, route *srd521.TravelRoute) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(route); err != nil {
		return err
	}
	if route.AltitudeFeet != nil && *route.AltitudeFeet < 0 {
		return fmt.Errorf("invalid altitude")
	}
	return nil
}

func containsTravel(options []TravelOption, id uuid.UUID) bool {
	for _, option := range options {
		if option.ToID == id {
			return true
		}
	}
	return false
}

// ParseTravelRoute validates trusted route facts with the same strict decoder
// and rules the travel preview uses. A route that is merely too long for one
// hour is still a valid fact; facts the preview would call undeclared,
// unknown or malformed are refused.
func ParseTravelRoute(data []byte) (srd521.TravelRoute, error) {
	var route srd521.TravelRoute
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&route); err != nil || decoder.Decode(new(any)) != io.EOF {
		return route, errors.New("Route facts include unknown or malformed fields, such as client-supplied mount or vehicle facts, which are not supported.")
	}
	if route.ForageDeclaration != "" {
		return route, errors.New("The server assigns a foraging declaration id.")
	}
	if route.AltitudeFeet != nil {
		if *route.AltitudeFeet < 0 {
			return route, errors.New("Route elevation must be a known nonnegative altitude.")
		}
		if route.Scale != "" || route.SpecialHours != nil {
			return route, errors.New("Explicit altitude uses ordinary route legs, not scaled or special routes.")
		}
	}
	if route.SpecialHours != nil {
		return route, srd521.ValidateSpecialRoute(route)
	}
	var unresolved srd521.TravelUnresolved
	if _, err := srd521.PlanTravel(route, srd521.PaceSlow); errors.As(err, &unresolved) {
		return route, unresolved
	}
	return route, nil
}
