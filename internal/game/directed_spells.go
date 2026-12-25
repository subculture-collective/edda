package game

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Control Water, Faithful Hound and Project Image are kept like wards on places:
// something in the story, or a turn of a fight, sets off what they do to creatures.

// directedNotes say for the player who saw through a projected image.
func (m StoryMagic) directedNotes() []string {
	if m.Ward == nil || len(m.Ward.Saw) == 0 {
		return nil
	}
	return []string{joinNames(m.Ward.Saw) + " saw through it"}
}

// directedLine tells the storyteller when to call which tool for a directed spell, or
// is "".
func (m StoryMagic) directedLine() string {
	switch {
	case m.Spell == srd521.ControlWaterSpell && m.Choice == srd521.WaterWhirl:
		return fmt.Sprintf(" Call %s for each creature that enters the whirlpool or is still in it after 6 seconds, and with the effect %s for one that takes an action to swim away. For the character's own check, call %s with DC %d.",
			domain.SpringWardTool, srd521.WhirlpoolSwim, domain.RequestCheckTool, m.DC)
	case m.Spell == srd521.ControlWaterSpell && m.Choice == srd521.WaterWave:
		return fmt.Sprintf(" The wave comes every 6 seconds. When it strikes vehicles, call %s with how many.", domain.SpringWardTool)
	case m.Spell == srd521.FaithfulHoundSpell:
		return fmt.Sprintf(" Call %s when an enemy of the character is within 5 feet of the hound, once every 6 seconds.", domain.SpringWardTool)
	case m.Spell == srd521.ProjectImageSpell:
		out := fmt.Sprintf(" Call %s for a creature that takes the time to examine the image, and %s when the image takes any damage.", domain.SpringWardTool, domain.EndMagicTool)
		if len(m.Ward.Saw) > 0 {
			out += " " + joinNames(m.Ward.Saw) + " saw that it is an illusion."
		}
		return out
	}
	return ""
}

// springWords are the words for setting off a ward in a fight.
type springWords struct{ title, what, possible, ask, sets string }

func springWordsFor(spell srd521.StorySpell) springWords {
	if spell.ID == srd521.ControlWaterSpell {
		return springWords{title: "Who is in your whirlpool", what: "What happens at the whirlpool", possible: "Do they enter it for the first time this turn, or end their turn in it?",
			ask: "Say who gets into your whirlpool, and ask the storyteller whether it takes them in.", sets: "puts them in"}
	}
	if spell.ID == srd521.ContingencySpell {
		return springWords{title: "What sets off your Contingency", what: "What happens", possible: "Is that what the character named when they cast it?",
			ask: "Say what happens that sets off your Contingency, and ask the storyteller whether it does.", sets: "sets off"}
	}
	return springWords{title: "What sets off your " + spell.Label, what: "What sets it off", possible: "Does that set it off, by what the character said at the casting?",
		ask: "Say what sets off your " + spell.Label + ", and ask the storyteller whether it does.", sets: "sets off"}
}

// GoesOff says in a result what set off a ward in a fight.
func (m StoryMagic) GoesOff(what string) string {
	if m.Spell == srd521.ControlWaterSpell {
		return "the whirlpool takes them in: “" + what + "”"
	}
	return "goes off: “" + what + "”"
}

// saidOf is what the player said of the live casting of a spell, as an answer to
// change.
func (b *sceneBuilder) saidOf(spell string) []string {
	live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
	if i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Spell == spell }); i >= 0 {
		return []string{live[i].What}
	}
	return nil
}

// HoundPost is a creature that a Faithful Hound of the player can stand beside in a
// fight. ID names both, as a target.
type HoundPost struct {
	ID, Cast, Beside uuid.UUID
	Name             string
}

// besideName names a creature of the fight as the player reads it.
func besideName(a combat.EncounterActor) string {
	if a.Player {
		return "you"
	}
	return a.Name
}

// houndField asks beside whom a hound appears in a fight.
func (b *sceneBuilder) houndField(now *storyRuling) SceneField {
	beside := SceneField{ID: "beside", Player: true, Label: "Whom the hound stands beside. It bites one enemy within 5 feet of it at the start of each of your turns", Kind: SceneOne}
	posts := b.enc.HoundPosts(uuid.Nil)
	for _, a := range b.enc.Actors {
		if !slices.Contains(posts, a.ID) {
			continue
		}
		label := a.Name
		if a.Player {
			label += " (you)"
		}
		beside.Options = append(beside.Options, SceneOption{ID: a.ID.String(), Label: label})
	}
	if now != nil {
		beside.Value = []string{now.Ward.Beside.String()}
	}
	return beside
}

// houndStands reports an answer about a hound that can still appear where the player
// said. Any other answer stands.
func (r *storyRuling) houndStands(enc *combat.Encounter) bool {
	return r.Spell != srd521.FaithfulHoundSpell || enc == nil || enc.Status != "active" || slices.Contains(enc.HoundPosts(uuid.Nil), r.Ward.Beside)
}

// HoundBeside is whom the hound that a casting makes stands beside in a fight.
func (p *StoryPlan) HoundBeside() uuid.UUID { return p.Ruling.Ward.Beside }

// prepareHound offers where the hound can go in a fight. Outside one the player says
// so in the story.
func prepareHound(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, plan *CohortPlan) (string, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil || encounter == nil || encounter.Status != "active" {
		return "", err
	}
	targets := []CohortTarget{}
	for _, hound := range plan.Targets {
		posts := encounter.HoundPosts(hound.ID)
		for _, a := range encounter.Actors {
			if !slices.Contains(posts, a.ID) {
				continue
			}
			post := HoundPost{ID: uuid.NewSHA1(hound.ID, a.ID[:]), Cast: hound.ID, Beside: a.ID, Name: besideName(a)}
			plan.Story.Posts = append(plan.Story.Posts, post)
			targets = append(targets, CohortTarget{ID: post.ID, Kind: hound.Kind, Name: "Beside " + post.Name})
		}
	}
	plan.Targets = targets
	if len(targets) == 0 {
		return "Nobody is close enough for the hound to go to.", nil
	}
	return "", nil
}

// Hounds are the Faithful Hounds of live where the caster is, for a fight there.
func Hounds(live []StoryMagic, location *uuid.UUID) []combat.Barrier {
	var out []combat.Barrier
	for _, m := range live {
		if m.Spell == srd521.FaithfulHoundSpell && location != nil && m.Location == *location {
			out = append(out, combat.HoundBarrier(m.Cast))
		}
	}
	return out
}
