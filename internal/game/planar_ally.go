package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Planar Ally (srd521/planar_ally.go; docs/spell-cohort.md). The storyteller says what
// comes and what it asks for a service. Until the two agree the creature is free, and only
// the caster's record knows it. From then on it serves as a bound creature does
// (service_spells.go), until its time is over (db.SettlePolymorphs).

// allyRuling is the creature that answers a casting.
type allyRuling struct {
	Name    string `json:"name"`
	Block   string `json:"stat_block"`
	Version string `json:"version"`
	Feet    int    `json:"distance_feet"`
}

// bargainRuling is what an ally asks for a service: how long it serves, and its payment in
// gold and in whatever else it wants.
type bargainRuling struct {
	Seconds int    `json:"seconds"`
	GP      int    `json:"gp"`
	Wants   string `json:"wants,omitempty"`
}

// paid says what the ally gets.
func (r bargainRuling) paid() string {
	out := strconv.Itoa(r.GP) + " GP"
	switch {
	case r.Wants == "" && r.GP == 0:
		return "nothing"
	case r.Wants == "":
		return out
	case r.GP == 0:
		return "“" + r.Wants + "”"
	}
	return out + " and “" + r.Wants + "”"
}

// free reports an ally that hasn't agreed to a service. It does as it likes.
func (m StoryMagic) free() bool {
	return m.Spell == srd521.PlanarAllySpell && m.Servant != nil && m.Until == 0
}

// allyLine tells the storyteller about an ally, as what the character has.
func (m StoryMagic) allyLine(now int) string {
	s, kind := m.Servant, "a creature"
	if block := blockRuled(s.Block, s.Version); block != nil {
		kind = fmt.Sprintf("%s (stat block %s)", srd521.AllyKind(block.monster), block.monster.Name)
	}
	home := "It goes home to its own plane for good with end_magic"
	if m.free() {
		out := fmt.Sprintf("has called %s with Planar Ally, %s that this being sent: “%s”. It is under no compulsion, and nobody commands it. The character can ask it for a service on the character sheet, and you then say what it wants for that. %s, at once if the two can't agree", s.Name, kind, m.What, home)
		if !s.here {
			out += fmt.Sprintf(". It is not here (npc_id %s)", s.ID)
		}
		return out
	}
	out := fmt.Sprintf("has the service of %s through Planar Ally, %s, for %s more. They agreed on this: “%s”. It got %s for it", s.Name, kind, m.left(now), m.What, s.Paid)
	switch {
	case s.here && s.stays:
		out += ". It is here, and stays here when the character leaves"
	case s.here:
		out += ". It is here, and goes along with the character. When its task takes it away, move it with update_npc"
	default:
		out += fmt.Sprintf(". It is not here (npc_id %s)", s.ID)
		if s.place != "" {
			out += ", but at " + s.place
		}
	}
	return out + ". " + home + ", once the task is done and it has reported back if it can. When the time is over it is gone by itself"
}

// ally is the form of a casting: whom the character beseeches, and what comes.
func (b *sceneBuilder) ally(spell srd521.StorySpell) (*SceneForm, error) {
	comes := &SceneWhen{Field: "possible", Option: yes}
	what := SceneField{ID: "what", Player: true, Label: spell.Asks, Kind: SceneText, Max: storyTextMax}
	possible := SceneField{ID: "possible", about: "what", Label: spell.Check, Kind: SceneOne, Options: []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}}
	why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "Why nothing comes", Kind: SceneText, Max: storyTextMax}
	block := SceneField{ID: "block", about: "what", When: comes, Label: "What comes: a Celestial, an Elemental or a Fiend loyal to that being, and not necessarily the one your character asked for", Kind: SceneText, Max: 60, StatBlock: true}
	name := SceneField{ID: "name", about: "what", When: comes, Label: "The creature's own name", Kind: SceneText, Max: 60}
	feet := feetField(fieldDistance, "How far from you it appears, in feet", touchFeet, srd521.AllyRangeFeet, 30)
	feet.When, feet.about = comes, "what"
	now := readStoryRuling(b.pc.Stats, b.pc.CurrentLocationID, spell, "", spell.Level)
	if now != nil {
		what.Value, possible.Value = []string{now.What}, []string{no}
		if a := now.Servant.Ally; now.Possible && a != nil {
			possible.Value, name.Value, feet.Value = []string{yes}, []string{a.Name}, []string{strconv.Itoa(a.Feet)}
			if known := blockRuled(a.Block, a.Version); known != nil {
				block.Value = []string{known.monster.Name}
			}
		} else {
			why.Value = []string{now.Why}
		}
	}
	form := &SceneForm{Title: "Who answers your " + spell.Label, Help: storyEffect(spell, "", spell.Level, "your character"), StatBlocks: srd521.AllyNames(), Fields: []SceneField{what, possible, why, block, name, feet}}
	return b.settleBargain(form, spell, "", func(v SceneAnswers) (*servantRuling, string, error) {
		if v.one("possible") == no {
			return &servantRuling{}, "The GM ruled that nothing answers your Planar Ally. " + sentence(capitalized(v.one("why"))), nil
		}
		slug, m, ok := srd521.AllyNamed(v.one("block"))
		if !ok {
			return nil, "", errors.New("Planar Ally brings a Celestial, an Elemental or a Fiend. Choose one of the stat blocks offered.")
		}
		ruled, err := sceneBlock(slug)
		return &servantRuling{Ally: &allyRuling{Name: v.one("name"), Block: slug, Version: ruled.version, Feet: v.number(fieldDistance)}},
			fmt.Sprintf("The GM ruled that %s, %s, answers your Planar Ally.", v.one("name"), srd521.AllyKind(m)), err
	}, now)
}

// bargain is the form of a later use: which service the character asks an ally for, and
// what the ally says to that.
func (b *sceneBuilder) bargain(spell srd521.StorySpell) (*SceneForm, error) {
	of := SceneField{ID: "of", Player: true, Label: "Your ally", Kind: SceneOne}
	live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
	if err := settleStory(b.ctx, b.db, b.campaign.ID, b.pc, live, b.now); err != nil {
		return nil, err
	}
	for _, m := range live {
		if m.free() && m.Servant.here {
			of.Options = append(of.Options, SceneOption{ID: m.Cast.String(), Label: m.Servant.Name, Detail: m.What})
		}
	}
	if len(of.Options) == 0 {
		return nil, nil
	}
	of.Value = []string{of.Options[0].ID}
	agrees := &SceneWhen{Field: "possible", Option: yes}
	what := SceneField{ID: "what", Player: true, Label: spell.AsksFor(srd521.StoryBargain), Kind: SceneText, Max: storyTextMax}
	goes := SceneField{ID: "goes", Player: true, Label: "When you go to another place", Kind: SceneOne, Options: []SceneOption{{ID: servantGoes, Label: "It comes along"}, {ID: servantStays, Label: "It stays where it is"}}, Value: []string{servantGoes}}
	possible := SceneField{ID: "possible", about: "what", Label: spell.CheckFor(srd521.StoryBargain, 0), Kind: SceneOne, Options: []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}}
	why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "Why it doesn't agree", Kind: SceneText, Max: storyTextMax}
	unit := SceneField{ID: "unit", about: "what", When: agrees, Label: "What you count the time of its service in", Kind: SceneOne}
	for _, u := range srd521.AllyUnits {
		unit.Options = append(unit.Options, SceneOption{ID: u.ID, Label: u.Label, Detail: fmt.Sprintf("up to %d", u.Most)})
	}
	count := SceneField{ID: "count", about: "what", When: agrees, Label: "How many minutes, hours or days it serves at most", Kind: SceneNumber, Min: 1, Max: 60}
	gp := SceneField{ID: "gp", about: "what", When: agrees, Label: fmt.Sprintf("The payment it asks, in GP: %d for each minute, %d for each hour or %d for each day. Make it half or nothing if the task suits the creature, about half if it holds no danger, and more if it is very dangerous", srd521.AllyMinuteGP, srd521.AllyHourGP, srd521.AllyDayGP), Kind: SceneNumber, Max: srd521.AllyMostGP}
	wants := SceneField{ID: "wants", about: "what", When: agrees, Label: "What it wants besides gold, or in place of it: a gift to a temple, a magic item, a quest", Kind: SceneText, Max: storyTextMax, Optional: true}
	now := readStoryRuling(b.pc.Stats, b.pc.CurrentLocationID, spell, srd521.StoryBargain, 0)
	if now != nil {
		of.Value, what.Value, possible.Value = []string{now.Servant.Of.String()}, []string{now.What}, []string{no}
		if now.Servant.Stays {
			goes.Value = []string{servantStays}
		}
		if r := now.Servant.Bargain; now.Possible && r != nil {
			possible.Value, gp.Value = []string{yes}, []string{strconv.Itoa(r.GP)}
			if r.Wants != "" {
				wants.Value = []string{r.Wants}
			}
			for _, u := range slices.Backward(srd521.AllyUnits) {
				if r.Seconds%u.Seconds == 0 && r.Seconds/u.Seconds <= u.Most {
					unit.Value, count.Value = []string{u.ID}, []string{strconv.Itoa(r.Seconds / u.Seconds)}
					break
				}
			}
		} else {
			why.Value = []string{now.Why}
		}
	}
	form := &SceneForm{Title: "What you ask of your ally", Help: storyEffect(spell, srd521.StoryBargain, spell.Level, "your character"), Fields: []SceneField{of, what, goes, possible, why, unit, count, gp, wants}}
	return b.settleBargain(form, spell, srd521.StoryBargain, func(v SceneAnswers) (*servantRuling, string, error) {
		id, err := uuid.Parse(v.one("of"))
		if err != nil {
			return nil, "", err
		}
		name := ""
		if i := slices.IndexFunc(of.Options, func(o SceneOption) bool { return o.ID == v.one("of") }); i >= 0 {
			name = of.Options[i].Label
		}
		r := &servantRuling{Of: id, Stays: v.one("goes") == servantStays}
		if v.one("possible") == no {
			return r, fmt.Sprintf("The GM ruled that %s doesn't agree to this: “%s”. %s", name, v.one("what"), sentence(capitalized(v.one("why")))), nil
		}
		u := srd521.AllyUnits[slices.IndexFunc(srd521.AllyUnits, func(u srd521.AllyUnit) bool { return u.ID == v.one("unit") })]
		if v.number("count") > u.Most {
			return nil, "", fmt.Errorf("A service counted in %s lasts %d at most.", u.ID, u.Most)
		}
		r.Bargain = &bargainRuling{Seconds: v.number("count") * u.Seconds, GP: v.number("gp"), Wants: v.one("wants")}
		return r, fmt.Sprintf("The GM ruled that %s does this for %s: “%s”. It serves up to %s.", name, r.Bargain.paid(), v.one("what"), srd521.TimeLeft(r.Bargain.Seconds)), nil
	}, now)
}

// settleBargain finishes a form of Planar Ally. read turns the answers into the ruling and
// the sentence that the history keeps.
func (b *sceneBuilder) settleBargain(form *SceneForm, spell srd521.StorySpell, choice string, read func(SceneAnswers) (*servantRuling, string, error), now *storyRuling) (*SceneForm, error) {
	b.settle(form, StoryRulingKey, "", func(stats []byte) bool {
		return readStoryRuling(stats, b.pc.CurrentLocationID, spell, choice, spell.Level) == nil
	}, func(v SceneAnswers) (any, error) {
		servant, _, err := read(v)
		return storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, What: v.one("what"), Possible: v.one("possible") == yes, Why: v.one("why"), Servant: servant}, err
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		_, ruling.Text, err = read(v)
		return ruling, err
	}
	// A no is an answer, and the player can ask for something else.
	form.Needed = now == nil || !now.Possible
	return form, nil
}

// waitsForPeace is why an ally can't be bargained with or sent home in a fight, or "".
func waitsForPeace(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (string, error) {
	enc, err := ReadEncounter(ctx, database, campaign)
	if err != nil || enc == nil || enc.Status != "active" {
		return "", err
	}
	return "That waits until the fight is over.", nil
}

// prepareAlly prepares a casting of Planar Ally, or the bargain with an ally. It returns why
// that can't be done, or "".
func prepareAlly(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	story := plan.Story
	r := story.Ruling
	if plan.Choice != srd521.StoryBargain {
		switch {
		case r == nil:
			return "Say whom you beseech, and ask the storyteller what answers.", nil
		case !r.Possible:
			return "The storyteller says that nothing comes: " + sentence(capitalized(r.Why)), nil
		}
		a := r.Servant.Ally
		if a == nil || blockRuled(a.Block, a.Version) == nil {
			story.Ruling = nil
			return "Say whom you beseech, and ask the storyteller what answers.", nil
		}
		story.Servant = &ServantPlan{Name: a.Name, Slug: a.Block, Feet: a.Feet}
		return "", nil
	}
	if blocked, err := waitsForPeace(ctx, database, campaign.ID); blocked != "" || err != nil {
		return blocked, err
	}
	const ask = "Say which service you ask for, and ask the storyteller what your ally wants for it."
	if r == nil {
		return ask, nil
	}
	i := slices.IndexFunc(story.Live, func(m StoryMagic) bool { return m.Cast == r.Servant.Of && m.free() })
	plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID != r.Servant.Of })
	if i < 0 || len(plan.Targets) == 0 {
		story.Ruling = nil
		return ask, nil
	}
	s := story.Live[i].Servant
	if !r.Possible {
		return fmt.Sprintf("%s doesn't agree: %s Ask for something else, or send it home.", s.Name, sentence(capitalized(r.Why))), nil
	}
	b := r.Servant.Bargain
	if b == nil || b.Seconds < 1 || b.GP < 0 {
		story.Ruling = nil
		return ask, nil
	}
	story.Servant = &ServantPlan{Name: s.Name, Slug: s.Block, Feet: s.Feet, Stays: r.Servant.Stays, Seconds: b.Seconds, Paid: b.paid()}
	if b.GP == 0 {
		return "", nil
	}
	holding, reason, err := ReadCoinHolding(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	if holding == nil {
		return reason, nil
	}
	if ok, err := story.Servant.pay(holding, b.GP); ok || err != nil {
		return "", err
	}
	return fmt.Sprintf("%s asks for %d GP, and you have %s.", s.Name, b.GP, holding.Coins), nil
}

// allyRules say in a preview what a casting brings, or what the two agree on.
func (p *ServantPlan) allyRules(choice, what string) string {
	if choice != srd521.StoryBargain {
		return fmt.Sprintf(" %s answers, and appears %d feet from you.", p.Name, p.Feet)
	}
	out := fmt.Sprintf(" %s serves you for up to %s: “%s”. It wants %s for that.", p.Name, srd521.TimeLeft(p.Seconds), what, p.Paid)
	if p.Coins != nil {
		out += fmt.Sprintf(" You pay the gold now, and have %s left.", p.After)
	}
	return out
}

// JoinCompany adds an ally that has just appeared to the caster's ruling on who is here,
// while that holds.
func JoinCompany(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, s ServantRecord) error {
	enc, err := ReadEncounter(ctx, database, campaign)
	if err != nil {
		return err
	}
	ruling, stands := readCompany(pc.Stats, pc.CurrentLocationID, enc)
	if !stands {
		return nil
	}
	if ruling.Creatures == nil {
		ruling.Creatures = map[uuid.UUID]companion{}
	}
	ruling.Creatures[s.ID] = companion{StatBlock: s.Block, Version: s.Version, Distance: s.Feet}
	raw, err := json.Marshal(ruling)
	if err != nil {
		return err
	}
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+companyKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, raw)
	return err
}

// SendHome takes the ally of m back to its home plane, if m brought one.
func SendHome(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, m StoryMagic) error {
	if m.Spell != srd521.PlanarAllySpell || m.Servant == nil {
		return nil
	}
	return db.SendHome(ctx, database, campaign, m.Servant.ID, m.Cast.String())
}
