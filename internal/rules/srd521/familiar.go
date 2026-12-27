package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Find Familiar (SRD 5.2.1 PDF p. 130; adapted, see Attribution): #1711-#1716.
// A Wizard casts it for 1 hour, or as a Ritual, with incense worth 10+ GP that
// the spell consumes. The familiar is a Beast form of Challenge Rating 0 the
// caster chooses, or a Celestial, Fey or Fiend that looks like it, kept in a
// summon bond (summons.go) on an NPC row. It joins the caster's encounters on
// its own initiative, can't attack, and is one per caster: casting again
// adopts a new form instead of making a second.
const (
	FamiliarRangeFeet     = 10
	FamiliarTelepathyFeet = 100
	FamiliarTouchFeet     = 100
	FamiliarRecallFeet    = 30
	// FamiliarIncenseGP is the least value of the consumed incense.
	FamiliarIncenseGP = 10

	// Follow-up choices of a live familiar. The Magic action ones cost no
	// slot, component or time; the senses one is a Bonus Action.
	CohortFamiliarSenses         = "familiar-senses"
	CohortFamiliarDismiss        = "familiar-dismiss"
	CohortFamiliarDismissForever = "familiar-dismiss-forever"
	CohortFamiliarReappear       = "familiar-reappear"

	// FamiliarSpaceKey and FamiliarSpaceProfile name the trusted ruling, in the
	// caster's stats, of an unoccupied space the familiar can appear in.
	FamiliarSpaceKey     = "srd521_familiar_space"
	FamiliarSpaceProfile = "familiar-space-v1"
)

var familiarTypes = []string{"celestial", "fey", "fiend"}

// FamiliarForms are the pinned Challenge Rating 0 Beasts a familiar can take:
// the first 24 small creature records.
func FamiliarForms() []string {
	forms := []string{}
	for _, s := range smallCreatureSpecs {
		if s.typ == "beast" && s.cr == "0" {
			forms = append(forms, s.slug)
		}
	}
	return forms
}

// IsFamiliarForm reports a pinned Challenge Rating 0 Beast.
func IsFamiliarForm(slug string) bool { return slices.Contains(FamiliarForms(), slug) }

// FamiliarTypes are the creature types a caster may choose in place of Beast.
func FamiliarTypes() []string { return slices.Clone(familiarTypes) }

// ParseFamiliarChoice reads a cast choice: "bat" is a Bat that stays a Beast,
// "bat.fey" a Fey Bat, and a "ritual-" prefix casts it as a Ritual.
func ParseFamiliarChoice(choice string) (form, creatureType string, ritual, ok bool) {
	if form, _, companion := WildCompanionForm(choice); companion {
		return form, "fey", false, true
	}
	choice, chain := strings.CutPrefix(choice, ChainCastPrefix)
	choice, movement, known := cutInvestment(choice)
	if !known || (movement != "" && !chain) {
		return "", "", false, false
	}
	rest, ritual := strings.CutPrefix(choice, CohortRitualPrefix)
	form, creatureType, typed := strings.Cut(rest, ".")
	if chain && !ritual && !typed && chainForm(form) {
		return form, "", false, true
	}
	if !IsFamiliarForm(form) || (chain && ritual) || (typed && !slices.Contains(familiarTypes, creatureType)) {
		return "", "", false, false
	}
	return form, creatureType, ritual, true
}

// FamiliarChoices lists every form with each creature type, once for the
// normal casting and once as a Ritual.
func FamiliarChoices() []SpellChoice {
	var out []SpellChoice
	for _, ritual := range []bool{false, true} {
		for _, form := range FamiliarForms() {
			for _, typ := range append([]string{""}, familiarTypes...) {
				id, label := form, titleSlug(form)
				if typ != "" {
					id, label = id+"."+typ, label+" ("+strings.ToUpper(typ[:1])+typ[1:]+")"
				}
				if ritual {
					id, label = CohortRitualPrefix+id, label+", as a Ritual"
				}
				out = append(out, SpellChoice{ID: id, Label: label, Slotless: ritual})
			}
		}
	}
	return out
}

func titleSlug(slug string) string {
	words := strings.Split(slug, "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// FamiliarFollowUp reports a choice that acts on a live familiar and casts
// nothing.
func FamiliarFollowUp(choice string) bool {
	switch choice {
	case CohortFamiliarSenses, CohortFamiliarDismiss, CohortFamiliarDismissForever, CohortFamiliarReappear:
		return true
	}
	return false
}

// NewFamiliar is the familiar a cast makes: the chosen form's bond to caster
// and the cast, and its pinned stat block. A form outside the pinned list is
// refused: an unknown Challenge Rating 0 Beast has no owner of its statistics.
func NewFamiliar(choice, caster, cast string) (Summon, Monster, error) {
	form, typ, _, ok := ParseFamiliarChoice(choice)
	if !ok || caster == "" || cast == "" {
		return Summon{}, Monster{}, fmt.Errorf("Find Familiar requires a pinned Challenge Rating 0 Beast or an eligible Pact of the Chain form")
	}
	record, version, err := familiarRecord(form)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	return Summon{Profile: SummonProfile, Kind: form, Version: version, Source: FindFamiliarSpell, CasterID: caster, CastID: cast, Type: typ, ChainForm: chainForm(form), WildCompanion: WildCompanionCast(choice), Investment: InvestmentChoice(choice)}, record, nil
}

// Adopt is a recast while the caster has a familiar: the same familiar, the
// same caster, in the newly chosen form. Nothing of the old form's statistics
// or type stays, and the bond is the new cast's.
func (s Summon) Adopt(choice, caster, cast string) (Summon, Monster, error) {
	if s.Source != FindFamiliarSpell || s.CasterID != caster {
		return Summon{}, Monster{}, fmt.Errorf("Find Familiar changes only your own familiar")
	}
	return NewFamiliar(choice, caster, cast)
}

// CreatureType is the familiar's type: a special form's own, or Beast unless
// the caster chose another.
func (s Summon) CreatureType() string {
	if s.Type != "" {
		return s.Type
	}
	if s.ChainForm {
		if record, err := s.Record(); err == nil {
			return record.Type
		}
	}
	return "beast"
}

// Familiar reports a Find Familiar bond.
func (s Summon) Familiar() bool { return s.Source == FindFamiliarSpell }

// FamiliarSpace is the trusted ruling of an unoccupied space the familiar can
// appear in. Edda keeps no map, so occupancy is the GM's.
type FamiliarSpace struct {
	DistanceFeet int
	Unoccupied   bool
	Sight        bool
}

// CanAppear reports that a space within rangeFeet of the caster, that the
// caster can see, is unoccupied.
func (f FamiliarSpace) CanAppear(rangeFeet int) bool {
	return f.Unoccupied && f.Sight && f.DistanceFeet >= 0 && f.DistanceFeet <= rangeFeet
}

// Dismiss sends the familiar to a pocket dimension, to come back with
// Reappear. Dismissing it forever is the caller's: nothing remains to keep.
// Anything it wore or carried stays where it was.
func (s Summon) Dismiss() (Summon, error) {
	if !s.Familiar() || s.Dismissed {
		return Summon{}, fmt.Errorf("you have no familiar here to dismiss")
	}
	s.Dismissed = true
	return s, nil
}

// Reappear brings a temporarily dismissed familiar back, in an unoccupied
// space within 30 feet of the caster.
func (s Summon) Reappear(space FamiliarSpace) (Summon, error) {
	switch {
	case !s.Familiar() || !s.Dismissed:
		return Summon{}, fmt.Errorf("your familiar is not in its pocket dimension")
	case !space.CanAppear(FamiliarRecallFeet):
		return Summon{}, fmt.Errorf("the familiar needs an unoccupied space you can see within %d feet", FamiliarRecallFeet)
	}
	s.Dismissed = false
	return s, nil
}

// FamiliarContact is what a caster knows of its familiar.
type FamiliarContact struct {
	// Telepathy reports that the familiar is within 100 feet, so the two
	// communicate telepathically.
	Telepathy bool `json:"telepathy"`
}

// FamiliarTelepathy reports telepathic communication at a distance.
func FamiliarTelepathy(distanceFeet int) FamiliarContact {
	return FamiliarContact{Telepathy: distanceFeet >= 0 && distanceFeet <= FamiliarTelepathyFeet}
}

// FamiliarSenses is what a Bonus Action shares: the familiar's special senses
// from its stat block, until the start of the caster's next turn. It carries
// no scene fact: what the familiar sees is for the GM to describe.
type FamiliarSenses struct {
	Form              string         `json:"form"`
	Special           map[string]int `json:"special_senses"`
	PassivePerception int            `json:"passive_perception"`
	UntilStartOf      string         `json:"until"`
}

// ShareSenses is the caster seeing and hearing through the familiar with a
// Bonus Action, gaining the benefit of the special senses it has. A dismissed
// familiar can't share.
func (s Summon) ShareSenses() (FamiliarSenses, error) {
	if !s.Familiar() || s.Dismissed {
		return FamiliarSenses{}, fmt.Errorf("you have no familiar here to see through")
	}
	record, err := s.Record()
	if err != nil {
		return FamiliarSenses{}, fmt.Errorf("unsupported familiar")
	}
	special := map[string]int{}
	for sense, feet := range record.Senses.Special {
		special[sense] = feet
	}
	return FamiliarSenses{Form: record.Name, Special: special, PassivePerception: record.Senses.PassivePerception, UntilStartOf: "your next turn"}, nil
}

// FamiliarDelivers reports a spell that a familiar can deliver to a creature in a fight: one
// that its caster touches a foe or a companion with. Distant Spell makes it no touch.
func FamiliarDelivers(spell CohortSpell) bool {
	return spell.RangeFeet == 5 && slices.Contains([]string{
		BestowCurseSpell, ChillTouchSpell, ContagionSpell, CureWoundsSpell, InflictWoundsSpell, RemoveCurseSpell, ShockingGraspSpell,
	}, spell.ID)
}

// TouchDelivery is the familiar delivering a spell with a range of Touch.
type TouchDelivery struct {
	// Reaction is whose Reaction the delivery takes: the familiar's.
	Reaction string `json:"reaction"`
}

// DeliverTouch checks that a familiar within 100 feet of the caster, with its
// Reaction available, delivers a Touch spell the caster casts. The cast keeps
// its own casting mode, cost and target authority; only the familiar's
// Reaction is spent.
func DeliverTouch(spellRange string, distanceFeet int, familiarReaction bool) (TouchDelivery, error) {
	switch {
	case spellRange != "touch":
		return TouchDelivery{}, fmt.Errorf("a familiar delivers only a spell with a range of Touch")
	case distanceFeet < 0 || distanceFeet > FamiliarTouchFeet:
		return TouchDelivery{}, fmt.Errorf("the familiar must be within %d feet of you", FamiliarTouchFeet)
	case !familiarReaction:
		return TouchDelivery{}, fmt.Errorf("the familiar has no Reaction to spend")
	}
	return TouchDelivery{Reaction: "familiar"}, nil
}

const FeaturePactOfTheChain = "pact-of-the-chain"
const PactOfTheChainSource = prefix + "warlock/invocations/pact-of-the-chain"
const ChainCastPrefix = "chain-"

// The Pact-only special forms (#1535). Those on the foe roster are in chain_forms.go.
const (
	VenomousSnakeForm = "venomous-snake"
	SphinxForm        = "sphinx-of-wonder"
)

var chainForms = []string{FoeImp, FoePseudodragon, FoeQuasit, FoeSkeleton, SphinxForm, FoeSprite, VenomousSnakeForm}

func chainForm(slug string) bool { return slices.Contains(chainForms, slug) }

func ChainCast(choice string) bool {
	rest, yes := strings.CutPrefix(choice, ChainCastPrefix)
	if !yes || strings.HasPrefix(rest, ChainCastPrefix) {
		return false
	}
	_, _, ritual, ok := ParseFamiliarChoice(choice)
	return ok && !ritual
}

// chainCastChoices lists Pact of the Chain's castings. With Investment of the
// Chain Master each casting also chooses the familiar's Fly or Swim Speed.
func chainCastChoices(investment bool) []SpellChoice {
	casts := []SpellChoice{}
	for _, form := range chainForms {
		casts = append(casts, SpellChoice{ID: form, Label: titleSlug(form)})
	}
	for _, c := range FamiliarChoices() {
		if !c.Slotless {
			casts = append(casts, c)
		}
	}
	out := []SpellChoice{}
	for _, c := range casts {
		id, label := ChainCastPrefix+c.ID, "Pact of the Chain: "+c.Label
		if !investment {
			out = append(out, SpellChoice{ID: id, Label: label + " (Magic action; no slot)", Slotless: true})
			continue
		}
		for _, movement := range investmentMovements {
			out = append(out, SpellChoice{ID: id + "@" + movement, Label: fmt.Sprintf("%s, %s %d ft. (Magic action; no slot)", label, titleSlug(movement), InvestmentFeet), Slotless: true})
		}
	}
	return append(out,
		SpellChoice{ID: CohortFamiliarSenses, Label: "See and hear through your familiar (Bonus Action; no cost)", Slotless: true},
		SpellChoice{ID: CohortFamiliarDismiss, Label: "Dismiss your familiar to a pocket dimension (Magic action; no cost)", Slotless: true},
		SpellChoice{ID: CohortFamiliarDismissForever, Label: "Dismiss your familiar forever (Magic action; no cost)", Slotless: true},
		SpellChoice{ID: CohortFamiliarReappear, Label: "Have your dismissed familiar reappear within 30 feet (Magic action; no cost)", Slotless: true},
	)
}

// Flyby reports a familiar that can fly out of an enemy's reach unharmed, such as an Owl.
func (s Summon) Flyby() bool {
	if s.familiarBlock() != nil {
		return false
	}
	c, err := SmallCreature(s.Kind)
	return err == nil && c.hasTrait("trait/flyby")
}
