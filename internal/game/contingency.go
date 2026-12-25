package game

import (
	"cmp"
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
	return srd521.HeldSpell{ID: w.Stored, Choice: w.StoredChoice, Slot: w.StoredSlot}
}

func (w wardRuling) heldSpell() srd521.HeldSpell {
	return srd521.HeldSpell{ID: w.Stored, Choice: w.StoredChoice, Slot: w.StoredSlot}
}

// wardedAt reports a ward that is where its caster is now: a Contingency goes where
// they go, and any other stays where it was cast.
func (m StoryMagic) wardedAt(location *uuid.UUID) bool {
	return m.Spell == srd521.ContingencySpell || location != nil && m.Location == *location
}

// heldMaterials are the priced components of the spells that Contingency can hold.
// Each casting consumes them.
var heldMaterials = map[string]struct {
	id, label string
	gp        int
}{
	srd521.ProtectionFromEvilAndGoodSpell: {srd521.HolyWaterID, "a flask of Holy Water", srd521.HolyWaterMinGP},
	srd521.NondetectionSpell:              {srd521.RestorationDustID, "diamond dust", srd521.NondetectionDustMinGP},
	srd521.StoneskinSpell:                 {srd521.RestorationDustID, "diamond dust", srd521.StoneskinDustMinGP},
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
	if need, priced := heldMaterials[held.ID]; priced {
		var err error
		if plan.Story.HeldMaterial, err = readCostlyItem(ctx, database, campaign.ID, pc.ID, need.id, need.gp, lock); err != nil {
			return "", err
		}
		if !plan.Story.HeldMaterial.Worth(need.gp) {
			return fmt.Sprintf("%s needs %s you own recorded at %d GP or more.", spell.Label, need.label, need.gp), nil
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
	srd521.BindWizardCasting(build, sheet)
	missing := srd521.CohortBuildComponentsFor(build, spell, held.Choice)
	if missing == "" || !focusCanSupply(build, spell, held.Choice) {
		return missing, nil
	}
	focus, err := heldFocus(ctx, database, campaign.ID, pc, build.Class, lock)
	if err != nil {
		return "", err
	}
	if focus.ID == uuid.Nil {
		return cmp.Or(focusReason(build.Class), missing), nil
	}
	build.Casting.Focus = true
	return srd521.CohortBuildComponentsFor(build, spell, held.Choice), nil
}

// HeldCast is the spell that a Contingency holds, as it takes effect on its caster
// now.
type HeldCast struct {
	Name   string
	Action *StoredAction
	// Fades says that it ends as soon as it takes effect: the caster is Incapacitated,
	// and it needs Concentration.
	Fades bool
	// Blocked is why it can't take effect, or "".
	Blocked string
}

// PrepareHeld prepares the spell that the Contingency m holds. The caster paid for it
// when they cast Contingency.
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
	if out.Action, err = prepareCohortCast(ctx, database, campaign, pc, intent, &ItemCast{Casting: held.Casting()}, lock); err != nil {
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
