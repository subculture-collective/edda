package game

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Enlarge/Reduce in play (srd521/spell_coverage5.go; docs/spell-cohort.md). The
// caster's saved Concentration says whom the spell holds, and a character's
// srd521_resized_gear which of its things changed size with it.

// resizeTargets offers whom Enlarge or Reduce can change: the caster, the characters
// and creatures it sees within range, and in a fight the creatures on its side. An
// unwilling one makes a Constitution saving throw.
func resizeTargets(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, rangeFeet, now int, lock bool) (blocked string, err error) {
	plan.MaxTargets = 1
	self.Size = srd521.CurrentSize(self.Raw, now)
	all, refused := []CohortTarget{self}, []string{}
	conditions, err := casterConditions(ctx, db, c, pc)
	if err != nil {
		return "", err
	}
	if !conditions.Has(srd521.ConditionBlinded) {
		others, no, err := resizeOthers(ctx, db, c, pc, self, rangeFeet, now, lock)
		if err != nil {
			return "", err
		}
		all, refused = append(all, others...), no
	}
	for _, t := range all {
		if _, ok := srd521.ResizedCreature(t.Size, plan.Choice); ok || t.Kind == "creature" && t.Size == "" {
			plan.Targets = append(plan.Targets, t)
			continue
		}
		switch {
		case t.Size == "":
			refused = append(refused, fmt.Sprintf("Edda doesn't know the size of %s.", t.Name))
		case plan.Choice == srd521.ReduceChoice:
			refused = append(refused, fmt.Sprintf("%s is %s already: no size is smaller.", t.Name, capitalized(t.Size)))
		default:
			refused = append(refused, fmt.Sprintf("%s is %s already: no size is larger.", t.Name, capitalized(t.Size)))
		}
	}
	if len(plan.Targets) == 0 {
		return strings.Join(refused, " "), nil
	}
	return "", nil
}

func resizeOthers(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, rangeFeet, now int, lock bool) (out []CohortTarget, refused []string, err error) {
	needs := cohortNeeds{rangeFeet: rangeFeet, visible: true}
	party, err := readCohortCharacters(ctx, db, c, pc, needs, lock)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range party {
		var stored map[string]json.RawMessage
		if t.HP <= 0 || json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		f, ok := parseSpellTarget(stored[spellTargetKey], pc.ID, pc.CurrentLocationID, false)
		if !ok {
			continue
		}
		t.ResizeUnwilling, t.Size = !*f.Willing, srd521.CurrentSize(t.Raw, now)
		out = append(out, t)
	}
	creatures, err := readCohortCreatures(ctx, db, c, pc, needs, lock)
	if err != nil {
		return nil, nil, err
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, nil, err
	}
	fight := enc != nil && enc.Status == "active"
	ruled, err := readRuledSpellFacts(ctx, db, c.ID, pc.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range creatures {
		f, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if !ok || t.HP <= 0 {
			continue
		}
		if facts, known := ruled[t.ID]; known && len(facts.block.monster.Sizes) > 0 {
			t.Size = srd521.LargestSize(facts.block.monster.Sizes)
		}
		if t.ResizeUnwilling = !*f.Willing; t.ResizeUnwilling {
			facts, err := ReadCreatureFacts(ctx, db, c.ID, t.ID, pc.ID, pc.CurrentLocationID, lock)
			if err != nil {
				return nil, nil, err
			}
			if facts == nil || facts.Defense == nil {
				refused = append(refused, fmt.Sprintf("Edda has no Constitution saving throw for %s.", t.Name))
				continue
			}
		}
		out = append(out, t)
	}
	if !fight {
		return out, refused, nil
	}
	for _, t := range fightSide(enc, self, rangeFeet)[1:] {
		if s := enc.SpaceOf(t.ID); !*s.LineOfSight || slices.ContainsFunc(out, func(o CohortTarget) bool { return o.ID == t.ID }) {
			continue
		}
		if i := slices.IndexFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.ID == t.ID }); i >= 0 {
			t.HP, t.MaxHP = enc.Actors[i].HP, enc.Actors[i].MaxHP
		}
		out = append(out, t)
	}
	for i := range out {
		if a := slices.IndexFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.ID == out[i].ID && !a.Player }); a >= 0 {
			if sizes := betweenSizes(enc, enc.Actors[a]); len(sizes) < 6 {
				out[i].Size = srd521.LargestSize(sizes)
			}
		}
	}
	return out, refused, nil
}

// ResizeOn is the live Enlarge or Reduce on a creature, or "".
func ResizeOn(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID, now int) (string, error) {
	effects, err := ReadCohortEffects(ctx, db, campaign, id, srd521.EnlargeReduceSpell, now)
	if err != nil || len(effects) == 0 {
		return "", err
	}
	return effects[0].Concentration.Choice, nil
}

// resizedCreatures are the live casts of Enlarge/Reduce by the creature they hold.
func resizedCreatures(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, now int) (map[uuid.UUID]string, error) {
	rows, err := db.Query(ctx, `SELECT held.id,p.stats#>>'{srd521,casting,concentration,choice}'
 FROM player_characters p,jsonb_array_elements_text(p.stats#>'{srd521,casting,concentration,recipient_ids}') held(id)
 WHERE p.campaign_id=$1 AND p.hp>0 AND p.status='active' AND p.stats#>>'{srd521,casting,concentration,spell}'=$2
 AND (p.stats#>>'{srd521,casting,concentration,started_at}')::int<=$3 AND (p.stats#>>'{srd521,casting,concentration,expires_at}')::int>$3`+outsideAntimagic("held.id")+`
 ORDER BY (p.stats#>>'{srd521,casting,concentration,started_at}')::int,p.id`, campaign, srd521.EnlargeReduceSpell, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]string{}
	for rows.Next() {
		var held, choice string
		if err := rows.Scan(&held, &choice); err != nil {
			return nil, err
		}
		if id, err := uuid.Parse(held); err == nil {
			out[id] = choice // The latest cast counts.
		}
	}
	return out, rows.Err()
}

// ResizeGear notes what a character wears and carries as Enlarge or Reduce takes hold
// of it: all of it changes size too. A weapon it threw earlier in the fight lies
// somewhere else.
func ResizeGear(ctx context.Context, db statedb.DBTX, campaign, character uuid.UUID, cast string) error {
	rows, err := db.Query(ctx, `SELECT id::text,quantity-COALESCE((properties->>'`+ThrownKey+`')::int,0) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0`, campaign, character)
	if err != nil {
		return err
	}
	defer rows.Close()
	gear := srd521.ResizedGear{Cast: cast, Items: map[string]int{}}
	for rows.Next() {
		var id string
		var pieces int
		if err := rows.Scan(&id, &pieces); err != nil {
			return err
		}
		if pieces > 0 {
			gear.Items[id] = pieces
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	raw, err := json.Marshal(gear)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.ResizedGearKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, character, campaign, raw)
	return err
}

// LetGo gives pieces of an item that Enlarge or Reduce changed with its owner their own
// size back, as when the owner drops them or a throw hits or misses.
func LetGo(ctx context.Context, db statedb.DBTX, campaign, character uuid.UUID, item string, pieces int) error {
	_, err := db.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['`+srd521.ResizedGearKey+`','items',$3::text],to_jsonb(GREATEST(0,(stats#>>ARRAY['`+srd521.ResizedGearKey+`','items',$3::text])::int-$4::int))),updated_at=clock_timestamp()
 WHERE id=$1 AND campaign_id=$2 AND (stats#>>ARRAY['`+srd521.ResizedGearKey+`','items',$3::text])::int>0`, character, campaign, item, pieces)
	return err
}

// PickedUp lets go of the weapons that the character threw in the fight that is over.
func PickedUp(ctx context.Context, db statedb.DBTX, campaign, character uuid.UUID) error {
	rows, err := db.Query(ctx, `SELECT id::text,(properties->>'`+ThrownKey+`')::int FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties ? '`+ThrownKey+`'`, campaign, character)
	if err != nil {
		return err
	}
	defer rows.Close()
	thrown := map[string]int{}
	for rows.Next() {
		var id string
		var pieces int
		if err := rows.Scan(&id, &pieces); err != nil {
			return err
		}
		thrown[id] = pieces
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for id, pieces := range thrown {
		if err := LetGo(ctx, db, campaign, character, id, pieces); err != nil {
			return err
		}
	}
	return nil
}

// resizedLine tells the storyteller whom else Enlarge or Reduce holds, or "".
func resizedLine(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, now int) (string, error) {
	held, err := resizedCreatures(ctx, db, campaign, now)
	if err != nil {
		return "", err
	}
	delete(held, actor)
	if len(held) == 0 {
		return "", nil
	}
	rows, err := db.Query(ctx, `SELECT id,name FROM (SELECT id,name FROM npcs WHERE campaign_id=$1 AND alive UNION ALL SELECT id,name FROM player_characters WHERE campaign_id=$1) here
 WHERE id=ANY($2) ORDER BY name,id`, campaign, slices.Collect(maps.Keys(held)))
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var others []string
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return "", err
		}
		others = append(others, name+", "+resizedWords(held[id]))
	}
	if err := rows.Err(); err != nil || len(others) == 0 {
		return "", err
	}
	return "creatures that Enlarge/Reduce has changed, with everything they wear and carry: " + strings.Join(others, "; "), nil
}

func resizedWords(choice string) string {
	if choice == srd521.ReduceChoice {
		return "reduced to half its height"
	}
	return "enlarged to twice its height"
}
