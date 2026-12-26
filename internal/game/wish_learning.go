package game

import (
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	// wishFeatKey holds the feats that the next Wish for Sudden Learning swaps, on its
	// caster.
	wishFeatKey     = "srd521_wish_feat"
	wishFeatProfile = "wish-feat-v1"
)

// readWishFeat is the swap that the player named for the next Wish, or nil.
func readWishFeat(stats []byte, location *uuid.UUID) *srd521.FeatSwap {
	var fact struct {
		Profile  string    `json:"profile"`
		Location uuid.UUID `json:"location_id"`
		srd521.FeatSwap
	}
	if location == nil || !readContact(stats, wishFeatKey, &fact) || fact.Profile != wishFeatProfile || fact.Location != *location {
		return nil
	}
	return &fact.FeatSwap
}

// WishLearning is what a Wish for Sudden Learning does.
type WishLearning struct {
	Swap srd521.FeatSwap
	// Text says which feat goes, which comes, and what that changes.
	Text string
}

// LearnFeat is what a swap makes of a character at campaign second now, or why it can't be.
func LearnFeat(pc domain.PlayerCharacter, swap srd521.FeatSwap, now int) (*srd521.LearnedFeat, error) {
	return srd521.LearnFeat(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience, now, swap)
}

// prepareLearning reads the swap that the player named for a Wish, or says that they have
// to name one.
func prepareLearning(pc domain.PlayerCharacter, plan *CohortPlan, now int) string {
	held, err := srd521.HeldFeats(pc.Stats, pc.Level)
	if err != nil {
		return err.Error()
	}
	swap := readWishFeat(pc.Stats, pc.CurrentLocationID)
	switch {
	case len(held) == 0:
		return "You have no feat that a Wish can replace."
	case !slices.ContainsFunc(held, func(h srd521.HeldFeat) bool { return h.Stays == "" }):
		return held[0].Label + " has to stay. " + held[0].Stays
	case swap == nil:
		return "Say first which of your feats goes, and which one comes."
	}
	learned, err := LearnFeat(pc, *swap, now)
	if err != nil {
		return err.Error()
	}
	plan.Learning = &WishLearning{Swap: *swap, Text: learned.Text}
	return ""
}

// wishFeat asks which feat of the caster goes and which one comes, with what is chosen for
// it. The player alone decides it.
func (b *sceneBuilder) wishFeat() (*SceneForm, error) {
	held, err := srd521.HeldFeats(b.pc.Stats, b.pc.Level)
	// The preview says why there is nothing to ask.
	if err != nil || !slices.ContainsFunc(held, func(h srd521.HeldFeat) bool { return h.Stays == "" }) {
		return nil, nil
	}
	learnable, err := srd521.LearnableFeats(b.pc.Stats, b.pc.Level)
	if err != nil {
		return nil, err
	}
	old := SceneField{ID: "old", Player: true, Label: "The feat that goes", Kind: SceneOne}
	var stay []string
	for _, h := range held {
		if h.Stays != "" {
			stay = append(stay, h.Label+" has to stay. "+h.Stays)
			continue
		}
		old.Options = append(old.Options, SceneOption{ID: h.Grant, Label: h.Label, Detail: h.From})
	}
	next := SceneField{ID: "new", Player: true, Label: "The feat that comes", Kind: SceneOne}
	form := &SceneForm{Title: "The feat you learn", Fields: []SceneField{old, next},
		Help: strings.Join(append([]string{"A feat goes with everything that it gave you. You need what the new one asks for without the old one."}, stay...), " ")}
	ask := func(id, label string, when SceneWhen, options []srd521.CreationOption) {
		f := SceneField{ID: id, Player: true, Label: label, Kind: SceneOne, When: &when}
		for _, o := range options {
			f.Options = append(f.Options, SceneOption{ID: o.ID, Label: o.Name})
		}
		form.Fields = append(form.Fields, f)
	}
	for _, feat := range learnable {
		form.Fields[1].Options = append(form.Fields[1].Options, SceneOption{ID: feat.ID, Label: feat.Name})
		when := SceneWhen{Field: "new", Option: feat.ID}
		if len(feat.Raises) > 0 {
			ask("raise-"+feat.ID, "What "+feat.Name+" raises", when, feat.Raises)
		}
		for i := range min(len(feat.Skills), srd521.SkilledChoices) {
			ask("skill-"+strconv.Itoa(i+1), "Skill or tool "+strconv.Itoa(i+1), when, feat.Skills)
		}
		if len(feat.Lists) == 0 {
			continue
		}
		lists, abilities := []srd521.CreationOption{}, []srd521.CreationOption{}
		for _, l := range feat.Lists {
			lists = append(lists, srd521.CreationOption{ID: l.List, Name: capitalized(l.List)})
		}
		for _, a := range srd521.MagicInitiateAbilities {
			abilities = append(abilities, srd521.CreationOption{ID: a, Name: capitalized(a)})
		}
		ask("list", "Its spell list", when, lists)
		ask("ability", "Its spellcasting ability", when, abilities)
		for _, l := range feat.Lists {
			when := SceneWhen{Field: "list", Option: l.List}
			for i := range srd521.MagicInitiateCantrips {
				ask("cantrip-"+strconv.Itoa(i+1)+"-"+l.List, capitalized(l.List)+" cantrip "+strconv.Itoa(i+1), when, l.Cantrips)
			}
			ask("spell-"+l.List, capitalized(l.List)+" level 1 spell", when, l.Spells)
		}
	}
	if now := readWishFeat(b.pc.Stats, b.pc.CurrentLocationID); now != nil {
		said := saidFeat(*now)
		for i := range form.Fields {
			if v := said[form.Fields[i].ID]; v != "" {
				form.Fields[i].Value = []string{v}
			}
		}
	}
	return b.settle(form, wishFeatKey, "", func(stats []byte) bool {
		swap := readWishFeat(stats, b.pc.CurrentLocationID)
		if swap == nil {
			return true
		}
		_, err := LearnFeat(b.pc, *swap, b.now)
		return err != nil
	}, func(v SceneAnswers) (any, error) {
		swap := chosenFeat(v)
		if _, err := LearnFeat(b.pc, swap, b.now); err != nil {
			return nil, err
		}
		return b.fact(wishFeatProfile, map[string]any{"old": swap.Old, "new": swap.New}), nil
	}), nil
}

// chosenFeat reads the answers of wishFeat, and saidFeat gives them back.
func chosenFeat(v SceneAnswers) srd521.FeatSwap {
	next := srd521.SelectedFeat{Feat: v.one("new")}
	if raise := v.one("raise-" + next.Feat); raise != "" {
		next.Increases, _ = srd521.ParseIncreases(raise)
	}
	for i := range srd521.SkilledChoices {
		if skill := v.one("skill-" + strconv.Itoa(i+1)); skill != "" {
			next.Proficiencies = append(next.Proficiencies, skill)
		}
	}
	if list := v.one("list"); list != "" {
		next.Spells = &srd521.MagicInitiateChoice{List: list, Ability: v.one("ability"), Spell: v.one("spell-" + list)}
		for i := range srd521.MagicInitiateCantrips {
			next.Spells.Cantrips = append(next.Spells.Cantrips, v.one("cantrip-"+strconv.Itoa(i+1)+"-"+list))
		}
	}
	return srd521.FeatSwap{Old: v.one("old"), New: next}
}

func saidFeat(swap srd521.FeatSwap) map[string]string {
	next := swap.New
	out := map[string]string{"old": swap.Old, "new": next.Feat}
	if len(next.Increases) > 0 {
		out["raise-"+next.Feat] = srd521.FormatIncreases(next.Increases)
	}
	for i, skill := range next.Proficiencies {
		out["skill-"+strconv.Itoa(i+1)] = skill
	}
	if m := next.Spells; m != nil {
		out["list"], out["ability"], out["spell-"+m.List] = m.List, m.Ability, m.Spell
		for i, cantrip := range m.Cantrips {
			out["cantrip-"+strconv.Itoa(i+1)+"-"+m.List] = cantrip
		}
	}
	return out
}

// learningRules says what a Wish for Sudden Learning does.
func learningRules(l *WishLearning) string {
	if l == nil {
		return "One of your feats goes, and you have another one that you are eligible for instead."
	}
	return l.Text
}
