package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const bardicInspirationSourceID = "srd-5.2.1:content/bard/bardic-inspiration"
const fontOfInspirationSourceID = "srd-5.2.1:content/bard/font-of-inspiration"

// InspirationTarget is one server-only offered recipient of a Bardic
// Inspiration die: another character of the campaign owner, a creature in the
// Bard's company or an ally in the fight.
type InspirationTarget struct {
	ID   uuid.UUID
	Name string
	// Creature marks a recipient that is no player character.
	Creature  bool
	Distance  int
	Held      *srd521.HeldInspiration
	Facts     []byte
	UpdatedAt time.Time
}

// InspirationTarget returns only a recipient revalidated in this preparation.
func (s *StoredAction) InspirationTarget(id uuid.UUID) *InspirationTarget {
	for i := range s.Inspiration {
		if s.Inspiration[i].ID == id {
			return &s.Inspiration[i]
		}
	}
	return nil
}

// bardBase starts a preview for an owned, supported Bard action. It answers
// nil, with the preview unavailable, when the character is not the campaign
// owner's isolated Bard or the intent carries a stray field.
func bardBase(ctx context.Context, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, slotLevel bool) (*StoredAction, *srd521.Build, *srd521.CharacterSheet, error) {
	// A neutral base: worn armor never affects a Wisdom check.
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, nil, nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil, nil, nil
	}
	p.Available = false
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Reason = "This action requires a Bard."
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.EntryID != "" || (!slotLevel && intent.SlotLevel != 0) || envelope.Build == nil || envelope.Build.Class != "bard" || envelope.Build.Features == nil {
		return result, nil, nil, nil
	}
	return result, envelope.Build, sheet, nil
}

// prepareBardicInspiration previews giving one die to another creature of the
// campaign owner. It rolls and writes nothing. In an active encounter it needs
// the Bard's own turn and Bonus Action; outside one no budget is tracked.
func prepareBardicInspiration(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	result, build, sheet, err := bardBase(ctx, campaign, pc, intent, false)
	if err != nil || build == nil {
		return result, err
	}
	p := result.Preview
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return result, nil }
	if reason := srd521.BardicInspirationReason(build, sheet); reason != "" {
		return refuse(reason)
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		switch {
		case encounter.Reaction != nil && encounter.Reaction.Pending != nil:
			return refuse("Choose or decline the pending reaction before continuing.")
		case !encounter.Active().Player || encounter.Active().ID != pc.ID:
			return refuse("Bardic Inspiration needs your own encounter turn.")
		case !encounter.Budget.BonusAction:
			return refuse("Your Bonus Action is already spent this turn.")
		}
		result.Encounter = encounter
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	if result.Inspiration, err = readInspirationTargets(ctx, database, campaign, pc, result.Encounter, result.Clock, lock); err != nil {
		return nil, err
	}
	if len(result.Inspiration) == 0 {
		return refuse("Nobody else within 60 feet who can see or hear you is without a Bardic Inspiration die.")
	}
	level := srd521.CharacterLevel(sheet)
	current, maximum := srd521.BardicInspirationUsesLeft(sheet)
	for _, t := range result.Inspiration {
		d := t.Distance
		p.Targets = append(p.Targets, ActionTarget{ID: t.ID, Label: t.Name + " (can see or hear you)", DistanceFeet: &d})
	}
	fingerprint := []any{p.ExpectedRevision, result.Clock, result.Inspiration, encounter}
	encoded, err := json.Marshal(fingerprint)
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("inspiration-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureBardicInspiration, Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{bardicInspirationSourceID}
	p.Options = []string{
		fmt.Sprintf("Spend your Bonus Action and 1 of %d Bardic Inspiration uses (%d of %d remain): the chosen creature holds one d%d for one hour. Nothing is rolled.", maximum, current, maximum, srd521.BardicInspirationDie(level)),
		"A creature holds one die at a time; one that already holds a live die is not offered.",
	}
	return result, nil
}

// readInspirationTargets offers the creatures within 60 feet of the Bard that can
// see or hear it and hold no live die: characters whose trusted ruling names this
// Bard, and the Bard's company, or its allies in a fight.
func readInspirationTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, encounter *combat.Encounter, now int, lock bool) ([]InspirationTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,updated_at,stats FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND id<>$3 AND user_id=$4 AND status='active' AND hp>0 AND stats ? '`+srd521.InspirationTargetKey+`' ORDER BY id`+locking, campaign.ID, *pc.CurrentLocationID, pc.ID, campaign.CreatedBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InspirationTarget
	for rows.Next() {
		t := InspirationTarget{}
		var stats []byte
		if err := rows.Scan(&t.ID, &t.Name, &t.UpdatedAt, &stats); err != nil {
			return nil, err
		}
		var stored map[string]json.RawMessage
		if json.Unmarshal(stats, &stored) != nil {
			continue
		}
		facts, ok := srd521.ParseInspirationFacts(stored[srd521.InspirationTargetKey], pc.ID.String(), pc.CurrentLocationID.String())
		if !ok {
			continue
		}
		// An unreadable die is not overwritten, and a live one is never replaced.
		held, err := srd521.DecodeHeldInspiration(stats)
		if err != nil || held.Live(now) {
			continue
		}
		t.Held, t.Distance, t.Facts = held, *facts.Distance, stored[srd521.InspirationTargetKey]
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	company, err := inspirationCompany(ctx, database, campaign, pc, encounter, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range company {
		if slices.ContainsFunc(out, func(known InspirationTarget) bool { return known.ID == t.ID }) {
			continue
		}
		sql := `SELECT stats,updated_at FROM player_characters WHERE id=$1 AND campaign_id=$2`
		if t.Creature {
			sql = `SELECT COALESCE(properties,'{}'::jsonb),updated_at FROM npcs WHERE id=$1 AND campaign_id=$2`
		}
		var stored []byte
		if err := database.QueryRow(ctx, sql+locking, t.ID, campaign.ID).Scan(&stored, &t.UpdatedAt); err != nil {
			return nil, err
		}
		if t.Held, err = srd521.DecodeHeldInspiration(stored); err != nil || t.Held.Live(now) {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// inspirationCompany lists who is near enough for a die by the ruling of who is with
// the Bard, or by the fight.
func inspirationCompany(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, encounter *combat.Encounter, lock bool) ([]InspirationTarget, error) {
	var out []InspirationTarget
	if encounter != nil {
		for _, ally := range alliesToHelp(encounter, srd521.BardicInspirationRangeFeet) {
			if !encounter.AwareOfPlayer(ally.ID) {
				continue
			}
			out = append(out, InspirationTarget{ID: ally.ID, Name: ally.Name, Creature: true, Distance: *ally.Space.DistanceFeet})
		}
		return out, nil
	}
	needs := cohortNeeds{rangeFeet: srd521.BardicInspirationRangeFeet}
	party, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range slices.Concat(party, creatures) {
		if t.HP > 0 {
			out = append(out, InspirationTarget{ID: t.ID, Name: t.Name, Creature: t.Kind == "creature", Distance: t.Distance})
		}
	}
	return out, nil
}

// prepareFontOfInspiration previews expending one spell slot, named by the
// intent's slot level, to regain one Bardic Inspiration use. It asks for no
// action, so no encounter budget is read or spent, and it is not a cast. It
// rolls and writes nothing.
func prepareFontOfInspiration(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	result, build, sheet, err := bardBase(ctx, campaign, pc, intent, true)
	if err != nil || build == nil {
		return result, err
	}
	p := result.Preview
	if reason := srd521.FontOfInspirationReason(build, sheet, intent.SlotLevel); reason != "" {
		p.Reason = reason
		return result, nil
	}
	current, maximum := srd521.BardicInspirationUsesLeft(sheet)
	slots, slotMaximum := resourceOf(sheet, fmt.Sprintf("spell-slot-%d", intent.SlotLevel))
	p.Available, p.Reason = true, ""
	p.Costs = []ActionCost{{ResourceID: fmt.Sprintf("spell-slot-%d", intent.SlotLevel), Amount: 1}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{fontOfInspirationSourceID}
	p.Options = []string{
		fmt.Sprintf("Expend 1 of your %d level %d spell slots (%d of %d remain) with no action: regain 1 Bardic Inspiration use (%d of %d now). This is not casting, so it does not use your one slot cast per turn.", slotMaximum, intent.SlotLevel, slots, slotMaximum, current, maximum),
		"A Short or Long Rest regains uses separately.",
	}
	return result, nil
}

// superiorInspirationForecast tells the Initiative preview what Superior
// Inspiration will do; it never changes availability.
func superiorInspirationForecast(p *ActionPreview, pc domain.PlayerCharacter) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.HasFeature(sheet, srd521.FeatureSuperiorInspiration) {
		return
	}
	current, _ := srd521.BardicInspirationUsesLeft(sheet)
	if current >= srd521.SuperiorInspirationThreshold {
		p.Options = append(p.Options, fmt.Sprintf("Superior Inspiration: you have %d Bardic Inspiration uses, so Initiative regains none.", current))
		return
	}
	p.Options = append(p.Options, fmt.Sprintf("Superior Inspiration: rolling Initiative regains expended Bardic Inspiration uses until %d remain (you have %d).", srd521.SuperiorInspirationThreshold, current))
}

// applyCuttingWords previews the Bard's decision on a hit waiting for it: take
// Cutting Words against the attack roll or the damage roll, or decline. Nothing
// is rolled or spent by the preview.
func applyCuttingWords(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	trigger := encounter.Reaction.Pending
	if intent.Kind != combat.EncounterCuttingWords && intent.Kind != combat.EncounterDecline {
		refuse("Choose or decline the pending reaction before continuing.")
		return
	}
	hit := trigger.CuttingWords
	choice := intent.EntryID
	if intent.Kind == combat.EncounterDecline {
		choice = ""
	}
	if hit == nil || hit.Attack == nil || (choice != "" && choice != srd521.CuttingWordsAttack && choice != srd521.CuttingWordsDamage) || (intent.Kind == combat.EncounterCuttingWords && choice == "") || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || encounter.Striker() == nil {
		refuse("This reaction trigger is unavailable.")
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil {
		refuse("Action previews are unavailable for this character build.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/bard/college-of-lore/cutting-words", "srd-5.2.1:content/combat/reactions"}
	attack := hit.Attack
	waiting := fmt.Sprintf("%s's %s %s (total %d against your Armor Class %d) for %d %s damage, which is waiting.", encounter.Striker().Name, attack.Weapon, attack.Outcome, attack.Total, hit.ArmorClass, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{waiting + " Declining spends no Reaction or Bardic Inspiration use; you take it and " + goesOn(encounter)}
		return
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendCuttingWords(); err != nil {
		refuse(err.Error())
		return
	}
	if reason := srd521.CuttingWordsReason(envelope.Build, sheet, attack); reason != "" {
		refuse(reason)
		return
	}
	level := srd521.CharacterLevel(sheet)
	current, maximum := srd521.BardicInspirationUsesLeft(sheet)
	roll := "attack roll, which can turn the hit into a miss (a natural 20 still hits)"
	if choice == srd521.CuttingWordsDamage {
		roll = "damage roll, before any Resistance"
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: srd521.FeatureBardicInspiration, Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Spend your Reaction and 1 of %d Bardic Inspiration uses (%d remain): roll 1d%d and subtract it from the %s.", waiting, maximum, current, srd521.BardicInspirationDie(level), roll)}
}
