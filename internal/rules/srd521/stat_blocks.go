package srd521

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

//go:embed testdata/monsters_*.json
var statBlockData embed.FS

// StatBlock is one printed SRD 5.2.1 stat block with its content revision. It
// says what a creature is. Nothing here plays its traits or actions.
type StatBlock struct {
	Slug, Version string
	Monster       Monster
}

// StatBlocks is every stat block of the source, in order of name. Callers share
// the records and must not change them.
var StatBlocks = sync.OnceValues(func() ([]StatBlock, error) {
	var out []StatBlock
	add := func(m Monster) error {
		data, err := json.Marshal(m)
		if err != nil {
			return err
		}
		// A condition immunity with a printed exception still holds against
		// everyone the exception doesn't name.
		for _, c := range []string{ConditionCharmed, ConditionFrightened} {
			if strings.Contains(strings.ToLower(m.ConditionImmunityNote), c) {
				m.ConditionImmunities = append(slices.Clone(m.ConditionImmunities), c)
			}
		}
		out = append(out, StatBlock{Slug: m.ID[strings.LastIndex(m.ID, "/")+1:], Version: fmt.Sprintf("stat-block-v1:%x", sha256.Sum256(data)), Monster: m})
		return nil
	}
	files, err := statBlockData.ReadDir("testdata")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		data, err := statBlockData.ReadFile("testdata/" + f.Name())
		if err != nil {
			return nil, err
		}
		c, err := DecodeMonsters(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		for _, m := range c.Monsters {
			if err := add(m); err != nil {
				return nil, err
			}
		}
	}
	batch, err := LoadMonsterBatch02()
	if err != nil {
		return nil, err
	}
	for _, b := range batch.StatBlocks {
		m := b.Monster
		m.Tags, m.Skills = b.Tags, b.Skills
		m.Vulnerabilities, m.Resistances = b.DamageVulnerabilities, b.DamageResistances
		m.Immunities, m.ConditionImmunities = b.DamageImmunities, b.ConditionImmunities
		if err := add(m); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(out, func(a, b StatBlock) int { return strings.Compare(a.Monster.Name, b.Monster.Name) })
	return out, nil
})

// StatBlockNamed is the stat block with this name or slug.
func StatBlockNamed(name string) (StatBlock, error) {
	blocks, err := StatBlocks()
	if err != nil {
		return StatBlock{}, err
	}
	name = strings.ReplaceAll(name, "'", "’")
	i := slices.IndexFunc(blocks, func(b StatBlock) bool {
		return strings.EqualFold(b.Monster.Name, name) || strings.EqualFold(b.Slug, name)
	})
	if i < 0 {
		return StatBlock{}, errors.New(UnknownStatBlock(name))
	}
	return blocks[i], nil
}

// UnknownStatBlock says that Edda has no stat block with this name, and which ones share a
// word with it.
func UnknownStatBlock(name string) string {
	said := fmt.Sprintf("Edda has no stat block called %s.", name)
	blocks, err := StatBlocks()
	if err != nil {
		return said
	}
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == ' ' || r == '-' || r == ',' })
	var like []string
	for _, b := range blocks {
		if slices.ContainsFunc(strings.Split(b.Slug, "-"), func(w string) bool { return len(w) > 2 && slices.Contains(words, w) }) {
			like = append(like, b.Monster.Name)
		}
	}
	if len(like) == 0 {
		return said
	}
	return said + " It has these: " + strings.Join(like[:min(len(like), 12)], ", ") + "."
}
