package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// returnKey holds the answer about the spot a caster comes back to when they
	// end Etherealness, and blinkKey the space a blinking caster comes back to.
	returnKey     = "srd521_ethereal_return"
	returnProfile = "ethereal-return-v1"
	blinkKey      = "srd521_blink_return"
	// shuntMax is the farthest a creature can be put away from an occupied space.
	shuntMax = 1000

	etherealReason       = "You are on the Ethereal Plane. You can see the plane you left, but you can't touch it."
	etherealTargetReason = "You are on the Ethereal Plane. You can affect only what is there with you."
	etherealApartReason  = "It is on the Ethereal Plane, where you can't reach it."
	etherealTravelReason = "This spell finds nothing on the Ethereal Plane that could take you anywhere. End Etherealness first."
	etherealGateReason   = "Edda can't open a portal from the Ethereal Plane. End Etherealness first."
	etherealAgainReason  = "You are on the Ethereal Plane already. Cast there, the spell would end at once."
)

// EtherealOne is a creature that Etherealness holds on the Ethereal Plane, or that a Wind
// Walk holds.
type EtherealOne struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Party marks one of the owner's characters, and Recorded one whose Hit
	// Points are on record.
	Party    bool `json:"party,omitempty"`
	Recorded bool `json:"recorded,omitempty"`
	Caster   bool `json:"caster,omitempty"`
}

// etherealCast is one live Etherealness, with whose it is.
type etherealCast struct {
	Caster   uuid.UUID
	Name     string
	Location *uuid.UUID
	Stats    []byte
	Magic    StoryMagic
}

// etherealCasts are the live castings of Etherealness in a campaign.
func etherealCasts(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]etherealCast, error) {
	rows, err := database.Query(ctx, `SELECT id,name,current_location_id,stats FROM player_characters WHERE campaign_id=$1 AND stats->'`+StoryMagicKey+`' @> '[{"spell":"`+srd521.EtherealnessSpell+`"}]' ORDER BY id`, campaign)
	if err != nil {
		return nil, fmt.Errorf("read who is on the Ethereal Plane: %w", err)
	}
	defer rows.Close()
	var found []etherealCast
	for rows.Next() {
		var c etherealCast
		if err := rows.Scan(&c.Caster, &c.Name, &c.Location, &c.Stats); err != nil {
			return nil, err
		}
		found = append(found, c)
	}
	if err := rows.Err(); err != nil || len(found) == 0 {
		return nil, err
	}
	rows.Close()
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	var out []etherealCast
	for _, c := range found {
		for _, m := range StoryMagicOn(c.Stats, c.Location, now) {
			if m.Spell == srd521.EtherealnessSpell {
				c.Magic = m
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// etherealCreatures are the creatures of a campaign that Etherealness holds on
// the Ethereal Plane.
func etherealCreatures(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (map[uuid.UUID]bool, error) {
	casts, err := etherealCasts(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]bool{}
	for _, c := range casts {
		for _, one := range c.Magic.Ethereal {
			out[one.ID] = true
		}
	}
	return out, nil
}

// leaveEthereal takes creatures that went to another plane out of the castings
// of Etherealness that held them. One that holds nobody is over.
func leaveEthereal(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, gone []uuid.UUID) error {
	casts, err := etherealCasts(ctx, database, campaign)
	if err != nil || len(casts) == 0 {
		return err
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return err
	}
	for _, c := range casts {
		live := StoryMagicOn(c.Stats, c.Location, now)
		for i := range live {
			live[i].Ethereal = slices.DeleteFunc(live[i].Ethereal, func(o EtherealOne) bool { return slices.Contains(gone, o.ID) })
		}
		live = slices.DeleteFunc(live, func(m StoryMagic) bool { return m.Spell == srd521.EtherealnessSpell && len(m.Ethereal) == 0 })
		if err := SaveStoryMagic(ctx, database, campaign, c.Caster, live); err != nil {
			return err
		}
	}
	return nil
}

// etherealGate keeps the Ethereal Plane and the plane beside it apart. It takes
// the creatures of the other side out of an action's targets, and names why the
// actor can't do it, or "".
func etherealGate(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	ethereal, err := etherealCreatures(ctx, database, campaign)
	if err != nil || len(ethereal) == 0 {
		return "", err
	}
	away := ethereal[pc.ID]
	if away {
		if reason := etherealRefuses(intent, result); reason != "" {
			return reason, nil
		}
	}
	if result.apart, err = apartCreatures(ctx, database, campaign, ethereal, away, result); err != nil || len(result.apart) == 0 {
		return "", err
	}
	switch {
	case !result.without(result.apart):
		return "", nil
	case away:
		return etherealTargetReason, nil
	}
	return etherealApartReason, nil
}

// without takes creatures out of an action's targets. It reports an action that
// had targets and has none left.
func (s *StoredAction) without(gone map[uuid.UUID]bool) bool {
	had := len(s.Preview.Targets)
	s.Preview.Targets = slices.DeleteFunc(s.Preview.Targets, func(t ActionTarget) bool { return gone[t.ID] })
	s.Targets = slices.DeleteFunc(s.Targets, func(t MartialTarget) bool { return gone[t.ID] })
	if s.Cohort != nil {
		s.Cohort.Targets = slices.DeleteFunc(s.Cohort.Targets, func(t CohortTarget) bool { return gone[t.ID] || gone[t.Holder] })
		s.Preview.Targets = slices.DeleteFunc(s.Preview.Targets, func(t ActionTarget) bool {
			return !slices.ContainsFunc(s.Cohort.Targets, func(o CohortTarget) bool { return o.ID == t.ID })
		})
	}
	return had > 0 && len(s.Preview.Targets) == 0
}

// Apart reports a creature that is on the other side of the Ethereal Plane's
// border.
func (s *StoredAction) Apart(id uuid.UUID) bool { return s.apart[id] }

// apartCreatures are those of an action's targets that are creatures on the other
// side of the border.
func apartCreatures(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, ethereal map[uuid.UUID]bool, away bool, result *StoredAction) (map[uuid.UUID]bool, error) {
	if !away {
		return ethereal, nil
	}
	ids := []uuid.UUID{}
	for _, t := range result.Preview.Targets {
		ids = append(ids, t.ID)
	}
	for _, t := range result.Targets {
		ids = append(ids, t.ID)
	}
	if result.Cohort != nil {
		for _, t := range result.Cohort.Targets {
			ids = append(ids, t.ID, t.Holder)
		}
	}
	rows, err := database.Query(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND id=ANY($2) UNION SELECT id FROM player_characters WHERE campaign_id=$1 AND id=ANY($2)`, campaign, ids)
	if err != nil {
		return nil, fmt.Errorf("read the targets: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if !ethereal[id] {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// etherealRefuses is why nobody on the Ethereal Plane can take intent, or "".
func etherealRefuses(intent ActionIntent, result *StoredAction) string {
	switch intent.Kind {
	case combat.EncounterStart, combat.EncounterMount, srd521.OilDouse, srd521.GearUse, srd521.OpenDoor, srd521.AmmoRecoverAction,
		srd521.MinorIllusionTouch, srd521.DisguiseTouch, srd521.TerrainTouch,
		srd521.CoinPayment, srd521.TradeBuy, srd521.TradeSell, srd521.ProvisionBuy, srd521.ShipRepair, srd521.VehicleHitch, srd521.DeepWaterSwimHour:
		return etherealReason
	case srd521.SpellCast:
		spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID)
		if !ok || srd521.StoryUse(choice) && choice != srd521.StoryStride && choice != srd521.StoryStep && choice != srd521.StorySend {
			return ""
		}
		if choice == srd521.StoryStep || choice == srd521.StorySend {
			return etherealReason
		}
		switch spell.ID {
		case srd521.BlinkSpell, srd521.EtherealnessSpell:
			return etherealAgainReason
		case srd521.TeleportSpell, srd521.DimensionDoorSpell, srd521.TransportPlantsSpell, srd521.TreeStrideSpell:
			return etherealTravelReason
		case srd521.GateSpell:
			return etherealGateReason
		}
		if result.Cohort != nil && slices.ContainsFunc(result.Cohort.Targets, func(t CohortTarget) bool {
			return slices.Contains([]string{"area", "plant", "plant-area", "object", "located"}, t.Kind)
		}) {
			return etherealTargetReason
		}
	}
	return ""
}

// etherealFightLine says what a fight's rules do with Blink and Time Stop, or "".
func etherealFightLine(plan *CohortPlan) string {
	switch {
	case plan.Choice == srd521.StoryBlinkBack:
		return "Nobody makes an Opportunity Attack against you for it."
	case plan.Choice == srd521.StoryRoll:
		return "You can move in the sphere until your turn ends, at up to half your Speed."
	case srd521.StoryUse(plan.Choice):
		return ""
	case plan.Story.Wall != nil:
		return "In the fight, nobody gets past the wall to those on its other side."
	case plan.Spell.ID == srd521.BlinkSpell:
		return "As each of your turns ends, this one too, Edda rolls the d6. While you are away the others can't reach you, and you take no Reaction."
	case plan.Spell.ID == srd521.TimeStopSpell:
		return "Your turns follow this one. Edda ends the spell once something you do in them affects somebody else. It doesn't measure the 1,000 feet."
	}
	return ""
}

// etherealReturn is where a caster who ends Etherealness comes back, as the
// player said it, and what the storyteller says is there.
type etherealReturn struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Cast     uuid.UUID `json:"cast_id"`
	Where    string    `json:"where"`
	Free     bool      `json:"free"`
	// Who comes back in an occupied space, and Feet how far the nearest free one
	// is.
	Who  []uuid.UUID `json:"who"`
	Feet int         `json:"feet"`
}

func readEtherealReturn(stats []byte, location *uuid.UUID, cast StoryMagic) *etherealReturn {
	var stored map[string]json.RawMessage
	var r etherealReturn
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[returnKey], "profile", "location_id", "cast_id", "where", "free", "who", "feet") || json.Unmarshal(stored[returnKey], &r) != nil ||
		r.Profile != returnProfile || r.Location != *location || r.Cast != cast.Cast || r.Where == "" || !r.Free && (r.Feet < 1 || r.Feet > shuntMax || len(r.Who) == 0) {
		return nil
	}
	return &r
}

// comeBack is the form for ending Etherealness, or nil.
func (b *sceneBuilder) comeBack() *SceneForm {
	live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Spell == srd521.EtherealnessSpell })
	if i < 0 {
		return nil
	}
	cast := live[i]
	read := func(stats []byte) *etherealReturn { return readEtherealReturn(stats, b.pc.CurrentLocationID, cast) }
	now := read(b.pc.Stats)
	taken := &SceneWhen{Field: "free", Option: no}
	where := SceneField{ID: "where", Player: true, Label: "The spot you have reached, where you come back", Kind: SceneText, Max: storyTextMax}
	free := SceneField{ID: "free", about: "where", Label: "Is that space free of creatures and objects?", Kind: SceneOne, Options: yesNo()}
	who := SceneField{ID: "who", about: "where", When: taken, Label: "Who comes back in a space that isn't free", Kind: SceneMany}
	feet := feetField("feet", "How far the nearest free space is, in feet", 1, shuntMax, -1)
	feet.about, feet.When = "where", taken
	for _, one := range cast.Ethereal {
		who.Options = append(who.Options, SceneOption{ID: one.ID.String(), Label: one.Name})
	}
	if now != nil {
		where.Value, free.Value, who.Value = []string{now.Where}, []string{yesOr(now.Free)}, idStrings(now.Who)
		if !now.Free {
			feet = feetField("feet", feet.Label, 1, shuntMax, now.Feet)
			feet.about, feet.When = "where", taken
		}
	}
	form := &SceneForm{Title: "Where you come back from the Ethereal Plane", Help: "Whoever comes back in a space that isn't free is put into the nearest free one, and takes 2 Force damage for each foot of the way.", Fields: []SceneField{where, free, feet}}
	if len(cast.Ethereal) > 1 {
		form.Fields = slices.Insert(form.Fields, 2, who)
	}
	b.settle(form, returnKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		r := etherealReturn{Profile: returnProfile, Location: *b.pc.CurrentLocationID, Cast: cast.Cast, Where: v.one("where"), Free: v.one("free") == yes, Who: []uuid.UUID{}}
		if r.Free {
			return r, nil
		}
		r.Feet = v.number("feet")
		if r.Who = v.ids("who"); len(cast.Ethereal) == 1 {
			r.Who = []uuid.UUID{cast.Ethereal[0].ID}
		}
		if len(r.Who) == 0 {
			return nil, fmt.Errorf("Say who comes back in a space that isn't free.")
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		r := ruling.Facts[returnKey].(etherealReturn)
		ruling.Text = "The GM ruled that the space is free where you come back: “" + r.Where + "”."
		if !r.Free {
			names := []string{}
			for _, one := range cast.Ethereal {
				if slices.Contains(r.Who, one.ID) {
					names = append(names, one.Name)
				}
			}
			ruling.Text = fmt.Sprintf("The GM ruled that %s would come back in an occupied space: “%s”. The nearest free one is %d feet away.", joinNames(names), r.Where, r.Feet)
		}
		return ruling, nil
	}
	return form
}

// etherealCompanyLine tells the storyteller that somebody else's Etherealness
// holds a character, or "".
func etherealCompanyLine(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) (string, error) {
	casts, err := etherealCasts(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	for _, c := range casts {
		if c.Caster != actor && slices.ContainsFunc(c.Magic.Ethereal, func(o EtherealOne) bool { return o.ID == actor }) {
			return "is on the Border Ethereal through " + c.Name + "'s Etherealness: they see this plane in gray, up to 60 feet away, but can't touch anything here, and nobody here perceives them without special means", nil
		}
	}
	return "", nil
}

// rules says in the preview where the caster comes back and what it costs.
func (r *etherealReturn) rules() string {
	switch {
	case r == nil:
		return ""
	case r.Free:
		return " You come back here: “" + r.Where + "”."
	}
	return fmt.Sprintf(" You come back here: “%s”. A space there isn't free: whoever is in it is put %d feet away and takes %d Force damage.", r.Where, r.Feet, srd521.ShuntDamage(r.Feet))
}

// blinkBack is the form for the space a blinking caster comes back to, or nil
// when the fight doesn't wait for it.
func (b *sceneBuilder) blinkBack() *SceneForm {
	if !b.fighting() || !b.enc.Budget.Returned || b.enc.Active().ID != b.pc.ID {
		return nil
	}
	form := b.landing(blinkKey, srd521.BlinkFeet, "Your character comes back in a free space they can see, within 10 feet of the one they left. Distances are in steps of 5 feet.", "The GM ruled on where the character comes back from the Ethereal Plane.")
	form.Title = "Where you come back from the Ethereal Plane"
	return form
}

// prepareEtherealUse reads what coming back from the Ethereal Plane needs. It
// returns why the caster can't, or "".
func prepareEtherealUse(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan) (string, error) {
	story := plan.Story
	switch {
	case plan.Choice == srd521.StoryBlinkBack:
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return "", err
		}
		if enc == nil || enc.Status != "active" || enc.Active().ID != pc.ID || !enc.Budget.Returned {
			return "You choose that in a fight, first thing on a turn that brings you back from the Ethereal Plane.", nil
		}
		if story.Landing, _ = readLanding(pc.Stats, pc.CurrentLocationID, blinkKey, srd521.BlinkFeet); story.Landing.FeetFrom(enc) == nil {
			return "The storyteller has to say how far the space you come back to is from each creature in the fight.", nil
		}
	case plan.Choice == srd521.StoryEnd && story.Spell.ID == srd521.EtherealnessSpell:
		i := slices.IndexFunc(story.Live, func(m StoryMagic) bool { return m.Spell == srd521.EtherealnessSpell })
		if story.Return = readEtherealReturn(pc.Stats, pc.CurrentLocationID, story.Live[i]); story.Return == nil {
			return "Say where you come back, and ask the storyteller whether that space is free.", nil
		}
	}
	return "", nil
}
