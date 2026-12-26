package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Reincarnate (SRD 5.2.1 PDF p. 158; adapted, see Attribution): a 1 hour casting that
// gives a dead Humanoid's soul a new body, whose species a d10 or the GM decides. The
// creature keeps what it could do, loses the traits of its species and gains those of
// the new one.
const (
	ReincarnateSpell      = "reincarnate"
	ReincarnateMaxSeconds = 10 * 86400
	RareOilsID            = "rare-oils"
	RareOilsMinGP         = 1000
	// NewBodyKey holds what the GM and the player decided of a dead creature's new body.
	NewBodyKey     = "srd521_new_body"
	newBodyProfile = "new-body-v1"
)

// bodySpecies are the species of the d10, from 2. A 1 is rolled again.
var bodySpecies = []string{"dragonborn", "dwarf", "elf", "gnome", "goliath", "halfling", speciesHuman, "orc", "tiefling"}

// NewBody is the ruling on one dead creature. Its choices are made for every species
// before the d10 falls, so the creature that returns lacks none.
type NewBody struct {
	Profile string `json:"profile"`
	// Humanoid says the dead creature was one. Nothing else gets a new body.
	Humanoid bool `json:"humanoid"`
	// Species is the one the GM chose, or "" for the d10's.
	Species string `json:"species,omitempty"`
	// Lineages holds the lineage of each species that has one, and Skill the one an Elf
	// takes. Ability is the spellcasting ability of the species' spells. Only a
	// character has them.
	Lineages map[string]string `json:"lineages,omitempty"`
	Skill    string            `json:"skill,omitempty"`
	Ability  string            `json:"ability,omitempty"`
	Size     string            `json:"size,omitempty"`
}

// PlainBody is the ruling on a creature that is no character.
func PlainBody(humanoid bool, species string) NewBody {
	return NewBody{Profile: newBodyProfile, Humanoid: humanoid, Species: species}
}

// BodyPick is one choice a new species leaves to the player.
type BodyPick struct {
	// Species is the species the choice belongs to, or "" for a choice that several share.
	Species, Field, Label string
	Options               []CreationOption
}

// BodyPicks lists what the player decides of a character's new body.
func BodyPicks() []BodyPick {
	var out []BodyPick
	for _, id := range bodySpecies {
		entry := speciesTable[id]
		for _, p := range entry.picks() {
			pick := BodyPick{Field: p.Field, Label: p.Label, Options: p.Options}
			switch p.Field {
			case "lineage":
				pick.Species, pick.Label = id, "If it becomes "+Indefinite(entry.name)+": "+p.Label
			case "species_skill":
				pick.Species, pick.Label = id, "If it becomes "+Indefinite(entry.name)+": the skill of its Keen Senses"
			case "spell_ability":
				pick.Label = "Ability for the spells of its new species, if that has any"
			case "size":
				pick.Label = "Size, if its new species can be Small or Medium"
			}
			if !slices.ContainsFunc(out, func(o BodyPick) bool { return o.Species == pick.Species && o.Field == pick.Field }) {
				out = append(out, pick)
			}
		}
	}
	return out
}

// Take records the chosen option of p.
func (n *NewBody) Take(p BodyPick, option string) {
	switch p.Field {
	case "lineage":
		if n.Lineages == nil {
			n.Lineages = map[string]string{}
		}
		n.Lineages[p.Species] = option
	case "species_skill":
		n.Skill = option
	case "spell_ability":
		n.Ability = option
	case "size":
		n.Size = option
	}
}

// Taken is the option that was chosen for p, or "".
func (n NewBody) Taken(p BodyPick) string {
	switch p.Field {
	case "lineage":
		return n.Lineages[p.Species]
	case "species_skill":
		return n.Skill
	case "spell_ability":
		return n.Ability
	}
	return n.Size
}

// DecodeNewBody reads the ruling on a creature, or nil.
func DecodeNewBody(data []byte) *NewBody {
	var n NewBody
	if found, err := strictKey(data, NewBodyKey, &n); !found || err != nil || n.Profile != newBodyProfile || n.Species != "" && !slices.Contains(bodySpecies, n.Species) {
		return nil
	}
	return &n
}

// complete reports a body whose player made every choice.
func (n NewBody) complete() bool {
	return !slices.ContainsFunc(BodyPicks(), func(p BodyPick) bool {
		return !slices.ContainsFunc(p.Options, func(o CreationOption) bool { return o.ID == n.Taken(p) })
	})
}

// Reincarnatable reports whether Reincarnate can reach the creature whose stats or
// properties these are at campaign second now: a Humanoid that left a body or a piece of
// one, whose soul is willing and which died no more than 10 days ago. Unlike the other
// revivals it reaches those that died of old age, and it needs no whole body.
func Reincarnatable(data []byte, now int, character bool) bool {
	var death DeathRecord
	if found, err := strictKey(data, DeathRecordKey, &death); !found || err != nil {
		return false
	}
	var reposes []ReposeInterval
	if _, err := strictKey(data, "srd521_gentle_repose", &reposes); err != nil {
		return false
	}
	var facts Resurrection
	if found, err := strictKey(data, ResurrectionKey, &facts); !found || err != nil || facts.Profile != resurrectionProfile || facts.SpiritWilling == nil || !*facts.SpiritWilling {
		return false
	}
	body := DecodeNewBody(data)
	if body == nil || !body.Humanoid || character && !body.complete() {
		return false
	}
	return (slices.Contains(revivableCauses, death.Cause) || death.Cause == DeathByOldAge) && death.Profile == deathRecordProfile && death.DiedAt >= 0 && death.DiedAt <= now &&
		RevivalElapsed(death.DiedAt, now, reposes) <= ReincarnateMaxSeconds
}

// RollReincarnation is the species of a new body: the GM's, or the d10's. rolls are the
// d10s, with every 1 that was rolled again.
func (n NewBody) RollReincarnation(dice Dice) (rolls []int, species string, err error) {
	if n.Species != "" {
		return nil, n.Species, nil
	}
	for range 100 {
		roll, _, err := RollCohortDice(1, 10, dice)
		if err != nil {
			return nil, "", err
		}
		rolls = append(rolls, roll[0])
		if roll[0] > 1 {
			return rolls, bodySpecies[roll[0]-2], nil
		}
	}
	return nil, "", errors.New("the d10 showed nothing but 1s")
}

// speciesSkills are the skill proficiencies the character has from its species now, and
// whether the stats say so.
func speciesSkills(stats []byte, class string, r SpeciesRecord) ([]string, bool) {
	if r.Reborn || r.ID != speciesHuman && len(r.entry().skills) == 0 {
		return r.Skills, true
	}
	var saved map[string]json.RawMessage
	var admission struct {
		Class ClassOrigin `json:"class"`
	}
	if json.Unmarshal(stats, &saved) != nil || json.Unmarshal(saved["srd521_"+class+"_admission"], &admission) != nil {
		return nil, false
	}
	if o := admission.Class; o.Species == r.ID && o.SpeciesSkill != "" {
		return append([]string{o.SpeciesSkill}, o.SkilledFeat...), true
	}
	return nil, false
}

// ReincarnationReason is why Edda can't give the character with these stats another
// species, or "".
func ReincarnationReason(stats []byte) string {
	r, b := recordSpecies(stats), readBuild(stats)
	if r != nil && b != nil && b.Multiclass == nil && (b.Features != nil || b.Monk != nil) {
		if _, known := speciesSkills(stats, b.Class, *r); known {
			return ""
		}
	}
	return "was made before Edda recorded what comes from a character's species, so it can't get a new one"
}

// Reborn are a character's stats in its new body.
type Reborn struct {
	Stats []byte
	// HitPoints is what the change of species adds to the maximum.
	HitPoints int
	// Label is the new species with its lineage. Lost and Gained are the skill
	// proficiencies that came and went with the species.
	Label        string
	Lost, Gained []string
}

// SkillChange tells the skill proficiencies that came and went, as a further sentence.
func (r *Reborn) SkillChange() (text string) {
	for _, change := range []struct {
		verb   string
		skills []string
	}{{"loses", r.Lost}, {"gains", r.Gained}} {
		if len(change.skills) == 0 {
			continue
		}
		names := make([]string, len(change.skills))
		for i, id := range change.skills {
			names[i] = proficiencyName(id)
		}
		text += ". It " + change.verb + " proficiency in " + strings.Join(names, ", ")
	}
	return text
}

// Reincarnate gives a character of this level the species of its new body. The skills of
// the old species go, but for one that the character has Expertise in: that comes from
// its class.
func (n NewBody) Reincarnate(stats []byte, level int, species string) (*Reborn, error) {
	if reason := ReincarnationReason(stats); reason != "" {
		return nil, errors.New("this character " + reason)
	}
	entry, ok := speciesTable[species]
	if !ok || !n.complete() {
		return nil, errors.New("this new body lacks a choice")
	}
	var saved map[string]json.RawMessage
	var build map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(stats, &saved), json.Unmarshal(saved["srd521"], &build)); err != nil {
		return nil, fmt.Errorf("invalid SRD build data: %w", err)
	}
	b, old := readBuild(stats), *recordSpecies(stats)
	had, _ := speciesSkills(stats, b.Class, old)
	// A feat that a Wish put in place of the Human's Skilled doesn't come from a species.
	humanSkills := 4
	if wishedAway(b, versatileGrant) {
		humanSkills = 1
		had = had[:min(1, len(had))]
	}
	out := &Reborn{HitPoints: -speciesHP(&Build{Species: &old}, level)}
	b.Skills = slices.DeleteFunc(slices.Clone(b.Skills), func(skill string) bool {
		lost := slices.Contains(had, skill) && !slices.Contains(b.Expertise, skill)
		if lost {
			out.Lost = append(out.Lost, skill)
		}
		return lost
	})
	known := slices.Clone(b.Skills)
	if b.Features != nil {
		known = append(known, b.Features.LoreSkills...)
	}
	open := func(from []string) []string {
		return slices.DeleteFunc(slices.Clone(from), func(skill string) bool { return slices.Contains(known, skill) })
	}
	next := SpeciesRecord{ID: species, Lineage: n.Lineages[species], Reborn: true}
	switch {
	case species == speciesHuman:
		// As at creation: the Human's own skill and the three of the Skilled feat.
		next.Skills = open(humanSkillOrder)
		next.Skills = next.Skills[:min(humanSkills, len(next.Skills))]
	case len(entry.skills) > 0:
		// One it has already is no use, so it takes another then.
		next.Skills = open(append([]string{n.Skill}, entry.skills...))
		next.Skills = next.Skills[:min(1, len(next.Skills))]
	}
	if entry.ability {
		next.Ability = n.Ability
	}
	out.Gained = slices.DeleteFunc(slices.Clone(next.Skills), func(skill string) bool { return slices.Contains(out.Lost, skill) })
	out.Lost = slices.DeleteFunc(out.Lost, func(skill string) bool { return slices.Contains(next.Skills, skill) })
	b.Skills = append(b.Skills, next.Skills...)
	b.Species = &next
	out.HitPoints += speciesHP(b, level)
	out.Label = next.Label()
	switch casting := SpeciesCasting(b, b.Class); {
	case b.Casting == nil && casting != nil:
		b.Casting = casting
	case casting == nil && isInitiateCaster(b) && len(initiateSelections(b)) == 0:
		b.Casting = nil
	}
	size := entry.sizes[0]
	if len(entry.sizes) > 1 {
		size = n.Size
	}
	delete(build, "casting")
	changes := map[string]any{"species": next, "skills": b.Skills}
	if b.Casting != nil {
		changes["casting"] = b.Casting
	}
	for key, value := range changes {
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		build[key] = raw
	}
	creation := map[string]json.RawMessage{}
	if raw := saved["srd521_creation"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &creation); err != nil {
			return nil, err
		}
		creation["origin"], _ = json.Marshal(entry.name)
	}
	whole := maps.Clone(saved)
	delete(whole, NewBodyKey)
	for key, value := range map[string]any{"srd521": build, "srd521_creation": creation, SizeKey: size} {
		if key == "srd521_creation" && len(creation) == 0 {
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		whole[key] = raw
	}
	var err error
	if out.Stats, err = json.Marshal(whole); err != nil {
		return nil, err
	}
	return out, nil
}

// SpeciesNames are the species a new body can have, in the d10's order.
func SpeciesNames() []CreationOption {
	out := make([]CreationOption, len(bodySpecies))
	for i, id := range bodySpecies {
		out[i] = CreationOption{ID: id, Name: speciesTable[id].name}
	}
	return out
}

func init() {
	cohortSpells = append(cohortSpells, CohortSpell{ID: ReincarnateSpell, Label: "Reincarnate", Level: 5, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "rare oils worth 1,000+ GP, consumed", Costly: true})
	endingEffects[SourceID(ReincarnateSpell)] = []string{ConditionPoisoned}
}
