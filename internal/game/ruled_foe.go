package game

import (
	"fmt"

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
}

// RuledFoeSlugs are the stat blocks the ruling offers: the Bandit, the two
// beasts and every roster foe (docs/foe-roster.md).
func RuledFoeSlugs() []string {
	return append([]string{BanditStatBlock, "wolf", "brown-bear"}, srd521.FoeRosterSlugs()...)
}

// ruledFoe is one offered stat block with the profile a ruled creature joins
// an encounter with. Exactly one of bandit, beast and foe is set.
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

// ruledStatBlocks lists the offered stat blocks and the highest average Hit
// Points among them.
func ruledStatBlocks() ([]RuledStatBlock, int, error) {
	blocks, hp := []RuledStatBlock{}, 0
	for _, slug := range RuledFoeSlugs() {
		r, err := readRuledFoe(slug, "")
		if err != nil {
			return nil, 0, err
		}
		blocks = append(blocks, RuledStatBlock{Slug: slug, Name: r.monster.Name, CR: r.monster.CR, XP: r.monster.XP})
		hp = max(hp, r.monster.HP.Average)
	}
	return blocks, hp, nil
}

// MaxRuledFoeHP is the highest average Hit Points of any offered stat block.
func MaxRuledFoeHP() (int, error) {
	_, hp, err := ruledStatBlocks()
	return hp, err
}

// RuledFoeHP is the average Hit Points of one offered stat block.
func RuledFoeHP(slug string) (int, error) {
	r, err := readRuledFoe(slug, "")
	return r.monster.HP.Average, err
}
