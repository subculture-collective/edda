package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// lostBodyKey marks a dead creature elsewhere whose body no longer exists, so
	// True Resurrection gives it a new one beside the caster.
	lostBodyKey = "srd521_lost_body"
	// speciesByDie leaves the species of a new body to Reincarnate's d10.
	speciesByDie = "d10"
)

func init() {
	cohortRules[srd521.ReincarnateSpell] = "A 1 hour casting: the soul of a dead Humanoid you touch, or of one you hold a piece of, gets a new body if it died no more than 10 days ago (Gentle Repose days don't count) and is willing. A d10 decides the new species, unless the GM chooses one. It returns with all its Hit Points and keeps what it could do, but its old species' traits give way to those of the new one. For your own dead character you make the choices of every species before the cast. Consumes rare oils you own recorded at 1,000 GP or more. Outside encounters only."
}

// newBodyFields ask what a dead Humanoid's new body will be: the storyteller which
// species, and, while one of the owner's characters lies dead here, the player what each
// species leaves to them.
func newBodyFields(known []sceneCreature) (species SceneField, picks []SceneField) {
	species = SceneField{ID: "species", Label: "The species of the new body", Kind: SceneOne, Value: []string{speciesByDie}, Options: []SceneOption{{ID: speciesByDie, Label: "The d10 decides"}}}
	for _, s := range srd521.SpeciesNames() {
		species.Options = append(species.Options, SceneOption{ID: s.ID, Label: s.Name})
	}
	var own *srd521.NewBody
	party := false
	for _, c := range known {
		party = party || c.party
		if now := srd521.DecodeNewBody(c.Raw); now != nil {
			if now.Species != "" {
				species.Value = []string{now.Species}
			}
			if c.party && own == nil {
				own = now
			}
		}
	}
	if !party {
		return species, nil
	}
	for _, p := range srd521.BodyPicks() {
		f := SceneField{ID: bodyPickField(p), Player: true, Label: p.Label, Kind: SceneOne}
		for _, o := range p.Options {
			f.Options = append(f.Options, SceneOption{ID: o.ID, Label: o.Name, Detail: o.Summary})
		}
		f.Value = []string{p.Options[0].ID}
		if own != nil && own.Taken(p) != "" {
			f.Value = []string{own.Taken(p)}
		}
		picks = append(picks, f)
	}
	return species, picks
}

func bodyPickField(p srd521.BodyPick) string {
	if p.Species == "" {
		return "body_" + p.Field
	}
	return "body_" + p.Species + "_" + p.Field
}

// newBody is what the answered form says of one creature's new body.
func newBody(v SceneAnswers, c sceneCreature, kind string) srd521.NewBody {
	species := v.one("species")
	if species == speciesByDie {
		species = ""
	}
	out := srd521.PlainBody(kind == "humanoid", species)
	if c.party {
		for _, p := range srd521.BodyPicks() {
			out.Take(p, v.one(bodyPickField(p)))
		}
	}
	return out
}

// prepareReincarnate offers the dead a new body can be made for, and says which of the
// owner's characters can't have one.
func prepareReincarnate(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, dead []CohortTarget, now int, lock bool) (string, error) {
	reason := ""
	for _, t := range dead {
		if !srd521.Reincarnatable(t.Raw, now, t.Kind == "character") {
			continue
		}
		if t.Kind == "character" {
			if why := srd521.ReincarnationReason(t.Raw); why != "" {
				reason = t.Name + " " + why + "."
				continue
			}
		}
		plan.Targets = append(plan.Targets, t)
	}
	var err error
	if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.RareOilsID, srd521.RareOilsMinGP, lock); err != nil {
		return "", err
	}
	switch {
	case len(plan.Targets) == 0 && reason != "":
		return reason, nil
	case plan.Material == nil:
		return "Reincarnate consumes rare oils you own recorded at 1,000 GP or more.", nil
	}
	return "", nil
}

// deadElsewhere lists the dead creatures the story has shown the caster, and the owner's
// dead characters, that lie at another place.
func (b *sceneBuilder) deadElsewhere() ([]sceneCreature, error) {
	locking := ""
	if b.lock {
		locking = " FOR UPDATE"
	}
	rows, err := b.db.Query(b.ctx, `SELECT id,name,stats FROM player_characters WHERE campaign_id=$1 AND current_location_id IS DISTINCT FROM $2 AND id<>$3 AND user_id=$4 AND status='active' ORDER BY name,id`+locking, b.campaign.ID, *b.pc.CurrentLocationID, b.pc.ID, b.campaign.CreatedBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sceneCreature
	for rows.Next() {
		c := sceneCreature{party: true}
		if err := rows.Scan(&c.ID, &c.Name, &c.Raw); err != nil {
			return nil, err
		}
		if saves, err := srd521.DecodeDeathSaves(c.Raw); err == nil && saves.Dead {
			out = append(out, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	creatures, err := b.db.Query(b.ctx, `SELECT n.id,n.name,COALESCE(n.properties,'{}'::jsonb) FROM npcs n WHERE n.campaign_id=$1 AND n.location_id IS DISTINCT FROM $2 AND NOT n.alive AND `+knownCreature+` ORDER BY n.name,n.id`+locking, b.campaign.ID, *b.pc.CurrentLocationID, b.pc.ID)
	if err != nil {
		return nil, err
	}
	defer creatures.Close()
	for creatures.Next() {
		var c sceneCreature
		if err := creatures.Scan(&c.ID, &c.Name, &c.Raw); err != nil {
			return nil, err
		}
		if len(out) < companyLimit && faithDisclosedCreature(c.Raw) {
			out = append(out, c)
		}
	}
	return out, creatures.Err()
}

// readLostBodies offers the dead elsewhere whose body the GM ruled to exist no more,
// while the caster is where that was ruled.
func readLostBodies(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	var out []CohortTarget
	for _, from := range []struct{ kind, query string }{
		{"character", `SELECT id,name,max_hp,updated_at,stats FROM player_characters WHERE campaign_id=$1 AND current_location_id IS DISTINCT FROM $2 AND status='active' AND stats ? '` + lostBodyKey + `' ORDER BY id`},
		{"remains", `SELECT id,name,0,updated_at,properties FROM npcs WHERE campaign_id=$1 AND location_id IS DISTINCT FROM $2 AND NOT alive AND properties ? '` + lostBodyKey + `' ORDER BY id`},
	} {
		if lock {
			from.query += " FOR UPDATE"
		}
		if err := func() error {
			rows, err := database.Query(ctx, from.query, campaign.ID, *pc.CurrentLocationID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				t := CohortTarget{Kind: from.kind, Lost: true}
				if err := rows.Scan(&t.ID, &t.Name, &t.MaxHP, &t.UpdatedAt, &t.Raw); err != nil {
					return err
				}
				var stored map[string]json.RawMessage
				if json.Unmarshal(t.Raw, &stored) != nil {
					continue
				}
				if _, ok := recipientSpace(stored[lostBodyKey], remainsProfile, pc.ID, pc.CurrentLocationID, touchFeet); !ok {
					continue
				}
				if t.Kind == "remains" {
					t.MaxHP = remainsMaxHP(t.Raw)
				}
				out = append(out, t)
			}
			return rows.Err()
		}(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// lostBodies is the question whose body no longer exists, about the dead elsewhere.
func lostBodies(elsewhere []sceneCreature, pc uuid.UUID, place *uuid.UUID) SceneField {
	f := SceneField{ID: "lost", Label: "Dead elsewhere whose body no longer exists, and whose spirit is free and willing to return", Kind: SceneMany, Optional: true}
	for _, c := range elsewhere {
		f.Options = append(f.Options, SceneOption{ID: c.ID.String(), Label: c.Name})
		if hasLostBody(c.Raw, pc, place) {
			f.Value = append(f.Value, c.ID.String())
		}
	}
	return f
}

func hasLostBody(raw []byte, pc uuid.UUID, place *uuid.UUID) bool {
	var stored map[string]json.RawMessage
	if json.Unmarshal(raw, &stored) != nil {
		return false
	}
	_, ok := recipientSpace(stored[lostBodyKey], remainsProfile, pc, place, touchFeet)
	return ok
}

// deadHere keeps the characters among these targets that are dead, and every remains.
func deadHere(targets []CohortTarget) []CohortTarget {
	return slices.DeleteFunc(targets, func(t CohortTarget) bool {
		saves, err := srd521.DecodeDeathSaves(t.Raw)
		return t.Kind == "character" && (err != nil || !saves.Dead) || t.MaxHP < 1
	})
}
