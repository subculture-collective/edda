package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// LargeSpaceKey holds the GM's ruling on whether the character has room to
	// become Large where it stands. Large Form spends it.
	LargeSpaceKey     = "srd521_large_form_space"
	largeSpaceProfile = "large-form-space-v1"
)

// LargeSpace is that ruling.
type LargeSpace struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Hidden   *bool     `json:"hidden"`
	Room     *bool     `json:"room"`
}

// NewLargeSpace is the GM's ruling for the character's current scene.
func NewLargeSpace(location uuid.UUID, room bool) LargeSpace {
	hidden := false
	return LargeSpace{Profile: largeSpaceProfile, Location: location, Hidden: &hidden, Room: &room}
}

// largeSpaceReason says why the space doesn't allow Large Form, or "".
func largeSpaceReason(stats []byte, location *uuid.UUID) string {
	const unknown = "Ask the GM whether you have room to become Large where you stand."
	var stored map[string]json.RawMessage
	var f LargeSpace
	if json.Unmarshal(stats, &stored) != nil || !exactFields(stored[LargeSpaceKey], "profile", "location_id", "hidden", "room") || json.Unmarshal(stored[LargeSpaceKey], &f) != nil {
		return unknown
	}
	if f.Profile != largeSpaceProfile || location == nil || f.Location != *location || f.Hidden == nil || *f.Hidden || f.Room == nil {
		return unknown
	}
	if !*f.Room {
		return "You don't have room to become Large where you stand."
	}
	return ""
}

func plainIntent(intent ActionIntent) bool {
	return intent.EntryID == "" && intent.Ability == "" && intent.Skill == "" && intent.SlotLevel == 0
}

// GiantBoonReason says why the benefit can't affect the creature it hit, or "".
func GiantBoonReason(id string, encounter *combat.Encounter, target MartialTarget) string {
	if id != srd521.TraitHillsTumble {
		return ""
	}
	size, err := target.TargetSize()
	if err != nil {
		return "Hill's Tumble needs this creature's size: " + err.Error()
	}
	if ok, _ := srd521.PushSizeAllows(size); !ok {
		return "Hill's Tumble knocks down only a Large or smaller creature."
	}
	if slices.ContainsFunc(target.ConditionImmunities(), func(c string) bool { return strings.EqualFold(c, "prone") }) {
		return "This creature can't be knocked Prone."
	}
	if slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == target.ID && a.Prone }) {
		return "This creature is already Prone."
	}
	return ""
}

// giantBoonEffect is what a use of the benefit does, before its dice.
func giantBoonEffect(id string, critical bool) string {
	count, sides, damageType := srd521.GiantBoonDamage(id, critical)
	if damageType != "" {
		damageType = strings.ToUpper(damageType[:1]) + damageType[1:]
	}
	switch id {
	case srd521.TraitFiresBurn:
		return fmt.Sprintf("it takes %dd%d %s damage more", count, sides, damageType)
	case srd521.TraitFrostsChill:
		return fmt.Sprintf("it takes %dd%d %s damage more and its Speed drops by %d feet until the start of your next turn", count, sides, damageType, srd521.ChillSpeedFeet)
	}
	return "it has the Prone condition"
}

// prepareGiantBoon previews Fire's Burn, Frost's Chill or Hill's Tumble on a
// creature the player just hit.
func prepareGiantBoon(pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, encounter *combat.Encounter) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !plainIntent(intent) {
		refuse("Choose only the creature you hit.")
		return
	}
	id, name := srd521.GiantHitBoon(sheet)
	if id == "" {
		refuse("Your character has no Giant Ancestry benefit that follows a hit.")
		return
	}
	if reason := srd521.SpeciesTraitReason(pc.Stats, sheet, id, name, result.Clock); reason != "" {
		refuse(reason)
		return
	}
	reason := name + " follows a hit of yours that dealt damage to a creature still standing, before you do anything else."
	p.Targets = []ActionTarget{}
	p.Options = []string{}
	var kept []MartialTarget
	for _, target := range result.Targets {
		hit := encounter.GiantHit(target.ID)
		if hit == nil || !encounter.Living(target.ID) {
			continue
		}
		if why := GiantBoonReason(id, encounter, target); why != "" {
			reason = why
			continue
		}
		kept = append(kept, target)
		choice := ActionTarget{ID: target.ID, Label: target.Name}
		if space := encounter.SpaceOf(target.ID); space != nil {
			choice.DistanceFeet = space.DistanceFeet
		}
		p.Targets = append(p.Targets, choice)
		p.Options = append(p.Options, fmt.Sprintf("%s on %s, with no action: %s.", name, target.Name, giantBoonEffect(id, hit.Critical)))
	}
	result.Targets = kept
	if len(kept) == 0 {
		refuse(reason)
		return
	}
	left := srd521.SpeciesUsesLeft(sheet, id)
	p.Options = append(p.Options, fmt.Sprintf("You have %d left; a Long Rest restores them.", left))
	p.Modifier, p.CostStatus = nil, "encounter"
	p.Costs = []ActionCost{{ResourceID: id, Amount: 1}}
	p.SourceIDs = []string{srd521.SpeciesSource(sheet)}
}

// preparePausedGiantHit previews the choice after a hit the player made as a
// Reaction, while the foe's turn waits.
func preparePausedGiantHit(pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, encounter *combat.Encounter) {
	p := result.Preview
	switch {
	case intent.Kind == combat.EncounterGiantBoon:
		prepareGiantBoon(pc, intent, result, encounter)
	case intent.Kind == combat.EncounterChampionCriticalMove && encounter.CriticalMove != nil:
		prepareChampionCriticalMove(pc, intent, encounter, p)
	case intent.Kind == combat.EncounterDecline && plainIntent(intent):
		p.Modifier, p.Targets, p.Costs, p.CostStatus = nil, []ActionTarget{}, []ActionCost{}, "encounter"
		p.Options = []string{"Keep your Giant Ancestry use. The creature's turn then goes on."}
	default:
		p.Available, p.Reason = false, "Use your Giant Ancestry benefit on the hit, or decline it, before continuing."
	}
}

// prepareCloudsJaunt previews Cloud's Jaunt: a Bonus Action teleport to the
// space the GM ruled on, as Misty Step's destination is.
func prepareCloudsJaunt(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) {
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !plainIntent(intent) {
		refuse("Choose only Cloud's Jaunt.")
		return
	}
	if reason := srd521.SpeciesTraitReason(pc.Stats, sheet, srd521.TraitCloudsJaunt, "Cloud's Jaunt", now); reason != "" {
		refuse(reason)
		return
	}
	if !encounter.Budget.BonusAction {
		refuse("You have already taken your Bonus Action this turn.")
		return
	}
	tp, ok := ReadTeleport(pc.Stats, pc.CurrentLocationID)
	if !ok || tp.Foe == nil {
		refuse("Cloud's Jaunt needs a free space you can see within 30 feet. Ask the GM for one.")
		return
	}
	copy := *encounter
	if err := copy.Teleport(*tp.Foe); err != nil {
		refuse(err.Error())
		return
	}
	p.Modifier, p.Targets, p.CostStatus = nil, []ActionTarget{}, "encounter"
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.TraitCloudsJaunt, Amount: 1}}
	p.SourceIDs = []string{srd521.SpeciesSource(sheet)}
	p.Options = []string{fmt.Sprintf("Cloud's Jaunt: with a Bonus Action, teleport %d feet to the free space the GM named. You are then %d feet from the foe. It isn't a spell, uses no movement and provokes no Opportunity Attack. You have %d left; a Long Rest restores them.", tp.Distance, *tp.Foe, srd521.SpeciesUsesLeft(sheet, srd521.TraitCloudsJaunt))}
}

// applyStonesEndurance previews Stone's Endurance against the hit that waits,
// in its own window or in another Reaction's.
func applyStonesEndurance(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	if intent.Kind != combat.EncounterStonesEndurance && intent.Kind != combat.EncounterDecline {
		refuse("Choose or decline the pending reaction before continuing.")
		return
	}
	attack, _ := encounter.WaitingHit()
	if attack == nil {
		refuse("No hit is waiting for Stone's Endurance.")
		return
	}
	if !plainIntent(intent) || encounter.Active().Player || encounter.Active().ID != encounter.Reaction.Pending.TargetID {
		refuse("This reaction trigger is unavailable.")
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		refuse("Action previews are unavailable for this character build.")
		return
	}
	p.Modifier, p.Targets, p.Costs, p.CostStatus = nil, []ActionTarget{}, []ActionCost{}, "encounter"
	p.SourceIDs = []string{srd521.SpeciesSource(sheet), "srd-5.2.1:content/combat/reactions"}
	hit := fmt.Sprintf("%s's %s hit you for %d %s damage, which is waiting.", encounter.Active().Name, attack.Weapon, attack.Damage, attack.DamageType)
	if intent.Kind == combat.EncounterDecline {
		p.Options = []string{hit + " Declining spends no Reaction; you take it and the creature's turn resumes."}
		return
	}
	if reason := srd521.SpeciesTraitReason(pc.Stats, sheet, srd521.TraitStonesEndurance, "Stone's Endurance", result.Clock); reason != "" {
		refuse(reason)
		return
	}
	if !srd521.CanStonesEndurance(pc.Stats, sheet, attack, result.Clock) {
		refuse("This hit deals no damage to lower.")
		return
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendStonesEndurance(); err != nil {
		refuse("No eligible reaction is pending.")
		return
	}
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: srd521.TraitStonesEndurance, Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Stone's Endurance lowers it by 1d12 %+d (Constitution), before any Resistance. You have %d left; a Long Rest restores them.", hit, sheet.Abilities["constitution"].Modifier.Value, srd521.SpeciesUsesLeft(sheet, srd521.TraitStonesEndurance))}
}

// applyStormsThunder previews Storm's Thunder as the answer to a hit the
// player has taken. applyDamaged has checked the trigger.
func applyStormsThunder(pc domain.PlayerCharacter, result *StoredAction, encounter *combat.Encounter, intent ActionIntent, hit string) {
	p := result.Preview
	refuse := func(reason string) { p.Available, p.Reason = false, reason }
	p.Modifier, p.Targets = nil, []ActionTarget{}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !plainIntent(intent) {
		refuse("Storm's Thunder can't answer this hit.")
		return
	}
	if reason := srd521.SpeciesTraitReason(pc.Stats, sheet, srd521.TraitStormsThunder, "Storm's Thunder", result.Clock); reason != "" {
		refuse(reason)
		return
	}
	if reason := StormsThunderReason(encounter); reason != "" {
		refuse(reason)
		return
	}
	copy := *encounter
	state := *encounter.Reaction
	copy.Reaction = &state
	if err := copy.SpendStormsThunder(); err != nil {
		refuse("No eligible reaction is pending.")
		return
	}
	p.SourceIDs = append(p.SourceIDs, srd521.SpeciesSource(sheet))
	p.Costs = []ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: srd521.TraitStormsThunder, Amount: 1}}
	p.Options = []string{fmt.Sprintf("%s Storm's Thunder: %s takes 1d8 Thunder damage, with no attack roll and no saving throw. You have %d left; a Long Rest restores them.", hit, encounter.Active().Name, srd521.SpeciesUsesLeft(sheet, srd521.TraitStormsThunder))}
}

// StormsThunderReason says why Storm's Thunder can't reach the foe whose turn
// it is, or "".
func StormsThunderReason(encounter *combat.Encounter) string {
	space := encounter.SpaceOf(encounter.Active().ID)
	if space == nil || space.DistanceFeet == nil {
		return "Storm's Thunder needs your distance to the creature that hurt you."
	}
	if *space.DistanceFeet > srd521.StormsThunderFeet {
		return fmt.Sprintf("Storm's Thunder reaches only %d feet.", srd521.StormsThunderFeet)
	}
	return ""
}

// prepareLargeForm previews starting or ending Large Form, in or out of an
// encounter.
func prepareLargeForm(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "strength"})
	if err != nil {
		return nil, err
	}
	result := &StoredAction{Preview: p}
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	refuse := func(reason string) (*StoredAction, error) {
		p.Available, p.Reason = false, reason
		return result, nil
	}
	p.Modifier, p.Targets, p.Costs = nil, []ActionTarget{}, []ActionCost{}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	end := intent.EntryID == srd521.LargeFormEndEntry
	if err != nil || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.EntryID != "" && !end {
		return refuse("Choose whether to start or end Large Form.")
	}
	if !srd521.HasSpeciesTrait(sheet, srd521.TraitLargeForm) {
		return refuse("Large Form needs a Goliath of level 5.")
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
			return refuse("Large Form needs your own encounter turn.")
		case !end && !encounter.Budget.BonusAction:
			return refuse("You have already taken your Bonus Action this turn.")
		case !end && encounter.Mount != nil:
			return refuse("Dismount before you become Large.")
		}
		result.Encounter = encounter
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	var saved struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &saved); err != nil {
		return nil, err
	}
	until, running := srd521.LargeFormUntil(saved.Build, result.Clock)
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.SpeciesSource(sheet)}
	if end {
		if !running {
			return refuse("Large Form isn't running.")
		}
		p.Options = []string{"End Large Form with no action. You are Medium again and your Speed drops by 10 feet. The use stays spent."}
		return result, nil
	}
	if running {
		return refuse(fmt.Sprintf("Large Form is already running, for %d more seconds.", until-result.Clock))
	}
	if reason := srd521.SpeciesTraitReason(pc.Stats, sheet, srd521.TraitLargeForm, "Large Form", result.Clock); reason != "" {
		return refuse(reason)
	}
	if reason := largeSpaceReason(pc.Stats, pc.CurrentLocationID); reason != "" {
		return refuse(reason)
	}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.TraitLargeForm, Amount: 1}}
	p.Options = []string{"Large Form: with a Bonus Action, become Large for 10 minutes, or until you end it. You have Advantage on Strength checks and 10 feet more Speed, and you carry as one size larger. It isn't a spell and changes nothing you wear or hold. A Long Rest restores it."}
	return result, nil
}

// SpaceRuling is the campaign owner's ruling on a space around the active
// character: a free space it can see and teleport to, or whether it has room
// to become Large. It sets exactly one.
type SpaceRuling struct {
	Actor    uuid.UUID            `json:"actor_id"`
	Location uuid.UUID            `json:"location_id"`
	Teleport *TeleportDestination `json:"teleport,omitempty"`
	Room     *bool                `json:"large_room,omitempty"`
}

// TeleportDestination is how far a teleport's free space is from the
// character and, in an encounter, from the foe.
type TeleportDestination struct {
	Distance int  `json:"distance_feet"`
	Foe      *int `json:"foe_distance_feet"`
}

// Fact is the ruling's stored key and value, or the reason it can't be made.
func (r SpaceRuling) Fact() (key string, value any, reason string) {
	if (r.Teleport == nil) == (r.Room == nil) {
		return "", nil, "Rule on a teleport's space or on room to become Large."
	}
	if r.Room != nil {
		return LargeSpaceKey, NewLargeSpace(r.Location, *r.Room), ""
	}
	t := *r.Teleport
	if t.Distance < 5 || t.Distance > 30 || t.Distance%5 != 0 || t.Foe != nil && (*t.Foe < 0 || *t.Foe > 1000 || *t.Foe%5 != 0) {
		return "", nil, "Give the space's distance from the character, 5 to 30 feet, and its distance from the foe, in steps of 5 feet."
	}
	hidden, seen, occupied := false, true, false
	return teleportKey, teleportFacts{Profile: teleportProfile, Location: r.Location, Hidden: &hidden, Distance: &t.Distance, Seen: &seen, Occupied: &occupied, Foe: t.Foe}, ""
}
