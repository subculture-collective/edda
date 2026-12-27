package game

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// WaitingChoice is a choice that the character's last roll left open: what
// happened, and the answers, each an action to preview. The ones of a fight
// hold up everything else the player can do.
type WaitingChoice struct {
	Text    string
	Answers []srd521.ClassAction
	// Dice counts the answers, from the first, that each reroll one damage die.
	// One answer may name up to Most of them together.
	Dice, Most int
}

// Answer is the action that these numbers of the answers, from 1, ask for.
func (w *WaitingChoice) Answer(numbers []int) (srd521.ClassAction, bool) {
	numbers = slices.Compact(slices.Sorted(slices.Values(numbers)))
	if len(numbers) == 0 || numbers[0] < 1 || numbers[len(numbers)-1] > len(w.Answers) {
		return srd521.ClassAction{}, false
	}
	answer := w.Answers[numbers[0]-1]
	if len(numbers) == 1 {
		return answer, true
	}
	if len(numbers) > w.Most || numbers[len(numbers)-1] > w.Dice {
		return srd521.ClassAction{}, false
	}
	for _, n := range numbers[1:] {
		answer.EntryID += "," + strconv.Itoa(n)
	}
	return answer, true
}

// rollAnswers say what each answer to a failed roll does.
var rollAnswers = map[string]string{
	srd521.RollInspiration: "Add your Bardic Inspiration die",
	srd521.RollPeerless:    "Add your Bardic Inspiration die with Peerless Skill",
	srd521.RollTactical:    "Add 1d10 with Tactical Mind",
	srd521.RollOwnLuck:     "Add 1d10 with Dark One’s Own Luck",
	srd521.RollFate:        "Add 2d4 with Improve Fate",
	srd521.RollProwess:     "Hit instead with Peerless Aim",
	srd521.RollLuck:        "Turn the d20 into a 20 with Stroke of Luck",
	srd521.RollHeroic:      "Reroll the d20 with Heroic Inspiration",
	srd521.SeekingDecision: "Reroll the d20 with Seeking Spell (1 Sorcery Point)",
	srd521.SeekingFirst:    "Reroll the first d20 with Seeking Spell (1 Sorcery Point)",
	srd521.SeekingSecond:   "Reroll the second d20 with Seeking Spell (1 Sorcery Point)",
	srd521.RollAccept:      "Accept the failure",
}

// ReadWaitingChoice reads the choice that waits for the character, or nil.
func ReadWaitingChoice(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter) (*WaitingChoice, error) {
	if h, _ := srd521.DecodeHeldSave(pc.Stats); h != nil {
		return &WaitingChoice{Text: h.Failed() + " Nothing it belongs to has applied yet.", Answers: h.Waiting().Choices}, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err == nil {
		w, answers, err := failedSaveAnswers(ctx, database, campaign.ID, pc.ID, pc.Stats, sheet, now)
		if err != nil {
			return nil, err
		}
		if w != nil {
			return &WaitingChoice{Text: fmt.Sprintf("Your %s saving throw failed: total %d against DC %d. No damage has applied yet.", w.Receipt.Ability, w.Receipt.Check.Total, *w.Receipt.DC), Answers: answers}, nil
		}
	}
	if encounter != nil && encounter.Status == "active" {
		if w := encounterChoice(encounter, pc, now); w != nil {
			return w, nil
		}
	}
	for _, w := range rollChoices(pc.Stats) {
		first := w.Answers[0]
		prepared, err := PrepareStoredAction(ctx, database, campaign, pc, ActionIntent{ActorID: pc.ID, Kind: first.Kind, EntryID: first.EntryID}, false)
		if err != nil {
			return nil, err
		}
		if prepared.Preview.Available {
			return w, nil
		}
	}
	return nil, nil
}

// encounterChoice reads the choice that holds up the fight.
func encounterChoice(e *combat.Encounter, pc domain.PlayerCharacter, now int) *WaitingChoice {
	i := slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == pc.ID })
	if i < 0 {
		return nil
	}
	if e.AlertSwap {
		w := &WaitingChoice{Text: fmt.Sprintf("You rolled Initiative %d. Alert lets you swap it with a willing ally before the first turn.", e.Actors[i].Initiative)}
		for _, a := range e.AlertSwapAllies() {
			w.add(combat.EncounterAlertSwap, a.ID.String(), fmt.Sprintf("Swap with %s (%d)", a.Name, a.Initiative))
		}
		w.add(combat.EncounterAlertSwap, combat.AlertKeep, "Keep the rolled order")
		return w
	}
	if s := e.SavageWindowOpen(); s != nil {
		rolls := s.Attack.SavageAttacker.Rolls
		w := &WaitingChoice{Text: fmt.Sprintf("Your %s hit %s (total %d), and Savage Attacker rolled its damage dice twice. No damage has applied yet.", s.Attack.Weapon, encounterActorName(e, s.TargetID), s.Attack.Total)}
		w.add(combat.EncounterDamageChoice, srd521.SavageFirst, "Use the first roll: "+joinFaces(rolls[0].Dice))
		w.add(combat.EncounterDamageChoice, srd521.SavageSecond, "Use the second roll: "+joinFaces(rolls[1].Dice))
		return w
	}
	roll := e.RollWindowOpen()
	if roll == nil {
		return nil
	}
	foe := encounterActorName(e, roll.TargetID)
	if spell := roll.Empowered; spell != nil {
		w := &WaitingChoice{Dice: len(roll.Attack.DamageDice), Most: spell.Limit}
		w.Text = fmt.Sprintf("Your %s hit %s. Empowered Spell can reroll up to %d of its damage dice for 1 Sorcery Point; every new number counts. No damage has applied yet.", roll.Attack.Weapon, foe, spell.Limit)
		for i, face := range roll.Attack.DamageDice {
			w.add(combat.EncounterRollChoice, fmt.Sprintf("%s:%d", srd521.EmpoweredDecision, i+1), fmt.Sprintf("Reroll the d%d that shows %d", spell.Sides, face))
		}
		w.add(combat.EncounterRollChoice, srd521.EmpoweredAccept, "Keep the damage")
		return w
	}
	w := &WaitingChoice{}
	options := roll.Options
	if roll.Seeking == nil {
		// Unreadable stats leave accepting, whose preview says what is wrong.
		options = []string{srd521.RollAccept}
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		facts, unread := RollFacts(pc.Stats, now, e)
		if err == nil && unread == nil {
			options = RollChoiceOptions(sheet, roll, facts)
		}
	}
	switch roll.Action {
	case combat.RollHide:
		w.Text = fmt.Sprintf("Your Hide check failed (total %d). The failure has not applied yet.", roll.Check.Total)
	case combat.RollEscape:
		w.Text = fmt.Sprintf("Your check to escape failed (total %d). The failure has not applied yet.", roll.Check.Total)
	case combat.RollLanding:
		w.Text = fmt.Sprintf("Your check to land on your feet failed (total %d). The failure has not applied yet.", roll.Check.Total)
	case combat.RollSleight:
		w.Text = fmt.Sprintf("Your Sleight of Hand check failed (total %d). The failure has not applied yet.", roll.Check.Total)
	default:
		w.Text = fmt.Sprintf("Your %s attack against %s missed (total %d). Nothing that follows the miss has happened yet.", roll.Attack.Weapon, foe, roll.Attack.Total)
	}
	for _, option := range options {
		w.add(combat.EncounterRollChoice, option, rollAnswers[option])
	}
	return w
}

// rollChoices are the choices the saved stats may hold outside the encounter.
// Their own previews say whether one can still be made.
func rollChoices(stats []byte) []*WaitingChoice {
	var out []*WaitingChoice
	if held, _ := srd521.DecodeHeroicInspiration(stats); held {
		if window, _ := srd521.DecodeHeroicWindow(stats); window != nil {
			w := &WaitingChoice{Text: fmt.Sprintf("You can reroll the d20 you just rolled (%d) with Heroic Inspiration, before anything else happens.", window.Receipt.Dice[0].Value)}
			w.add(srd521.HeroicInspiration, srd521.HeroicUse, "Reroll it and use the new number, even if it is lower")
			w.add(srd521.HeroicInspiration, srd521.HeroicDecline, "Keep the roll")
			out = append(out, w)
		}
	}
	if offer, _ := srd521.DecodeTempHPOffer(stats); offer != nil {
		held := 0
		if pool, _ := srd521.DecodeTempHP(stats); pool != nil {
			held = pool.Amount
		}
		w := &WaitingChoice{Text: fmt.Sprintf("You were given %d Temporary Hit Points while you have %d. They don't add together.", offer.Amount, held)}
		w.add(srd521.TempHPChoice, srd521.TempHPKeep, fmt.Sprintf("Keep your %d", held))
		w.add(srd521.TempHPChoice, srd521.TempHPReplace, fmt.Sprintf("Take the %d new ones instead", offer.Amount))
		out = append(out, w)
	}
	return out
}

func (w *WaitingChoice) add(kind, entry, label string) {
	w.Answers = append(w.Answers, srd521.ClassAction{Kind: kind, EntryID: entry, Label: label})
}

// String lists what waits and the numbered answers.
func (w *WaitingChoice) String() string {
	var b strings.Builder
	b.WriteString(w.Text)
	for i, answer := range w.Answers {
		fmt.Fprintf(&b, "\n%d. %s", i+1, answer.Label)
	}
	return b.String()
}
