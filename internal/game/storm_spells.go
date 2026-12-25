package game

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	nextTurn := " In a fight the next turn comes at the start of yours. Outside one, let it come with "
	cohortRules[srd521.StormOfVengeanceSpell] = "A churning storm cloud with a 300-foot radius forms above a ruled point within 1 mile while you concentrate, up to 1 minute. Thunder: each creature under it, you too, makes a Constitution saving throw or takes 2d6 Thunder damage and has the Deafened condition until the spell ends. At the start of each of your later turns the storm does something else to whoever is under it. Turn 2: acidic rain, 4d6 Acid damage. Turn 3: six bolts of lightning strike six different creatures of your choice, 10d6 Lightning damage or half as much with a Dexterity saving throw. Turn 4: hailstones, 2d6 Bludgeoning damage. Turns 5 to 10: gusts and freezing rain, 1d6 Cold damage each time, and from then on the area is Difficult Terrain and Heavily Obscured and nobody can make ranged attacks with weapons there." + nextTurn + "`storm-of-vengeance:next-turn`."
	cohortRules[srd521.TsunamiSpell] = "A wall of water up to 300 feet long, 300 feet high and 50 feet thick springs into existence at a ruled point within 1 mile while you concentrate, up to 6 rounds. It takes 1 minute to cast. Each creature in the area makes a Strength saving throw: 6d10 Bludgeoning damage, or half on a success. At the start of each of your later turns the wall and whoever is in it move 50 feet away from you, and each Huge or smaller creature in it or in its way makes a Strength saving throw or takes 5d10 Bludgeoning damage, once a round. At the end of the turn the wall is 50 feet lower and the damage 1d10 less; at 0 feet the spell ends. A creature in the wall must make a Strength (Athletics) check against your spell save DC to move at all." + nextTurn + "`tsunami:next-turn`."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.StormOfVengeanceSpell, srd521.TsunamiSpell)
}

const (
	fieldBolts  = "bolts"
	fieldHeight = "wave_height"
	fieldStorm  = "storm"
	fieldWalks  = "walks"
	fieldFeet   = "thorn_feet"
	fieldSearch = "searches"
)

// StormRuling is what a spell that brings a storm or a wave needs besides who is in its
// area.
type StormRuling struct {
	// Outdoors says that the caster of a Call Lightning is outdoors in a storm, and Weather
	// is the ruling on the scene's weather for which it was said.
	Outdoors bool      `json:"outdoors,omitempty"`
	Weather  uuid.UUID `json:"weather_id,omitzero"`
	// Bolts are the creatures that the lightning of a Storm of Vengeance strikes.
	Bolts []uuid.UUID `json:"bolt_ids,omitempty"`
	// Height is how high a Tsunami rose.
	Height int `json:"height_feet,omitempty"`
	// Turn is the turn of the live spell that the ruling was made on, and 0 before the cast.
	Turn int `json:"turn,omitempty"`
	// Walks are the creatures that travel Feet over the thorns of a Spike Growth in the next
	// 6 seconds, and Searches those of them that search the ground first.
	Walks    []uuid.UUID `json:"walk_ids,omitempty"`
	Feet     int         `json:"feet,omitempty"`
	Searches []uuid.UUID `json:"search_ids,omitempty"`
}

// valid reports a ruling that spell can use over these creatures.
func (s *StormRuling) valid(spell string, creatures []uuid.UUID) bool {
	if s == nil {
		return spell != srd521.TsunamiSpell
	}
	sky, bolts, wave := s.Outdoors || s.Weather != uuid.Nil, len(s.Bolts) > 0, s.Height != 0
	if s.Turn < 0 {
		return false
	}
	among := func(ids, all []uuid.UUID) bool {
		return !repeats(ids) && !slices.ContainsFunc(ids, func(id uuid.UUID) bool { return !slices.Contains(all, id) })
	}
	if spell == srd521.SpikeGrowthSpell {
		return !sky && !bolts && !wave && among(s.Walks, creatures) && among(s.Searches, s.Walks) && s.Feet <= srd521.ThornFeetMost && (s.Feet >= 5 || s.Feet == 0 && len(s.Walks) == 0)
	}
	if len(s.Walks) > 0 || s.Feet != 0 || len(s.Searches) > 0 {
		return false
	}
	switch spell {
	case srd521.CallLightningSpell:
		return !bolts && !wave && s.Turn == 0
	case srd521.StormOfVengeanceSpell:
		return !sky && !wave && len(s.Bolts) <= srd521.StormBolts && among(s.Bolts, creatures)
	case srd521.TsunamiSpell:
		return !sky && !bolts && s.Height > 0 && s.Height <= srd521.TsunamiHeight && s.Height%srd521.TsunamiShrink == 0
	}
	return srd521.ZoneTurns(spell) && !sky && !bolts && !wave
}

// spent reports a ruling on a spell that was live already, which says nothing about a new
// cast of it.
func (r AreaRuling) spent() bool { return r.Storm != nil && r.Storm.Turn != 0 }

// StormTargets are the creatures that the lightning strikes: those the caster chose, or
// without a choice the first living foes in the area of a fight.
func StormTargets(r AreaRuling, inside []uuid.UUID, enc *combat.Encounter) []uuid.UUID {
	out := []uuid.UUID{}
	if r.Storm != nil {
		for _, id := range r.Storm.Bolts {
			if slices.Contains(inside, id) {
				out = append(out, id)
			}
		}
		return out
	}
	if enc == nil || enc.Status != "active" {
		return out
	}
	for _, a := range enc.Actors {
		if len(out) < srd521.StormBolts && enc.Living(a.ID) && slices.Contains(inside, a.ID) && !enc.Away(a.ID) {
			out = append(out, a.ID)
		}
	}
	return out
}

// underStorm says whether the caster of a Call Lightning is outdoors in a storm, or why
// that is still open.
func underStorm(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, location *uuid.UUID, r AreaRuling) (bool, string, error) {
	weather, err := ReadScenePrecipitation(ctx, database, campaign, location)
	if err != nil {
		return false, "", err
	}
	if r.Storm != nil && r.Storm.Weather == weather.id() {
		return r.Storm.Outdoors, "", nil
	}
	if weather.Heavy() {
		return false, "The GM has to say whether you are outdoors in a storm.", nil
	}
	return false, "", nil
}

func (w *ScenePrecipitation) id() uuid.UUID {
	if w == nil {
		return uuid.Nil
	}
	return w.ID
}

// prepareNextTurn resolves the area of a spell whose next turn its caster lets come
// outside a fight.
func prepareNextTurn(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	spell := plan.Spell
	cast := liveAreaCast(casting, spell.ID, now)
	if cast == nil {
		return "You have no live " + spell.Label + ".", nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" {
		return "In a fight the spell's next turn comes at the start of yours.", nil
	}
	turn := srd521.SpellTurn(casting.Concentration, now) + 1
	if now+srd521.NextTurnSeconds >= casting.Concentration.ExpiresAt {
		return spell.Label + " has no turn left.", nil
	}
	ruling, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, spell, cast.SlotLevel)
	switch {
	case !ok || !ruling.Stands(pc.CurrentLocationID, enc), spell.ID != srd521.StormOfVengeanceSpell && (ruling.Storm == nil || ruling.Storm.Turn != turn-1):
		return "The GM has to say who is in your " + spell.Label + " now.", nil
	case spell.ID == srd521.StormOfVengeanceSpell && turn == srd521.StormBoltTurn && ruling.Storm == nil:
		return "Choose first whom the lightning strikes.", nil
	}
	for _, id := range ruling.Near {
		// The hot side of a Wall of Fire burns whoever is close to it.
		if spell.ID == srd521.WallOfFireSpell && !slices.Contains(ruling.Creatures, id) {
			ruling.Creatures = append(slices.Clip(ruling.Creatures), id)
		}
	}
	saves := spell.ID != srd521.StormOfVengeanceSpell && spell.ID != srd521.WallOfFireSpell && spell.ID != srd521.SpikeGrowthSpell
	area, reason, err := resolveArea(ctx, database, campaign, pc, spell, ruling, enc, saves, lock)
	if err != nil || area == nil {
		return reason, err
	}
	if spell.ID == srd521.SpikeGrowthSpell {
		for _, t := range area.Creatures {
			if !slices.Contains(ruling.Storm.Searches, t.ID) {
				continue
			}
			if _, known, err := NoticeCheck(ctx, database, campaign.ID, t.ID); err != nil || !known {
				return "Edda doesn't know how well " + t.Name + " notices things.", err
			}
		}
	}
	plan.Area, plan.RepeatSlot, plan.Turn = area, cast.SlotLevel, turn
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: spell.Label + ": " + area.Names(), Raw: pc.Stats}}
	return "", nil
}

// turnOption tells the player what the next turn of the spell does.
func (p *CohortPlan) turnOption(dc int) string {
	if srd521.ZoneTurns(p.Spell.ID) {
		return p.zoneTurnOption(dc)
	}
	names := func(ids []uuid.UUID) string {
		return nobodyOr(slices.DeleteFunc(slices.Clone(p.Area.Creatures), func(t CohortTarget) bool { return !slices.Contains(ids, t.ID) }))
	}
	if p.Spell.ID == srd521.TsunamiSpell {
		d := srd521.WaveDamage(p.Turn)
		return fmt.Sprintf("Turn %d: the wave rolls %d feet farther away from you. Huge or smaller creatures in it or in its way make a DC %d Strength saving throw or take %dd%d Bludgeoning damage: %s. Then it is %d feet high.",
			p.Turn, srd521.TsunamiMoves, dc, d.Count, d.Sides, names(p.Area.Ruling.Creatures), srd521.WaveHeight(p.Area.Ruling.Storm.Height, p.Turn))
	}
	storm, _ := srd521.StormTurnOf(p.Turn)
	d := storm.Damage
	if storm.Bolts {
		return fmt.Sprintf("Turn %d: %s and hit %s. Each takes %dd%d %s damage, or half as much with a DC %d Dexterity saving throw.", p.Turn, storm.Tells, names(StormTargets(p.Area.Ruling, p.Area.Ruling.Creatures, nil)), d.Count, d.Sides, capitalized(d.Type), dc)
	}
	return fmt.Sprintf("Turn %d: %s. Each of these takes %dd%d %s damage: %s.", p.Turn, storm.Tells, d.Count, d.Sides, capitalized(d.Type), names(p.Area.Ruling.Creatures))
}

// spellTurn is the turn that the caster's live spell is on, and 0 before the cast.
func (b *sceneBuilder) spellTurn(spell string) int {
	if b.build.Casting == nil || liveAreaCast(b.build.Casting, spell, b.now) == nil {
		return 0
	}
	if b.fighting() && b.enc.Zone != nil && b.enc.Zone.Spell == spell && b.enc.Zone.Stage > 0 {
		return b.enc.Zone.Stage
	}
	return srd521.SpellTurn(b.build.Casting.Concentration, b.now)
}

// stormArea adds to the form of an area what a storm or a wave needs besides. It returns
// how the answers are read.
func (b *sceneBuilder) stormArea(form *SceneForm, spell srd521.CohortSpell, known []CohortTarget, creatures []SceneOption, ruling AreaRuling) (func(SceneAnswers, *AreaRuling) error, error) {
	turn, was := b.spellTurn(spell.ID), ruling.Storm
	if was == nil {
		was = &StormRuling{}
	}
	switch spell.ID {
	case srd521.CallLightningSpell:
		if turn > 0 {
			// Its later bolts are as strong as the storm that the caster took control of.
			return func(_ SceneAnswers, r *AreaRuling) error { r.Storm = ruling.Storm; return nil }, nil
		}
		weather, err := ReadScenePrecipitation(b.ctx, b.db, b.campaign.ID, b.pc.CurrentLocationID)
		if err != nil {
			return nil, err
		}
		said, outdoors := ruling.Storm != nil && was.Weather == weather.id(), weather.Heavy()
		if said {
			outdoors = was.Outdoors
		}
		form.Needed = form.Needed || weather.Heavy() && !said
		form.Fields = append(form.Fields, SceneField{ID: fieldStorm, Label: "You are outdoors in a storm, so each bolt deals 1d10 more", Kind: SceneOne, Options: yesNo(), Value: []string{yesOr(outdoors)}})
		return func(v SceneAnswers, r *AreaRuling) error {
			r.Storm = &StormRuling{Outdoors: v.one(fieldStorm) == yes, Weather: weather.id()}
			return nil
		}, nil

	case srd521.StormOfVengeanceSpell:
		form.Help += " The storm strikes everyone under its cloud, you too."
		if turn == 0 || turn >= srd521.StormBoltTurn {
			return func(_ SceneAnswers, _ *AreaRuling) error { return nil }, nil
		}
		others := slices.DeleteFunc(slices.Clone(creatures), func(o SceneOption) bool { return o.ID == b.pc.ID.String() })
		inside := []uuid.UUID{}
		for _, t := range known {
			if slices.Contains(ruling.Creatures, t.ID) {
				inside = append(inside, t.ID)
			}
		}
		form.Help += fmt.Sprintf(" On its third turn %d bolts of lightning strike %d different creatures or objects of the caster's choice.", srd521.StormBolts, srd521.StormBolts)
		form.Needed = form.Needed || !b.fighting() && turn == srd521.StormBoltTurn-1 && ruling.Storm == nil
		form.Fields = append(form.Fields, SceneField{ID: fieldBolts, Player: true, Label: fmt.Sprintf("Whom the lightning strikes on the storm's third turn, up to %d of those under the cloud", srd521.StormBolts), Kind: SceneMany, Options: others, Value: idStrings(StormTargets(ruling, inside, b.enc))})
		form.own = func(v SceneAnswers) error {
			if len(v.ids(fieldBolts)) > srd521.StormBolts {
				return fmt.Errorf("Lightning strikes at most %d creatures.", srd521.StormBolts)
			}
			return nil
		}
		return func(v SceneAnswers, r *AreaRuling) error {
			if err := form.own(v); err != nil {
				return err
			}
			r.Storm = &StormRuling{Turn: turn, Bolts: slices.DeleteFunc(v.ids(fieldBolts), func(id uuid.UUID) bool { return !slices.Contains(r.Creatures, id) })}
			return nil
		}, nil

	case srd521.TsunamiSpell:
		form.Help += fmt.Sprintf(" The wave is %d feet thick.", srd521.TsunamiThick)
		height := was.Height
		if height == 0 {
			height = srd521.TsunamiHeight
		}
		if turn == 0 {
			f := SceneField{ID: fieldHeight, Player: true, Label: "How high the wave rises. It loses 50 feet each turn", Kind: SceneOne, Value: []string{strconv.Itoa(height)}}
			for feet := srd521.TsunamiHeight; feet > 0; feet -= srd521.TsunamiShrink {
				f.Options = append(f.Options, SceneOption{ID: strconv.Itoa(feet), Label: fmt.Sprintf("%d feet", feet)})
			}
			form.Fields = append(form.Fields, f)
			return func(v SceneAnswers, r *AreaRuling) error {
				r.Storm = &StormRuling{Height: v.number(fieldHeight)}
				return nil
			}, nil
		}
		form.Help += fmt.Sprintf(" At the start of each of your turns it rolls %d feet farther away from you and takes along whoever is in it.", srd521.TsunamiMoves)
		if !b.fighting() {
			form.Help += " Say who is in it or in its way as it rolls on."
			form.Needed = form.Needed || was.Turn != turn
		}
		return func(_ SceneAnswers, r *AreaRuling) error {
			r.Storm = &StormRuling{Height: height, Turn: turn}
			return nil
		}, nil
	}
	if srd521.ZoneTurns(spell.ID) && turn > 0 && !b.fighting() {
		b.zoneTurnForm(form, spell.ID, was.Turn != turn)
		if spell.ID == srd521.SpikeGrowthSpell {
			b.thornFields(form, creatures, was)
		}
		return func(v SceneAnswers, r *AreaRuling) error {
			r.Storm = &StormRuling{Turn: turn}
			if spell.ID == srd521.SpikeGrowthSpell {
				r.Storm.walks(v, r.Creatures)
			}
			return nil
		}, nil
	}
	return func(_ SceneAnswers, _ *AreaRuling) error { return nil }, nil
}

// stormText adds what a storm's or a wave's ruling says besides who is in the area.
func stormText(spell string, creatures []SceneOption, s *StormRuling) string {
	switch {
	case s == nil:
	case spell == srd521.CallLightningSpell && s.Outdoors:
		return " The caster is outdoors in a storm."
	case len(s.Bolts) > 0:
		return " Lightning will strike " + labelsOf(creatures, s.Bolts) + "."
	case len(s.Walks) > 0:
		out := fmt.Sprintf(" %s will travel %d feet over the thorns", labelsOf(creatures, s.Walks), s.Feet)
		if len(s.Searches) > 0 {
			out += ", and " + labelsOf(creatures, s.Searches) + " will search the ground first"
		}
		return out + "."
	case spell == srd521.TsunamiSpell && s.Turn == 0:
		return fmt.Sprintf(" The wave rises %d feet high.", s.Height)
	}
	return ""
}
