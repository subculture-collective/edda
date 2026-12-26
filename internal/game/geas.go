package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	geasRulingKey = "srd521_geas_ruling"
	geasProfile   = "geas-v1"

	geasNeedsRuling = "Geas needs the GM's ruling on your command and the creature that hears it."
)

// GeasRuling is the GM's account of one spoken command: which creature hears
// it, whether that creature can understand it and whether it would mean certain
// death. Edda reads neither a language nor an intent from the words.
type GeasRuling struct {
	Profile     string    `json:"profile"`
	Location    uuid.UUID `json:"location_id"`
	Target      uuid.UUID `json:"target_id"`
	Command     string    `json:"command"`
	Understands *bool     `json:"understands"`
	Suicidal    *bool     `json:"suicidal"`
}

// GeasPlan is what one casting does, fixed at preview. It is never shown.
type GeasPlan struct {
	Command               string
	Understands, Suicidal bool
	// Immune is a pinned stat block that can't be Charmed.
	Immune bool
	// Effect and Violation are the live Geas and the declared act against it
	// that this follow-up resolves.
	Effect    *srd521.GeasEffect
	Violation *srd521.GeasViolation
}

// ReadGeasRuling reads the caster's ruled command for its scene.
func ReadGeasRuling(stats []byte, location *uuid.UUID) (GeasRuling, bool) {
	var stored map[string]json.RawMessage
	var r GeasRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[geasRulingKey], "profile", "location_id", "target_id", "command", "understands", "suicidal") || json.Unmarshal(stored[geasRulingKey], &r) != nil {
		return GeasRuling{}, false
	}
	if r.Profile != geasProfile || r.Location != *location || r.Understands == nil || r.Suicidal == nil || !srd521.GeasCommandValid(r.Command) {
		return GeasRuling{}, false
	}
	return r, true
}

// geasFacts is a creature's live Geas and whether its stat block refuses the
// Charmed condition.
func geasFacts(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID, now int) (held, immune bool, err error) {
	var properties, target []byte
	if err := database.QueryRow(ctx, `SELECT properties,properties->'srd521_target' FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&properties, &target); err != nil {
		return false, false, err
	}
	_, held = srd521.LiveGeas(properties, now)
	block, err := creatureBlock(ctx, database, campaignID, id, target)
	if err != nil {
		return false, false, err
	}
	immune = block != nil && slices.ContainsFunc(block.ConditionImmunities, func(c string) bool { return strings.EqualFold(c, srd521.ConditionCharmed) })
	return held, immune, nil
}

// prepareGeas offers the one creature the ruled command names, if the caster
// sees it within 60 feet, its Wisdom save is ruled and no Geas holds it yet.
func prepareGeas(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	if plan.Choice == srd521.GeasDisobeyed {
		return prepareGeasViolation(ctx, database, campaign.ID, pc, plan, now, lock)
	}
	ruling, ok := ReadGeasRuling(pc.Stats, pc.CurrentLocationID)
	if !ok {
		return geasNeedsRuling, nil
	}
	found, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.GeasRangeFeet, visible: true}, lock)
	if err != nil {
		return "", err
	}
	found = slices.DeleteFunc(found, func(t CohortTarget) bool { return t.ID != ruling.Target })
	if found, err = withDefense(ctx, database, campaign.ID, found, lock); err != nil {
		return "", err
	}
	plan.Geas = &GeasPlan{Command: ruling.Command, Understands: *ruling.Understands, Suicidal: *ruling.Suicidal}
	for _, t := range found {
		held, immune, err := geasFacts(ctx, database, campaign.ID, t.ID, now)
		if err != nil {
			return "", err
		}
		if !held {
			plan.Targets, plan.Geas.Immune = append(plan.Targets, t), immune
		}
	}
	return "", nil
}

// prepareGeasViolation offers the one creature whose act against the caster's
// live Geas the GM declared. Nothing about the creature's conduct is inferred.
func prepareGeasViolation(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	var violation srd521.GeasViolation
	if !readContact(pc.Stats, srd521.GeasViolationKey, &violation) {
		return "The GM has declared no act against your Geas.", nil
	}
	target, effect, reason, err := GeasViolated(ctx, database, campaignID, pc.ID, violation, now, lock)
	if err != nil || reason != "" {
		return reason, err
	}
	plan.Geas = &GeasPlan{Command: effect.Command, Effect: effect, Violation: &violation}
	plan.Targets = []CohortTarget{*target}
	return "", nil
}

// GeasViolated reads the creature a declared act names and the live Geas it
// broke. The reason is set when the act deals no damage: the creature is gone,
// the Geas has ended or is another's, it no longer Charms the creature in the
// encounter, or it has dealt its damage that day.
func GeasViolated(ctx context.Context, database statedb.DBTX, campaignID, caster uuid.UUID, violation srd521.GeasViolation, now int, lock bool) (*CohortTarget, *srd521.GeasEffect, string, error) {
	const gone = "That creature is not under this Geas."
	target := CohortTarget{ID: violation.TargetID, Kind: "creature"}
	query := `SELECT name,COALESCE(hp,0),properties,updated_at FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive AND hp>0`
	if lock {
		query += " FOR UPDATE"
	}
	err := database.QueryRow(ctx, query, violation.TargetID, campaignID).Scan(&target.Name, &target.HP, &target.Raw, &target.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, gone, nil
	}
	if err != nil {
		return nil, nil, "", err
	}
	effect, live := srd521.LiveGeas(target.Raw, now)
	if !live {
		return nil, nil, gone, nil
	}
	if reason := srd521.GeasViolationReason(effect, violation, caster.String()); reason != "" {
		return nil, nil, reason, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaignID)
	if err != nil {
		return nil, nil, "", err
	}
	if encounter != nil && encounter.Status == "active" {
		for _, a := range encounter.Actors {
			if a.ID == target.ID && !slices.ContainsFunc(a.Instances, func(c srd521.ConditionInstance) bool { return c.ID == effect.Charm().ID }) {
				return nil, nil, "That creature is not Charmed by this Geas.", nil
			}
		}
	}
	return &target, &effect, "", nil
}

// restorableCreatures lists the creatures within reach that Greater Restoration
// can free from a Geas or a Befuddlement, or whose true memory it can restore. An encounter keeps
// its own copy of a creature's conditions, so this is played between encounters
// only.
func restorableCreatures(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, choice string, rangeFeet, now int, lock bool) ([]CohortTarget, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil || (encounter != nil && encounter.Status == "active") {
		return nil, err
	}
	found, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: rangeFeet}, lock)
	if err != nil {
		return nil, err
	}
	var out []CohortTarget
	for _, t := range found {
		curses, err := readCreatureCurses(ctx, database, campaign.ID, t.ID, nil, now)
		if err != nil {
			return nil, err
		}
		if choice == srd521.GreaterRestorationMemory && curses.Memory || choice == srd521.ConditionCharmed && curses.Geas != "" || choice == srd521.GreaterRestorationMind && curses.Befuddled {
			out = append(out, t)
		}
	}
	return out, nil
}

// liftGeas ends a Geas of the character that somebody else's magic ended, on the creature
// that end names or the only one under one. It returns nothing when end means another spell.
func (s *StoryService) liftGeas(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd, now int) (map[string]any, error) {
	spell, _ := srd521.CohortSpellByID(srd521.GeasSpell)
	if !strings.EqualFold(end.Spell, spell.Label) {
		return nil, nil
	}
	rows, err := s.db.Query(ctx, `SELECT id,name,properties FROM npcs WHERE campaign_id=$1 AND alive AND properties ? $2 ORDER BY name,id FOR UPDATE`, campaign, srd521.GeasKey)
	if err != nil {
		return nil, fmt.Errorf("read who is under a Geas: %w", err)
	}
	var ids []uuid.UUID
	var names []string
	var id uuid.UUID
	var name string
	var properties []byte
	if _, err := pgx.ForEachRow(rows, []any{&id, &name, &properties}, func() error {
		if g, ok := srd521.LiveGeas(properties, now); ok && g.CasterID == actor.String() {
			ids, names = append(ids, id), append(names, name)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read who is under a Geas: %w", err)
	}
	if len(ids) == 0 {
		return nil, errors.New("nobody is under a Geas of the character")
	}
	at := slices.IndexFunc(names, func(name string) bool { return strings.EqualFold(name, end.Which) })
	if at < 0 && (end.Which != "" || len(ids) > 1) {
		return nil, fmt.Errorf("say in which one of them is free of the Geas: %s", strings.Join(names, ", "))
	}
	at = max(at, 0)
	if err := s.noFight(ctx, campaign, spell.Label); err != nil {
		return nil, err
	}
	_, err = s.db.Exec(ctx, `UPDATE npcs SET properties=properties-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, ids[at], campaign, srd521.GeasKey)
	return map[string]any{"name": spell.Label, "reason": end.Reason, "what": "its hold on " + names[at]}, err
}
