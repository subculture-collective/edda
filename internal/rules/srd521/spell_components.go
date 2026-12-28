package srd521

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Spell components with a cost. A spell that names a priced component needs
// that very object (SRD 5.2.1 p. 105), but the equipment list sells none of
// them. Each is therefore goods of its own here, at whatever whole number of GP
// it is worth: "Diamond (300 GP)". Its price is its worth.

const (
	// ComponentCategory is the Category of their listings.
	ComponentCategory       = "spell component"
	componentIdentityPrefix = "edda:component/"
	// MaxComponentGP is the most one component is worth: True Resurrection's
	// diamonds.
	MaxComponentGP = TrueResurrectionDiamondMinGP
)

// SpellComponent is one kind of priced Material component.
type SpellComponent struct {
	// ID is the srd521_id a spell looks for.
	ID   string
	Name string
	// MinGP is the least it is worth: what the cheapest spell asks.
	MinGP int
	// Valuable marks a gem or art object, which keeps its full value when sold
	// (p. 89). Anything else fetches half.
	Valuable bool
	// Single marks one a spell reads as an item record of its own.
	Single  bool
	aliases []string
}

var spellComponents = []SpellComponent{
	{ID: RevivifyDiamondID, Name: "Diamond", MinGP: ChromaticDiamondMinGP, Valuable: true},
	{ID: RestorationDustID, Name: "Diamond dust", MinGP: NondetectionDustMinGP, Valuable: true, aliases: []string{"Powdered diamond"}},
	{ID: IdentifyPearlID, Name: "Pearl", MinGP: IdentifyPearlGP, Valuable: true},
	{ID: BlackPearlPowderID, Name: "Black pearl powder", MinGP: BlackPearlPowderMinGP, Valuable: true, aliases: []string{"Black pearl dust", "Powdered black pearl", "Crushed black pearl", "Powder of crushed black pearl"}},
	{ID: RubyDustID, Name: "Ruby dust", MinGP: RubyDustMinGP, Valuable: true, aliases: []string{"Powdered ruby"}},
	{ID: MagicMouthJadeID, Name: "Jade dust", MinGP: MagicMouthJadeGP, Valuable: true, aliases: []string{"Powdered jade"}},
	{ID: InstantSummonsSapphireID, Name: "Sapphire", MinGP: InstantSummonsMinGP, Valuable: true, Single: true},
	{ID: IncenseID, Name: "Incense", MinGP: FamiliarIncenseGP, aliases: []string{"Burning incense"}},
	{ID: IvoryStripID, Name: "Ivory strip", MinGP: IvoryStripGP, Valuable: true, aliases: []string{"Strip of ivory"}},
	{ID: DivinatoryTokensID, Name: "Divinatory tokens", MinGP: DivinatoryTokensMinGP, aliases: []string{"Divination tokens", "Marked bones", "Marked sticks", "Marked cards", "Divination cards"}},
	{ID: MushroomPowderID, Name: "Mushroom powder", MinGP: MushroomPowderMinGP},
	{ID: TeleportCircleInk, Name: "Rare inks", MinGP: TeleportCircleInkGP},
	{ID: ArcaneSwordFocusID, Name: "Miniature sword", MinGP: ArcaneSwordFocusGP, Valuable: true},
	{ID: SummonDragonComponentID, Name: "Dragon-engraved object", MinGP: SummonDragonComponentGP, Valuable: true, aliases: []string{"Object engraved with a dragon"}},
	{ID: HeroesFeastBowl, Name: "Gem-encrusted bowl", MinGP: HeroesFeastBowlGP, Valuable: true, aliases: []string{"Jeweled bowl"}},
	{ID: HolyAuraReliquary, Name: "Reliquary", MinGP: HolyAuraReliquaryGP, Valuable: true},
	{ID: PlatinumRingID, Name: "Platinum ring", MinGP: PlatinumRingMinGP, Valuable: true},
	{ID: ClairvoyanceEyeID, Name: "Glass eye", MinGP: ClairvoyanceFocusGP, Valuable: true, Single: true},
	{ID: ClairvoyanceHornID, Name: "Jeweled horn", MinGP: ClairvoyanceFocusGP, Valuable: true, Single: true},
	{ID: GoldDustID, Name: "Gold dust", MinGP: ArcaneLockDustMinGP, Valuable: true, aliases: []string{"Powdered gold"}},
	{ID: GemDustID, Name: "Gem dust", MinGP: SequesterDustMinGP, Valuable: true, aliases: []string{"Powdered gems"}},
	{ID: MiniatureDoorID, Name: "Miniature door", MinGP: MansionDoorMinGP, Valuable: true},
	{ID: AgateID, Name: "Agate", MinGP: AwakenAgateMinGP, Valuable: true},
	{ID: DivinationToolsID, Name: "Divination tools", MinGP: FindPathToolsMinGP, aliases: []string{"Set of divination tools", "Divination runes"}},
	{ID: RareChestID, Name: "Rare chest", MinGP: SecretChestMinGP, Valuable: true, Single: true, aliases: []string{"Exquisite chest", "Chest of rare materials"}},
	{ID: ChestReplicaID, Name: "Miniature chest", MinGP: SecretChestReplicaGP, Valuable: true, Single: true, aliases: []string{"Replica chest", "Chest replica", "Tiny replica chest"}},
	{ID: ForkedRodID, Name: "Forked metal rod", MinGP: ForkedRodMinGP, Valuable: true, Single: true, aliases: []string{"Forked rod", "Tuning fork", "Planar tuning fork", "Planar fork"}},
	{ID: SilverPowderID, Name: "Powdered silver", MinGP: SilverPowderMinGP, Valuable: true, aliases: []string{"Silver powder", "Silver dust", "Salt and powdered silver", "Powdered silver and salt"}},
	{ID: SilverRodID, Name: "Silver rod", MinGP: SilverRodMinGP, Valuable: true, aliases: []string{"Rod of silver"}},
	{ID: StatuetteID, Name: "Statuette", MinGP: StatuetteMinGP, Valuable: true, aliases: []string{"Statuette of the target", "Carved statuette"}},
	{ID: SelfStatuetteID, Name: "Statuette of yourself", MinGP: ProjectImageStatuette, Valuable: true, aliases: []string{"Statuette of the caster", "Statuette of the character"}},
	{ID: BlackOnyxID, Name: "Black onyx", MinGP: BlackOnyxMinGP, Valuable: true, aliases: []string{"Onyx", "Black onyx stone", "Onyx stone"}},
	{ID: SealableVesselID, Name: "Sealable vessel", MinGP: CloneVesselMinGP, Valuable: true, aliases: []string{"Sealable urn", "Sealable coffin", "Clone vessel"}},
	{ID: BindingJewelID, Name: "Jewel", MinGP: BindingJewelMinGP, Valuable: true},
	{ID: RareOilsID, Name: "Rare oils", MinGP: RareOilsMinGP, Valuable: true, aliases: []string{"Rare oil", "Oils of reincarnation"}},
	{ID: JadeCircletID, Name: "Jade circlet", MinGP: JadeCircletMinGP, Valuable: true, aliases: []string{"Circlet of jade"}},
	{ID: SoulGemID, Name: "Soul gem", MinGP: SoulGemMinGP, Valuable: true, Single: true, aliases: []string{"Soul crystal", "Soul reliquary", "Soul container", "Soul jar", "Magic jar"}},
	{ID: JacinthID, Name: "Jacinth", MinGP: JacinthMinGP, Valuable: true, aliases: []string{"Hyacinth stone"}},
	{ID: SilverBarID, Name: "Silver bar", MinGP: SilverBarMinGP, Valuable: true, aliases: []string{"Bar of silver", "Silver ingot"}},
	{ID: ScryingFocusID, Name: "Scrying focus", MinGP: ScryingFocusGP, Valuable: true, Single: true, aliases: []string{"Scrying mirror", "Silver mirror", "Water-filled font", "Scrying font"}},
}

// componentNeed is what one casting asks for: Count of the component, each
// worth GP.
type componentNeed struct {
	id    string
	gp    int
	count int
}

// spellComponentNeeds are the priced components of each spell that names one.
// Protection from Evil and Good's Holy Water and Illusory Script's ink are on
// the equipment list; Detect Thoughts and Gentle Repose take Copper Pieces, and
// True Strike the weapon itself.
var spellComponentNeeds = map[string][]componentNeed{
	ChromaticOrbSpell:       {{RevivifyDiamondID, ChromaticDiamondMinGP, 1}},
	RevivifySpell:           {{RevivifyDiamondID, RevivifyDiamondMinGP, 1}},
	RaiseDeadSpell:          {{RevivifyDiamondID, RaiseDeadDiamondMinGP, 1}},
	ResurrectionSpell:       {{RevivifyDiamondID, ResurrectionDiamondMinGP, 1}},
	TrueResurrectionSpell:   {{RevivifyDiamondID, TrueResurrectionDiamondMinGP, 1}},
	NondetectionSpell:       {{RestorationDustID, NondetectionDustMinGP, 1}},
	StoneskinSpell:          {{RestorationDustID, StoneskinDustMinGP, 1}},
	GlyphSpell:              {{RestorationDustID, GlyphDustMinGP, 1}},
	SymbolSpell:             {{RestorationDustID, SymbolDustMinGP, 1}},
	GuardsWardsSpell:        {{SilverRodID, SilverRodMinGP, 1}},
	ForbiddanceSpell:        {{RubyDustID, ForbiddanceDustMinGP, 1}},
	HallowSpell:             {{IncenseID, HallowIncenseMinGP, 1}},
	GreaterRestoration:      {{RestorationDustID, RestorationDustMinGP, 1}},
	IdentifySpell:           {{IdentifyPearlID, IdentifyPearlGP, 1}},
	CircleOfDeathSpell:      {{BlackPearlPowderID, BlackPearlPowderMinGP, 1}},
	ContinualFlameSpell:     {{RubyDustID, RubyDustMinGP, 1}},
	MagicMouthSpell:         {{MagicMouthJadeID, MagicMouthJadeGP, 1}},
	ProgrammedIllusionSpell: {{MagicMouthJadeID, ProgrammedIllusionJadeGP, 1}},
	InstantSummonsSpell:     {{InstantSummonsSapphireID, InstantSummonsMinGP, 1}},
	FindFamiliarSpell:       {{IncenseID, FamiliarIncenseGP, 1}},
	DivinationSpell:         {{IncenseID, IncenseMinGP, 1}},
	LegendLoreSpell:         {{IncenseID, LegendLoreIncenseGP, 1}, {IvoryStripID, IvoryStripGP, IvoryStripCount}},
	AugurySpell:             {{DivinatoryTokensID, DivinatoryTokensMinGP, 1}},
	TrueSeeingSpell:         {{MushroomPowderID, MushroomPowderMinGP, 1}},
	TeleportCircleSpell:     {{TeleportCircleInk, TeleportCircleInkGP, 1}},
	ArcaneSwordSpell:        {{ArcaneSwordFocusID, ArcaneSwordFocusGP, 1}},
	SummonDragonSpell:       {{SummonDragonComponentID, SummonDragonComponentGP, 1}},
	HeroesFeastSpell:        {{HeroesFeastBowl, HeroesFeastBowlGP, 1}},
	HolyAuraSpell:           {{HolyAuraReliquary, HolyAuraReliquaryGP, 1}},
	WardingBondSpell:        {{PlatinumRingID, PlatinumRingMinGP, 2}},
	ClairvoyanceSpell:       {{ClairvoyanceEyeID, ClairvoyanceFocusGP, 1}, {ClairvoyanceHornID, ClairvoyanceFocusGP, 1}},
	ScryingSpell:            {{ScryingFocusID, ScryingFocusGP, 1}},
	ForcecageSpell:          {{RubyDustID, ForcecageDustMinGP, 1}},
	MagicCircleSpell:        {{SilverPowderID, SilverPowderMinGP, 1}},
	ArcaneLockSpell:         {{GoldDustID, ArcaneLockDustMinGP, 1}},
	SequesterSpell:          {{GemDustID, SequesterDustMinGP, 1}},
	MagnificentMansion:      {{MiniatureDoorID, MansionDoorMinGP, 1}},
	AwakenSpell:             {{AgateID, AwakenAgateMinGP, 1}},
	FindThePathSpell:        {{DivinationToolsID, FindPathToolsMinGP, 1}},
	PlaneShiftSpell:         {{ForkedRodID, ForkedRodMinGP, 1}},
	GateSpell:               {{RevivifyDiamondID, GateDiamondMinGP, 1}},
	ProjectImageSpell:       {{SelfStatuetteID, ProjectImageStatuette, 1}},
	ContingencySpell:        {{SelfStatuetteID, ContingencyStatuette, 1}},
	ImprisonmentSpell:       {{StatuetteID, StatuetteMinGP, 1}},
	CreateUndeadSpell:       {{BlackOnyxID, BlackOnyxMinGP, 1}},
	CloneSpell:              {{RevivifyDiamondID, CloneDiamondMinGP, 1}, {SealableVesselID, CloneVesselMinGP, 1}},
	ReincarnateSpell:        {{RareOilsID, RareOilsMinGP, 1}},
	ShapechangeSpell:        {{JadeCircletID, JadeCircletMinGP, 1}},
	PlanarBindingSpell:      {{BindingJewelID, BindingJewelMinGP, 1}},
	SimulacrumSpell:         {{RubyDustID, SimulacrumDustGP, 1}},
	MagicJarSpell:           {{SoulGemID, SoulGemMinGP, 1}},
	AstralProjectionSpell:   {{JacinthID, JacinthMinGP, 1}, {SilverBarID, SilverBarMinGP, 1}},
	SecretChestSpell:        {{RareChestID, SecretChestMinGP, 1}, {ChestReplicaID, SecretChestReplicaGP, 1}},
}

// SpellPiece is a priced Material component that a casting needs: Count of it, each worth
// GP.
type SpellPiece struct {
	ID, Name  string
	GP, Count int
}

// SpellPieces are the priced components of a spell, the one it uses up first. With either,
// one of them is enough. The coins of Detect Thoughts and Gentle Repose and the ink of
// Illusory Script aren't among them.
func SpellPieces(id string) (pieces []SpellPiece, either bool) {
	if id == ProtectionFromEvilAndGoodSpell {
		return []SpellPiece{{ID: HolyWaterID, Name: "Flask of Holy Water", GP: HolyWaterMinGP, Count: 1}}, false
	}
	for _, need := range spellComponentNeeds[id] {
		c, _ := spellComponent(need.id)
		pieces = append(pieces, SpellPiece{ID: need.id, Name: c.Name, GP: need.gp, Count: need.count})
	}
	return pieces, id == ClairvoyanceSpell
}

func spellComponent(id string) (SpellComponent, bool) {
	i := slices.IndexFunc(spellComponents, func(c SpellComponent) bool { return c.ID == id })
	if i < 0 {
		return SpellComponent{}, false
	}
	return spellComponents[i], true
}

// title is the goods' name with their worth, as "Pearl (100 GP)".
func (c SpellComponent) title(gp int) string {
	return fmt.Sprintf("%s (%s)", c.Name, FormatCoinValue(int64(gp)*GoldValueCP))
}

func (c SpellComponent) listing(gp int) EquipmentListing {
	return EquipmentListing{
		Identity: componentIdentityPrefix + c.ID + "/" + strconv.Itoa(gp), Name: c.title(gp), Category: ComponentCategory,
		PriceCP: int64(gp) * GoldValueCP, weight: tableWeight{listed: true}, component: &c, componentGP: gp,
	}
}

// ComponentIdentity names a priced component worth gp, or "" when the two are
// no component a spell asks for.
func ComponentIdentity(id string, gp int) string {
	c, ok := spellComponent(id)
	if !ok || gp < c.MinGP || gp > MaxComponentGP {
		return ""
	}
	return c.listing(gp).Identity
}

// componentListing reads the identity of a priced component.
func componentListing(identity string) (EquipmentListing, bool) {
	id, worth, ok := strings.Cut(strings.TrimPrefix(identity, componentIdentityPrefix), "/")
	gp, err := strconv.Atoi(worth)
	if !ok || err != nil || ComponentIdentity(id, gp) != identity {
		return EquipmentListing{}, false
	}
	c, _ := spellComponent(id)
	return c.listing(gp), true
}

// Component returns the priced spell component this listing is, and what it is
// worth in GP.
func (l EquipmentListing) Component() (c SpellComponent, gp int, ok bool) {
	if l.component == nil {
		return SpellComponent{}, 0, false
	}
	return *l.component, l.componentGP, true
}

// KeepsValue reports goods that sell for their full price.
func (l EquipmentListing) KeepsValue() bool { return l.component != nil && l.component.Valuable }

var (
	componentWorth = regexp.MustCompile(`[0-9]{1,3}(?:,[0-9]{3})+|[0-9]+`)
	// worthWords are what people say around a price.
	worthWords = []string{"gp", "gold", "piece", "coin", "worth", "value", "valued", "at", "least", "each", "in"}
)

var componentNames = sync.OnceValue(func() map[string]SpellComponent {
	names := map[string]SpellComponent{}
	for _, c := range spellComponents {
		for _, name := range append([]string{c.Name}, c.aliases...) {
			names[EquipmentNameKey(name)] = c
		}
	}
	return names
})

// componentNamed finds the priced component a name means, such as "a pearl
// worth 100 GP". A name without a price means the least the component is worth.
// found reports a component whose price can't be read or is too low.
func componentNamed(name string) (listing EquipmentListing, found bool, err error) {
	worths := componentWorth.FindAllString(name, -1)
	words := slices.DeleteFunc(strings.Fields(EquipmentNameKey(componentWorth.ReplaceAllString(name, " "))), func(word string) bool {
		return slices.Contains(worthWords, word)
	})
	c, ok := componentNames()[strings.Join(words, " ")]
	if !ok || len(worths) > 1 {
		return EquipmentListing{}, false, nil
	}
	gp := c.MinGP
	if len(worths) == 1 {
		if gp, err = strconv.Atoi(strings.ReplaceAll(worths[0], ",", "")); err != nil || gp < c.MinGP || gp > MaxComponentGP {
			return EquipmentListing{}, true, fmt.Errorf("%w: %s is a spell component worth %s to %s", ErrNoEquipmentListing, c.Name, FormatCoinValue(int64(c.MinGP)*GoldValueCP), FormatCoinValue(MaxComponentGP*GoldValueCP))
		}
	}
	return c.listing(gp), true, nil
}

// ComponentWorthReason says why a name of a priced spell component states a worth that the
// component can't have, or "" for every other name.
func ComponentWorthReason(name string) string {
	if _, found, err := componentNamed(name); found && err != nil {
		return strings.TrimPrefix(err.Error(), ErrNoEquipmentListing.Error()+": ")
	}
	return ""
}

// componentLine says which priced components the character's spells need, by the
// names they are sold and given under.
func componentLine(casting *Spellcasting) string {
	if casting == nil {
		return ""
	}
	uses := map[componentNeed][]string{}
	for _, spell := range casting.Spells {
		for _, need := range spellComponentNeeds[spell.ID] {
			if !slices.Contains(uses[need], spell.Label) {
				uses[need] = append(uses[need], spell.Label)
			}
		}
	}
	needs := slices.SortedFunc(maps.Keys(uses), func(a, b componentNeed) int {
		return cmp.Or(cmp.Compare(a.id, b.id), cmp.Compare(a.gp, b.gp))
	})
	parts := make([]string, 0, len(needs))
	for _, need := range needs {
		c, _ := spellComponent(need.id)
		name := c.title(need.gp)
		if need.count > 1 {
			name = fmt.Sprintf("%d × %s", need.count, name)
		}
		slices.Sort(uses[need])
		parts = append(parts, name+" for "+strings.Join(uses[need], ", "))
	}
	return strings.Join(parts, "; ")
}
