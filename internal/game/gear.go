package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// GearItem is an item the character owns that a use of gear takes.
type GearItem struct {
	ID         uuid.UUID
	Name, Slug string
	Identity   string
	Properties json.RawMessage
	Quantity   int
	// Left is how many uses the one that is in use has left, or 0 when none is in use, and
	// Empty says that the one in use is used up.
	Left  int
	Empty bool
}

// GearTarget is what a use of gear is aimed at: a creature, an object or a weapon.
type GearTarget struct {
	ID     uuid.UUID
	Name   string
	Facts  *CreatureFacts
	Cover  string
	Object *CohortTarget
	// Weapon is the owned weapon or ammunition that a poison coats.
	Weapon *GearItem
	// Size is a creature's size, where that matters.
	Size string
	// KnockedOut says that the creature lies Unconscious outside a fight.
	KnockedOut bool
}

// GearPlan is one prepared use of adventuring gear.
type GearPlan struct {
	Action srd521.GearAction
	// Item is the piece of gear, and With what else it needs, such as something to hammer
	// an Iron Spike in with.
	Item *GearItem
	With *GearItem
	// Left is the gear out of the character's hands, and Back the piece of it that the
	// character gets back or uses.
	Left []srd521.LeftGear
	Back *srd521.LeftGear
	Fast bool
	// DC is of the target's saving throw, and Check the character's own check.
	DC int
	// The check holds a function, which has no JSON; the preview's modifier stands for it.
	Check   *srd521.Check `json:"-"`
	Targets []GearTarget
	// Water is how many ounces are in the vessel afterwards.
	Water int
	// Note is what the storyteller is told, where the action itself doesn't say it.
	Note string
}

// Target is the chosen target.
func (p *GearPlan) Target(id uuid.UUID) *GearTarget {
	if p == nil {
		return nil
	}
	if i := slices.IndexFunc(p.Targets, func(t GearTarget) bool { return t.ID == id }); i >= 0 {
		return &p.Targets[i]
	}
	return nil
}

// spendKind is what the use takes in a fight.
func (p *GearPlan) spendKind() string {
	switch {
	case p.Action.Cost == srd521.GearAttack:
		return combat.EncounterForgoAttack
	case p.Action.Cost == srd521.GearBonus || p.Fast:
		return srd521.ItemUseBonus
	case p.Action.Cost == srd521.GearReaction:
		return combat.EncounterRecall
	}
	return combat.EncounterUtilize
}

// readGearItems reads the plain gear of a character that is at hand and has a use.
func readGearItems(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]GearItem, error) {
	return gearAtHand(ctx, database, campaign, actor, lock, func(id ItemIdentity) bool { return srd521.GearSlug(id.Identity) != "" })
}

// gearAtHand reads the plain gear of a character that is at hand: not packed away, loaded
// on something or a magic item.
func gearAtHand(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool, wanted func(ItemIdentity) bool) ([]GearItem, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,properties,quantity FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND rarity='common' ORDER BY id`+locking, campaign, actor)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (GearItem, error) {
		var g GearItem
		return g, row.Scan(&g.ID, &g.Name, &g.Properties, &g.Quantity)
	})
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(g GearItem) bool {
		id := readItemIdentity(g.Properties)
		return id.Unreadable || id.CoinRecord || id.Base != "" || id.Barding != "" || !wanted(id)
	})
	if len(all) == 0 {
		return nil, nil
	}
	loaded, err := ReadTransports(ctx, database, campaign, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, database, campaign, actor, lock)
	if err != nil {
		return nil, err
	}
	var out []GearItem
	for _, g := range all {
		g.Identity = readItemIdentity(g.Properties).Identity
		g.Slug = srd521.GearSlug(g.Identity)
		if carrierOf(loaded, g.ID) != nil {
			continue
		}
		if packed, err := packedOwner(gear, g.ID); err != nil {
			return nil, err
		} else if packed != uuid.Nil {
			continue
		}
		var kept map[string]json.RawMessage
		if json.Unmarshal(g.Properties, &kept) != nil {
			continue
		}
		if raw := kept[srd521.GearUsesKey(g.Slug)]; raw != nil {
			if json.Unmarshal(raw, &g.Left) != nil || g.Left < 0 || g.Left == 0 && g.Quantity == 1 {
				continue
			}
			g.Empty = g.Left == 0
		}
		out = append(out, g)
	}
	return out, nil
}

// Uses is how often the item can still be used in this way.
func (g GearItem) Uses(a srd521.GearAction) int {
	switch {
	case a.Uses <= 1:
		return g.Quantity
	case g.Left > 0 || g.Empty || g.Quantity == 0:
		return max(g.Quantity-1, 0)*a.Uses + g.Left
	}
	return g.Quantity * a.Uses
}

// Spend takes one use and returns what the one in use has left then, or 0 when none is in
// use any more.
func (g *GearItem) Spend(a srd521.GearAction) int {
	uses := g.Uses(a) - 1
	size := max(a.Uses, 1)
	g.Quantity, g.Left, g.Empty = (uses+size-1)/size, uses%size, false
	return g.Left
}

// gearFrom is the first item with one of the slugs that is accepts.
func gearFrom(items []GearItem, is func(slug string) bool) *GearItem {
	if i := slices.IndexFunc(items, func(g GearItem) bool { return is(g.Slug) }); i >= 0 {
		return &items[i]
	}
	return nil
}

// GearActions lists what a character can do with the gear it carries and with what it left
// within reach. Whether a use is possible now is its preview's to say.
func GearActions(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet) ([]srd521.ClassAction, error) {
	items, err := readGearItems(ctx, database, campaign, pc.ID, false)
	if err != nil {
		return nil, err
	}
	left, err := srd521.DecodeLeftGear(pc.Stats)
	if err != nil {
		return nil, err
	}
	fast := srd521.FastHandsReason(sheet, true) == ""
	type listed struct {
		rank int
		srd521.ClassAction
	}
	var uses []listed
	for i, g := range items {
		if slices.ContainsFunc(items[:i], func(o GearItem) bool { return o.Slug == g.Slug }) {
			continue
		}
		for _, a := range srd521.GearActionsOf(g.Slug) {
			if !gearOffered(a, g, pc, left) {
				continue
			}
			label := a.Label + " (" + srd521.GearCostText(a.Cost)
			if a.Uses > 0 {
				label += fmt.Sprintf("; %d left", g.Uses(a))
			}
			uses = append(uses, listed{srd521.GearRank(a), srd521.ClassAction{Kind: srd521.GearUse, EntryID: a.Entry(g.ID.String()), Label: label + ")"}})
			if fast && a.Cost == srd521.GearUtilize {
				uses = append(uses, listed{srd521.GearRank(a), srd521.ClassAction{Kind: srd521.GearUse, EntryID: a.Entry(g.ID.String()) + ":" + srd521.FastHandsEntry, Label: a.Label + " with Fast Hands (Bonus Action)"}})
			}
		}
	}
	slices.SortStableFunc(uses, func(a, b listed) int { return a.rank - b.rank })
	var out []srd521.ClassAction
	for _, u := range uses {
		out = append(out, u.ClassAction)
	}
	for _, g := range left {
		if rule, _ := srd521.GroundGearOf(g.Slug); rule.Lost {
			continue
		}
		if g.Kept || pc.CurrentLocationID != nil && g.Location == pc.CurrentLocationID.String() {
			out = append(out, srd521.ClassAction{Kind: srd521.GearUse, EntryID: g.ID + ":" + srd521.GearTakeBack, Label: takeBackLabel(g)})
		}
	}
	return out, nil
}

// gearOffered hides a use that has nothing to work on.
func gearOffered(a srd521.GearAction, g GearItem, pc domain.PlayerCharacter, left []srd521.LeftGear) bool {
	switch a.Deed {
	case srd521.GearLight:
		return slices.ContainsFunc(left, func(g srd521.LeftGear) bool { return g.Slug == "oil" && g.Laid })
	case srd521.GearFix:
		return slices.ContainsFunc(left, func(g srd521.LeftGear) bool { return g.Slug == "manacles" && g.Holds != "" && !g.Fixed })
	case srd521.GearAnchor:
		return (AnchorOf(pc) != nil) == (a.Use == "undo")
	case srd521.GearWater:
		return (readWater(g.Properties) > 0) == (a.Use == "pour-out") && !packsThings(g.Properties)
	}
	return true
}

// packsThings reports a container that has things in it.
func packsThings(properties []byte) bool {
	var held struct {
		Contents []uuid.UUID `json:"srd521_backpack_contents"`
	}
	return json.Unmarshal(properties, &held) != nil || len(held.Contents) > 0
}

func takeBackLabel(g srd521.LeftGear) string {
	if g.Kept && g.Holds != "" {
		return fmt.Sprintf("Release %s from the %s (%s)", g.Holder, g.Name, srd521.GearCostText(srd521.GearBonus))
	}
	if g.Kept {
		return fmt.Sprintf("Call the %s back into your hand (%s)", g.Name, srd521.GearCostText(srd521.GearReaction))
	}
	if g.Holds != "" {
		return fmt.Sprintf("Take the %s off %s", g.Name, g.Holder)
	}
	if rule, ok := srd521.GroundGearOf(g.Slug); ok && rule.Gather > 0 {
		return fmt.Sprintf("Gather the %s (%d minutes)", g.Name, rule.Gather/60)
	}
	return "Pick up the " + g.Name
}

// AnchorKey is where a character fastened itself with a Climber's Kit.
const AnchorKey = "srd521_anchor"

// AnchorOf is the place where the character is anchored with its Climber's Kit, or nil. It
// left the anchor behind when it went elsewhere.
func AnchorOf(pc domain.PlayerCharacter) *uuid.UUID { return anchorIn(pc.Stats, pc.CurrentLocationID) }

// AnchoredFall is how far a character falls: no further than the anchor of its Climber's Kit
// lets it.
func AnchoredFall(stats []byte, location *uuid.UUID, feet int) int {
	if anchorIn(stats, location) == nil {
		return feet
	}
	return min(feet, srd521.AnchorFeet)
}

func anchorIn(stats []byte, location *uuid.UUID) *uuid.UUID {
	var kept struct {
		Anchor *struct {
			Location uuid.UUID `json:"location_id"`
		} `json:"srd521_anchor"`
	}
	if json.Unmarshal(stats, &kept) != nil || kept.Anchor == nil || location == nil || kept.Anchor.Location != *location {
		return nil
	}
	return &kept.Anchor.Location
}

// prepareGear prepares one use of adventuring gear.
func prepareGear(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	result := &StoredAction{Preview: p}
	if !p.Available {
		return result, nil
	}
	p.Available, p.Modifier, p.Targets, p.Options = false, nil, []ActionTarget{}, []string{}
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return result, nil }
	raw, use, fast, ok := srd521.ParseGearEntry(intent.EntryID)
	id, idErr := uuid.Parse(raw)
	if !ok || idErr != nil || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.GearUse, EntryID: intent.EntryID}) {
		return refuse("Choose a piece of your gear and what to do with it.")
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return refuse("Action previews are unavailable for this character build.")
	}
	if reason := srd521.FastHandsReason(sheet, true); fast && reason != "" {
		return refuse(reason)
	}
	if result.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	var build struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &build); err != nil {
		return nil, fmt.Errorf("read the character: %w", err)
	}
	if srd521.GearAway(&build.Build, result.Clock) {
		return refuse("In the shape of an animal you have no hands for your gear.")
	}
	plan := &GearPlan{Fast: fast}
	if plan.Left, err = srd521.DecodeLeftGear(pc.Stats); err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	fight := encounter
	if encounter != nil && encounter.Status != "active" {
		fight = nil
	}
	items, err := readGearItems(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	work := gearWork{ctx: ctx, database: database, campaign: campaign, pc: pc, sheet: sheet, lock: lock, fight: fight, last: encounter, now: result.Clock, plan: plan, preview: p, items: items}
	if use == srd521.GearTakeBack {
		i := slices.IndexFunc(plan.Left, func(g srd521.LeftGear) bool { return g.ID == id.String() })
		if i < 0 || !plan.Left[i].Kept && (pc.CurrentLocationID == nil || plan.Left[i].Location != pc.CurrentLocationID.String()) {
			return refuse("None of your gear lies here.")
		}
		plan.Back = &plan.Left[i]
		cost := srd521.GearUtilize
		switch {
		case plan.Back.Kept && plan.Back.Holds != "":
			cost = srd521.GearBonus
		case plan.Back.Kept:
			cost = srd521.GearReaction
		}
		plan.Action = srd521.GearAction{Slug: plan.Back.Slug, Use: use, Label: takeBackLabel(*plan.Back), Cost: cost}
	} else {
		i := slices.IndexFunc(items, func(g GearItem) bool { return g.ID == id })
		if i < 0 {
			return refuse("You don't have that at hand.")
		}
		plan.Item = &items[i]
		if plan.Action, ok = srd521.GearActionOf(plan.Item.Slug, use); !ok {
			return refuse("Your " + plan.Item.Name + " isn't used like that.")
		}
	}
	if fight != nil {
		result.Encounter = fight
		if fight.Reaction != nil && fight.Reaction.Pending != nil || fight.AlertSwap {
			return refuse("Resolve the pending encounter choice first.")
		}
		if plan.Action.Cost == srd521.GearWork {
			return refuse("There is no time for that in a fight.")
		}
		if err := tries(fight, pc.ID, plan.spendKind()); err != nil {
			return refuse(err.Error())
		}
	}
	reason, err := work.prepare()
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return refuse(reason)
	}
	if len(p.Targets) > 0 && !slices.ContainsFunc(p.Targets, func(t ActionTarget) bool { return t.UnavailableReason == "" }) {
		return refuse(p.Targets[0].UnavailableReason)
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, pc.UpdatedAt, intent, plan, p.Modifier, p.Options, fight, result.Clock})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("use-gear-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	if plan.Item != nil && plan.Action.Uses > 0 {
		p.Costs = append(p.Costs, ActionCost{ResourceID: "item:" + plan.Item.ID.String(), Amount: 1})
	}
	switch kind := plan.spendKind(); {
	case fight == nil:
	case kind == combat.EncounterForgoAttack:
		p.Costs = append(p.Costs, ActionCost{ResourceID: "attack", Amount: 1})
	case kind == srd521.ItemUseBonus:
		p.Costs = append(p.Costs, ActionCost{ResourceID: "bonus-action", Amount: 1})
	case kind == combat.EncounterRecall:
		p.Costs = append(p.Costs, ActionCost{ResourceID: "reaction", Amount: 1})
	default:
		p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.ActionUtilize + "-action", Amount: 1})
	}
	p.CostStatus = "encounter"
	if fight == nil {
		p.CostStatus = "fixture-only"
	}
	if fast {
		p.SourceIDs = append(p.SourceIDs, srd521.FastHandsSource)
	}
	sources := []string{plan.Action.SourceID()}
	for _, id := range p.SourceIDs {
		if !slices.Contains(sources, id) {
			sources = append(sources, id)
		}
	}
	p.SourceIDs = sources
	result.Gear = plan
	return result, nil
}

// tries asks a copy of the fight whether the character can spend this now.
func tries(fight *combat.Encounter, actor uuid.UUID, kind string) error {
	raw, err := json.Marshal(fight)
	if err != nil {
		return err
	}
	var trial combat.Encounter
	if err := json.Unmarshal(raw, &trial); err != nil {
		return err
	}
	return trial.Spend(actor, kind)
}

// gearWork is what the parts of prepareGear share.
type gearWork struct {
	ctx      context.Context
	database statedb.DBTX
	campaign domain.Campaign
	pc       domain.PlayerCharacter
	sheet    *srd521.CharacterSheet
	lock     bool
	// fight is the fight that goes on, or nil, and last the latest one.
	fight, last *combat.Encounter
	now         int
	plan        *GearPlan
	preview     *ActionPreview
	items       []GearItem
}

// says adds a line to the preview.
func (w *gearWork) says(line string) { w.preview.Options = append(w.preview.Options, line) }

// prepare fills in the plan and the preview, or says why the use isn't possible.
func (w *gearWork) prepare() (string, error) {
	a := w.plan.Action
	if a.Blunt {
		if w.plan.With = gearFrom(w.items, srd521.Blunt); w.plan.With == nil {
			return "Hammering in a spike takes something blunt, such as a Light Hammer.", nil
		}
	}
	if w.plan.Back != nil {
		return w.takesBack()
	}
	switch a.Deed {
	case srd521.GearThrow:
		return w.throws()
	case srd521.GearBind, srd521.GearFix:
		return w.binds()
	case srd521.GearLay:
		return w.lays()
	case srd521.GearLight:
		return w.lights()
	case srd521.GearCoat:
		return w.coats()
	case srd521.GearTake:
		return w.takes()
	case srd521.GearStabilize:
		return w.stabilizes()
	case srd521.GearWater:
		return w.water()
	case srd521.GearAnchor:
		return w.anchors()
	}
	return w.tells()
}

// throws offers the creatures and objects within range of a thrown flask, vial or net.
func (w *gearWork) throws() (string, error) {
	a := w.plan.Action
	thrown, _ := srd521.ThrownGearOf(a.Slug)
	if w.fight == nil && !thrown.Objects {
		return "Throwing that takes an enemy in a fight.", nil
	}
	w.plan.DC = srd521.ThrownGearDC(w.sheet.Abilities["dexterity"].Modifier.Value, w.sheet.Proficiency.Value)
	if w.fight != nil {
		if !OilAttackAvailable(w.fight, w.pc.ID) {
			return "Throwing it takes the place of one attack of the Attack action on your turn.", nil
		}
		for _, actor := range w.fight.Actors {
			if actor.Player || !w.fight.IsFoe(actor.ID) || actor.HP <= 0 || w.fight.Unseen(actor.ID) || w.fight.Away(actor.ID) {
				continue
			}
			space := w.fight.SpaceOf(actor.ID)
			if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > a.Range {
				continue
			}
			facts, err := ReadCreatureFacts(w.ctx, w.database, w.campaign.ID, actor.ID, w.pc.ID, w.pc.CurrentLocationID, w.lock)
			if err != nil {
				return "", err
			}
			if facts == nil {
				continue
			}
			option := ActionTarget{ID: actor.ID, Label: actor.Name, DistanceFeet: space.DistanceFeet, ReachFeet: a.Range}
			if thrown.Holds && actor.HasFromSource(srd521.ConditionRestrained, srd521.NetSource) {
				option.UnavailableReason = actor.Name + " is in a Net already."
			}
			size, err := w.sizeOf(actor.ID)
			if err != nil {
				return "", err
			}
			w.plan.Targets = append(w.plan.Targets, GearTarget{ID: actor.ID, Name: actor.Name, Facts: facts, Cover: space.Cover, Size: size})
			w.preview.Targets = append(w.preview.Targets, option)
		}
	}
	if thrown.Objects {
		objects, err := readCohortObjects(w.ctx, w.database, w.campaign, w.pc, nil, cohortNeeds{rangeFeet: a.Range, visible: true}, w.lock)
		if err != nil {
			return "", err
		}
		for _, t := range objects {
			if t.Body == nil {
				continue
			}
			object, distance := t, t.Distance
			w.plan.Targets = append(w.plan.Targets, GearTarget{ID: t.ID, Name: t.Name, Object: &object})
			w.preview.Targets = append(w.preview.Targets, ActionTarget{ID: t.ID, Label: t.Name + " (object)", DistanceFeet: &distance})
		}
	}
	if len(w.plan.Targets) == 0 {
		return fmt.Sprintf("You see nothing to throw it at within %d feet.", a.Range), nil
	}
	w.says(fmt.Sprintf("%s at a target you can see within %d feet, in place of one attack. It must succeed on a DC %d Dexterity saving throw %s.", a.Label, a.Range, w.plan.DC, thrown.Text()))
	if thrown.Objects {
		w.says("An object has no Dexterity and fails the save.")
	}
	w.preview.SourceIDs = append(w.preview.SourceIDs, "srd-5.2.1:content/actions/attack", "srd-5.2.1:content/d20-tests/saving-throws")
	return "", nil
}

// helpless reports a creature that can be bound: Grappled, Incapacitated or Restrained.
func helpless(c srd521.Conditions) bool {
	return c.IsIncapacitated() || c.Has(srd521.ConditionGrappled) || c.Has(srd521.ConditionRestrained)
}

// binds offers the creatures within 5 feet that a Rope, a Chain or Manacles can go on.
func (w *gearWork) binds() (string, error) {
	a := w.plan.Action
	held := func(id uuid.UUID, slug string) *srd521.LeftGear {
		if i := slices.IndexFunc(w.plan.Left, func(g srd521.LeftGear) bool { return g.Holds == id.String() && g.Slug == slug }); i >= 0 {
			return &w.plan.Left[i]
		}
		return nil
	}
	offer := func(id uuid.UUID, name string, out bool, why string) {
		reach := a.Range
		w.plan.Targets = append(w.plan.Targets, GearTarget{ID: id, Name: name, KnockedOut: out})
		w.preview.Targets = append(w.preview.Targets, ActionTarget{ID: id, Label: name, ReachFeet: reach, UnavailableReason: why})
	}
	small := func(id uuid.UUID) (bool, error) {
		size, err := w.sizeOf(id)
		return size == "small" || size == "medium", err
	}
	consider := func(id uuid.UUID, name string, out bool, conditions srd521.Conditions) error {
		if a.Deed == srd521.GearFix {
			if g := held(id, "manacles"); g != nil && !g.Fixed {
				offer(id, name, out, "")
			}
			return nil
		}
		why := ""
		switch {
		case held(id, a.Slug) != nil:
			why = fmt.Sprintf("%s is bound like that already.", name)
		case !out && !helpless(conditions):
			why = fmt.Sprintf("%s has to be Grappled, Incapacitated or Restrained first.", name)
		case a.Slug == "manacles":
			fits, err := small(id)
			if err != nil {
				return err
			}
			if !fits {
				why = "Manacles fit only a Small or Medium creature."
			}
		}
		offer(id, name, out, why)
		return nil
	}
	if w.fight != nil {
		for _, actor := range w.fight.Foes() {
			if !w.fight.Living(actor.ID) || !w.fight.InReach(w.pc.ID, actor.ID, a.Range) {
				continue
			}
			if err := consider(actor.ID, actor.Name, false, actor.Conditions); err != nil {
				return "", err
			}
		}
	} else {
		targets, err := readMartialTargets(w.ctx, w.database, w.campaign, w.pc, w.lock)
		if err != nil {
			return "", err
		}
		if targets, err = addFoughtKnockOuts(w.ctx, w.database, w.campaign, w.pc, w.last, targets, w.lock); err != nil {
			return "", err
		}
		for _, t := range targets {
			if !t.KnockOut.Live() || t.Space.DistanceFeet != nil && *t.Space.DistanceFeet > a.Range {
				continue
			}
			if err := consider(t.ID, t.Name, true, srd521.Conditions{}); err != nil {
				return "", err
			}
		}
	}
	if len(w.plan.Targets) == 0 {
		if a.Deed == srd521.GearFix {
			return "No creature within 5 feet wears your Manacles.", nil
		}
		if w.fight == nil {
			return "No Unconscious creature is within 5 feet.", nil
		}
		return "No creature is within 5 feet.", nil
	}
	if a.Deed == srd521.GearFix {
		w.says("You hammer an Iron Spike in and fasten the Manacles to it. The creature has the Restrained condition for as long as it wears them.")
		return "", nil
	}
	hold, _ := srd521.GearHoldOf(a.Slug)
	var ways []string
	for _, e := range hold.Escapes {
		ways = append(ways, e.Check())
	}
	effect := "It has the Restrained condition until it escapes"
	if a.Slug == "manacles" {
		effect = "It has Disadvantage on attack rolls while it wears them"
	}
	w.says(fmt.Sprintf("%s within %d feet that is Grappled, Incapacitated or Restrained: a DC %d %s check. %s. To escape it takes an action and makes a %s check.",
		a.Label, a.Range, a.DC, srd521.CheckTitle(a.Ability, a.Skill), effect, strings.Join(ways, " or ")))
	return "", w.checks()
}

// sizeOf is the size of a creature, in the fight or by its stat block.
func (w *gearWork) sizeOf(id uuid.UUID) (string, error) {
	var facts combat.FoeFacts
	if w.fight != nil {
		facts, _ = w.fight.FactsOf(id)
	} else if w.last != nil {
		facts, _ = w.last.FactsOf(id)
	}
	block, ok := BlockOf(facts)
	if !ok {
		return "", nil
	}
	size := srd521.LargestSize(block.Sizes)
	if w.fight != nil {
		size = w.fight.SizeNow(id, size)
	}
	return size, nil
}

// checks prepares the character's own check.
func (w *gearWork) checks() error {
	a := w.plan.Action
	check := srd521.Check{Kind: srd521.AbilityCheck, Ability: a.Ability, Skill: a.Skill}
	var err error
	if check.Guidance, err = GuidanceCastID(w.ctx, w.database, w.campaign.ID, w.pc.ID, check.Skill, w.now); err != nil {
		return err
	}
	if check.Enhanced, err = EnhanceAbilityCastID(w.ctx, w.database, w.campaign.ID, w.pc.ID, check.Ability, w.now); err != nil {
		return err
	}
	if w.fight != nil {
		actor := w.fight.Active()
		conditions := actor.Conditions.Clone()
		check.Conditions, check.Roller, check.Sees, check.Raging = &conditions, actor.ID.String(), w.fight.Sees, w.fight.RageOf(actor.ID) != nil
	} else {
		conditions, err := srd521.DecodeConditions(w.pc.Stats)
		if err != nil {
			return err
		}
		check.Conditions = &conditions
	}
	modifier, sources, err := srd521.CheckModifier(w.sheet, check)
	if err != nil {
		return err
	}
	notes, by := srd521.RulingNotes(w.sheet, check)
	w.preview.Modifier = &modifier
	for _, note := range notes {
		w.says(note)
	}
	if check.Guidance != "" {
		w.says("Guidance: add 1d4 to this ability check.")
	}
	if check.Enhanced != "" {
		w.says("Enhance Ability: Advantage on this check.")
	}
	w.preview.SourceIDs = append(append(w.preview.SourceIDs, sources...), by...)
	w.plan.Check = &check
	return nil
}

// lays puts something on the ground in front of the character.
func (w *gearWork) lays() (string, error) {
	a := w.plan.Action
	if w.pc.CurrentLocationID == nil {
		return "Nobody knows where you are.", nil
	}
	rule, _ := srd521.GroundGearOf(a.Slug)
	if w.fight != nil && w.fight.PlayerAloft() {
		return "You are up in the air, out of reach of the ground.", nil
	}
	if a.Slug == "oil" && w.fight != nil && w.fight.Underwater() {
		return "Oil doesn't stay on the ground under water.", nil
	}
	covers := "the 5-foot square"
	if rule.Feet > 5 {
		covers = fmt.Sprintf("the %d-foot square", rule.Feet)
	}
	w.says(fmt.Sprintf("%s over %s in front of you, on level ground. %s.", a.Label, covers, rule.Text()))
	if w.fight == nil {
		w.says("It lies ready when a fight starts here. You and your companions know where it is.")
	} else {
		w.says("Your enemies come through it on their way to you. You and your companions step around it.")
	}
	if rule.Gather > 0 {
		w.says(fmt.Sprintf("Gathering it up again takes %d minutes.", rule.Gather/60))
	}
	return "", nil
}

// lights sets fire to Oil that the character poured.
func (w *gearWork) lights() (string, error) {
	for i, g := range w.plan.Left {
		if g.Slug != "oil" || !g.Laid {
			continue
		}
		if w.fight == nil {
			return "Lighting the Oil does something only while a fight goes on. It burns for 12 seconds.", nil
		}
		laid := w.fight.LaidGearOf(g.ID)
		if laid == nil || laid.Burns() {
			continue
		}
		if at := max(laid.At, -laid.At); at > w.plan.Action.Range {
			return "The poured Oil is out of your reach.", nil
		}
		w.plan.Back = &w.plan.Left[i]
		w.says(fmt.Sprintf("You light the poured Oil. It burns until the end of your turn 2 rounds from now and deals %d Fire damage, once a turn, to a creature that enters it or ends its turn there.", srd521.BurningOilFire))
		return "", nil
	}
	return "You have no poured Oil to light here.", nil
}

// coats offers the weapons and ammunition that a Basic Poison goes on.
func (w *gearWork) coats() (string, error) {
	for i := range w.items {
		g := &w.items[i]
		weapon, ammunition := srd521.PoisonFits(g.Slug)
		if !weapon && !ammunition {
			continue
		}
		label := g.Name
		if ammunition {
			label = fmt.Sprintf("%d of your %s", min(srd521.PoisonedAmmunition, g.Quantity), g.Name)
		}
		option := ActionTarget{ID: g.ID, Label: label}
		if effect, err := srd521.DecodeWeaponPoison(g.Properties); err != nil {
			return "", err
		} else if effect.Live(w.now) {
			option.UnavailableReason = g.Name + " is poisoned already."
		}
		w.plan.Targets = append(w.plan.Targets, GearTarget{ID: g.ID, Name: g.Name, Weapon: g})
		w.preview.Targets = append(w.preview.Targets, option)
	}
	if len(w.plan.Targets) == 0 {
		return "You have no weapon or ammunition that deals Piercing or Slashing damage.", nil
	}
	w.says(fmt.Sprintf("Coat one weapon or up to %d pieces of ammunition. The next creature that takes Piercing or Slashing damage from it within 1 minute takes an extra 1d4 Poison damage.", srd521.PoisonedAmmunition))
	return "", nil
}

// takes is Antitoxin or Perfume.
func (w *gearWork) takes() (string, error) {
	live, err := ReadPotions(w.ctx, w.database, w.campaign.ID, w.pc.ID, w.now)
	if err != nil {
		return "", err
	}
	w.says(srd521.GearEffectText(w.plan.Action.Slug))
	if slices.ContainsFunc(live, func(e srd521.PotionEffect) bool { return e.Potion == w.plan.Action.Slug }) {
		w.says("It still works on you. A new dose starts the hour again.")
	}
	return "", nil
}

// stabilizes offers the characters at 0 Hit Points within 5 feet.
func (w *gearWork) stabilizes() (string, error) {
	found, err := readCohortCharacters(w.ctx, w.database, w.campaign, w.pc, cohortNeeds{rangeFeet: w.plan.Action.Range}, w.lock)
	if err != nil {
		return "", err
	}
	for _, t := range found {
		if saves, err := srd521.DecodeDeathSaves(t.Raw); err != nil || t.HP != 0 || saves.Dead || saves.Stable {
			continue
		}
		distance := t.Distance
		w.plan.Targets = append(w.plan.Targets, GearTarget{ID: t.ID, Name: t.Name})
		w.preview.Targets = append(w.preview.Targets, ActionTarget{ID: t.ID, Label: t.Name, DistanceFeet: &distance, ReachFeet: w.plan.Action.Range})
	}
	if len(w.plan.Targets) == 0 {
		return "No Unconscious character with 0 Hit Points is within 5 feet.", nil
	}
	w.says("Use the kit once to stabilize an Unconscious creature that has 0 Hit Points. It takes no Wisdom (Medicine) check.")
	return "", nil
}

// anchors fastens the character with its Climber's Kit, or undoes that.
func (w *gearWork) anchors() (string, error) {
	anchored := AnchorOf(w.pc) != nil
	switch {
	case w.plan.Action.Use == "undo" && !anchored:
		return "You aren't anchored here.", nil
	case w.plan.Action.Use == "undo":
		w.says("You undo your anchor and can move freely again.")
		return "", nil
	case anchored:
		return "You are anchored already.", nil
	case w.pc.CurrentLocationID == nil:
		return "Nobody knows where you are.", nil
	}
	w.says(fmt.Sprintf("You anchor yourself with pitons and the harness. You can't fall more than %d feet from the anchor, and you can't move more than %d feet from it until you undo it as a Bonus Action.", srd521.AnchorFeet, srd521.AnchorFeet))
	return "", nil
}

// water fills a vessel, wherever the story has water, or empties it.
func (w *gearWork) water() (string, error) {
	item := w.plan.Item
	vessel, _ := srd521.ContainerOf(srd521.EquipmentIdentityForSlug(item.Slug))
	held := readWater(item.Properties)
	switch {
	case packsThings(item.Properties):
		return fmt.Sprintf("Take the things out of the %s first.", vessel.Name), nil
	case w.plan.Action.Use == "fill" && held > 0:
		return fmt.Sprintf("The %s is full already.", vessel.Name), nil
	case w.plan.Action.Use == "fill":
		w.says(fmt.Sprintf("Where there is water, you fill the %s: %s.", vessel.Name, srd521.LiquidText(vessel.Ounces)))
		w.plan.Water = vessel.Ounces
	case held == 0:
		return fmt.Sprintf("The %s holds no water.", vessel.Name), nil
	default:
		w.says(fmt.Sprintf("You pour %s of water out of the %s.", srd521.LiquidText(held), vessel.Name))
	}
	return "", nil
}

// tells prepares what the storyteller takes from there.
func (w *gearWork) tells() (string, error) {
	a := w.plan.Action
	switch {
	case a.Slug == "grappling-hook" && gearFrom(w.items, func(slug string) bool { return slug == "rope" }) != nil:
		w.plan.Note = "The Rope tied to it can be climbed."
	case a.Slug == "magnifying-glass":
		if w.plan.With = gearFrom(w.items, func(slug string) bool { return slug == "tinderbox" }); w.plan.With == nil {
			return "Lighting a fire with it takes tinder, as from a Tinderbox.", nil
		}
	case a.Slug == "block-and-tackle":
		w.plan.Note = fmt.Sprintf("With the Block and Tackle you can hoist up to %d pounds, four times the weight you can normally lift.", srd521.HoistPounds(w.sheet))
		w.says(w.plan.Note)
	}
	if a.Seconds > 0 {
		w.says(fmt.Sprintf("It takes %s.", srd521.TimeLeft(a.Seconds)))
	}
	if a.DC == 0 {
		if a.Done != "" {
			w.says(a.Done)
		}
		return "", nil
	}
	w.says(fmt.Sprintf("%s: a DC %d %s check.", a.Label, a.DC, srd521.CheckTitle(a.Ability, a.Skill)))
	return "", w.checks()
}

// takesBack gets gear back from the ground or off a creature.
func (w *gearWork) takesBack() (string, error) {
	g := w.plan.Back
	rule, onGround := srd521.GroundGearOf(g.Slug)
	switch {
	case g.Kept && g.Holds != "":
		w.says(fmt.Sprintf("You say the command word and release %s from the %s.", g.Holder, g.Name))
		return "", nil
	case g.Kept:
		w.says(fmt.Sprintf("You say the command word and the %s coils up in your hand.", g.Name))
		return "", nil
	}
	if g.Holds == "" {
		if w.fight != nil {
			return "Pick it up when the fight is over.", nil
		}
		if onGround && rule.Lost {
			return "The Oil on the ground is spent.", nil
		}
		if rule.Gather > 0 {
			w.says(fmt.Sprintf("Gathering it takes %d minutes.", rule.Gather/60))
		} else {
			w.says("You pick it up.")
		}
		return "", nil
	}
	if w.fight == nil {
		w.says(fmt.Sprintf("You take the %s off %s, who is free then.", g.Name, g.Holder))
		return "", nil
	}
	id, err := uuid.Parse(g.Holds)
	if err != nil || !w.fight.InReach(w.pc.ID, id, 5) {
		return fmt.Sprintf("%s isn't within 5 feet of you.", g.Holder), nil
	}
	// The Net and the Hunting Trap take a check of whoever frees the creature. The
	// character's own knots, and Manacles that it has the key of, don't.
	if g.Slug == "net" || g.Slug == "hunting-trap" {
		escape := g.Hold().Escapes[0]
		w.plan.Action.Ability, w.plan.Action.Skill, w.plan.Action.DC = escape.Ability, escape.Skill, escape.DC
		w.says(fmt.Sprintf("You free %s with a %s check.", g.Holder, escape.Check()))
		return "", w.checks()
	}
	w.says(fmt.Sprintf("You take the %s off %s, who is free then.", g.Name, g.Holder))
	return "", nil
}

// BlockOf is the stat block behind a creature's facts.
func BlockOf(f combat.FoeFacts) (m srd521.Monster, ok bool) {
	var err error
	switch {
	case f.Foe != nil:
		m, err = f.Foe.Record()
	case f.Bandit != nil:
		m, _, err = f.Bandit.Record()
	case f.Beast != nil:
		m, _, err = f.Beast.Record()
	default:
		return m, false
	}
	return m, err == nil
}
