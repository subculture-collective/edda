package srd521

import (
	"bytes"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
)

// SpellCreature is an offline catalogue entry, separate from a fixed Monster
// and from a live Summon. Spell retains the typed caster formulas, control,
// placement, slot levels and duration. Only Find Steed needs a supplemental
// stat block: its spell record stops at the reference to page 131.
type SpellCreature struct {
	SchemaVersion     int
	ID                string
	Page              int
	Source            Source
	Spell             SpellRecord
	Steed             *OtherworldlySteed
	RequiredMechanics []string
}

// Available stays closed even for a known key set. No lifecycle or action
// implementation is registered by importing a source record.
func (SpellCreature) Available() bool { return false }

type creatureSource struct {
	spell, block string
	batch, page  int
	keys         []string
}

// Required spell keys are pinned separately so dropping an unresolved effect
// cannot produce a smaller, apparently complete creature.
var creatureSpellKeys = map[string][]string{
	"animate-objects": {
		"summon.animate-objects",
		"control.animate-objects-command",
		"damage.animated-object-slam",
		"creature.animated-object-stat-block",
		"initiative.shared-after-caster",
		"object.revert-at-zero-hit-points",
		"concentration.source-duration",
		"scaling.per-slot-by-size",
	},
	"find-steed": {
		"summon.find-steed",
		"limit.one-steed-replaced-by-new-one",
		"combat.steed-ally-shared-initiative-controlled-mount",
		"state.steed-disappears-at-zero-hit-points-or-caster-death",
		"stat-block.otherworldly-steed",
		"stat-block.slot-level-as-spell-level",
	},
	"giant-insect": {
		"summon.giant-insect",
		"control.giant-insect-verbal-commands",
		"damage.giant-insect-poison-jab-piercing",
		"damage.giant-insect-poison-jab-poison",
		"damage.giant-insect-web-bolt",
		"condition.giant-insect-venomous-spew-poisoned",
		"creature.giant-insect-stat-block",
		"initiative.shared-after-caster",
		"scaling.stat-block-spell-level",
		"concentration.source-duration",
	},
	"summon-dragon": {
		"summon.summon-dragon",
		"stat-block.draconic-spirit",
		"scaling.stat-block-by-slot",
		"concentration.source-duration",
		"components.material",
	},
}

var creatureSources = []creatureSource{
	{"animate-objects", "animated-object", 196, 109, []string{
		"target/unworn-uncarried-unfixed-nonmagical", "limit/size-weighted-caster-modifier",
		"control/mental-bonus-action-500-feet", "control/same-order-multiple", "control/dodge-avoid-harm",
		"initiative/after-caster", "duration/concentration", "end/revert-carry-excess-damage",
		"defense/damage-and-condition-immunities", "sense/blindsight", "language/understand-caster",
		"action/slam", "damage/size-slot-and-caster-modifier"}},
	{"find-steed", "otherworldly-steed", 205, 131, []string{
		"control/controlled-mount-while-ridden", "control/independent-protection-if-caster-incapacitated",
		"initiative/after-incapacitated-caster", "duration/instantaneous-bond", "end/zero-hp-or-caster-death",
		"end/leave-gear", "limit/replace-steed", "choice/returning-or-new-steed", "choice/creature-type",
		"movement/flight-at-level-four", "language/caster-only-telepathy", "trait/life-bond",
		"action/otherworldly-slam", "damage/by-creature-type", "bonus/fell-glare", "condition/frightened",
		"bonus/fey-step", "movement/teleport-rider", "bonus/healing-touch", "recharge/long-rest"}},
	{"giant-insect", "giant-insect", 207, 136, []string{
		"choice/insect-form", "movement/wasp-flight", "control/verbal-no-action", "control/dodge-avoid-harm",
		"initiative/after-caster", "duration/concentration", "end/zero-hp-or-spell-end", "sense/darkvision",
		"language/understand-caster", "trait/spider-climb", "action/multiattack", "action/poison-jab",
		"action/spider-web-bolt", "movement/web-speed-zero", "bonus/centipede-venomous-spew", "condition/poisoned"}},
	{"summon-dragon", "draconic-spirit", 221, 166, []string{
		"control/verbal-no-action", "control/dodge-avoid-harm", "initiative/after-caster", "duration/concentration",
		"end/zero-hp-or-spell-end", "sense/blindsight", "sense/darkvision", "language/draconic-and-understand-caster",
		"defense/resistances-and-condition-immunities", "trait/shared-resistances", "choice/caster-resistance",
		"action/multiattack", "action/rend", "action/breath-weapon", "choice/breath-damage-type", "save/dexterity-half"}},
}

// LoadSpellCreatures joins the pinned offline spell batches by exact ID.
// Spell.RequiredMechanics remains intact alongside the block-specific keys.
// The filesystem root is the catalogue testdata directory.
func LoadSpellCreatures(data fs.FS) ([]SpellCreature, error) {
	var out []SpellCreature
	for _, src := range creatureSources {
		raw, err := fs.ReadFile(data, fmt.Sprintf("spells_%d.json", src.batch))
		if err != nil {
			return nil, err
		}
		batch, err := DecodeSpellRecords(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(batch.Records, func(s SpellRecord) bool { return s.ID == prefix+"spells/"+src.spell })
		if i < 0 || batch.Records[i].SourceDetails == nil {
			return nil, fmt.Errorf("missing source for %s", src.block)
		}
		spell := batch.Records[i]
		d := spell.SourceDetails
		c := SpellCreature{SchemaVersion: 1, ID: prefix + "monsters/" + src.block, Page: src.page, Source: batch.Source, Spell: spell}
		c.Source.Changes += fmt.Sprintf(" Adapted the page %d creature block into an offline dependency record. No playable summon is granted.", src.page)
		c.RequiredMechanics = src.dependencies()
		if d.Steed != nil {
			c.Steed = steedBlock()
		}
		if err := c.Validate(); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (src creatureSource) dependencies() []string {
	keys := append([]string{"ownership/caster-and-cast", "control/ally-of-caster-and-allies", "initiative/shared-caster-count", "scaling/slot-level", "scaling/caster-proficiency", "attack/caster-spell-attack"}, src.keys...)
	if src.block != "animated-object" {
		keys = append(keys, "save/caster-spell-dc")
	}
	return keys
}

// Validate checks the join as well as the nested pinned spell. In particular,
// an edited block cannot silently drop a dependency or change form bonuses.
func (c SpellCreature) Validate() error {
	if c.SchemaVersion != 1 || c.Spell.SourceDetails == nil {
		return fmt.Errorf("missing or unsupported creature schema")
	}
	if err := (SpellRecords{SchemaVersion: 1, Source: c.Source, Records: []SpellRecord{c.Spell}}).Validate(); err != nil {
		return err
	}
	for _, src := range creatureSources {
		if c.ID != prefix+"monsters/"+src.block {
			continue
		}
		if !slices.Equal(c.Spell.RequiredMechanics, creatureSpellKeys[src.spell]) {
			return fmt.Errorf("changed spell dependencies for %s", c.ID)
		}
		if c.Page != src.page || c.Spell.ID != prefix+"spells/"+src.spell || !slices.Equal(c.RequiredMechanics, src.dependencies()) {
			return fmt.Errorf("invalid source or dependencies for %s", c.ID)
		}
		d := c.Spell.SourceDetails
		if d.Steed != nil {
			if d.Steed.StatBlock != src.block || !reflect.DeepEqual(c.Steed, steedBlock()) {
				return fmt.Errorf("invalid steed block")
			}
		} else if c.Steed != nil || !(d.Objects != nil && d.Objects.StatBlock == src.block || d.Insect != nil && d.Insect.StatBlock == src.block || d.SummonDragon != nil && src.block == "draconic-spirit") {
			return fmt.Errorf("wrong creature block for %s", c.ID)
		}
		return nil
	}
	return fmt.Errorf("unknown creature %q", c.ID)
}

// CasterInputs names references needed to interpret the whole block, even
// for actions restricted to one form. Nil distinguishes missing from zero.
type CasterInputs struct {
	Proficiency, SpellAttack, SpellSaveDC, AbilityModifier *int
}

// CheckInputs checks catalogue boundaries only. It cannot create a creature,
// choose a form, roll dice, or authorize a cast.
func (c SpellCreature) CheckInputs(level int, in CasterInputs) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if !slices.Contains(c.Spell.SlotLevels, level) {
		return fmt.Errorf("unsupported spell level")
	}
	if in.Proficiency == nil || in.SpellAttack == nil {
		return fmt.Errorf("caster proficiency and spell attack required")
	}
	if c.Spell.SourceDetails.Objects != nil {
		if in.AbilityModifier == nil {
			return fmt.Errorf("caster ability modifier required")
		}
	} else if in.SpellSaveDC == nil {
		return fmt.Errorf("caster spell save DC required")
	}
	return nil
}
