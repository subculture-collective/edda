package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const fightUsage = "Use /fight to list creatures, or /fight TARGET-ID [WEAPON-ID] to roll Initiative.\n" +
	"On your turn: /fight approach [TARGET-ID], retreat [TARGET-ID], move, dash, dodge, disengage, hide or end-turn. /fight help [TARGET-ID] distracts an enemy within 5 feet, for an ally's next attack. To leave a grapple or a restraint: /fight escape athletics|acrobatics, or escape free with Freedom of Movement. What your class features do is under /feature. When a charm or a suggestion holds everyone left, or they are objects: /fight stop.\n" +
	"When a creature gives you a reaction: /fight react [WEAPON-ID|unarmed], shield SLOT, counterspell SLOT, rebuke [SLOT], deflect, uncanny-dodge, cutting-words attack|damage, improve-fate, countercharm, hunters-defense, stones-endurance, storms-thunder, or snare-missile with Gloves of Missile Snaring; catch-arrow with an Arrow-Catching Shield takes over a hit on a companion; absorb-spell with an Ioun Stone of Absorption cancels a creature's spell; /fight decline turns it down. To cast from a Spell Scroll, give scroll:ITEM-ID in place of SLOT, and from another item, such as a Cube of Force, item:ITEM-ID.\n" +
	"Dragonborn: /fight breath cone|line, or wings [dismiss]. Orc: /fight rush. Goliath: /fight boon [TARGET-ID] after a hit, jaunt, or large-form [end].\n" +
	"Undead you raised: /fight animate-dead attack|dodge or create-undead attack|dodge commands them with a Bonus Action, and finger-of-death attack|dodge orders Zombies with no action. Objects you animated: /fight animate-objects attack|dodge. A giant insect: /fight giant-insect attack|dodge, and a Draconic Spirit: /fight summon-dragon attack|dodge, both with no action. An object that True Polymorph made a creature: /fight true-polymorph attack|dodge, with no action. Your servants: /fight planar-ally attack|dodge, planar-binding attack|dodge and simulacrum attack|dodge, also with no action.\n" +
	"Your familiar: /fight familiar ORDER tells it what to do on its next turn, such as dodge; /fight familiar help [TARGET-ID] has it distract a foe on each turn, and /fight familiar stay [TARGET-ID] keeps it beside one, from where it delivers your touch spells. With Investment of the Chain Master, /fight familiar attack [necrotic|radiant] takes a Bonus Action and /fight familiar ward your reaction. With Pact of the Chain, /fight familiar strike [necrotic|radiant] [TARGET-ID] gives it one of your attacks.\n" +
	"At a lock, a trap or a pocket: /fight pick-lock, disarm-trap or pick-pocket takes a Utilize action, and a Thief adds fast for a Bonus Action.\n" +
	"In Gaseous Form, in a fight or not: /fight mist end. In the shape that Animal Shapes gave you: /fight shape end.\n" +
	"Under Wind Walk, to become a cloud or take your own shape again: /fight cloud turn, or outside a fight with everybody it holds: /fight cloud turn all.\n" +
	"In a Beast's shape: /fight form ACTION [TARGET-ID] with an action of the shape, such as multiattack or bite; add +knock-out to spare the creature, or +primal-cold, -fire, -lightning or -thunder for a Druid's Primal Strike. /fight nimble disengage or nimble hide takes a big cat's Bonus Action, and a Rogue's. For an opportunity attack: /fight react form-attack:ACTION.\n" +
	"Then /confirm-fight or /cancel-fight."

// fightMoves are the steps /fight previews that name nothing else.
var fightMoves = map[string]game.ActionIntent{
	"dash":              {Kind: combat.EncounterDash},
	"dodge":             {Kind: combat.EncounterDodge},
	"disengage":         {Kind: combat.EncounterDisengage},
	"hide":              {Kind: combat.EncounterHide},
	"escape athletics":  {Kind: combat.EncounterEscape, Skill: "athletics"},
	"escape acrobatics": {Kind: combat.EncounterEscape, Skill: "acrobatics"},
	// A raging Barbarian's Primal Knowledge.
	"escape acrobatics strength": {Kind: combat.EncounterEscape, Skill: "acrobatics", Ability: "strength"},
	"escape free":                {Kind: combat.EncounterEscape, Skill: srd521.FreeEscapeSkill},
	"deflect":                    {Kind: combat.EncounterDeflect},
	"uncanny-dodge":              {Kind: combat.EncounterUncannyDodge},
	"cutting-words attack":       {Kind: combat.EncounterCuttingWords, EntryID: "attack"},
	"cutting-words damage":       {Kind: combat.EncounterCuttingWords, EntryID: "damage"},
	"countercharm":               {Kind: srd521.CountercharmAction},
	"improve-fate":               {Kind: combat.EncounterFate, EntryID: srd521.FatePenalty},
	"hunters-defense":            {Kind: combat.EncounterHuntersDefense},
	// An Infernal Tiefling casts Hellish Rebuke once without a slot.
	"rebuke":           {Kind: combat.EncounterHellishRebuke, EntryID: srd521.CohortSpecies, SlotLevel: 1},
	"breath cone":      {Kind: combat.EncounterBreathWeapon, EntryID: srd521.BreathWeaponCone},
	"breath line":      {Kind: combat.EncounterBreathWeapon, EntryID: srd521.BreathWeaponLine},
	"wings":            {Kind: combat.EncounterDraconicFlight},
	"wings dismiss":    {Kind: combat.EncounterDraconicFlight, EntryID: srd521.DraconicFlightDismissEntry},
	"rush":             {Kind: combat.EncounterDash, EntryID: srd521.AdrenalineRushEntry},
	"boon":             {Kind: combat.EncounterGiantBoon},
	"jaunt":            {Kind: combat.EncounterCloudsJaunt},
	"large-form":       {Kind: combat.EncounterLargeForm},
	"large-form end":   {Kind: combat.EncounterLargeForm, EntryID: srd521.LargeFormEndEntry},
	"stones-endurance": {Kind: combat.EncounterStonesEndurance},
	"storms-thunder":   {Kind: combat.EncounterStormsThunder},
	"snare-missile":    {Kind: combat.EncounterSnare},
	"catch-arrow":      {Kind: combat.EncounterCatchArrow},
	"absorb-spell":     {Kind: combat.EncounterAbsorb},
	"mist end":         {Kind: srd521.EndGaseousForm},
	"shape end":        {Kind: srd521.EndAnimalShape},
	"cloud turn":       {Kind: srd521.WindWalkTurn},
	"cloud turn all":   {Kind: srd521.WindWalkTurn, EntryID: srd521.WindWalkAll},
	"nimble disengage": {Kind: combat.EncounterDisengage, EntryID: combat.CunningActionEntry},
	"nimble hide":      {Kind: combat.EncounterHide, EntryID: combat.CunningActionEntry},
	"stop":             {Kind: combat.EncounterStandDown},
	"pick-lock":        {Kind: combat.EncounterSleight, EntryID: srd521.PickLock},
	"pick-lock fast":   {Kind: combat.EncounterSleight, EntryID: srd521.PickLock + ":" + srd521.FastHandsEntry},
	"disarm-trap":      {Kind: combat.EncounterSleight, EntryID: srd521.DisarmTrap},
	"disarm-trap fast": {Kind: combat.EncounterSleight, EntryID: srd521.DisarmTrap + ":" + srd521.FastHandsEntry},
	"pick-pocket":      {Kind: combat.EncounterSleight, EntryID: srd521.PickPocket},
	"pick-pocket fast": {Kind: combat.EncounterSleight, EntryID: srd521.PickPocket + ":" + srd521.FastHandsEntry},
	"familiar ward":    {Kind: combat.EncounterFamiliarWard},
	// One command for every creature a spell raised or animated.
	"animate-dead attack":    {Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonCommandAttack},
	"animate-dead dodge":     {Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonCommandDodge},
	"create-undead attack":   {Kind: combat.EncounterCommandUndead, EntryID: srd521.CreateUndeadSpell + ":" + srd521.SummonCommandAttack},
	"create-undead dodge":    {Kind: combat.EncounterCommandUndead, EntryID: srd521.CreateUndeadSpell + ":" + srd521.SummonCommandDodge},
	"finger-of-death attack": {Kind: combat.EncounterCommandUndead, EntryID: srd521.FingerOfDeathSpell + ":" + srd521.SummonCommandAttack},
	"finger-of-death dodge":  {Kind: combat.EncounterCommandUndead, EntryID: srd521.FingerOfDeathSpell + ":" + srd521.SummonCommandDodge},
	"true-polymorph attack":  {Kind: combat.EncounterCommandUndead, EntryID: srd521.TruePolymorphSpell + ":" + srd521.SummonCommandAttack},
	"true-polymorph dodge":   {Kind: combat.EncounterCommandUndead, EntryID: srd521.TruePolymorphSpell + ":" + srd521.SummonCommandDodge},
	"planar-ally attack":     {Kind: combat.EncounterCommandUndead, EntryID: srd521.PlanarAllySpell + ":" + srd521.SummonCommandAttack},
	"planar-ally dodge":      {Kind: combat.EncounterCommandUndead, EntryID: srd521.PlanarAllySpell + ":" + srd521.SummonCommandDodge},
	"planar-binding attack":  {Kind: combat.EncounterCommandUndead, EntryID: srd521.PlanarBindingSpell + ":" + srd521.SummonCommandAttack},
	"planar-binding dodge":   {Kind: combat.EncounterCommandUndead, EntryID: srd521.PlanarBindingSpell + ":" + srd521.SummonCommandDodge},
	"simulacrum attack":      {Kind: combat.EncounterCommandUndead, EntryID: srd521.SimulacrumSpell + ":" + srd521.SummonCommandAttack},
	"simulacrum dodge":       {Kind: combat.EncounterCommandUndead, EntryID: srd521.SimulacrumSpell + ":" + srd521.SummonCommandDodge},
	"animate-objects attack": {Kind: combat.EncounterCommandUndead, EntryID: srd521.AnimateObjectsSpell + ":" + srd521.SummonCommandAttack},
	"animate-objects dodge":  {Kind: combat.EncounterCommandUndead, EntryID: srd521.AnimateObjectsSpell + ":" + srd521.SummonCommandDodge},
	"giant-insect attack":    {Kind: combat.EncounterCommandUndead, EntryID: srd521.GiantInsectSpell + ":" + srd521.SummonCommandAttack},
	"giant-insect dodge":     {Kind: combat.EncounterCommandUndead, EntryID: srd521.GiantInsectSpell + ":" + srd521.SummonCommandDodge},
	"summon-dragon attack":   {Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonDragonSpell + ":" + srd521.SummonCommandAttack},
	"summon-dragon dodge":    {Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonDragonSpell + ":" + srd521.SummonCommandDodge},
}

// fightSpells are the reaction spells /fight casts with a slot or a scroll.
var fightSpells = map[string]string{"rebuke": combat.EncounterHellishRebuke, "shield": combat.EncounterShield, "counterspell": combat.EncounterCounterspell}

// fightIntent reads the words after /fight. target is the creature to fight, to
// step toward or away from, or to use a Goliath's boon on.
func fightIntent(words []string) (intent game.ActionIntent, target uuid.UUID, ok bool) {
	if len(words) == 0 {
		return game.ActionIntent{Kind: combat.EncounterStart}, uuid.Nil, true
	}
	if move, known := fightMoves[strings.Join(words, " ")]; known {
		return move, uuid.Nil, true
	}
	if len(words) == 1 && guardiansMoves[words[0]] != "" {
		return game.ActionIntent{Kind: guardiansMoves[words[0]]}, uuid.Nil, true
	}
	if words[0] == "form" && (len(words) == 2 || len(words) == 3) {
		intent = game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: srd521.FormAttackPrefix + words[1]}
		if len(words) == 2 {
			return intent, uuid.Nil, true
		}
		target, err := uuid.Parse(words[2])
		return intent, target, err == nil && target != uuid.Nil
	}
	if words[0] == "familiar" {
		return familiarIntent(words[1:])
	}
	if len(words) > 2 {
		return intent, uuid.Nil, false
	}
	last := ""
	if len(words) == 2 {
		last = words[1]
	}
	switch kind := fightSpells[words[0]]; {
	case kind != "" && (strings.HasPrefix(last, "scroll:") || strings.HasPrefix(last, "item:")):
		_, id, _ := strings.Cut(last, ":")
		item, err := uuid.Parse(id)
		return game.ActionIntent{Kind: kind, ItemID: item}, uuid.Nil, err == nil && item != uuid.Nil
	case kind != "":
		slot, err := strconv.Atoi(last)
		return game.ActionIntent{Kind: kind, SlotLevel: slot}, uuid.Nil, err == nil && slot >= 1 && slot <= 9
	case words[0] == "approach" || words[0] == "retreat":
		target, err := uuid.Parse(last)
		return game.ActionIntent{Kind: guardiansMoves[words[0]]}, target, err == nil && target != uuid.Nil
	case words[0] == "react":
		intent := game.ActionIntent{Kind: combat.EncounterReact, EntryID: last}
		if option, ok := strings.CutPrefix(last, "unarmed"); ok {
			intent.EntryID = srd521.UnarmedDamage + option
		}
		_, unarmed := game.UnarmedReaction(intent)
		return intent, uuid.Nil, unarmed || last == "" || uuid.Validate(last) == nil || strings.HasPrefix(last, srd521.FormAttackPrefix)
	case words[0] == "help":
		target, err := uuid.Parse(last)
		return game.ActionIntent{Kind: combat.EncounterHelp}, target, last == "" || err == nil && target != uuid.Nil
	case words[0] == "boon":
		target, err := uuid.Parse(last)
		return game.ActionIntent{Kind: combat.EncounterGiantBoon}, target, err == nil
	}
	target, err := uuid.Parse(words[0])
	return game.ActionIntent{Kind: combat.EncounterStart, EntryID: last}, target, err == nil && target != uuid.Nil && (last == "" || uuid.Validate(last) == nil)
}

// familiarIntent reads the words after /fight familiar: an order, the command to
// attack, or the attack it makes in place of one of the player's.
func familiarIntent(words []string) (intent game.ActionIntent, target uuid.UUID, ok bool) {
	if len(words) == 0 {
		return intent, uuid.Nil, false
	}
	switch words[0] {
	case "attack":
		intent.Kind = combat.EncounterCommandFamiliar
	case "strike":
		intent.Kind = combat.EncounterFamiliarAttack
	default:
		// An order to help or to stay beside a foe may name it.
		intent.Kind, intent.EntryID = combat.EncounterOrderFamiliar, words[0]
		if srd521.FamiliarStands(words[0]) && len(words) == 2 {
			target, err := uuid.Parse(words[1])
			return intent, target, err == nil && target != uuid.Nil
		}
		return intent, uuid.Nil, len(words) == 1
	}
	intent.EntryID, words = srd521.SummonCommandAttack, words[1:]
	if len(words) > 0 && (words[0] == "necrotic" || words[0] == "radiant") {
		intent.EntryID, words = intent.EntryID+"-"+words[0], words[1:]
	}
	if len(words) == 0 {
		return intent, uuid.Nil, true
	}
	target, err := uuid.Parse(words[0])
	return intent, target, intent.Kind == combat.EncounterFamiliarAttack && len(words) == 1 && err == nil && target != uuid.Nil
}

type fightEngine interface {
	PreviewFight(context.Context, uuid.UUID, game.ActionIntent) (*game.ActionPreview, error)
}

type fightPreparedMsg struct {
	campaign uuid.UUID
	target   uuid.UUID
	p        *game.ActionPreview
	err      error
}

// previewFight reads "/fight ..." and previews what it names.
func (a *App) previewFight(ctx context.Context, campaign uuid.UUID, fields []string) tea.Cmd {
	se, ok := a.engine.(fightEngine)
	intent, target, valid := fightIntent(fields[1:])
	if !ok || !valid {
		a.systemSay(fightUsage)
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		p, err := se.PreviewFight(ctx, campaign, intent)
		return fightPreparedMsg{campaign, target, p, err}
	}
}

// fightPrepared lists the creatures a fight can start with, or holds the
// previewed step for /confirm-fight.
func (a *App) fightPrepared(m fightPreparedMsg) {
	a.turnBusy = false
	if m.err == nil && m.p != nil {
		defer a.sceneAsked(m.p)
	}
	switch {
	case m.err != nil || m.p == nil:
		a.systemSay("Could not preview the fight.")
		return
	case !m.p.Available:
		a.systemSay(m.p.Reason)
		return
	}
	request := &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent}, m.campaign, "fight"}
	label := ""
	boon, form, strike, help := m.p.Intent.Kind == combat.EncounterGiantBoon, m.p.Intent.Kind == combat.EncounterWildShape, m.p.Intent.Kind == combat.EncounterFamiliarAttack, m.p.Intent.Kind == combat.EncounterHelp
	if (m.p.Intent.Kind == combat.EncounterReact || (boon || form || strike || help) && m.target == uuid.Nil) && len(m.p.Targets) == 1 {
		request.TargetID, label = m.p.Targets[0].ID, m.p.Targets[0].Label+": "
	}
	if m.p.Intent.Kind == combat.EncounterStart || (boon || form || strike || help) && request.TargetID == uuid.Nil {
		var known []string
		for _, target := range m.p.Targets {
			if target.ID == m.target {
				if target.UnavailableReason != "" {
					a.systemSay(target.UnavailableReason)
					return
				}
				request.TargetID, label = target.ID, target.Label+": "
			}
			if target.UnavailableReason == "" {
				known = append(known, target.Label+" ("+target.ID.String()+")")
			}
		}
		switch {
		case m.target != uuid.Nil && request.TargetID == uuid.Nil:
			a.systemSay("That target is unavailable.")
			return
		case form && m.target == uuid.Nil:
			a.systemSay("Creatures in its reach: " + strings.Join(known, ", ") + ". Run /fight form ACTION TARGET-ID.")
			return
		case strike && m.target == uuid.Nil:
			a.systemSay("Creatures your familiar can attack: " + strings.Join(known, ", ") + ". Run /fight familiar strike TARGET-ID.")
			return
		case help && m.target == uuid.Nil:
			a.systemSay("Enemies you can distract: " + strings.Join(known, ", ") + ". Run /fight help TARGET-ID.")
			return
		case m.target == uuid.Nil && len(known) == 0:
			a.systemSay("No creature is ready to fight. The campaign owner can rule one with /gm foes.")
			return
		case boon && m.target == uuid.Nil:
			a.systemSay("Creatures you just hit: " + strings.Join(known, ", ") + ". Run /fight boon TARGET-ID.")
			return
		case m.target == uuid.Nil:
			a.systemSay("Creatures ready to fight: " + strings.Join(known, ", ") + ". Run /fight TARGET-ID to roll Initiative.")
			return
		}
	}
	// A step among several foes may name the one it is measured from, and an order to a
	// familiar the one it helps against.
	if kind := m.p.Intent.Kind; (kind == combat.EncounterApproach || kind == combat.EncounterRetreat || kind == combat.EncounterOrderFamiliar) && len(m.p.Targets) > 0 {
		i := slices.IndexFunc(m.p.Targets, func(t game.ActionTarget) bool { return t.ID == m.target })
		switch {
		case i >= 0:
			request.TargetID, label = m.target, m.p.Targets[i].Label+": "
		case m.target != uuid.Nil:
			a.systemSay("That target is unavailable.")
			return
		default:
			known := make([]string, len(m.p.Targets))
			for i, t := range m.p.Targets {
				known[i] = t.Label + " (" + t.ID.String() + ")"
			}
			label = "Your foes: " + strings.Join(known, ", ") + ". "
		}
	}
	a.records.pack = request
	a.systemSay(label + strings.Join(m.p.Options, " ") + " /confirm-fight or /cancel-fight")
}
