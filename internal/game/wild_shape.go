package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// prepareWildShape previews a Druid's Wild Shape: take or replace a known form, or leave
// it, each with a Bonus Action on its turn in a fight and at any time outside one. It
// rolls nothing. The form's attacks are prepareFormAttack's.
func prepareWildShape(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, result *StoredAction, p *ActionPreview) {
	if isFormAttack(intent) {
		prepareFormAttack(pc, intent, encounter, result.Clock, p)
		return
	}
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !srd521.HasFeature(sheet, srd521.FeatureWildShape) {
		unavailable("Wild Shape needs a Druid of level 2 or more with a known form.")
		return
	}
	fighting := encounter != nil && encounter.Status == "active"
	if fighting && !encounter.Active().Player {
		unavailable("You use Wild Shape on your own turn.")
		return
	}
	now := result.Clock
	source := "srd-5.2.1:character/feature/druid/wild-shape"
	p.Modifier = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{source}
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	if fighting {
		if !encounter.Budget.BonusAction {
			unavailable("Your Bonus Action is already spent this turn.")
			return
		}
		p.Costs = append(p.Costs, ActionCost{ResourceID: "bonus-action", Amount: 1})
	}
	if intent.EntryID == srd521.WildShapeEndEntry {
		s := srd521.ActiveWildShape(envelope.Build, now)
		if s == nil {
			unavailable("You are not in a Wild Shape form.")
			return
		}
		p.Options = []string{"Leave your Wild Shape form. Your Hit Points stay as they are, no use comes back, and your own statistics return."}
		return
	}
	if fighting && encounter.HeldTrue(pc.ID) {
		unavailable(srd521.MoonbeamHolds)
		return
	}
	if reason := srd521.WildShapeReason(envelope.Build, sheet, intent.EntryID, now); reason != "" {
		unavailable(reason)
		return
	}
	form, equipment, _ := srd521.ParseWildShapeEntry(intent.EntryID)
	beast, err := srd521.BeastFormRecord(form)
	if err != nil {
		unavailable(err.Error())
		return
	}
	var worn []string
	if equipment == srd521.EquipmentWear {
		if len(srd521.FormWearables(pc.Stats)) == 0 {
			unavailable("You wear no magic item that a form could wear. Let your equipment merge or fall.")
			return
		}
		fits, ruled := srd521.ReadFormWear(pc.Stats, form)
		if !ruled {
			unavailable("The storyteller says first which of your magic items " + beast.WithArticle() + " can wear.")
			return
		}
		if len(fits) == 0 {
			unavailable("Nothing you wear fits " + beast.WithArticle() + ". Let your equipment merge or fall.")
			return
		}
		for _, thing := range fits {
			worn = append(worn, thing.Name)
		}
	}
	hours, level := srd521.WildShapeTerms(sheet)
	p.Costs = append(p.Costs, ActionCost{ResourceID: srd521.FeatureWildShape, Amount: 1})
	p.SourceIDs = append(p.SourceIDs, beast.Monster.ID, srd521.TempHPSource)
	p.Options = append([]string{
		fmt.Sprintf("Wild Shape: spend one use and become %s for %s, or until you leave the form, use Wild Shape again, have the Incapacitated condition or die.", beast.WithArticle(), srd521.TimeLeft(hours*3600)),
		fmt.Sprintf("You gain %d Temporary Hit Points (your Druid level); pools never add together. You have the form's statistics, senses and attacks, and keep your Hit Points, your Intelligence, Wisdom and Charisma, your class features and your feats. %s", level, srd521.WildShapeCastingNote(level)),
	}, beast.Describe()...)
	switch equipment {
	case srd521.EquipmentFall:
		p.Options = append(p.Options, "Your equipped items fall in your space: they are unequipped and stay yours.")
	case srd521.EquipmentWear:
		p.Options = append(p.Options, "The form wears your "+joinNames(worn)+", with all its effects. The rest of your equipment merges into the form and has no effect while you are in it.")
	default:
		p.Options = append(p.Options, "Your equipment merges into the form and has no effect while you are in it.")
	}
	if s := srd521.ActiveWildShape(envelope.Build, now); s != nil {
		p.Options = append(p.Options, "Your current form ends and the new one replaces it.")
	}
}

// SceneFormWear is what a Wild Shape form can wear of the Druid's magic items. Its choice is
// the form.
const SceneFormWear = "wild-shape-wear"

// formWear asks which of the magic items that the Druid wears this form can wear.
func (b *sceneBuilder) formWear(id string) *SceneForm {
	beast, err := srd521.BeastFormRecord(id)
	things := srd521.FormWearables(b.pc.Stats)
	if err != nil || len(things) == 0 || b.build.Features == nil || !slices.Contains(b.build.Features.KnownForms, id) {
		return nil
	}
	f := SceneField{ID: "worn", Label: "What " + beast.WithArticle() + " can wear", Kind: SceneMany}
	for _, thing := range things {
		f.Options = append(f.Options, SceneOption{ID: thing.ID, Label: thing.Name})
	}
	fits, _ := srd521.ReadFormWear(b.pc.Stats, id)
	for _, thing := range fits {
		f.Value = append(f.Value, thing.ID)
	}
	form := &SceneForm{
		Title:  "What the " + beast.Monster.Name + " can wear",
		Help:   fmt.Sprintf("%s is a %s Beast. Judge by its size and its shape whether it is practical for it to wear each item. The items don't change their size or shape for it. What it can't wear merges into the form.", capitalized(beast.WithArticle()), beast.Monster.Sizes[0]),
		Fields: []SceneField{f},
	}
	return b.settle(form, srd521.FormWearKey, "The GM ruled on what the "+beast.Monster.Name+" can wear.", func(stats []byte) bool {
		_, ruled := srd521.ReadFormWear(stats, id)
		return !ruled
	}, func(v SceneAnswers) (any, error) { return srd521.RuleFormWear(b.pc.Stats, id, v["worn"]), nil })
}

// wildShapeLine tells the storyteller what a Druid in form is and can do, with left seconds
// of it to go.
func wildShapeLine(form srd521.CreatureForm, worn []string, left int) string {
	gear := "its gear is out of use"
	if len(worn) > 0 {
		gear = "it still wears " + joinNames(worn) + ", while the rest of its gear is out of use"
	}
	speeds := []string{fmt.Sprintf("walks %d feet a turn", form.Monster.Speeds["walk"])}
	for _, s := range [][2]string{{"burrow", "burrows"}, {"climb", "climbs"}, {"fly", "flies"}, {"swim", "swims"}} {
		if feet := form.Monster.Speeds[s[0]]; feet > 0 {
			speeds = append(speeds, fmt.Sprintf("%s %d", s[1], feet))
		}
	}
	return fmt.Sprintf("is in the shape of %s (Wild Shape, %s left): a %s Beast that %s. It keeps its mind and can still speak, handles things only as that Beast could, and %s", form.WithArticle(), srd521.TimeLeft(left), form.Monster.Sizes[0], joinNames(speeds), gear)
}

// wildShapeGate names why a Druid in a Wild Shape form can't take intent, or
// "": it casts no spells and fights with the form's actions, not with weapons
// or its own Unarmed Strike.
func wildShapeGate(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent) (string, error) {
	if _, unarmed := UnarmedReaction(intent); !unarmed && intent.Kind != srd521.SpellCast && intent.Kind != srd521.MartialAttack && intent.Kind != combat.EncounterUnarmed {
		return "", nil
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil || envelope.Build.Features == nil || envelope.Build.Features.WildShape == nil {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil || srd521.ActiveWildShape(envelope.Build, now) == nil {
		return "", err
	}
	if intent.Kind == srd521.SpellCast {
		return srd521.BeastSpellsReason(envelope.Build.LevelIn("druid", pc.Level), intent.EntryID), nil
	}
	return "In a Wild Shape form you attack with the form's actions, not with weapons or your own Unarmed Strike.", nil
}
