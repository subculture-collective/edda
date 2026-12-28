package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// LightEntryPrefix selects a Light cast: EntryID is this prefix followed by
// one color from srd521.LightColors. The target is one eligible object the
// caster carries or that is unattended.
const LightEntryPrefix = "light:"

// lightObjectTypes are the item types that can hold the spell. Consumables
// and quest items are excluded: their use or removal is not modelled.
const lightObjectTypes = `('weapon','armor','misc')`

// LightObject is one object the caster can touch in this limited fixture,
// revalidated in this snapshot. It is either carried by the caster or has no
// holder. Objects held by anyone else are deliberately absent.
type LightObject struct {
	ID        uuid.UUID
	Name      string
	UpdatedAt time.Time
	Carried   bool
}

// LightObject returns only an object listed in this preparation snapshot.
func (s *StoredAction) LightObject(id uuid.UUID) *LightObject {
	for i := range s.LightObjects {
		if s.LightObjects[i].ID == id {
			return &s.LightObjects[i]
		}
	}
	return nil
}

// IsLightIntent reports whether the intent casts or dismisses Light.
func IsLightIntent(intent ActionIntent) bool {
	return intent.Kind == srd521.DismissLight || isLightCover(intent.Kind) || (intent.Kind == srd521.SpellCast && intent.Into == uuid.Nil && (intent.EntryID == srd521.LightSpell || strings.HasPrefix(intent.EntryID, LightEntryPrefix)))
}

func isLightCover(kind string) bool {
	return kind == srd521.CoverLight || kind == srd521.UncoverLight
}

// ApplyLight drops an ended Light from the sheet and names the object the
// caster can still reach.
func ApplyLight(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	if !sheet.Light.Active(now) {
		sheet.Light = nil
		return nil
	}
	item, err := uuid.Parse(sheet.Light.ItemID)
	if err != nil {
		return nil
	}
	objects, err := readLightObjectCandidates(ctx, database, campaign, actor, false)
	if err != nil {
		return err
	}
	for _, object := range objects {
		if object.ID == item {
			sheet.LightItem = object.Name
			break
		}
	}
	return nil
}

// LightColor returns the explicit color named by a Light cast entry.
func LightColor(entryID string) (string, bool) {
	color, ok := strings.CutPrefix(entryID, LightEntryPrefix)
	return color, ok && slices.Contains(srd521.LightColors, color)
}

// LightEmitter is the observer's active Light on an object they still carry.
type LightEmitter struct {
	CarriedSources []string `json:"carried_sources,omitempty"`
	Lamp           bool     `json:"lamp,omitempty"`
	EffectID       string   `json:"effect_id"`
	ItemID         string   `json:"item_id"`
	Item           string   `json:"item"`
	BrightFeet     int      `json:"bright_feet"`
	DimFeet        int      `json:"dim_feet"`
	// Beam is light in a cone only, which leaves its bearer's own space alone.
	Beam bool `json:"beam,omitempty"`
	// RevealFeet is how far a Lantern of Revealing makes Invisible creatures visible.
	RevealFeet int `json:"reveal_feet,omitempty"`
	// own is the light on the bearer once several sources are combined.
	own string
	// Spell says that the Light spell is one of the sources.
	Spell bool `json:"-"`
}

func readLightEffect(stats []byte) *srd521.LightEffect {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) != nil || envelope.Build.Casting == nil || envelope.Build.Casting.Light.Validate() != nil {
		return nil
	}
	return envelope.Build.Casting.Light
}

func lightItemName(ctx context.Context, database statedb.DBTX, campaign, actor, item uuid.UUID, lock bool) (string, bool, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT name FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND item_type IN `+lightObjectTypes+locking, db.ToPgUUID(item), db.ToPgUUID(campaign), db.ToPgUUID(actor))
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return "", false, rows.Err()
	}
	var name string
	if err := rows.Scan(&name); err != nil {
		return "", false, err
	}
	return name, true, rows.Err()
}

// ReadLightEmitter returns the actor's Light if it lasts at now, is not declared
// covered and its object is still carried by the actor. A covered, dropped,
// given-away or used-up object sheds no light here.
func ReadLightEmitter(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, now int, lock bool) (*LightEmitter, error) {
	light := readLightEffect(pc.Stats)
	if !light.Active(now) || light.Covered {
		return nil, nil
	}
	item, err := uuid.Parse(light.ItemID)
	if err != nil {
		return nil, nil
	}
	name, ok, err := lightItemName(ctx, database, campaignID, pc.ID, item, lock)
	if err != nil || !ok {
		return nil, err
	}
	return &LightEmitter{EffectID: light.ID, ItemID: light.ItemID, Item: name, BrightFeet: light.BrightFeet, DimFeet: light.DimFeet, Spell: true}, nil
}

// illuminate raises the light at a target's space by the observer's carried
// Light, then the unchanged #145 derivation decides sight.
func illuminate(space combat.Space, emitter *LightEmitter) (combat.Space, bool) {
	if emitter == nil {
		return space, false
	}
	return space.Illuminated(emitter.BrightFeet, emitter.DimFeet)
}

func prepareLight(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier = false, nil
	p.Reason = "Choose Light with an explicit color on one object you carry or that is unattended."
	fromItem := intent.ItemID != uuid.Nil
	if intent != (ActionIntent{ActorID: pc.ID, Kind: intent.Kind, EntryID: intent.EntryID, ItemID: intent.ItemID}) || fromItem && intent.Kind != srd521.SpellCast {
		return result, nil
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return result, nil
	}
	var spell *srd521.Spell
	if sheet.Spellcasting != nil {
		for i := range sheet.Spellcasting.Spells {
			if sheet.Spellcasting.Spells[i].ID == srd521.LightSpell {
				spell = &sheet.Spellcasting.Spells[i]
			}
		}
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	srd521.BindClassCasting(&envelope.Build, sheet, srd521.LightSpell)
	if fromItem {
		var reason string
		if result.Scroll, reason, err = readItemCast(ctx, database, campaign, pc, &envelope.Build, sheet, srd521.CohortSpell{ID: srd521.LightSpell, Label: "Light"}, intent.ItemID, 0, lock); err != nil {
			return nil, err
		}
		if reason == "" {
			reason = result.Scroll.quickly(intent, sheet, srd521.CohortSpell{ID: srd521.LightSpell, Casting: srd521.CastingAction})
		}
		if reason != "" {
			result.Scroll, p.Reason = nil, reason
			return result, nil
		}
	}
	current := readLightEffect(pc.Stats)
	if !current.Active(result.Clock) {
		current = nil
	}
	if intent.Kind == srd521.SpellCast || current != nil {
		readObjects := readLightObjects
		if intent.Kind == srd521.DismissLight {
			// Dismissal ends the source at a distance; it does not touch the object.
			readObjects = readLightObjectCandidates
		}
		result.LightObjects, err = readObjects(ctx, database, campaign.ID, pc.ID, lock)
		if err != nil {
			return nil, err
		}
		if fromItem {
			result.LightObjects = slices.DeleteFunc(result.LightObjects, func(o LightObject) bool { return o.ID == intent.ItemID })
		}
	}
	currentItem, reachable, stowed := "", false, false
	if current != nil {
		currentItem = "an object you no longer carry"
		if id, err := uuid.Parse(current.ItemID); err == nil {
			if object := result.LightObject(id); object != nil {
				currentItem, reachable = object.Name, true
			} else if name, held, err := lightItemName(ctx, database, campaign.ID, pc.ID, id, lock); err != nil {
				return nil, err
			} else if held {
				currentItem, stowed = name, true
			}
		}
	}
	result.Light, result.LightItem = current, currentItem
	seen := []any{p.ExpectedRevision, result.Clock, encounter, current, currentItem, result.LightObjects}
	if fromItem {
		seen = append(seen, result.Scroll)
	}
	encoded, err := json.Marshal(seen)
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("light-v1:%x", sha256.Sum256(encoded))
	if encounter != nil && encounter.Status == "active" && isLightCover(intent.Kind) {
		p.Reason = "Cover or uncover your Light outside encounters."
		return result, nil
	}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:content/spells/light"}
	if isLightCover(intent.Kind) {
		if intent.EntryID != "" {
			return result, nil
		}
		covered := intent.Kind == srd521.CoverLight
		switch {
		case current == nil:
			p.Reason = "No active Light to cover or uncover."
		case !reachable && stowed:
			p.Reason = "The lit object is not within reach. Unpack it or unload it first."
		case !reachable:
			p.Reason = "You no longer carry the object and cannot reach it unattended."
		case current.Covered && covered:
			p.Reason = "Your Light is already covered."
		case !current.Covered && !covered:
			p.Reason = "Your Light is not covered."
		default:
			option := "Declare that nothing opaque covers your Light on %s any more; it sheds light again."
			if covered {
				option = "Declare that something opaque now covers your Light on %s; it sheds no light until uncovered."
			}
			p.Available, p.Reason = true, ""
			p.Options = []string{fmt.Sprintf(option, currentItem) + " Expiry unchanged; no action cost is tracked for this declaration."}
		}
		return result, nil
	}
	if intent.Kind == srd521.DismissLight {
		if intent.EntryID != "" {
			return result, nil
		}
		if current == nil {
			p.Reason = "No active Light to dismiss."
			return result, nil
		}
		p.Available, p.Reason = true, ""
		p.Options = []string{fmt.Sprintf("Dismiss your Light on %s (%s, until campaign second %d); no action or slot cost.", currentItem, current.Color, current.ExpiresAt)}
		return result, nil
	}
	color, ok := LightColor(intent.EntryID)
	if !ok {
		p.Reason = "Choose an explicit Light color: " + strings.Join(srd521.LightColors, ", ") + "."
		return result, nil
	}
	if spell == nil && !fromItem {
		p.Reason = "This caster does not know Light."
		return result, nil
	}
	if fromItem && !envelope.Build.Casting.Verbal {
		p.Reason = "Light requires its Verbal component."
		return result, nil
	}
	if !fromItem && (!spell.ComponentsAvailable || ownsGear(pc.Stats) && envelope.Build.Features != nil) {
		var reason string
		if result.LightFocus, reason, err = lightFocus(ctx, database, campaign.ID, pc, &envelope.Build, lock); err != nil {
			return nil, err
		}
		if !result.LightFocus {
			p.Reason = cmp.Or(reason, "Light requires its verbal component and its material component or a focus.")
			return result, nil
		}
	}
	if len(result.LightObjects) == 0 {
		p.Reason = "Light needs one eligible object you carry or that is unattended. Objects held by anyone else are unavailable."
		return result, nil
	}
	p.Targets = lightTargets(result.LightObjects)
	source := srd521.LightSource(&envelope.Build, srd521.CasterClassLevel(sheet))
	from, material := srd521.LightFrom(source), "Holy Symbol focus"
	if from == "class" {
		material = "a firefly or phosphorescent moss, or a focus"
	}
	cast := fmt.Sprintf("Light (%s cantrip); Magic action; verbal component and %s; no slot.", from, material)
	if fromItem {
		cast, source = "Light; Magic action.", result.Scroll.Casting.Source
	}
	option := fmt.Sprintf("%s Touch one object you carry or that is unattended: %s bright light in a 20-foot radius and dim light 20 feet further for one hour (%d campaign seconds), or until you cast it again or dismiss it.", cast, color, srd521.LightDurationSeconds)
	if current != nil {
		option += fmt.Sprintf(" Ends your current Light on %s.", currentItem)
	}
	p.Options = []string{option}
	p.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
	if fromItem {
		p.Options = []string{result.Scroll.itemNote(sheet, srd521.CohortSpell{Label: "Light"}), option}
		if result.Scroll.Casting.Quick {
			p.Costs[0].ResourceID = "bonus-action"
		}
		p.Costs = append(p.Costs, result.Scroll.cost(sheet)...)
	}
	if note := strainNote(pc.Stats, result.CastLevels(intent)); note != "" {
		p.Options = append(p.Options, note)
	}
	if id, err := uuid.Parse(srd521.WornRobeOfEyes(pc.Stats, result.Clock)); err == nil {
		if robe := result.LightObject(id); robe != nil {
			p.Options = append(p.Options, "On "+robe.Name+": "+srd521.RobeOfEyesWarning(srd521.LightSpell))
		}
	}
	p.SourceIDs = append(p.SourceIDs, source)
	p.Available, p.Reason = true, ""
	return result, nil
}

// readLightObjects is the touch action's availability basis. Only objects
// carried within reach can be cast on or have their cover changed; authoritative
// scene rulings for unattended objects remain separate.
func readLightObjects(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]LightObject, error) {
	objects, err := readLightObjectCandidates(ctx, database, campaign, actor, lock)
	if err != nil || !slices.ContainsFunc(objects, func(o LightObject) bool { return o.Carried }) {
		return objects, err
	}
	transports, err := ReadTransports(ctx, database, campaign, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, database, campaign, actor, lock)
	if err != nil {
		return nil, err
	}
	return touchableLightObjects(objects, transports, gear)
}

func touchableLightObjects(objects []LightObject, transports []Transport, gear []gearRecord) ([]LightObject, error) {
	out := make([]LightObject, 0, len(objects))
	for _, object := range objects {
		if !object.Carried {
			out = append(out, object)
			continue
		}
		if carrierOf(transports, object.ID) != nil {
			continue
		}
		bag, err := packedOwner(gear, object.ID)
		if err != nil {
			return nil, err
		}
		if bag == uuid.Nil {
			out = append(out, object)
		}
	}
	return out, nil
}

// readLightObjectCandidates retains the existing inventory/scene facts for
// the sheet's passive naming. Touch actions additionally check actual custody.
func readLightObjectCandidates(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]LightObject, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	// Unattended objects require a trusted, player-visible touch ruling. Do not
	// offer arbitrary unowned campaign items, whose location, size or existence
	// may be private. Carried objects remain a local inventory fact.
	rows, err := database.Query(ctx, `SELECT i.id,i.name,i.updated_at,COALESCE(i.player_character_id=$2,false)
		FROM items i JOIN player_characters a ON a.id=$2 AND a.campaign_id=$1
		WHERE i.campaign_id=$1 AND i.quantity=1 AND i.item_type IN `+lightObjectTypes+`
		AND COALESCE(lower(i.properties->>'size'),'medium') IN ('tiny','small','medium','large') AND (
			i.player_character_id=$2 OR (
				i.player_character_id IS NULL
				AND i.properties->'srd521_light_target'->>'profile'='light-object-v1'
				AND i.properties->'srd521_light_target'->>'location_id'=a.current_location_id::text
				AND i.properties->'srd521_light_target' @> '{"visible":true,"known":true}'::jsonb
				AND jsonb_typeof(i.properties->'srd521_light_target'->'distance_feet')='number'
				AND i.properties->'srd521_light_target'->>'distance_feet' IN ('0','1','2','3','4','5')
				AND lower(i.properties->'srd521_light_target'->>'size') IN ('tiny','small','medium','large')
			)
		) ORDER BY i.id`+locking, db.ToPgUUID(campaign), db.ToPgUUID(actor))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	objects := []LightObject{}
	for rows.Next() {
		var object LightObject
		if err := rows.Scan(&object.ID, &object.Name, &object.UpdatedAt, &object.Carried); err != nil {
			return nil, err
		}
		objects = append(objects, object)
	}
	return objects, rows.Err()
}

func lightTargets(objects []LightObject) []ActionTarget {
	targets := make([]ActionTarget, 0, len(objects))
	for _, object := range objects {
		state := "unattended"
		if object.Carried {
			state = "carried"
		}
		targets = append(targets, ActionTarget{ID: object.ID, Label: object.Name + " (" + state + "; touch)"})
	}
	return targets
}

// lightFocus reports a Spellcasting Focus, a Component Pouch or a species trait that stands
// in for Light's Material component. The reason says what is needed.
func lightFocus(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, b *srd521.Build, lock bool) (bool, string, error) {
	light, ok := srd521.CohortSpellByID(srd521.LightSpell)
	if !ok || b.Casting == nil || !b.Casting.Verbal {
		return false, "", nil
	}
	if srd521.SpeciesMaterial(b, pc.Level, light.ID) {
		return true, "", nil
	}
	if !materialReplaced(b, light, "") {
		return false, "", nil
	}
	focus, err := materialOnHand(ctx, database, campaign, pc, b, light, "", lock)
	return focus.ID != uuid.Nil, materialReason(b, light, ""), err
}
