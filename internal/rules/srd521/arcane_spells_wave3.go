package srd521

import (
	"slices"
	"strings"
)

// The third wave of Sorcerer and Wizard spells (SRD 5.2.1 PDF pp. 111-171;
// adapted, see Attribution): Thunderwave, Sunbeam, Vampiric Touch and Flesh to
// Stone, which resolve like the earlier waves through the area, attack and
// affliction tables, and Prestidigitation, Augury, Divination and Continual
// Flame, which are utility casts that read the GM's trusted rulings or keep a
// small saved effect. They are cohort spells: a Sorcerer or Wizard whose printed
// list names one casts it through the spell cohort path with no other change.
const (
	KnockSpell            = "knock"
	AugurySpell           = "augury"
	DancingLightsSpell    = "dancing-lights"
	DancingLightsMove     = "move-lights"
	MageHandSpell         = "mage-hand"
	MageHandControl       = "control-hand"
	ContinualFlameSpell   = "continual-flame"
	DivinationSpell       = "divination"
	FleshToStoneSpell     = "flesh-to-stone"
	PrestidigitationSpell = "prestidigitation"
	SunbeamSpell          = "sunbeam"
	ThunderwaveSpell      = "thunderwave"
	VampiricTouchSpell    = "vampiric-touch"

	// Trusted sources of the conditions these spells give.
	FleshToStoneSource = prefix + "spells/flesh-to-stone"
	SunbeamSource      = prefix + "spells/sunbeam"

	// CohortRepeat is the Magic action that uses a live Vampiric Touch or
	// Sunbeam again, with no slot and no new components.
	CohortRepeat = "repeat"

	// ThunderwavePushFeet is how far a failed save pushes a creature, and
	// ThunderwaveBoomFeet how far its thunder is heard.
	ThunderwavePushFeet = 10
	ThunderwaveBoomFeet = 300
	// SunbeamLightFeet is the Bright (and Dim) Light the caster sheds.
	SunbeamLightFeet = 30

	// Divinatory components: Augury's tokens (25+ GP, not consumed),
	// Divination's incense (25+ GP, consumed) and Continual Flame's ruby dust
	// (50+ GP, consumed).
	DivinatoryTokensID    = "divinatory-tokens"
	DivinatoryTokensMinGP = 25
	IncenseID             = "incense"
	IncenseMinGP          = 25
	RubyDustID            = "ruby-dust"
	RubyDustMinGP         = 50

	// DivinationNoAnswerPercent is the cumulative chance, for each casting of
	// Augury or Divination after the first since a Long Rest, of no answer.
	DivinationNoAnswerPercent = 25

	// Prestidigitation: the most noninstantaneous effects a caster keeps, and
	// how long each lasts. A Minor Creation lasts until the end of the caster's
	// next turn, which a round stands for outside an encounter.
	PrestidigitationMaxEffects = 3
	PrestidigitationHour       = 3600
	PrestidigitationTurn       = 6

	// Prestidigitation's options.
	PrestiSensory  = "sensory"
	PrestiLight    = "light"
	PrestiSnuff    = "snuff"
	PrestiClean    = "clean"
	PrestiSoil     = "soil"
	PrestiChill    = "chill"
	PrestiWarm     = "warm"
	PrestiFlavor   = "flavor"
	PrestiMarkSign = "mark"
	PrestiTrinket  = "trinket"
	PrestiImage    = "image"
)

// The omens Augury can give; the GM's ruling chooses one.
var AuguryOmens = map[string]string{
	"weal":         "Weal: the results will be good",
	"woe":          "Woe: the results will be bad",
	"weal-and-woe": "Weal and woe: the results will be good and bad",
	"indifference": "Indifference: the results will be neither good nor bad",
}

// DivinationAnswerMax is the longest answer a ruling can give.
const DivinationAnswerMax = 200

// arcaneWave3Spells are the third wave's casting contracts.
var arcaneWave3Spells = []CohortSpell{
	{ID: KnockSpell, Label: "Knock", Level: 2, Casting: CastingAction, RangeFeet: 60},
	{ID: DancingLightsSpell, Label: "Dancing Lights", Casting: CastingAction, RangeFeet: DancingLightsRange, Concentration: DancingLightsSeconds, Somatic: true, MaterialText: "a bit of phosphorus"},
	{ID: MageHandSpell, Label: "Mage Hand", Casting: CastingAction, RangeFeet: MageHandRange, Somatic: true},
	{ID: SeemingSpell, Label: "Seeming", Level: 5, Casting: CastingAction, RangeFeet: 30, Somatic: true, MaxTargets: SeemingMaxWitnesses},
	{ID: DisguiseSelfSpell, Label: "Disguise Self", Level: 1, Casting: CastingAction, Somatic: true},
	{ID: SilentImageSpell, Label: "Silent Image", Level: 1, Casting: CastingAction, RangeFeet: 60, Somatic: true, MaterialText: "a bit of fleece", Concentration: MajorImageSeconds},
	{ID: MajorImageSpell, Label: "Major Image", Level: 3, Casting: CastingAction, RangeFeet: 120, Somatic: true, MaterialText: "a bit of fleece", Concentration: MajorImageSeconds},
	{ID: MinorIllusionSpell, Label: "Minor Illusion", Casting: CastingAction, RangeFeet: 30, Somatic: true, NoVerbal: true, MaterialText: "a bit of fleece"},
	{ID: MisleadSpell, Label: "Mislead", Level: 5, Casting: CastingAction, NoVerbal: true, Somatic: true, Concentration: 3600},
	{ID: ClairvoyanceSpell, Label: "Clairvoyance", Level: 3, Casting: CastingTenMinutes, RangeFeet: ClairvoyanceRangeFeet, Somatic: true, Costly: true, Concentration: ClairvoyanceSeconds, MaterialText: "a jeweled horn or glass eye worth 100+ GP, retained"},
	{ID: ArcaneSwordSpell, Label: "Arcane Sword", Level: 7, Casting: CastingAction, RangeFeet: ArcaneSwordRange, Somatic: true, Costly: true, Concentration: 60, MaterialText: "a miniature sword worth 250+ GP, retained"},
	{ID: HallucinatoryTerrainSpell, Label: "Hallucinatory Terrain", Level: 4, Casting: CastingTenMinutes, RangeFeet: HallucinatoryTerrainRange, Somatic: true, MaterialText: "a mushroom"},
	{ID: DimensionDoorSpell, Label: "Dimension Door", Level: 4, Casting: CastingAction, RangeFeet: DimensionDoorRange},
	{ID: TeleportCircleSpell, Label: "Teleportation Circle", Level: 5, Casting: CastingMinute, RangeFeet: 10, Costly: true, MaterialText: "rare inks worth 50+ GP, consumed"},
	{ID: ScryingSpell, Label: "Scrying", Level: 5, Casting: CastingTenMinutes, Somatic: true, Costly: true, Concentration: 600, MaterialText: "a focus worth 1,000+ GP, retained"},
	{ID: PrivateSanctumSpell, Label: "Private Sanctum", Level: 4, Casting: CastingTenMinutes, RangeFeet: PrivateSanctumReach, Somatic: true, MaterialText: "a thin sheet of lead"},
	{ID: ProgrammedIllusionSpell, Label: "Programmed Illusion", Level: 6, Casting: CastingAction, RangeFeet: ProgrammedIllusionRange, Somatic: true, Costly: true, MaterialText: "jade dust worth 25+ GP, retained"},
	{ID: MagicMouthSpell, Label: "Magic Mouth", Level: 2, Casting: CastingMinute, Ritual: true, RangeFeet: 30, Somatic: true, Costly: true, MaterialText: "jade dust worth 10+ GP, consumed"},
	{ID: InstantSummonsSpell, Label: "Instant Summons", Level: 6, Casting: CastingMinute, Ritual: true, Somatic: true, Costly: true, MaterialText: "a separate sapphire worth 1,000+ GP, retained"},
	{ID: GlibnessSpell, Label: "Glibness", Level: 8, Casting: CastingAction},
	{ID: SpeakDeadSpell, Label: "Speak with Dead", Level: 3, Casting: CastingAction, RangeFeet: 10, Somatic: true, MaterialText: "burning incense"},
	{ID: IllusoryScriptSpell, Label: "Illusory Script", Level: 1, Casting: CastingMinute, Ritual: true, Somatic: true, NoVerbal: true, Costly: true, MaterialText: "ink worth 10+ GP, consumed"},
	{ID: ContactOtherPlaneSpell, Label: "Contact Other Plane", Level: 5, Casting: CastingMinute, Ritual: true},
	{ID: IdentifySpell, Label: "Identify", Level: 1, Casting: CastingMinute, Ritual: true, Somatic: true, Costly: true, MaterialText: "a pearl worth 100+ GP, retained"},
	{ID: LegendLoreSpell, Label: "Legend Lore", Level: 5, Casting: CastingTenMinutes, Somatic: true, Costly: true, MaterialText: "incense worth 250+ GP, consumed; four ivory strips worth 50+ GP each, retained"},
	{ID: ThunderwaveSpell, Label: "Thunderwave", Level: 1, Casting: CastingAction, Somatic: true},
	{ID: SunbeamSpell, Label: "Sunbeam", Level: 6, Casting: CastingAction, Concentration: 60, Somatic: true, MaterialText: "a magnifying glass"},
	{ID: VampiricTouchSpell, Label: "Vampiric Touch", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
	{ID: FleshToStoneSpell, Label: "Flesh to Stone", Level: 6, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaterialText: "a cockatrice feather"},
	{ID: PrestidigitationSpell, Label: "Prestidigitation", Casting: CastingAction, RangeFeet: 10, Somatic: true},
	{ID: AugurySpell, Label: "Augury", Level: 2, Casting: CastingMinute, Ritual: true, Somatic: true, MaterialText: "specially marked sticks, bones, cards, or other divinatory tokens worth 25+ GP", Costly: true},
	{ID: DivinationSpell, Label: "Divination", Level: 4, Casting: CastingAction, Ritual: true, Somatic: true, MaterialText: "incense worth 25+ GP, consumed", Costly: true},
	{ID: ContinualFlameSpell, Label: "Continual Flame", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "ruby dust worth 50+ GP, consumed", Costly: true},
}

// IsArcaneUtility reports a spell the utility path owns: its effect is a ruled
// answer or a small saved effect, not damage or a condition.
func IsArcaneUtility(id string) bool {
	switch id {
	case KnockSpell, TeleportCircleSpell, DancingLightsSpell, MageHandSpell, SeemingSpell, DisguiseSelfSpell, ClairvoyanceSpell, SilentImageSpell, MisleadSpell, MajorImageSpell, ProgrammedIllusionSpell, MinorIllusionSpell, PrivateSanctumSpell, IllusoryScriptSpell, ScryingSpell, MagicMouthSpell, InstantSummonsSpell, GlibnessSpell, SpeakDeadSpell, ContactOtherPlaneSpell, IdentifySpell, LegendLoreSpell, PrestidigitationSpell, AugurySpell, DivinationSpell, ContinualFlameSpell:
		return true
	}
	return IsPaladinWave3Utility(id)
}

// IsDivination reports Augury and Divination, which read a ruled answer and
// can fail to give one on a repeated casting.
func IsDivination(id string) bool {
	return id == AugurySpell || id == DivinationSpell || id == CommuneSpell
}

// IsRepeatSpell reports a spell with a repeat action while it is live.
func IsRepeatSpell(id string) bool {
	return id == VampiricTouchSpell || id == SunbeamSpell || id == FlameBladeSpell || id == DragonsBreathSpell || id == CallLightningSpell || id == SpiritualWeaponSpell || id == HeatMetalSpell
}

// arcaneWave3Choices are the third wave's explicit options.
func arcaneWave3Choices(id string) []SpellChoice {
	switch id {
	case MisleadSpell:
		return []SpellChoice{{ID: MisleadReview, Label: "Review your active double (no action or slot)", Slotless: true}, {ID: MisleadMove, Label: "Move or direct your double (Magic action; no slot)", Slotless: true}, {ID: MisleadSense, Label: "See and hear through your double (no action or slot)", Slotless: true}}
	case ScryingSpell:
		return []SpellChoice{{ID: ScryingLocationChoice, Label: "Cast on a previously seen location (fixed sensor, no save)"}, {ID: ScryingObserve, Label: "See and hear through your live sensor (no action or slot)", Slotless: true}}
	case ClairvoyanceSpell:
		return []SpellChoice{{ID: ClairvoyanceSeeing, Label: "Seeing (retained 100+ GP glass eye)"}, {ID: ClairvoyanceHearing, Label: "Hearing (retained 100+ GP jeweled horn)"}, {ID: ClairvoyancePerceive, Label: "Perceive through the selected sense (no action or slot)", Slotless: true}, {ID: ClairvoyanceSwitch, Label: "Switch sense (Bonus Action; no slot)", Slotless: true}}
	case DancingLightsSpell:
		return []SpellChoice{
			{ID: "lights", Label: "Cast up to four dim lights"},
			{ID: "form", Label: "Combine four lights into one humanlike form"},
			{ID: DancingLightsMove, Label: "Move the lights up to 60 feet (Bonus Action)", Slotless: true},
		}
	case MageHandSpell:
		return []SpellChoice{
			{ID: MageHandManifest, Label: "Create a spectral hand"},
			{ID: MageHandUse, Label: "Create the hand and manipulate an object"},
			{ID: MageHandControl, Label: "Control the existing hand (Magic action)", Slotless: true},
		}
	case ArcaneSwordSpell:
		return []SpellChoice{{ID: ArcaneSwordRepeat, Label: "Move and attack again (Bonus Action; no slot)", Slotless: true}}
	case HallucinatoryTerrainSpell:
		return []SpellChoice{{ID: HallucinatoryWitness, Label: "Read a known witness’s authorized terrain impressions (no action or slot)", Slotless: true}}
	case TeleportCircleSpell:
		return []SpellChoice{{ID: TeleportCircleStudy, Label: "Study a currently observed sigil for one minute (no slot)", Slotless: true}}
	case MagicMouthSpell:
		return []SpellChoice{{ID: MagicMouthTrigger, Label: "Resolve an observed trigger (no action or slot)", Slotless: true}}
	case IllusoryScriptSpell:
		return []SpellChoice{{ID: ScriptDismiss, Label: "Dismiss a live script you wrote; no action or slot", Slotless: true}}
	case PrivateSanctumSpell:
		return []SpellChoice{
			{ID: PrivateSanctumExpand, Label: "Expand the cube by 100 feet per paid slot level above 4"},
			{ID: PrivateSanctumStatus, Label: "Review your ward (no action or slot)", Slotless: true},
		}
	case SilentImageSpell:
		return []SpellChoice{{ID: SilentImageMove, Label: "Move the live visual image (Magic action; no slot)", Slotless: true}}
	case MajorImageSpell:
		return []SpellChoice{{ID: MajorImageMove, Label: "Move or naturally alter the live image (Magic action; no slot)", Slotless: true}}
	case MinorIllusionSpell:
		return []SpellChoice{{ID: MinorIllusionSound, Label: "Sound (GM-ruled point and audible observers)"}, {ID: MinorIllusionImage, Label: "Image (static object at most 5 feet in each dimension)"}}
	case ProgrammedIllusionSpell:
		return []SpellChoice{{ID: ProgrammedIllusionTrigger, Label: "Resolve an observed trigger (no action or slot)", Slotless: true}, {ID: ProgrammedIllusionStatus, Label: "Review your illusion’s current phase (no action or slot)", Slotless: true}}
	case VampiricTouchSpell:
		return []SpellChoice{{ID: CohortRepeat, Label: "Attack again with your Vampiric Touch (Magic action; no slot)", Slotless: true}}
	case SunbeamSpell:
		return []SpellChoice{{ID: CohortRepeat, Label: "Create a new line of sunlight (Magic action; no slot)", Slotless: true}}
	case PrestidigitationSpell:
		var out []SpellChoice
		for _, o := range prestidigitationOptions {
			out = append(out, SpellChoice{ID: o.id, Label: o.label})
		}
		return out
	}
	return nil
}

// arcaneWave3ChoiceRequired reports a spell that cannot be cast without a choice.
func arcaneWave3ChoiceRequired(id string) bool {
	return id == DancingLightsSpell || id == MageHandSpell || id == PrestidigitationSpell || id == MinorIllusionSpell || id == ClairvoyanceSpell
}

type prestidigitationOption struct {
	id, label string
	// lasting marks a noninstantaneous effect, which counts against the cap.
	lasting bool
	seconds int
	outcome string
}

var prestidigitationOptions = []prestidigitationOption{
	{PrestiSensory, "Sensory Effect: a harmless puff of sparks, a gust of wind, faint musical notes or an odd odor (instant)", false, 0, "a harmless sensory effect appears at the point: a puff of sparks, a gust of wind, faint musical notes or an odd odor; it is instant and does nothing else"},
	{PrestiLight, "Fire Play: light a candle, a torch or a small campfire (instant)", false, 0, "a candle, a torch or a small campfire is lit; the fire does no damage and is no larger than a small campfire"},
	{PrestiSnuff, "Fire Play: snuff out a candle, a torch or a small campfire (instant)", false, 0, "a candle, a torch or a small campfire is snuffed out; a larger fire is unaffected"},
	{PrestiClean, "Clean one object of up to 1 cubic foot (instant)", false, 0, "one object of up to 1 cubic foot is cleaned; a creature is not, and nothing larger is"},
	{PrestiSoil, "Soil one object of up to 1 cubic foot (instant)", false, 0, "one object of up to 1 cubic foot is soiled with dirt, soot or grime; a creature is not"},
	{PrestiChill, "Minor Sensation: chill up to 1 cubic foot of nonliving material for 1 hour", true, PrestidigitationHour, "up to 1 cubic foot of nonliving material is chilled for 1 hour; a living creature's skin is not material"},
	{PrestiWarm, "Minor Sensation: warm up to 1 cubic foot of nonliving material for 1 hour", true, PrestidigitationHour, "up to 1 cubic foot of nonliving material is warmed for 1 hour; a living creature's skin is not material"},
	{PrestiFlavor, "Minor Sensation: flavor up to 1 cubic foot of nonliving material for 1 hour", true, PrestidigitationHour, "up to 1 cubic foot of nonliving material takes a flavor of your choice for 1 hour"},
	{PrestiMarkSign, "Magic Mark: a color, a small mark or a symbol on an object or surface for 1 hour", true, PrestidigitationHour, "a color, a small mark or a symbol appears on an object or a surface for 1 hour; it is not permanent"},
	{PrestiTrinket, "Minor Creation: a nonmagical trinket worth nothing, until the end of your next turn", true, PrestidigitationTurn, "a nonmagical trinket that fits in one hand appears and lasts until the end of your next turn; it does no damage and is worth no money"},
	{PrestiImage, "Minor Creation: an illusory image that fits in one hand, until the end of your next turn", true, PrestidigitationTurn, "an illusory image that fits in one hand appears and lasts until the end of your next turn; it is no physical barrier"},
}

// PrestidigitationOutcome is what one option does, and whether it lasts, and
// for how long.
func PrestidigitationOutcome(choice string) (outcome string, lasting bool, seconds int, ok bool) {
	if outcome, lasting, ok = ThaumaturgyOutcome(choice); ok {
		return outcome, lasting, ThaumaturgyMinute, true
	}
	for _, o := range prestidigitationOptions {
		if o.id == choice {
			return o.outcome, o.lasting, o.seconds, true
		}
	}
	return "", false, 0, false
}

// ExtendedPrestidigitationSeconds qualifies only the four actual hour-long
// Prestidigitation modes. Shared Thaumaturgy and shorter options are excluded.
func ExtendedPrestidigitationSeconds(choice string) int {
	switch choice {
	case PrestiChill, PrestiWarm, PrestiFlavor, PrestiMarkSign:
		_, _, seconds, _ := PrestidigitationOutcome(choice)
		return min(metamagicDayCap, 2*seconds)
	}
	return 0
}

// PrestidigitationEffect is one noninstantaneous effect the caster keeps.
type PrestidigitationEffect struct {
	CastID    string `json:"cast_id"`
	Kind      string `json:"kind"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
	Extended  bool   `json:"extended,omitempty"`
}

func (e PrestidigitationEffect) valid() bool {
	_, lasting, seconds, ok := PrestidigitationOutcome(e.Kind)
	if e.Extended {
		seconds = ExtendedPrestidigitationSeconds(e.Kind)
	}
	return e.CastID != "" && ok && lasting && seconds > 0 && e.StartedAt >= 0 && e.ExpiresAt-e.StartedAt == seconds
}

// LivePrestidigitation lists the effects still live at campaign second now.
func LivePrestidigitation(effects []PrestidigitationEffect, now int) []PrestidigitationEffect {
	var live []PrestidigitationEffect
	for _, e := range effects {
		if e.StartedAt <= now && now < e.ExpiresAt {
			live = append(live, e)
		}
	}
	return live
}

// PrestidigitationRoom names why a lasting option can't be cast now, or "". The
// cap is three across casts; a fourth is refused, never swapped for an older
// effect.
func PrestidigitationRoom(effects []PrestidigitationEffect, choice string, now int) string {
	_, lasting, _, ok := PrestidigitationOutcome(choice)
	if !ok {
		return "Prestidigitation has no such option."
	}
	n := 0
	for _, e := range LivePrestidigitation(effects, now) {
		if !IsThaumaturgyKind(e.Kind) {
			n++
		}
	}
	if lasting && n >= PrestidigitationMaxEffects {
		return "Prestidigitation already has three noninstantaneous effects active; one must end first."
	}
	return ""
}

// AddPrestidigitation records a new lasting effect, dropping the ended ones.
func AddPrestidigitation(effects []PrestidigitationEffect, e PrestidigitationEffect, now int) []PrestidigitationEffect {
	return append(LivePrestidigitation(effects, now), e)
}

// DivinationLedger counts, for each divination spell, the castings since the
// caster's last Long Rest. Rest is the campaign second of that Long Rest as the
// caster's class fixture records it (nil when it records none): a different
// value starts the count again.
type DivinationLedger struct {
	Rest  *int           `json:"rest"`
	Casts map[string]int `json:"casts"`
}

func sameRest(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Prior is how many times spell was cast since the Long Rest rest.
func (l *DivinationLedger) Prior(spell string, rest *int) int {
	if l == nil || !sameRest(l.Rest, rest) {
		return 0
	}
	return l.Casts[spell]
}

// Record counts one more casting of spell since the Long Rest rest.
func (l *DivinationLedger) Record(spell string, rest *int) *DivinationLedger {
	if l == nil || !sameRest(l.Rest, rest) {
		l = &DivinationLedger{Rest: rest, Casts: map[string]int{}}
	}
	l.Casts[spell]++
	return l
}

func (l *DivinationLedger) valid() bool {
	if l == nil {
		return true
	}
	for spell, n := range l.Casts {
		if !IsDivination(spell) || n < 1 || n > 1000 {
			return false
		}
	}
	return l.Rest == nil || *l.Rest >= 0
}

// NoAnswerPercent is the chance a casting that follows prior earlier ones since
// a Long Rest gives no answer: 25 percent for each casting after the first,
// cumulative, so the second is 25, the third 50 and the fifth always fails.
func NoAnswerPercent(prior int) int {
	return min(100, DivinationNoAnswerPercent*max(0, prior))
}

// NoAnswer rolls the d100 of a casting that follows prior earlier ones and
// reports whether it gives no answer. The first casting rolls nothing.
func NoAnswer(prior int, dice Dice) (bool, []int, error) {
	chance := NoAnswerPercent(prior)
	if chance == 0 {
		return false, nil, nil
	}
	rolls, total, err := RollCohortDice(1, 100, dice)
	return total <= chance, rolls, err
}

// DivinationAnswerValid reports a plain answer a ruling can give.
func DivinationAnswerValid(answer string) bool {
	if answer == "" || len(answer) > DivinationAnswerMax || strings.TrimSpace(answer) != answer {
		return false
	}
	for _, r := range answer {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// ContinualFlameKey holds a continual flame in an item's properties.
const ContinualFlameKey = "srd521_continual_flame"

// ContinualFlameLight is the light a continual flame sheds.
const ContinualFlameLight = "Bright Light in a 20-foot radius and Dim Light 20 feet beyond it; it looks like an ordinary flame but gives no heat and uses no fuel, can be covered or hidden but not smothered or quenched, and lasts until dispelled"

// ContinualFlameEffect is the flame on one object.
type ContinualFlameEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
}

// VampiricHeal is the Hit Points the caster regains from a hit: half the
// Necrotic damage actually dealt, rounded down.
func VampiricHeal(dealt int) int { return max(0, dealt) / 2 }

// validWave3 reports whether a fixture's saved wave 3 state is well formed for
// the spells it is entitled to.
func (f *SpellCohortFixture) validWave3() bool {
	thaumaturgy := 0
	for _, e := range f.Prestidigitation {
		if IsThaumaturgyKind(e.Kind) {
			thaumaturgy++
		}
	}
	if len(f.Prestidigitation)-thaumaturgy > PrestidigitationMaxEffects || thaumaturgy > ThaumaturgyMaxEffects || slices.ContainsFunc(f.Prestidigitation, func(e PrestidigitationEffect) bool { return !e.valid() }) {
		return false
	}
	return f.Divinations.valid()
}
