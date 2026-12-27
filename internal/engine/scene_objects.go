package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// objectHarm is what damage did to an object. Oil says that Burning Oil added its Fire
// damage, and Broken that nothing is left of the object.
type objectHarm struct {
	Outcome     string
	Oil, Broken bool
}

// damageObject damages an object of the scene. One whose Hit Points nobody ruled keeps
// none: the story decides what the damage does. An object is immune to Poison and
// Psychic damage.
func damageObject(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, object game.CohortTarget, parts []srd521.DamagePart, encounter *combat.Encounter, now int) (objectHarm, error) {
	var harms []string
	fire := false
	for _, p := range parts {
		if p.Type != "poison" && p.Type != "psychic" {
			harms = append(harms, fmt.Sprintf("%d %s", p.Amount, p.Type))
			fire = fire || p.Type == "fire" && p.Amount > 0
		}
	}
	if len(harms) == 0 {
		return objectHarm{Outcome: "takes no damage: objects are immune to Poison and Psychic damage"}, nil
	}
	harm := objectHarm{Outcome: "takes " + strings.Join(harms, " and ") + " damage"}
	if object.Body == nil {
		return harm, nil
	}
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT properties->$3 FROM npcs WHERE campaign_id=$1 AND id=$2 FOR UPDATE`, campaign, object.ID, srd521.ObjectBodyKey).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return harm, ErrActionRefresh
	}
	if err != nil {
		return harm, err
	}
	var body srd521.ObjectBody
	if json.Unmarshal(raw, &body) != nil || !body.Valid() || body.MaxHP != object.Body.MaxHP {
		return harm, ErrActionRefresh
	}
	if body.HP == 0 {
		return objectHarm{Outcome: "is broken already", Broken: true}, nil
	}
	if harm.Oil = fire && object.OilCoating.Live(now); harm.Oil {
		parts = append(slices.Clone(parts), srd521.DamagePart{Type: "fire", Amount: srd521.OilBonusFire})
		harm.Outcome += fmt.Sprintf("; Burning Oil adds %d Fire damage", srd521.OilBonusFire)
	}
	var resists []string
	why := ""
	switch water := srd521.WaterResistance().DamageType; {
	case object.Object.Magical != nil && *object.Object.Magical && !body.Consumable:
		resists, why = []string{srd521.AllDamage}, "its Resistance as a magic item"
	case submerged(encounter) && fire:
		resists, why = []string{water}, "the water around it"
	}
	taken := body.Takes(parts, resists...)
	if why != "" {
		harm.Outcome += fmt.Sprintf("; %s lowers that to %d", why, taken)
	}
	if taken == 0 {
		return harm, nil
	}
	if harm.Broken = body.HP == 0; harm.Broken {
		harm.Outcome += "; it breaks"
	} else {
		harm.Outcome += "; it is damaged"
	}
	if raw, err = json.Marshal(body); err != nil {
		return harm, err
	}
	return harm, guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, object.ID, srd521.ObjectBodyKey, raw)
}

// submerged reports a fight whose scene is underwater, with everything in it.
func submerged(encounter *combat.Encounter) bool {
	return activeEncounter(encounter) && encounter.Underwater()
}

// citeOil names the rule of Burning Oil in a receipt, once.
func citeOil(r *srd521.CohortCastReceipt, harm objectHarm) {
	if harm.Oil && !slices.Contains(r.SourceIDs, srd521.OilDouseIdentity) {
		r.SourceIDs = append(r.SourceIDs, srd521.OilDouseIdentity)
	}
}

// objectTool places the things of a scene for the storyteller, inside the transaction of
// the story turn.
type objectTool struct{ story *game.StoryService }

func (o objectTool) PlaceObjects(ctx context.Context, campaign, actor uuid.UUID, objects []tools.PlacedObject) (map[string]any, error) {
	return o.story.PlaceObjects(ctx, campaign, actor, objects, actionDice{})
}
