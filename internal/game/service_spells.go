package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Planar Binding and Simulacrum (srd521/service_spells.go; docs/spell-cohort.md). The
// caster's record names the servant, and the servant's row holds the bond
// (srd521.SummonKey). Either is over with the other (db.SettlePolymorphs). What the
// servant is told to do is the storyteller's to play. In a fight it is an ally.

// ServantRecord is the creature that a Planar Binding holds or a Simulacrum made.
type ServantRecord struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Of is the creature a simulacrum copies, and Friends who else it is Friendly to.
	Of      string `json:"of,omitempty"`
	Friends string `json:"friends,omitempty"`
	// Block and Version are the stat block of an ally that Planar Ally brought, Feet how far
	// from the caster it appeared, and Paid what it got for its service.
	Block   string `json:"stat_block,omitempty"`
	Version string `json:"version,omitempty"`
	Feet    int    `json:"distance_feet,omitempty"`
	Paid    string `json:"paid,omitempty"`

	// What settleServants reads: its Hit Points and a simulacrum's maximum, whether it is
	// where its caster is or on another plane, where that is, whether it stays there, and
	// whether its caster has just finished a Long Rest.
	hp, max             int
	here, apart, stays  bool
	place               string
	rested, alive, read bool
}

// missing are the Hit Points a repair can restore now.
func (s *ServantRecord) missing() int {
	if s == nil || !s.here || !s.rested {
		return 0
	}
	return max(0, s.max-s.hp)
}

// servantRuling is which creature a casting binds or copies, or which servant a later use
// is about, and what the player decides for it.
type servantRuling struct {
	Of uuid.UUID `json:"of"`
	// Stays says that it keeps to where it is when the character goes elsewhere.
	Stays   bool   `json:"stays,omitempty"`
	Friends string `json:"friends,omitempty"`
	// Points are the Hit Points of a repair.
	Points int `json:"points,omitempty"`
	// Ally is what a Planar Ally brings, and Bargain what it asks for a service.
	Ally    *allyRuling    `json:"ally,omitempty"`
	Bargain *bargainRuling `json:"bargain,omitempty"`
}

// ServantPlan is what a casting makes, or a later use does with a servant.
type ServantPlan struct {
	Name string
	// Slug, Size and MaxHP are what a casting copies or binds.
	Slug, Size string
	MaxHP      int
	Stays      bool
	Friends    string
	Points     int
	// Feet is how far from the caster an ally appears. Seconds is how long it serves then,
	// and Paid what for.
	Feet, Seconds int
	Paid          string
	// Coins pay for a repair or an ally, and After is what is left of them.
	Coins *CoinHolding
	After srd521.Coins
}

// settleStory works out what each clone, each servant and the soul of a Magic Jar among
// live can do now. The caster is pc.
func settleStory(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, live []StoryMagic, now int) error {
	if err := settleClones(ctx, database, campaign, pc, live, now); err != nil {
		return err
	}
	if err := settleJar(ctx, database, campaign, pc, live); err != nil {
		return err
	}
	for _, m := range live {
		s := m.Servant
		if s == nil {
			continue
		}
		var location *uuid.UUID
		var plane, own string
		var bond []byte
		err := database.QueryRow(ctx, `SELECT COALESCE(n.hp,0),n.alive,n.location_id,COALESCE(l.name,''),COALESCE(l.properties->>'`+srd521.PlaneKey+`',''),
 COALESCE((SELECT c.properties->>'`+srd521.PlaneKey+`' FROM locations c WHERE c.id=$3 AND c.campaign_id=n.campaign_id),''),n.properties->'`+srd521.SummonKey+`'
 FROM npcs n LEFT JOIN locations l ON l.id=n.location_id AND l.campaign_id=n.campaign_id WHERE n.id=$1 AND n.campaign_id=$2`, s.ID, campaign, pc.CurrentLocationID).Scan(&s.hp, &s.alive, &location, &s.place, &plane, &own, &bond)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read the servant: %w", err)
		}
		summon, err := srd521.DecodeSummon(bond)
		if free := m.free(); err != nil || free != (summon == nil) || !free && summon.CastID != m.Cast.String() {
			continue
		} else if free {
			summon = &srd521.Summon{}
		}
		var stored struct {
			Build srd521.Build `json:"srd521"`
		}
		_ = json.Unmarshal(pc.Stats, &stored)
		s.read, s.max, s.stays = true, summon.MaxHP, summon.Stays
		s.here = s.alive && location != nil && pc.CurrentLocationID != nil && *location == *pc.CurrentLocationID
		s.apart = location != nil && !srd521.SamePlane(plane, own)
		s.rested = srd521.RestedAt(&stored.Build, now)
	}
	return nil
}

// servantNotes say for the player who the servant is and where.
func (m StoryMagic) servantNotes() []string {
	s := m.Servant
	if s == nil || !s.read {
		return nil
	}
	out := []string{s.Name + " serves you"}
	if m.free() {
		out = []string{s.Name + " waits to hear what you ask of it"}
	}
	if m.Spell == srd521.SimulacrumSpell {
		out = []string{fmt.Sprintf("of %s, %d of %d Hit Points", s.Of, s.hp, s.max)}
	}
	switch {
	case s.here && (s.stays || m.free()):
		out = append(out, "it stays here when you leave")
	case !s.here && s.place != "":
		out = append(out, "at "+s.place)
	}
	return out
}

// servantLine tells the storyteller about a servant, as what the character has.
func (m StoryMagic) servantLine(now int) string {
	s, out := m.Servant, ""
	if m.Spell == srd521.PlanarAllySpell {
		return m.allyLine(now)
	}
	if m.Spell == srd521.SimulacrumSpell {
		out = fmt.Sprintf("has a simulacrum of %s, “%s”: a Construct made of snow, with the statistics %s had then and %d of %d Hit Points. It is Friendly to the character", s.Of, s.Name, s.Of, s.hp, s.max)
		if s.Friends != "" {
			out += " and to these: “" + s.Friends + "”"
		}
		out += ", and obeys the character. It can't cast Simulacrum, gains no levels and takes no rests. Nothing heals it but the character's repair right after a Long Rest, on the character sheet. At 0 Hit Points it melts away"
	} else {
		out = fmt.Sprintf("has bound %s to its service with Planar Binding, for %s more. It follows the character's orders to the best of its ability, and knows only what it is told. The spell makes it no friendlier: if it is Hostile, it tries to twist the orders for its own ends", s.Name, srd521.TimeLeft(m.Until-now))
	}
	out += ". Its order now: “" + m.What + "”. "
	switch {
	case s.here && s.stays:
		return out + "It is here, and stays here when the character leaves"
	case s.here:
		return out + "It is here, and goes along with the character. When an order sends it away, move it with update_npc"
	}
	out += fmt.Sprintf("It is not here (npc_id %s)", s.ID)
	if s.place != "" {
		out += ", but at " + s.place
	}
	switch {
	case m.Spell == srd521.SimulacrumSpell:
		return out
	case s.apart:
		return out + fmt.Sprintf(", on another plane than the character. Once it has done all it was told, it goes back to where it was bound, %s (location_id %s), and stays there until the spell ends: move it with update_npc", m.Place, m.Location)
	}
	return out + ". Once it has done all it was told, it travels to the character to say so: move it with update_npc"
}

// servantTargets are the creatures that a casting can bind or copy, and why it can't do so
// with others.
func servantTargets(ctx context.Context, database statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, spell srd521.StorySpell, lock bool) (able []CohortTarget, refused []string, err error) {
	feet := spell.RangeFeet
	if spell.ID == srd521.SimulacrumSpell {
		feet = srd521.SimulacrumRangeFeet
	}
	all, refused, err := shapeable(ctx, database, c, pc, CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, Raw: pc.Stats}, cohortNeeds{rangeFeet: feet}, lock)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range all {
		if t.Shape.Own == nil {
			continue
		}
		reason := srd521.ServesReason(spell.ID, t.Name, *t.Shape.Own)
		if reason == "" {
			reason = t.Shape.heldElsewhere(t.Name)
		}
		if reason == "" {
			able = append(able, t)
			continue
		}
		refused = append(refused, reason)
	}
	return able, refused, nil
}

const (
	servantGoes  = "along"
	servantStays = "stays"
)

// service is the form of Planar Binding and Simulacrum: whom the spell takes and what the
// servant is told, or what a later use does with it.
func (b *sceneBuilder) service(s SceneSubject) (*SceneForm, error) {
	choice := storyChoice(s.Choice)
	spell, _ := srd521.StorySpellByID(s.Spell)
	switch {
	case !spell.StoryAsks(choice):
		return nil, nil
	case choice == srd521.StoryBargain:
		return b.bargain(spell)
	case spell.ID == srd521.PlanarAllySpell:
		return b.ally(spell)
	}
	of := SceneField{ID: "of", Player: true, Label: "The creature you bind", Kind: SceneOne}
	if spell.ID == srd521.SimulacrumSpell {
		of.Label = "The creature you copy"
	}
	var servants []StoryMagic
	most := 0
	if srd521.StoryUse(choice) {
		of.Label = "Your servant"
		live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
		if err := settleStory(b.ctx, b.db, b.campaign.ID, b.pc, live, b.now); err != nil {
			return nil, err
		}
		for _, m := range live {
			if m.Spell == spell.ID && slices.ContainsFunc(m.uses(b.now), func(c srd521.SpellChoice) bool { return c.ID == choice }) {
				servants, most = append(servants, m), max(most, m.Servant.missing())
				of.Options = append(of.Options, SceneOption{ID: m.Cast.String(), Label: m.Servant.Name, Detail: m.What})
			}
		}
	} else {
		if company, err := b.companyFirst(); company != nil || err != nil {
			return company, err
		}
		able, _, err := servantTargets(b.ctx, b.db, b.campaign, b.pc, spell, b.lock)
		if err != nil {
			return nil, err
		}
		for _, t := range able {
			of.Options = append(of.Options, SceneOption{ID: t.ID.String(), Label: t.Name, Detail: fmt.Sprintf("%d feet from you", t.Distance)})
		}
	}
	if len(of.Options) == 0 {
		return nil, nil
	}
	of.Value = []string{of.Options[0].ID}
	what := SceneField{ID: "what", Player: true, Label: spell.AsksFor(choice), Kind: SceneText, Max: storyTextMax}
	goes := SceneField{ID: "goes", Player: true, Label: "When you go to another place", Kind: SceneOne, Options: []SceneOption{{ID: servantGoes, Label: "It comes along"}, {ID: servantStays, Label: "It stays where it is"}}, Value: []string{servantGoes}}
	friends := SceneField{ID: "friends", Player: true, Label: "Who else it is friendly to", Kind: SceneText, Max: storyTextMax, Optional: true}
	points := SceneField{ID: "points", Player: true, Label: fmt.Sprintf("How many Hit Points you restore, for %d GP each", srd521.SimulacrumPointGP), Kind: SceneNumber, Min: 1, Max: most}
	possible := SceneField{ID: "possible", about: "of", Label: spell.CheckFor(choice, max(spell.Level, s.SlotLevel)), Kind: SceneOne, Options: []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}}
	why := SceneField{ID: "why", about: "of", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	if len(servants) == 1 {
		m := servants[0]
		what.Value = []string{m.What}
		if m.Servant.stays {
			goes.Value = []string{servantStays}
		}
		if m.Servant.Friends != "" {
			friends.Value = []string{m.Servant.Friends}
		}
	}
	now := readStoryRuling(b.pc.Stats, b.pc.CurrentLocationID, spell, choice, s.SlotLevel)
	if now != nil {
		of.Value, what.Value, goes.Value, friends.Value = []string{now.Servant.Of.String()}, []string{now.What}, []string{servantGoes}, nil
		if now.Servant.Stays {
			goes.Value = []string{servantStays}
		}
		if now.Servant.Friends != "" {
			friends.Value = []string{now.Servant.Friends}
		}
		if now.Servant.Points > 0 {
			points.Value = []string{strconv.Itoa(now.Servant.Points)}
		}
		if !srd521.StoryUse(choice) {
			possible.Value = []string{yes}
			if !now.Possible {
				possible.Value, why.Value = []string{no}, []string{now.Why}
			}
		}
	}
	form := &SceneForm{Title: "What you do with " + spell.Label, Help: storyEffect(spell, choice, max(spell.Level, s.SlotLevel), "your character")}
	switch choice {
	case srd521.StoryRepair:
		form.Fields = []SceneField{of, points}
	case srd521.StoryOrder:
		form.Fields = []SceneField{of, what, goes}
	default:
		form.Fields = []SceneField{of, what, goes, possible, why}
	}
	if spell.ID == srd521.SimulacrumSpell && choice != srd521.StoryRepair {
		form.Fields = slices.Insert(form.Fields, 3, friends)
	}
	b.settle(form, storyRulingKey, "", func(stats []byte) bool {
		return readStoryRuling(stats, b.pc.CurrentLocationID, spell, choice, s.SlotLevel) == nil
	}, func(v SceneAnswers) (any, error) {
		id, err := uuid.Parse(v.one("of"))
		if err != nil {
			return nil, err
		}
		r := storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, Slot: storySlot(spell, s.SlotLevel), What: v.one("what"), Possible: v.one("possible") != no, Why: v.one("why"),
			Servant: &servantRuling{Of: id, Stays: v.one("goes") == servantStays, Friends: v.one("friends"), Points: v.number("points")}}
		if choice == srd521.StoryRepair {
			r.What = "repair"
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		name := ""
		if i := slices.IndexFunc(of.Options, func(o SceneOption) bool { return o.ID == v.one("of") }); i >= 0 {
			name = of.Options[i].Label
		}
		switch {
		case choice == srd521.StoryRepair:
			ruling.Text = fmt.Sprintf("You chose to restore %s Hit Points to %s.", v.one("points"), name)
		case choice == srd521.StoryOrder:
			ruling.Text = fmt.Sprintf("You chose an order for %s: “%s”.", name, v.one("what"))
		case v.one("possible") == no:
			ruling.Text = fmt.Sprintf("The GM ruled that %s can't take %s. %s", spell.Label, name, sentence(capitalized(v.one("why"))))
		default:
			ruling.Text = fmt.Sprintf("The GM ruled that %s can take %s. The first order: “%s”.", spell.Label, name, v.one("what"))
		}
		return ruling, nil
	}
	form.Needed = now == nil || !now.Possible
	return form, nil
}

// prepareService prepares a casting of Planar Binding or Simulacrum, or a later use of a
// servant. It returns why that can't be done, or "".
func prepareService(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	story := plan.Story
	spell, r := story.Spell, story.Ruling
	if spell.ID == srd521.PlanarAllySpell {
		return prepareAlly(ctx, database, campaign, pc, plan, lock)
	}
	if srd521.StoryUse(plan.Choice) {
		return prepareServantUse(ctx, database, campaign, pc, plan, lock)
	}
	able, refused, err := servantTargets(ctx, database, campaign, pc, spell, lock)
	if err != nil {
		return "", err
	}
	plan.MaxTargets, plan.Targets, plan.Form = 1, nil, refused
	if len(able) == 0 {
		none := "No Celestial, Elemental, Fey or Fiend you know of is within 60 feet of you."
		if spell.ID == srd521.SimulacrumSpell {
			none = "No Beast or Humanoid you know of is within 10 feet of you. Edda can't copy a player's character."
		}
		return strings.Join(append(refused, none), " "), nil
	}
	ask := "Say which creature the spell binds and what you order it to do first, and ask the storyteller whether it stays in range."
	if spell.ID == srd521.SimulacrumSpell {
		ask = "Say which creature you copy and what you order your simulacrum to do first, and ask the storyteller whether the creature stays near, with enough ice or snow."
	}
	if r == nil {
		return ask, nil
	}
	i := slices.IndexFunc(able, func(t CohortTarget) bool { return t.ID == r.Servant.Of })
	if i < 0 {
		// The scene has changed since.
		story.Ruling = nil
		return ask, nil
	}
	if !r.Possible {
		return "The storyteller says that can't be done: " + sentence(capitalized(r.Why)), nil
	}
	t := able[i]
	own := *t.Shape.Own
	story.Servant = &ServantPlan{Name: t.Name, Slug: own.ID[strings.LastIndex(own.ID, "/")+1:], Size: srd521.LargestSize(own.Sizes), MaxHP: max(own.HP.Average, t.HP), Stays: r.Servant.Stays, Friends: r.Servant.Friends}
	plan.Targets = []CohortTarget{t}
	return "", nil
}

// prepareServantUse prepares another order for a servant, or a repair.
func prepareServantUse(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	story := plan.Story
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" {
		return "That waits until the fight is over. In a fight, tell your servant to attack or to dodge.", nil
	}
	ask := "Say what you order your servant to do."
	if plan.Choice == srd521.StoryRepair {
		ask = "Say how many Hit Points you restore."
	}
	r := story.Ruling
	if r == nil {
		return ask, nil
	}
	i := slices.IndexFunc(story.Live, func(m StoryMagic) bool { return m.Cast == r.Servant.Of && m.Servant != nil })
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID != r.Servant.Of })
	if i < 0 || len(plan.Targets) == 0 {
		story.Ruling = nil
		return ask, nil
	}
	s := story.Live[i].Servant
	story.Servant = &ServantPlan{Name: s.Name, MaxHP: s.max, Stays: r.Servant.Stays, Friends: r.Servant.Friends, Points: r.Servant.Points}
	if plan.Choice == srd521.StoryOrder {
		return "", nil
	}
	if r.Servant.Points < 1 || r.Servant.Points > s.missing() {
		story.Ruling, story.Servant = nil, nil
		return ask, nil
	}
	holding, reason, err := ReadCoinHolding(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	if holding == nil {
		return reason, nil
	}
	gp := r.Servant.Points * srd521.SimulacrumPointGP
	if ok, err := story.Servant.pay(holding, gp); ok || err != nil {
		return "", err
	}
	return fmt.Sprintf("That takes components worth %d GP, and you have %s.", gp, holding.Coins), nil
}

// pay takes gp from the character's coins, or returns false when they aren't enough.
func (p *ServantPlan) pay(holding *CoinHolding, gp int) (bool, error) {
	price := int64(gp) * srd521.GoldValueCP
	paid, change, ok := holding.Coins.SuggestPayment(price)
	if !ok {
		return false, nil
	}
	p.Coins = holding
	var err error
	p.After, err = holding.Coins.Pay(price, paid, change)
	return true, err
}

// servantRules say in a preview what a casting makes, or a later use does.
func (p *StoryPlan) servantRules(choice string) string {
	s := p.Servant
	if s == nil {
		return ""
	}
	stays := ""
	if s.Stays {
		stays = " It stays where it is when you leave."
	}
	switch {
	case p.Spell.ID == srd521.PlanarAllySpell:
		return s.allyRules(choice, p.Ruling.What) + stays
	case choice == srd521.StoryRepair:
		return fmt.Sprintf(" You restore %d Hit Points to %s for components worth %d GP, bought from your coins. It stays within 5 feet of you for that.", s.Points, s.Name, s.Points*srd521.SimulacrumPointGP)
	case choice == srd521.StoryOrder:
		return " " + s.Name + " is told: “" + p.Ruling.What + "”." + stays
	case p.Spell.ID == srd521.SimulacrumSpell:
		return " You copy " + s.Name + "." + stays
	}
	return " You bind " + s.Name + "." + stays
}
