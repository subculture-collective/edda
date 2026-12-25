package game

import (
	"fmt"
	"sync"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// BanditStatBlock is the stat block of a ruling that names none.
const BanditStatBlock = "bandit"

// RuledStatBlock is one stat block the owner's initiative ruling offers.
type RuledStatBlock struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	CR   string `json:"challenge_rating"`
	XP   int    `json:"xp"`
	// NotPlayed names what the creature can do in a fight that Edda leaves out.
	NotPlayed []string `json:"not_played,omitempty"`
}

// RuledFoeSlugs are the stat blocks the ruling offers, by name: every one of the source
// (docs/foe-roster.md).
var RuledFoeSlugs = sync.OnceValue(func() []string {
	blocks, err := srd521.StatBlocks()
	if err != nil {
		return []string{BanditStatBlock}
	}
	slugs := make([]string, len(blocks))
	for i, b := range blocks {
		slugs[i] = b.Slug
	}
	return slugs
})

// ruledFoe is one offered stat block with the profile a ruled creature joins
// an encounter with. Exactly one of bandit, beast and foe is set: the Bandit, the Wolf and
// the Brown Bear have rules of their own.
type ruledFoe struct {
	monster srd521.Monster
	version string
	bandit  *srd521.BanditProfile
	beast   *srd521.BeastProfile
	foe     *srd521.FoeStatBlock
}

// readRuledFoe pins slug's current record with its default behaviour: no
// tactic, form or pack ally. Only the beasts read targetSize, the character's
// size; a character with no recorded size is Medium.
func readRuledFoe(slug, targetSize string) (ruledFoe, error) {
	var r ruledFoe
	var err error
	switch slug {
	case BanditStatBlock:
		r.monster, r.version, err = srd521.BanditRecord()
		r.bandit = &srd521.BanditProfile{Version: r.version, ActionID: "scimitar"}
	case "wolf", "brown-bear":
		action := "bite"
		if slug == "brown-bear" {
			action = "multiattack"
		}
		if targetSize == "" {
			targetSize = "medium"
		}
		r.monster, r.version, err = srd521.BeastRecord(slug + "-v1")
		r.beast = &srd521.BeastProfile{Version: r.version, ActionID: action, TargetSize: targetSize}
	default:
		r.monster, r.version, err = srd521.FoeRecord(slug)
		r.foe = &srd521.FoeStatBlock{Slug: slug, Version: r.version}
		if slug == srd521.FoeMummy {
			r.foe.Size = "medium"
		}
	}
	if err != nil {
		return ruledFoe{}, fmt.Errorf("ruled foe %q: %w", slug, err)
	}
	return r, nil
}

// ruledStatBlocks lists the offered stat blocks.
var ruledStatBlocks = sync.OnceValues(func() ([]RuledStatBlock, error) {
	blocks := []RuledStatBlock{}
	for _, slug := range RuledFoeSlugs() {
		r, err := readRuledFoe(slug, "")
		if err != nil {
			return nil, err
		}
		block := RuledStatBlock{Slug: slug, Name: r.monster.Name, CR: r.monster.CR, XP: r.monster.XP}
		if body := r.foe.Body(); body != nil {
			block.NotPlayed = body.Unplayed()
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
})

// MaxRuledFoeHP is the highest average Hit Points of any offered stat block.
var MaxRuledFoeHP = sync.OnceValues(func() (int, error) {
	hp := 0
	for _, slug := range RuledFoeSlugs() {
		average, err := RuledFoeHP(slug)
		if err != nil {
			return 0, err
		}
		hp = max(hp, average)
	}
	return hp, nil
})

// RuledFoeHP is the average Hit Points of one offered stat block.
func RuledFoeHP(slug string) (int, error) {
	r, err := readRuledFoe(slug, "")
	return r.monster.HP.Average, err
}
