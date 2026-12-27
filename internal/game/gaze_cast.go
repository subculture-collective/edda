package game

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Gaze of Two Minds in a fight (docs/gaze-of-two-minds.md): the Warlock links to a
// companion, sees what it sees, and can cast spells from its space.

// castFromKey is the context key of the creature whose space a spell is cast from.
type castFromKey struct{}

// CastingFrom makes ReadEncounter measure a fight from the space of a linked companion.
// uuid.Nil is the caster's own space.
func CastingFrom(ctx context.Context, creature uuid.UUID) context.Context {
	return context.WithValue(ctx, castFromKey{}, creature)
}

// lookFrom measures the fight from where ctx casts a spell. A place the player can't cast
// from leaves the fight as it is, and castFromGate refuses the spell.
func lookFrom(ctx context.Context, encounter *combat.Encounter) error {
	from, _ := ctx.Value(castFromKey{}).(uuid.UUID)
	if from == uuid.Nil || encounter == nil || encounter.Status != "active" || encounter.CastFromReason(from) != "" {
		return nil
	}
	return encounter.LookFrom(from)
}

// castFromMark ends the pose of a ruling made for a spell cast from this creature's space.
func castFromMark(creature uuid.UUID) string {
	if creature == uuid.Nil {
		return ""
	}
	return ":from:" + creature.String()
}

// SettleCastFrom keeps what the GM ruled for a spell cast from this creature's space: the
// area it left behind doesn't move when the distances are the caster's own again.
func SettleCastFrom(ctx context.Context, database statedb.DBTX, campaign, caster, creature uuid.UUID) error {
	_, err := database.Exec(ctx, `UPDATE player_characters SET stats=replace(stats::text,$3,'')::jsonb,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats::text LIKE '%'||$3||'%'`, caster, campaign, castFromMark(creature))
	return err
}

var fromYou = regexp.MustCompile(`\bfrom you\b`)

// fromElsewhere words a form for a spell cast from a companion's space, where every
// distance is measured from the companion.
func (b *sceneBuilder) fromElsewhere(form *SceneForm) {
	from := b.enc.CastsFrom()
	if from == uuid.Nil {
		return
	}
	name := encounterActorName(b.enc, from)
	say := func(text string) string { return fromYou.ReplaceAllLiteralString(text, "from "+name) }
	form.Title, form.Help = say(form.Title), "You cast it from "+name+"'s space. "+say(form.Help)
	for i := range form.Fields {
		f := &form.Fields[i]
		f.Label, f.Options = say(f.Label), slices.Clone(f.Options)
		for j := range f.Options {
			f.Options[j].Detail = say(f.Options[j].Detail)
		}
	}
	if answer := form.answer; answer != nil {
		form.answer = func(v SceneAnswers) (*SceneRuling, error) {
			ruling, err := answer(v)
			if err != nil {
				err = errors.New(say(err.Error()))
			}
			return ruling, err
		}
	}
}

// CastOrigin is a space that a spell can be cast from. ID is uuid.Nil for the caster's own.
type CastOrigin struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	// UnavailableReason says why the spell can't be cast from there now.
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

// castOrigins offers the caster's own space and a linked companion's for a spell that can
// be cast from either. A space that the intent names stays in the list, so that the caster
// can go back to its own.
func castOrigins(pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, encounter *combat.Encounter) {
	linked := encounter.LinkedTo()
	_, choice, cohort := srd521.ParseCohortEntry(intent.EntryID)
	if linked != nil && (intent.Kind != srd521.SpellCast || !cohort || srd521.FollowUp(choice) || result.Cohort != nil && ownSpaceOnly(pc, result.Cohort) != "") {
		linked = nil
	}
	if linked == nil && intent.CastFrom == uuid.Nil {
		return
	}
	origins := []CastOrigin{{Label: "Your own space"}}
	if linked != nil {
		other := CastOrigin{ID: linked.ID, Label: linked.Name + "'s space"}
		if encounter.CastsFrom() == uuid.Nil {
			other.UnavailableReason = encounter.CastFromReason(linked.ID)
		}
		origins = append(origins, other)
	}
	if from := intent.CastFrom; from != uuid.Nil && (linked == nil || linked.ID != from) {
		origins = append(origins, CastOrigin{ID: from, Label: "The other space you chose", UnavailableReason: "You can't cast this from there now."})
	}
	result.Preview.Origins = origins
}

// ownSpaceOnly is why this casting can't start in a linked companion's space, or "".
func ownSpaceOnly(pc domain.PlayerCharacter, plan *CohortPlan) string {
	switch {
	case srd521.FollowUp(plan.Choice):
		return "This uses a spell you already cast, so it starts from your own space."
	case plan.Story != nil:
		return "The storyteller plays what " + plan.Spell.Label + " does. Cast it from your own space."
	case plan.Teleport != nil || plan.FamiliarTouch != nil || plan.ArcaneHand != nil:
		return plan.Spell.Label + " starts from your own space."
	case plan.Area != nil:
		return ""
	}
	others := false
	for _, t := range plan.Targets {
		if t.ID != pc.ID && t.Kind != "creature" && t.Kind != "character" {
			return plan.Spell.Label + " starts from your own space here."
		}
		others = others || t.ID != pc.ID
	}
	if len(plan.Targets) > 0 && !others {
		return plan.Spell.Label + " reaches nobody but you. Cast it from your own space."
	}
	return ""
}

// castFromGate is why this spell can't be cast from the space that its intent names, or "".
func castFromGate(pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, encounter *combat.Encounter) string {
	if intent.CastFrom == uuid.Nil {
		return ""
	}
	p := result.Preview
	if encounter == nil || encounter.Status != "active" || encounter.CastsFrom() != intent.CastFrom {
		if encounter != nil && encounter.Status == "active" {
			return encounter.CastFromReason(intent.CastFrom)
		}
		return "Only a spell in a fight is cast from a linked creature's space."
	}
	if !result.IsCohortCast() {
		return "This isn't a spell that you can cast from a linked creature's space."
	}
	plan := result.Cohort
	if reason := ownSpaceOnly(pc, plan); reason != "" {
		return reason
	}
	if plan.Area == nil {
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID == pc.ID })
		p.Targets = slices.DeleteFunc(p.Targets, func(t ActionTarget) bool { return t.ID == pc.ID })
	}
	if p.Available {
		p.ExpectedRevision = fmt.Sprintf("cast-from-v1:%x", sha256.Sum256([]byte(p.ExpectedRevision+intent.CastFrom.String())))
		p.SourceIDs = append(p.SourceIDs, srd521.GazeTwoMindsSource)
		p.Options = append(p.Options, "You cast it from "+encounterActorName(encounter, intent.CastFrom)+"'s space, so distances are measured from there.")
	}
	return ""
}

// prepareGazeLink previews the Bonus Action that links to a companion beside the Warlock,
// or keeps the link until the end of its next turn.
func prepareGazeLink(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	p.Available, p.Modifier = false, nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{srd521.GazeTwoMindsSource}
	p.Reason = "This character doesn't have Gaze of Two Minds."
	if !GazeEntitled(pc) || intent.ItemID != uuid.Nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return
	}
	lasts := " perceive through its senses, with any special senses it has, until the end of your next turn. You can cast spells from its space while it is within 60 feet of you."
	switch intent.EntryID {
	case combat.GazeKeep:
		if p.Reason = encounter.KeepReason(); p.Reason != "" {
			return
		}
		p.Options = []string{"You keep your link to " + encounter.LinkedTo().Name + ":" + " you" + lasts}
	case combat.GazeLink:
		p.Reason = "Touch a companion: none is within 5 feet of you."
		for _, a := range encounter.Allies() {
			if encounter.LinkReason(a.ID) == "" {
				p.Targets = append(p.Targets, foeTarget(encounter, a.ID))
			}
		}
		if len(p.Targets) == 0 {
			return
		}
		p.Options = []string{"You touch a companion and" + lasts}
	default:
		p.Reason = "Choose to link to a companion or to keep the link you have."
		return
	}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	p.Available, p.Reason = true, ""
}
