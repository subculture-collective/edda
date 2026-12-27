package srd521

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Magic Jar sends the caster's soul into a container, and from there into the body of a
// Humanoid (SRD 5.2.1 PDF pp. 146-147; adapted, see Attribution). In a host the caster has
// its Hit Points, Hit Point Dice, Strength, Dexterity, Constitution, Speed and senses, and
// keeps every other statistic. The body it left waits in Host.Own.
const (
	MagicJarSpell = "magic-jar"
	MagicJarLabel = "Magic Jar"

	// MagicJarFeet is how far the soul can go from the container, and back to it.
	MagicJarFeet = 100
	// MagicJarRetry is how long a creature that resisted is safe from the caster.
	MagicJarRetry = storyDay

	// SoulGemID is the gem, crystal or reliquary that holds the soul.
	SoulGemID    = "soul-gem"
	SoulGemMinGP = 500

	// JarResistedKey is, on a creature, when each caster's soul failed to possess it.
	JarResistedKey = "srd521_magic_jar_resisted"
)

// Later uses of a live Magic Jar.
const (
	// StoryPossess projects the soul into a Humanoid, and StoryReturn into the caster's own
	// body, which ends the spell.
	StoryPossess = "possess"
	StoryReturn  = "return-to-body"
	// StoryToJar leaves the host for the container.
	StoryToJar = "return-to-container"
	// StoryTakeJar and StoryLeaveJar say whether a host carries the container.
	StoryTakeJar  = "take-container"
	StoryLeaveJar = "leave-container"
)

var jarSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: MagicJarSpell, Label: MagicJarLabel, Level: 6, Casting: CastingMinute, Somatic: true, MaterialText: "a gem, crystal or reliquary worth 500+ GP", Costly: true}, Dispelled: true,
		Effect: "The caster's body falls into a catatonic state as their soul enters the container, and is aware of what is around it from there. The soul can't move or take Reactions. The only action it can take is to go up to 100 feet: back to the caster's living body, which ends the spell, or into a Humanoid that the caster can see. A creature that Protection from Evil and Good or Magic Circle wards can't be possessed. The Humanoid makes a Charisma saving throw. On a success it resists, and the caster can't try again for 24 hours. On a failure the caster controls its body, and its soul is trapped in the container, where it is Incapacitated. If that body dies, the creature dies, and the caster has to make a Charisma saving throw to get back into the container within 100 feet, or dies. When the spell ends, the container is destroyed and every soul returns to its own living body within 100 feet. A soul that can't return dies."},
}

func jarUses() []SpellChoice {
	return []SpellChoice{
		{ID: StoryPossess, Label: "Possess a Humanoid you can see within 100 feet (action)", Slotless: true},
		{ID: StoryReturn, Label: "Return to your own body and end the spell (action)", Slotless: true},
		{ID: StoryToJar, Label: "Go back to the container (Magic action)", Slotless: true},
		{ID: StoryTakeJar, Label: "Take the container with you (no action)", Slotless: true},
		{ID: StoryLeaveJar, Label: "Leave the container here (no action)", Slotless: true},
	}
}

// JarUse reports a later use of Magic Jar.
func JarUse(choice string) bool {
	return slices.ContainsFunc(jarUses(), func(c SpellChoice) bool { return c.ID == choice })
}

// Host is the Humanoid whose body a character's soul is in.
type Host struct {
	CastID   string `json:"cast_id"`
	Creature string `json:"creature_id"`
	Name     string `json:"name"`
	Block    string `json:"stat_block"`
	MaxHP    int    `json:"max_hp"`
	// Own is the body the soul left.
	Own OwnBody `json:"own"`
}

// OwnBody is what belongs to a body that waits for its soul: its Hit Points and Hit Point
// Dice, what it wears, and the records of its stats that are about the body. BaseHP is the
// maximum that the levels give, without what spells, items and wounds changed.
type OwnBody struct {
	HP      int                        `json:"hp"`
	MaxHP   int                        `json:"max_hp"`
	BaseHP  int                        `json:"base_hp"`
	HitDice int                        `json:"hit_dice"`
	Armor   string                     `json:"armor,omitempty"`
	Shield  bool                       `json:"shield,omitempty"`
	Keys    map[string]json.RawMessage `json:"keys,omitempty"`
}

// nutritionKey and waterKey count what a character ate and drank, day by day.
const (
	nutritionKey = "srd521_nutrition"
	waterKey     = "srd521_water"
)

// bodyKeys are the records of a character's stats that are about its body. Curses, a Geas,
// Bardic Inspiration and Concentration go where the soul goes.
var bodyKeys = []string{AidKey, FeastKey, HPMaxReductionsKey, AbilityReductionsKey, ItemHitPointsKey, DeathWardKey, TempHPKey, TempHPOfferKey,
	"srd521_conditions", "srd521_death_saves", ExhaustionKey, RangerEffectsKey, PotionsKey, FreedomOfMovementKey, RegenerateKey, DisguiseMarkKey, SeemingMarkKey,
	"srd521_magic_aura", FeatherFallKey, SizeKey, ResizedGearKey, RaiseDeadPenaltyKey, KnockOutKey, FailedSaveKey, HeldSaveKey, OilCoatingKey, "srd521_suffocation",
	nutritionKey, waterKey, "srd521_burning", "srd521_burning_hazard", "srd521_withered", "srd521_frozen_statue", "srd521_flame_exposure", "srd521_swim_hour", "srd521_swim_history"}

// monster is the host's stat block.
func (h *Host) monster() (Monster, error) {
	block, err := StatBlockNamed(h.Block)
	return block.Monster, err
}

// HostOf is the host that a character's soul is in, or nil.
func HostOf(stats []byte) *Host { return readBuild(stats).host() }

func (b *Build) host() *Host {
	if b == nil {
		return nil
	}
	return b.Host
}

// EnterHost puts a character's soul into the body of host, which has hp of its Hit Points
// left. It returns the character's stats there; host then holds the body it left, whose Hit
// Points are ownHP of ownMax. The caller saves the Hit Points.
func EnterHost(stats []byte, host Host, ownHP, ownMax int) ([]byte, *Host, error) {
	m, err := host.monster()
	if err != nil {
		return nil, nil, err
	}
	body, err := readBody(stats)
	if err != nil {
		return nil, nil, err
	}
	if body.build["host"] != nil {
		return nil, nil, fmt.Errorf("the soul is in another body already")
	}
	worn, b := readWearing(stats), readBuild(stats)
	bonus, lowered, err := maximumChanges(stats)
	if err != nil {
		return nil, nil, err
	}
	host.Own = OwnBody{HP: ownHP, MaxHP: ownMax, BaseHP: ownMax - bonus + lowered, HitDice: b.HitDice, Armor: worn.Armor, Shield: worn.Shield, Keys: bodyRecords(body.stats)}
	for key := range host.Own.Keys {
		delete(body.stats, key)
	}
	out, err := body.wear(&host, m.HP.Dice, "none", false)
	return out, &host, err
}

// LeaveHost puts a character's soul back into its own body at the time now, with what the body
// had when the soul left it. It returns the stats and the Hit Points there.
func LeaveHost(stats []byte, now int) (out []byte, own OwnBody, err error) {
	host := HostOf(stats)
	if host == nil {
		return nil, own, fmt.Errorf("the soul is in its own body")
	}
	body, err := readBody(stats)
	if err != nil {
		return nil, own, err
	}
	body.restore(host.Own.Keys, now)
	armor := host.Own.Armor
	if armor == "" {
		armor = "none"
	}
	out, err = body.wear(nil, host.Own.HitDice, armor, host.Own.Shield)
	return out, host.Own, err
}

// WearInHost puts the suit of armor and the Shield that a host wears on the character in it.
func WearInHost(stats []byte, armor string, shield bool) ([]byte, error) {
	b, err := readBody(stats)
	if err != nil {
		return nil, err
	}
	host := HostOf(stats)
	if host == nil {
		return nil, fmt.Errorf("the soul is in its own body")
	}
	return b.wear(host, readBuild(stats).HitDice, armor, shield)
}

// storedBody is a character's stats, opened as far as a change of body goes.
type storedBody struct {
	stats, build map[string]json.RawMessage
}

func readBody(stats []byte) (*storedBody, error) {
	b := &storedBody{}
	if err := json.Unmarshal(stats, &b.stats); err != nil {
		return nil, fmt.Errorf("read the character's body: %w", err)
	}
	if err := json.Unmarshal(b.stats["srd521"], &b.build); err != nil || b.build == nil {
		return nil, fmt.Errorf("read the character's build")
	}
	return b, nil
}

// wear writes the parts of the build that go with the body.
func (b *storedBody) wear(host *Host, hitDice int, armor string, shield bool) ([]byte, error) {
	delete(b.build, "host")
	for key, value := range map[string]any{"hit_dice": hitDice, "armor": armor, "shield": shield, "host": host} {
		if key == "host" && host == nil {
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		b.build[key] = raw
	}
	raw, err := json.Marshal(b.build)
	if err != nil {
		return nil, err
	}
	b.stats["srd521"] = raw
	return json.Marshal(b.stats)
}

// ownView is the stats of a character in a host as its build was before: with the Hit Point
// Dice of its own body.
func (h *Host) ownView(stats []byte) ([]byte, error) {
	b, err := readBody(stats)
	if err != nil {
		return nil, err
	}
	delete(b.build, "host")
	if b.build["hit_dice"], err = json.Marshal(h.Own.HitDice); err != nil {
		return nil, err
	}
	if b.stats["srd521"], err = json.Marshal(b.build); err != nil {
		return nil, err
	}
	return json.Marshal(b.stats)
}

// hostAbilities are the scores that a host gives.
var hostAbilities = []string{"strength", "dexterity", "constitution"}

// applyHost gives the sheet what a host's body has: its Hit Points, of which hp of maxHP are
// left, its Hit Point Dice, Strength, Dexterity, Constitution, Speed and senses.
func applyHost(sheet *CharacterSheet, h *Host, hitDice, hp, maxHP int) error {
	m, err := h.monster()
	if err != nil {
		return err
	}
	if maxHP != h.MaxHP || hp < 0 || hp > maxHP || hitDice < 0 || hitDice > m.HP.Dice {
		return fmt.Errorf("invalid Hit Points or Hit Dice of the body the character is in")
	}
	source := strings.TrimPrefix(m.ID, prefix)
	for _, name := range hostAbilities {
		shiftAbility(sheet, name, m.Abilities[abilityKey(name)].Score, m.Name+" "+abilityLabels[name], m.ID)
	}
	sheet.MaxHP = derived(term(m.Name+" Hit Points", maxHP, source))
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	speed := derived(term(m.Name+" Speed", m.Speeds["walk"], source))
	sheet.Speed = &speed
	sheet.ClimbSpeed, sheet.SwimSpeed, sheet.FlySpeed = m.Speeds["climb"], m.Speeds["swim"], m.Speeds["fly"]
	sheet.Senses = m.sheetSenses()
	for i, r := range sheet.Resources {
		if r.ID == "hit-dice" {
			sheet.levels = r.Maximum
			sheet.Resources[i].Label, sheet.Resources[i].Current, sheet.Resources[i].Maximum = fmt.Sprintf("Hit Dice of %s (d%d)", h.Name, m.HP.Sides), hitDice, m.HP.Dice
		}
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{MagicJarSpell + "-host", "In the body of " + h.Name + " (" + m.Name + "): it has that body's Hit Points, Hit Point Dice, Strength, Dexterity, Constitution, Speed and senses", SourceID(MagicJarSpell), false})
	return nil
}

// ownScoresOnly are the books that raised a score the character keeps in a host.
func ownScoresOnly(studied []Studied) []Studied {
	return slices.DeleteFunc(slices.Clone(studied), func(s Studied) bool { return slices.Contains(hostAbilities, abilityBooks[s.Item]) })
}

// sheetSenses are a stat block's special senses for a sheet.
func (m Monster) sheetSenses() []SheetSense {
	var out []SheetSense
	for _, name := range []string{"darkvision", BlindsightSense, TremorsenseSense, TruesightSense} {
		if feet := m.Senses.Special[name]; feet > 0 {
			out = append(out, SheetSense{ID: name, Label: strings.ToUpper(name[:1]) + name[1:], Feet: feet, Source: m.ID})
		}
	}
	return out
}

// HitDieSides is the size of the Hit Point Dice a character rolls, its host's or those of
// its class, or 0.
func (b *Build) HitDieSides() int {
	if b.Host != nil {
		m, err := b.Host.monster()
		if err != nil {
			return 0
		}
		return m.HP.Sides
	}
	return FeatureHitDie(b.Class)
}

// CanHost reports a creature whose body a soul can enter by its stat block: a Humanoid.
func (b StatBlock) CanHost() bool { return b.Monster.Type == "humanoid" }

// HostGear is one thing that a host's body carries.
type HostGear struct {
	StoryGift
	Quantity int
	// Worn marks its suit of armor and its Shield.
	Worn bool
}

var gearNumber = regexp.MustCompile(`^(.*?)s? \((\d+)\)$`)

// HostCarries is the gear of a stat block, as items a character can use.
func (b StatBlock) HostCarries() ([]HostGear, error) {
	var out []HostGear
	for _, name := range b.Monster.Gear {
		one := HostGear{Quantity: 1}
		if m := gearNumber.FindStringSubmatch(name); m != nil {
			name = m[1]
			one.Quantity, _ = strconv.Atoi(m[2])
		}
		var err error
		if one.StoryGift, err = StoryGiftNamed(name); err != nil {
			return nil, fmt.Errorf("read the gear of %s: %w", b.Monster.Name, err)
		}
		one.Worn = IsWearable(one.ID)
		out = append(out, one)
	}
	return out, nil
}

// JarResisted is how many seconds are left in which a creature with these properties can't
// be possessed by caster again, or 0.
func JarResisted(properties []byte, caster string, now int) int {
	var stored struct {
		Resisted map[string]int `json:"srd521_magic_jar_resisted"`
	}
	if json.Unmarshal(properties, &stored) != nil {
		return 0
	}
	at, ok := stored.Resisted[caster]
	if !ok {
		return 0
	}
	return max(0, at+MagicJarRetry-now)
}

// ZeroHPHost is the drop to 0 Hit Points of a body that a character's soul is only a guest
// in.
const ZeroHPHost = "host-dies"

// HostDeath is a drop to 0 Hit Points, or a death outright, that killed the host's body and
// not the character. What becomes of the character's soul is settled after it.
func HostDeath(drop *ZeroHPReceipt, name string) *ZeroHPReceipt {
	r := *drop
	r.Event, r.Outcome, r.After = ZeroHPHost, "", r.Before
	r.SourceIDs = []string{prefix + "damage/dropping-to-0-hit-points", SourceID(MagicJarSpell)}
	r.Reason = "Dropped to 0 HP: the body of " + name + " dies."
	return &r
}
