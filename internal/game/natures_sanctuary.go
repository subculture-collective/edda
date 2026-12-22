package game

import (
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// sanctuaryKey is the ruling, in the caster's own stats, of the ground point of
// a Nature's Sanctuary Cube and who stands in it: the model can't write it.
const (
	sanctuaryKey     = "srd521_sanctuary"
	sanctuaryProfile = "natures-sanctuary-v1"
)

// SanctuaryRuling is one ruled ground point. MoveFeet is how far it is from
// the Cube's present point, when the Druid means to move it there.
type SanctuaryRuling struct {
	PointID   uuid.UUID
	Distance  int
	MoveFeet  int
	Occupants []uuid.UUID
}

// ReadSanctuaryRuling reads the caster's ruling for its location. An
// unreadable ruling, or a point beyond range or off the ground, rules nothing.
func ReadSanctuaryRuling(stats []byte, location *uuid.UUID) (SanctuaryRuling, bool) {
	var stored map[string]json.RawMessage
	var r struct {
		Profile   string      `json:"profile"`
		Location  uuid.UUID   `json:"location_id"`
		Point     uuid.UUID   `json:"point_id"`
		Distance  int         `json:"point_distance_feet"`
		Move      int         `json:"move_feet"`
		OnGround  bool        `json:"on_ground"`
		Occupants []uuid.UUID `json:"occupants"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[sanctuaryKey], "profile", "location_id", "point_id", "point_distance_feet", "move_feet", "on_ground", "occupants") || json.Unmarshal(stored[sanctuaryKey], &r) != nil {
		return SanctuaryRuling{}, false
	}
	if r.Profile != sanctuaryProfile || r.Location != *location || r.Point == uuid.Nil || !r.OnGround || r.Distance < 0 || r.Distance > srd521.NaturesSanctuaryRangeFeet || r.Move < 0 || len(r.Occupants) > 32 {
		return SanctuaryRuling{}, false
	}
	return SanctuaryRuling{PointID: r.Point, Distance: r.Distance, MoveFeet: r.Move, Occupants: r.Occupants}, true
}

// prepareSanctuary previews raising the Cube (a Magic action and one Wild Shape
// use) or moving the live one (a Bonus Action) to the ruled
// point. It writes nothing and names only the Druid and its allies.
func prepareSanctuary(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	moving := intent.Kind == combat.EncounterSanctuaryMove
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.EntryID != "" {
		unavailable("Nature's Sanctuary takes no entry.")
		return
	}
	if reason := srd521.NaturesSanctuaryReason(sheet, &envelope.Build); reason != "" {
		unavailable(reason)
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Nature's Sanctuary needs your active encounter turn.")
		return
	}
	ruling, ruled := ReadSanctuaryRuling(pc.Stats, pc.CurrentLocationID)
	if !ruled {
		unavailable("Nature's Sanctuary needs a point on the ground within 120 feet, ruled by the GM.")
		return
	}
	uses, maximum := resourceOf(sheet, srd521.FeatureWildShape)
	live := encounter.LiveSanctuary()
	switch {
	case moving && live == nil:
		unavailable("You have no Nature's Sanctuary to move.")
		return
	case moving && ruling.PointID == live.PointID:
		unavailable("The GM has ruled no new point for the Cube.")
		return
	case moving && ruling.MoveFeet > srd521.NaturesSanctuaryMoveFeet:
		unavailable("The Cube moves at most 60 feet.")
		return
	case moving && !encounter.Budget.BonusAction:
		unavailable("Your Bonus Action is already spent this turn.")
		return
	case !moving && !encounter.Budget.Action:
		unavailable("Your action is already spent this turn.")
		return
	case !moving && uses < 1:
		unavailable("No Wild Shape use remains.")
		return
	}
	p.Modifier = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.NaturesSanctuarySource}
	var inside []string
	for _, id := range encounter.SanctuaryMembers(pc.ID, ruling.Occupants) {
		inside = append(inside, encounterActorName(encounter, id))
	}
	who := "nobody on your side"
	if len(inside) > 0 {
		who = strings.Join(inside, ", ")
	}
	damage := srd521.NaturesWardResistance(envelope.Build.Features.Land)
	effect := fmt.Sprintf("Half Cover, and for your allies Resistance to %s damage, inside the Cube. In it now: %s.", damage, who)
	if moving {
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		p.Options = []string{fmt.Sprintf("Move your Nature's Sanctuary %d feet to a ruled point %d feet away. %s", ruling.MoveFeet, ruling.Distance, effect)}
	} else {
		p.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: srd521.FeatureWildShape, Amount: 1}}
		p.Options = []string{fmt.Sprintf("Nature's Sanctuary: a 15-foot Cube %d feet away for 1 minute or until you are Incapacitated, for 1 of %d Wild Shape uses (%d of %d remain). %s", ruling.Distance, uses, uses-1, maximum, effect)}
	}
	p.Available, p.Reason = true, ""
}
