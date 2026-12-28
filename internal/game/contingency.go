package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// heldSpell is the spell that a glyph or a Contingency holds.
func (w WardRecord) heldSpell() srd521.HeldSpell {
	return srd521.HeldSpell{ID: w.Stored, Choice: w.StoredChoice, Slot: w.StoredSlot, Words: w.StoredWords, Modifier: w.StoredModifier}
}

func (w wardRuling) heldSpell() srd521.HeldSpell {
	return srd521.HeldSpell{ID: w.Stored, Choice: w.StoredChoice, Slot: w.StoredSlot, Words: w.StoredWords}
}

// wardedAt reports a ward that is where its caster is now: a Contingency goes where
// they go, and any other stays where it was cast.
func (m StoryMagic) wardedAt(location *uuid.UUID) bool {
	return m.Spell == srd521.ContingencySpell || location != nil && m.Location == *location
}

// heldMaterials are the priced components that the spells which a Contingency or a glyph can
// hold consume.
var heldMaterials = map[string]struct {
	id, label string
	gp        int
}{
	srd521.ProtectionFromEvilAndGoodSpell: {srd521.HolyWaterID, "a flask of Holy Water", srd521.HolyWaterMinGP},
	srd521.NondetectionSpell:              {srd521.RestorationDustID, "diamond dust", srd521.NondetectionDustMinGP},
	srd521.StoneskinSpell:                 {srd521.RestorationDustID, "diamond dust", srd521.StoneskinDustMinGP},
	srd521.GreaterRestoration:             {srd521.RestorationDustID, "diamond dust", srd521.RestorationDustMinGP},
	srd521.TrueSeeingSpell:                {srd521.MushroomPowderID, "mushroom powder", srd521.MushroomPowderMinGP},
	srd521.SequesterSpell:                 storyMaterials[srd521.SequesterSpell],
	srd521.ForcecageSpell:                 storyMaterials[srd521.ForcecageSpell],
	srd521.MagicCircleSpell:               storyMaterials[srd521.MagicCircleSpell],
}

// heldOwned is the priced component of such a spell that casting it doesn't use up.
func heldOwned(id string) (srd521.OwnedComponent, bool) {
	if id == srd521.HolyAuraSpell {
		return srd521.OwnedComponent{ItemID: srd521.HolyAuraReliquary, MinGP: srd521.HolyAuraReliquaryGP, Text: "a reliquary"}, true
	}
	return srd521.OwnedComponentOf(id)
}

// holdField asks which spell a Contingency holds.
func (b *sceneBuilder) holdField(now *storyRuling) (SceneField, error) {
	sheet, err := srd521.Project(b.pc.Stats, b.pc.Level, b.pc.HP, b.pc.MaxHP, b.pc.Experience)
	if err != nil {
		return SceneField{}, err
	}
	field := SceneField{ID: "spell", Player: true, Label: "The prepared spell it holds, with the slot you cast it at. It takes that slot besides Contingency's own, and will work only on you", Kind: SceneOne}
	for _, held := range srd521.Holdable(sheet) {
		field.Options = append(field.Options, SceneOption{ID: held.Key(), Label: fmt.Sprintf("%s, with a level %d slot", held.Name(), held.Slot)})
	}
	if now != nil {
		field.Value = []string{now.Ward.heldSpell().Key()}
	}
	return field, nil
}

// prepareContingency checks the spell that a casting of Contingency holds, which the
// caster casts along with it. It returns why it can't be cast, or "".
func prepareContingency(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, sheet *srd521.CharacterSheet, lock bool) (string, error) {
	if plan.Story.Ruling == nil {
		if len(srd521.Holdable(sheet)) == 0 {
			return "Contingency holds a spell of level 5 or lower that you have prepared, that you cast with an action and that works on you, with a slot of its own. You have none now.", nil
		}
		return "", nil
	}
	held := plan.Story.Ruling.Ward.heldSpell()
	spell, _ := srd521.CohortSpellByID(held.ID)
	if !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == held.ID && s.Prepared }) {
		return spell.Label + " is not prepared, so Contingency can't hold it.", nil
	}
	if srd521.CastSlotsLeft(sheet, held.Slot) < 1 {
		return fmt.Sprintf("Holding %s takes a level %d slot besides Contingency's own.", spell.Label, held.Slot), nil
	}
	return prepareHeldComponents(ctx, database, campaign, pc, plan, sheet, held, lock)
}

// prepareHeldComponents checks the components of a spell that the caster casts into a
// Contingency or a glyph. It returns what is missing, or "".
func prepareHeldComponents(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, sheet *srd521.CharacterSheet, held srd521.HeldSpell, lock bool) (string, error) {
	spell, _ := srd521.CohortSpellByID(held.ID)
	if need, priced := heldOwned(held.ID); priced {
		owned, err := readCostlyItem(ctx, database, campaign.ID, pc.ID, need.ItemID, need.MinGP, lock)
		if err != nil {
			return "", err
		}
		if !owned.Worth(need.MinGP) {
			return fmt.Sprintf("%s needs %s you own recorded at %d GP or more; the cast doesn't use it up.", spell.Label, need.Text, need.MinGP), nil
		}
		return "", nil
	}
	if need, priced := heldMaterials[held.ID]; priced {
		owned, err := readCostlyItems(ctx, database, campaign.ID, pc.ID, need.id, need.gp, lock)
		if err != nil {
			return "", err
		}
		besides := ""
		for _, m := range owned {
			// The glyph itself has used one of the same stack by then.
			if plan.Material != nil && m.ID == plan.Material.ID && !plan.Material.Waived {
				m.Quantity--
				besides = " besides what the glyph itself uses up"
			}
			if m.Quantity > 0 {
				plan.Story.HeldMaterial = &m
				break
			}
		}
		if !plan.Story.HeldMaterial.Worth(need.gp) {
			return fmt.Sprintf("%s needs %s you own recorded at %d GP or more%s.", spell.Label, need.label, need.gp, besides), nil
		}
		return "", nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return "", err
	}
	build := &envelope.Build
	srd521.BindClassCasting(build, sheet, spell.ID)
	missing := srd521.CohortBuildComponentsFor(build, spell, held.Choice)
	if missing == "" || !materialReplaced(build, spell, held.Choice) {
		return missing, nil
	}
	focus, err := materialOnHand(ctx, database, campaign.ID, pc, build, spell, held.Choice, lock)
	if err != nil {
		return "", err
	}
	if focus.ID == uuid.Nil {
		return materialReason(build, spell, held.Choice), nil
	}
	build.Casting.Focus = true
	return srd521.CohortBuildComponentsFor(build, spell, held.Choice), nil
}

// HeldCast is the spell that a Contingency or a glyph holds, as it takes effect on its
// caster now.
type HeldCast struct {
	Name   string
	Action *StoredAction
	// Fades says that it ends as soon as it takes effect: the caster is Incapacitated,
	// and it needs Concentration.
	Fades bool
	// Blocked is why it can't take effect, or "".
	Blocked string
}

// PrepareHeld prepares the spell that m, a Contingency or a glyph, holds. The caster paid
// for it when they cast m.
func PrepareHeld(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, m StoryMagic, lock bool) (*HeldCast, error) {
	held := m.Ward.heldSpell()
	out := &HeldCast{Name: held.Name()}
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil {
		return nil, err
	}
	if spell, _ := srd521.CohortSpellByID(held.ID); conditions.IsIncapacitated() && spell.Concentrates(held.Slot) {
		out.Fades = true
		return out, nil
	}
	intent := ActionIntent{ActorID: pc.ID, Kind: srd521.SpellCast, EntryID: held.Entry(), SlotLevel: held.Slot}
	if out.Action, err = prepareCohortCast(ctx, database, campaign, pc, intent, &ItemCast{Casting: held.Casting(m.Spell)}, lock); err != nil {
		return nil, err
	}
	if out.Action.Clock, err = ReadSpellClock(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	if !out.Action.Preview.Available {
		out.Blocked = out.Action.Preview.Reason
	}
	return out, nil
}

// TakesHold says that the spell a Contingency holds takes effect.
func (m StoryMagic) TakesHold() string {
	held := m.Ward.heldSpell()
	return fmt.Sprintf("%s, cast with a level %d slot, takes effect on its caster, and Contingency ends", held.Name(), held.Slot)
}

// EndContingency ends a Contingency whose spell has taken effect.
func EndContingency(ctx context.Context, database statedb.DBTX, campaign, actor, cast uuid.UUID) error {
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return err
	}
	live, _, _, err := readStoryMagic(ctx, database, campaign, actor, now, true)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Cast == cast })
	if i < 0 {
		return errors.New("the Contingency is gone")
	}
	return endStoryMagic(ctx, database, campaign, actor, live, i)
}

// SettleContingency ends each Contingency of the campaign whose statuette is no
// longer on its caster. It returns what to tell the player, or "".
func SettleContingency(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (string, error) {
	rows, err := database.Query(ctx, `SELECT id,name FROM player_characters WHERE campaign_id=$1 AND stats @> jsonb_build_object($2::text,jsonb_build_array(jsonb_build_object('spell',$3::text))) ORDER BY id`, campaign, StoryMagicKey, srd521.ContingencySpell)
	if err != nil {
		return "", fmt.Errorf("read the Contingencies: %w", err)
	}
	type caster struct {
		id   uuid.UUID
		name string
	}
	casters := []caster{}
	for rows.Next() {
		var c caster
		if err := rows.Scan(&c.id, &c.name); err != nil {
			rows.Close()
			return "", err
		}
		casters = append(casters, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(casters) == 0 {
		return "", err
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	transports, err := ReadTransports(ctx, database, campaign, true)
	if err != nil {
		return "", err
	}
	told := ""
	for _, c := range casters {
		live, _, _, err := readStoryMagic(ctx, database, campaign, c.id, now, true)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Spell == srd521.ContingencySpell && m.Ward.Statuette != uuid.Nil })
		if i < 0 {
			continue
		}
		statuette := live[i].Ward.Statuette
		var carried bool
		if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0)`, statuette, campaign, c.id).Scan(&carried); err != nil {
			return "", fmt.Errorf("look for the statuette: %w", err)
		}
		if carried && carrierOf(transports, statuette) == nil {
			continue
		}
		if err := endStoryMagic(ctx, database, campaign, c.id, live, i); err != nil {
			return "", err
		}
		told += " " + c.name + "'s Contingency ends: its statuette is no longer on them."
	}
	return told, nil
}

// setsOffHeld is the entry that sets off a Contingency. Its spell takes effect
// whether or not the caster wants it to or can act.
const setsOffHeld = srd521.ContingencySpell + ":" + srd521.StorySpring

// spendHeld lets a Contingency go off in a fight, on its caster's turn.
func spendHeld(encounter *combat.Encounter, actor uuid.UUID) error {
	if encounter.Active().ID != actor {
		return errors.New("command refused: in a fight your Contingency goes off on your turn")
	}
	return nil
}
