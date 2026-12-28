package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

const (
	// StoryMagicKey holds the caster's lasting story spells.
	StoryMagicKey = "srd521_story_magic"
	// StoryHereKey holds the ones that end when the caster goes elsewhere. Every
	// move to another location removes it.
	StoryHereKey = "srd521_story_here"
	// StoryRoomsKey holds what the caster said of each room Demiplane made.
	StoryRoomsKey = "srd521_story_rooms"

	// StoryRulingKey holds the storyteller's answer about a casting. It can be a secret
	// until the spell is cast.
	StoryRulingKey     = "srd521_story_ruling"
	storyRulingProfile = "story-spell-v1"
	// storyTextMax is the longest text a story spell's form takes.
	storyTextMax = 200
	// storyNewRoom is the option of Demiplane's form that makes a new room.
	storyNewRoom = "new"
	// storyRoomsOffered is how many earlier rooms the form names.
	storyRoomsOffered = 20
)

func init() {
	for _, id := range srd521.StorySpellIDs() {
		spell, _ := srd521.StorySpellByID(id)
		rules := spell.EffectFor("", spell.Level)
		switch id {
		case srd521.CreateDestroyWater:
			rules = "Create or destroy up to 10 gallons of water, or rain or fog in a 30-foot Cube; 10 gallons and 5 feet more for each slot level above 1."
		case srd521.CreationSpell:
			rules += " The Cube grows by 5 feet for each slot level above 5."
		}
		if spell.StoryAsks("") {
			rules += " Say what you want to do, and the storyteller says whether it can be done."
		}
		cohortRules[id] = rules
		if spell.Casting == srd521.CastingAction {
			cohortEncounterSpells = append(cohortEncounterSpells, id)
		}
	}
}

// StoryMagic is one lasting story spell of a character.
type StoryMagic struct {
	Cast   uuid.UUID `json:"cast_id"`
	Spell  string    `json:"spell"`
	Choice string    `json:"choice,omitempty"`
	Slot   int       `json:"slot,omitempty"`
	// What is what the player said of it, and Tells what the storyteller added.
	What  string `json:"what,omitempty"`
	Tells string `json:"tells,omitempty"`
	// Room is the number of Demiplane's room, from 1.
	Room int `json:"room,omitempty"`
	// Location and Place are where it was cast.
	Location uuid.UUID `json:"location_id"`
	Place    string    `json:"place"`
	At       int       `json:"at"`
	// Unheld marks a spell of a potion, which needs none of the Concentration it would
	// otherwise take.
	Unheld bool `json:"unheld,omitempty"`
	// Until is the second it ends, or 0 for one that lasts until dispelled. A
	// concentration spell takes it from the caster's concentration.
	Until int `json:"until,omitempty"`
	// Ready is the second the latest change of the weather or the ground is
	// complete.
	Ready int `json:"ready,omitempty"`
	// Hidden says a Secret Chest is on the Ethereal Plane, Chest which item it is and Load
	// what is in it.
	Hidden bool       `json:"hidden,omitempty"`
	Chest  uuid.UUID  `json:"chest_id,omitzero"`
	Load   *ChestLoad `json:"load,omitempty"`
	// To is where a way that the spell opened leads: a linked plant, a Gate or a
	// Teleportation Circle. Plane is the plane a Gate was opened on. exit is where it
	// leads from where the character is now, or nil when the way isn't there.
	To    *TripPlace `json:"to,omitempty"`
	Plane string     `json:"plane,omitempty"`
	exit  *TripPlace
	// Ethereal are the creatures Etherealness holds on the Ethereal Plane, the
	// caster among them.
	Ethereal []EtherealOne `json:"ethereal,omitempty"`
	// Wind are the creatures that a Wind Walk holds, the caster among them. What it does
	// to each is kept on the creature (srd521.WindWalk).
	Wind []EtherealOne `json:"wind,omitempty"`
	// Astral are the creatures whose astral forms an Astral Projection has out, the caster
	// among them until their own is over. Where its body is stands on each creature
	// (srd521.AstralForm).
	Astral []EtherealOne `json:"astral,omitempty"`
	// Held are the creatures a held spell has a grip on, DC the save against it
	// and Order what they do on their turns in a fight.
	Held  []HeldOne `json:"held,omitempty"`
	DC    int       `json:"dc,omitempty"`
	Order string    `json:"order,omitempty"`
	// Dream is whose dreams a Dream enters.
	Dream *DreamRecord `json:"dream,omitempty"`
	// Ward is what a ward on a place keeps besides.
	Ward *WardRecord `json:"ward,omitempty"`
	// Wall is whom a wall keeps apart.
	Wall *WallRecord `json:"wall,omitempty"`
	// Barrier is whom a barrier stops and who is inside.
	Barrier *BarrierRecord `json:"barrier,omitempty"`
	// Hand is what an Arcane Hand has left.
	Hand *HandRecord `json:"hand,omitempty"`
	// Lift is what Levitate holds up in the air.
	Lift *LiftRecord `json:"lift,omitempty"`
	// Clone is whom a Clone duplicates.
	Clone *CloneRecord `json:"clone,omitempty"`
	// Shape is whom Animal Shapes holds.
	Shape *ShapeRecord `json:"shape,omitempty"`
	// Servant is whom Planar Binding or Simulacrum gives the caster.
	Servant *ServantRecord `json:"servant,omitempty"`
	// Jar is where the souls of a Magic Jar are.
	Jar *JarRecord `json:"jar,omitempty"`
	// Told is what a told spell keeps besides (told_spells.go).
	Told *ToldRecord `json:"told,omitempty"`
}

// Contract is the spell's contract.
func (m StoryMagic) Contract() srd521.StorySpell {
	spell, _ := srd521.LastingSpellByID(m.Spell)
	if m.Unheld {
		spell.Seconds, spell.Concentration = max(spell.Seconds, spell.Concentration), 0
	}
	return spell
}

// Exit is where the way that the spell opened leads from where the character is, or nil.
func (m StoryMagic) Exit() *TripPlace { return m.exit }

// leads is where the way that the spell opened leads from a location, or nil. A Gate goes
// both ways.
func (m StoryMagic) leads(from *uuid.UUID) *TripPlace {
	switch {
	case m.To == nil || from == nil:
		return nil
	case *from == m.Location:
		return m.To
	case (m.Spell == srd521.GateSpell || m.Contract().Open) && *from == m.To.ID:
		return &TripPlace{ID: m.Location, Name: m.Place, Plane: srd521.PlaneName(m.Plane)}
	}
	return nil
}

// Ended reports a Secret Chest whose spell is over. Nobody knows until the
// caster reaches for the chest.
func (m StoryMagic) Ended(now int) bool { return m.Until > 0 && now >= m.Until }

// left is how long it lasts, in words, or "" where the caster can't know.
func (m StoryMagic) left(now int) string {
	if m.Until <= now || m.Spell == srd521.SecretChestSpell || m.Spell == srd521.PowerWordStunSpell {
		return ""
	}
	return srd521.TimeLeft(m.Until - now)
}

// label names it for the player.
func (m StoryMagic) label(now int) string {
	out, notes := m.Contract().Label, []string{}
	if left := m.left(now); left != "" {
		notes = append(notes, left+" left")
	}
	if m.Hidden {
		notes = append(notes, "on the Ethereal Plane")
	}
	if now < m.Ready {
		notes = append(notes, "the change is complete in "+srd521.TimeLeft(m.Ready-now))
	}
	notes = slices.Concat(notes, m.wardNotes(now), m.wallNotes(), m.barrierNotes(), m.directedNotes(), m.handNotes(), m.liftNotes(), m.cloneNotes(now), m.servantNotes(), m.jarNotes(), m.toldNotes(now))
	if len(notes) > 0 {
		out += " (" + strings.Join(notes, "; ") + ")"
	}
	if m.What != "" {
		out += ": " + m.What
	}
	if to := cmp.Or(m.exit, m.To); to != nil {
		out += " (to " + to.Name + ")"
	}
	if on := cmp.Or(m.heldNames(), m.shapedNames()); on != "" {
		out += ", on " + on
	}
	if with := m.company(); with != "" {
		out += ", with " + with
	}
	return out + m.dreamLabel(now)
}

// uses are what the caster can do with the spell while it lasts.
func (m StoryMagic) uses(now int) []srd521.SpellChoice {
	return slices.DeleteFunc(m.Contract().Uses(m.Hidden), func(c srd521.SpellChoice) bool {
		switch c.ID {
		case srd521.StoryEnterDream:
			return m.Dream == nil || m.Dream.Asleep(now)
		case srd521.StoryStep, srd521.StorySend:
			return m.exit == nil
		case srd521.StorySpring:
			return len(m.FightSprings(now)) == 0
		case srd521.StoryGround:
			return m.ground() == nil
		case srd521.StoryEnd:
			return m.permanent()
		case srd521.StoryFold:
			// The cloth lies where it was unfolded.
			return m.exit == nil || m.To == nil || m.exit.ID != m.To.ID
		case srd521.StoryRoll:
			return !m.rolls()
		case srd521.StoryWake, srd521.StoryGather:
			return c.ID != m.Clone.use()
		case srd521.StoryOrder:
			return m.Servant == nil || !m.Servant.here
		case srd521.StoryRepair:
			return m.Servant.missing() == 0
		case srd521.StoryBargain:
			return !m.free() || !m.Servant.here
		}
		if m.Jar != nil {
			return !m.Jar.uses(c.ID)
		}
		return !m.lifts(c.ID)
	})
}

// company names whom Etherealness, Wind Walk or Astral Projection holds besides its caster,
// or "".
func (m StoryMagic) company() string {
	names := []string{}
	for _, one := range slices.Concat(m.Ethereal, m.Wind, m.Astral) {
		if !one.Caster {
			names = append(names, one.Name)
		}
	}
	return joinNames(names)
}

// line tells the storyteller about it, as what the character has.
func (m StoryMagic) line(now int, here bool) string {
	if m.Clone != nil && m.Clone.Left != nil {
		return m.oldBody()
	}
	if m.Servant != nil {
		return m.servantLine(now)
	}
	if m.Jar != nil {
		return m.jarLine()
	}
	spell := m.Contract()
	out := "has cast " + spell.Label
	if spell.Open {
		out = "has laid open the " + spell.Label
	}
	if srd521.IsToldItem(m.Spell) {
		out = "has used the " + srd521.PowerItemName(m.Spell) + ": " + spell.Label
	}
	if m.Spell == srd521.LightningSpheresID {
		out = "has made lightning spheres with a Ring of Shooting Stars"
	}
	if m.Spell == srd521.BeadOfForceID {
		out = "has made a " + spell.Label + " with a Bead of Force"
	}
	if left := m.left(now); left != "" {
		out += ", which lasts " + left + " more"
	}
	if m.Spell == srd521.EtherealnessSpell && !slices.ContainsFunc(m.Ethereal, func(o EtherealOne) bool { return o.Caster }) {
		return out + ". The character has left the Ethereal Plane since. The spell still holds " + m.company() + " there"
	}
	if !here {
		out += ", at " + m.Place + " and not where the character is now"
	}
	if m.What != "" {
		out += ": “" + m.What + "”"
	}
	if m.To != nil {
		out += ", which leads to " + m.To.Name
	}
	if m.exit != nil && m.exit.ID == m.Location {
		out += ". The character is on that side of the portal now, and can go back through it to " + m.Place
	}
	if on := cmp.Or(m.heldNames(), m.shapedNames()); on != "" && m.Ward == nil {
		out += ". It " + map[bool]string{true: "still affects ", false: "holds "}[srd521.IsAfterEffect(m.Spell)] + on
	}
	if m.Tells != "" {
		out += ". " + m.TellsLabel() + ": “" + m.Tells + "”"
	}
	if now < m.Ready {
		out += ". That change is complete only in " + srd521.TimeLeft(m.Ready-now)
	}
	out += ". " + storyEffect(spell, m.Choice, m.Slot, "the character")
	switch {
	case m.Hidden:
		out += " The chest is on the Ethereal Plane now."
	case m.Spell == srd521.SecretChestSpell:
		out += " The chest is in this world now."
	case m.Spell == srd521.CreationSpell:
		out += " It is already there: don't give it as an item."
	case m.Spell == srd521.EtherealnessSpell && m.company() != "":
		out += " With the character on the Ethereal Plane: " + m.company() + "."
	}
	out += m.wardLine(now) + m.wallLine() + m.barrierLine() + m.handLine() + m.liftLine() + m.cloneLine(now) + m.toldLine(now)
	return strings.TrimSuffix(out, ".")
}

// StoryMagicOn are the live story spells of a character whose stored stats
// these are, in the order they were cast.
func StoryMagicOn(stats []byte, location *uuid.UUID, now int) []StoryMagic {
	var stored struct {
		Build *struct {
			Casting *struct {
				Concentration *srd521.Concentration `json:"concentration"`
			} `json:"casting"`
		} `json:"srd521"`
		Magic []StoryMagic `json:"srd521_story_magic"`
		Here  []StoryMagic `json:"srd521_story_here"`
	}
	if json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	var held *srd521.Concentration
	if stored.Build != nil && stored.Build.Casting != nil {
		held = stored.Build.Casting.Concentration
	}
	var out []StoryMagic
	for _, m := range append(stored.Magic, stored.Here...) {
		_, ok := srd521.LastingSpellByID(m.Spell)
		spell := m.Contract()
		m.Held = slices.DeleteFunc(m.Held, func(one HeldOne) bool { return m.Freed(one, now) })
		if !ok || !spell.Lasts() || m.At > now || srd521.IsHeldSpell(m.Spell) && len(m.Held) == 0 || spell.Ward && (m.Ward == nil || !m.settledWard(now)) || spell.Serves && m.Servant == nil {
			continue
		}
		switch {
		case spell.Wall && m.Wall == nil, spell.Barrier && m.Barrier == nil, m.Spell == srd521.ArcaneHandSpell && (m.Hand == nil || m.Hand.HP < 1), m.Spell == srd521.LevitateSpell && m.Lift == nil, spell.Stays && m.Clone == nil,
			m.Spell == srd521.AnimalShapesSpell && (m.Shape == nil || len(m.Shape.Ones) == 0), m.Spell == srd521.WindWalkSpell && len(m.Wind) == 0, m.Spell == srd521.AstralProjectionSpell && len(m.Astral) == 0, m.Spell == srd521.MagicJarSpell && m.Jar == nil:
			continue
		case m.permanent(), spell.Stays:
		case spell.Concentration > 0:
			if held == nil || held.ID != m.Cast.String() || held.Spell != m.Spell || held.StartedAt > now {
				continue
			}
			if m.Until = held.ExpiresAt; held.ExpiresAt > now {
				break
			}
			if !m.WallFacts().Stays {
				continue
			}
			m.standForGood()
		case m.Hidden:
		case m.Spell == srd521.BlinkSpell && now == m.Until:
			// The turn on which its caster last comes back.
		case m.Until == 0 && !spell.Endless() && !m.permanent() && !m.free(), m.Ended(now):
			continue
		}
		if spell.Here && (location == nil || *location != m.Location) {
			continue
		}
		m.exit = m.leads(location)
		out = append(out, m)
	}
	// What works through another spell ends with it.
	live := map[string]bool{}
	for _, m := range out {
		live[m.Spell] = true
	}
	return slices.DeleteFunc(out, func(m StoryMagic) bool {
		return m.Contract().Unmet(func(id string) bool { return live[id] }) != ""
	})
}

// storyRuling is what the player wants of one casting, and whether the
// storyteller says it can be done.
type storyRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Spell    string    `json:"spell"`
	Choice   string    `json:"choice"`
	// Slot is the slot level the answer holds for, or 0 for any.
	Slot int `json:"slot"`
	// Room is the earlier room a Demiplane opens, or 0 for a new one.
	Room     int    `json:"room"`
	What     string `json:"what"`
	Possible bool   `json:"possible"`
	Why      string `json:"why"`
	Tells    string `json:"tells"`
	// Ward is what the player decides of a ward besides.
	Ward wardRuling `json:"ward,omitzero"`
	// Wall is whom a wall keeps apart.
	Wall *wallRuling `json:"wall,omitempty"`
	// Barrier is whom a Magic Circle stops and who is inside.
	Barrier *barrierRuling `json:"barrier,omitempty"`
	// Lift is what a lift spell moves.
	Lift *liftRuling `json:"lift,omitempty"`
	// Clone is whom a Clone duplicates, or which clone a later use is about.
	Clone *cloneRuling `json:"clone,omitempty"`
	// Shape is which creature takes which shape.
	Shape *shapeRuling `json:"shape,omitempty"`
	// Servant is which creature a casting binds or copies, or what a servant is told.
	Servant *servantRuling `json:"servant,omitempty"`
	// Wish is what a wish's own question settled.
	Wish *wishRuling `json:"wish,omitempty"`
	// Told is what a told spell settles besides.
	Told *ToldRuling `json:"told,omitempty"`
}

// storyChoice is the choice a ruling is about: a free casting is a casting.
func storyChoice(choice string) string {
	if srd521.FreeCast(choice) {
		return ""
	}
	return choice
}

// rulingChoice is the choice that a ruling about this spell names.
func rulingChoice(spell srd521.StorySpell, choice string) string {
	if spell.Told {
		return srd521.CastChoice(choice)
	}
	return storyChoice(choice)
}

// storySlot is the slot level a ruling is about.
func storySlot(spell srd521.StorySpell, slot int) int {
	if !spell.Scales() {
		return 0
	}
	return max(spell.Level, slot)
}

// readStoryRuling reads the answer about this casting where the caster is, or
// nil.
func readStoryRuling(stats []byte, location *uuid.UUID, spell srd521.StorySpell, choice string, slot int) *storyRuling {
	var stored map[string]json.RawMessage
	var r storyRuling
	fields := []string{"profile", "location_id", "spell", "choice", "slot", "room", "what", "possible", "why", "tells"}
	if spell.Ward {
		fields = append(fields, "ward")
	}
	if spell.Wall {
		fields = append(fields, "wall")
	}
	if spell.Barrier {
		fields = append(fields, "barrier")
	}
	if spell.Lift {
		fields = append(fields, "lift")
	}
	if spell.Stays {
		fields = append(fields, "clone")
	}
	if spell.Shape {
		fields = append(fields, "shape")
	}
	if spell.Serves {
		fields = append(fields, "servant")
	}
	if spell.ID == srd521.WishSpell {
		fields = append(fields, "wish")
	}
	if spell.Told {
		fields = append(fields, "told")
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[StoryRulingKey], fields...) || json.Unmarshal(stored[StoryRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != storyRulingProfile || r.Location != *location || r.Spell != spell.ID || r.Choice != rulingChoice(spell, choice) || r.Slot != storySlot(spell, slot) ||
		r.What == "" && (!spell.Told || !spell.Looks(r.Choice)) || r.Room < 0 || r.Room > len(storyRooms(stats)) || r.Possible && (spell.TellsFor(r.Choice) != "") != (r.Tells != "") || spell.Ward && !r.Ward.valid(spell, r.Choice, max(spell.Level, slot)) ||
		spell.Shape && (r.Shape == nil || len(r.Shape.Ones) == 0) || spell.Serves && r.Servant == nil || spell.ID == srd521.WishSpell && !r.Wish.valid(r.Choice, r.Possible) ||
		spell.Told && !r.Told.valid(spell, r.Choice, r.Possible) {
		return nil
	}
	return &r
}

// storyRooms are what the caster said of each of their Demiplane rooms.
func storyRooms(stats []byte) []string {
	var stored struct {
		Rooms []string `json:"srd521_story_rooms"`
	}
	_ = json.Unmarshal(stats, &stored)
	return stored.Rooms
}

// story is the form of a story spell that needs the player's words and the
// storyteller's answer, or nil.
func (b *sceneBuilder) story(s SceneSubject) (*SceneForm, error) {
	choice := storyChoice(s.Choice)
	spell, ok := srd521.AskedSpellByID(s.Spell, choice)
	if !ok || !spell.StoryAsks(choice) || spell.ChoiceRequired() && choice == "" {
		return nil, nil
	}
	if spell.Wall || spell.Barrier || spell.Lift && !(spell.ID == srd521.LevitateSpell && srd521.StoryAgain(choice)) || spell.ID == srd521.WishSpell && choice == srd521.WishRedoOther {
		if company, err := b.companyFirst(); company != nil || err != nil {
			return company, err
		}
	}
	slot := storySlot(spell, s.SlotLevel)
	var clone SceneField
	if spell.Stays {
		var err error
		if clone, err = b.cloneField(choice); err != nil || len(clone.Options) == 0 {
			return nil, err
		}
	}
	read := func(stats []byte) *storyRuling {
		r := readStoryRuling(stats, b.pc.CurrentLocationID, spell, choice, slot)
		if r != nil && (spell.Wall && !r.Wall.stands(b.pc.CurrentLocationID, b.enc) || spell.Barrier && !r.Barrier.stands(b.pc.CurrentLocationID, b.enc) || spell.Lift && !r.Lift.stands(b.pc.CurrentLocationID, b.enc) || !r.houndStands(b.enc) || choice == srd521.WishRedoOther && !r.Wish.Redo.stands(b.enc, b.now) || spell.Stays && !clone.offers(r.Clone.Of.String())) {
			return nil
		}
		return r
	}
	now := read(b.pc.Stats)
	what := SceneField{ID: "what", Player: true, Label: spell.AsksFor(choice), Kind: SceneText, Max: storyTextMax}
	if spell.Ward {
		what.Max = wardTextMax
	}
	if srd521.WaterAgain(choice) != "" || spell.ID == srd521.LevitateSpell && srd521.StoryAgain(choice) {
		what.Value = b.saidOf(spell.ID)
	}
	possible := SceneField{ID: "possible", about: "what", Label: spell.CheckFor(choice, max(spell.Level, s.SlotLevel)), Kind: SceneOne, Options: []SceneOption{{ID: yes, Label: "Yes"}, {ID: no, Label: "No"}}}
	if spell.Wall {
		possible.Label = spell.WallCheck(choice)
	}
	why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	tells := SceneField{ID: "tells", about: "what", When: &SceneWhen{Field: "possible", Option: yes}, Label: spell.Tells, Kind: SceneText, Max: storyTextMax}
	room := SceneField{ID: "room", Player: true, Label: "The room the door leads to", Kind: SceneOne, Options: []SceneOption{{ID: storyNewRoom, Label: "A new, empty room"}}, Value: []string{storyNewRoom}}
	rooms := storyRooms(b.pc.Stats)
	for i := max(0, len(rooms)-storyRoomsOffered); i < len(rooms); i++ {
		room.Options = append(room.Options, SceneOption{ID: strconv.Itoa(i + 1), Label: fmt.Sprintf("Room %d", i+1), Detail: rooms[i]})
	}
	if now != nil {
		what.Value, possible.Value = []string{now.What}, []string{no}
		if now.Possible {
			possible.Value = []string{yes}
		}
		if now.Why != "" {
			why.Value = []string{now.Why}
		}
		if now.Room > 0 {
			room.Value = []string{strconv.Itoa(now.Room)}
		}
	}
	form := &SceneForm{Title: "What you do with " + spell.Label, Help: storyEffect(spell, choice, max(spell.Level, s.SlotLevel), "your character"), Fields: []SceneField{what, possible, why}}
	if spell.ID == srd521.FabricateSpell {
		form.Help += " " + b.artisan()
	}
	if spell.Tells != "" {
		form.Fields = append(form.Fields, tells)
	}
	if spell.ID == srd521.WishSpell {
		own, err := b.wishFields(choice, now)
		if err != nil {
			return nil, err
		}
		if own[0].Player {
			form.Fields, own = slices.Insert(form.Fields, 1, own[0]), own[1:]
		}
		form.Fields = append(form.Fields, own...)
	}
	if spell.Room {
		form.Fields = slices.Insert(form.Fields, 0, room)
	}
	if spell.Ward {
		own, err := b.wardFields(spell, choice, max(spell.Level, s.SlotLevel), now)
		if err != nil {
			return nil, err
		}
		form.Fields = slices.Insert(form.Fields, 0, own...)
		if spell.Ground {
			there, err := b.overlaps(spell)
			if err != nil {
				return nil, err
			}
			form.Help += there
		}
		form.own = func(v SceneAnswers) error {
			if spell.ID == srd521.PrivateSanctumSpell && len(v["secures"]) == 0 {
				return errors.New("Choose at least one way to secure the area.")
			}
			if spell.ID == srd521.GlyphSpell && choice == srd521.StoredGlyph {
				return checkStored(v)
			}
			if spell.Ground {
				return checkGround(spell, choice, groundAnswers(v))
			}
			return nil
		}
	}
	if spell.Wall {
		own, err := b.wallFields(spell, choice, now)
		if err != nil {
			return nil, err
		}
		form.Fields = slices.Insert(form.Fields, 1, own...)
	}
	if spell.Barrier {
		own, err := b.barrierFields(spell, choice, now)
		if err != nil {
			return nil, err
		}
		form.Fields = slices.Insert(form.Fields, 1, own...)
	}
	if spell.Lift {
		own, err := b.liftFields(spell, choice, now)
		if err != nil {
			return nil, err
		}
		form.Fields = slices.Insert(form.Fields, 1, own...)
		if b.fighting() {
			form.Help += " To move a creature in this fight, choose one of the other options."
		}
	}
	if spell.Stays {
		if now != nil {
			clone.Value = []string{now.Clone.Of.String()}
		}
		form.Fields = slices.Insert(form.Fields, 0, clone)
	}
	b.settle(form, StoryRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		earlier, _ := strconv.Atoi(v.one("room"))
		r := storyRuling{Profile: storyRulingProfile, Location: *b.pc.CurrentLocationID, Spell: spell.ID, Choice: choice, Slot: slot, Room: earlier,
			What: v.one("what"), Possible: v.one("possible") == yes, Why: v.one("why"), Tells: v.one("tells")}
		if spell.Ward {
			if err := form.own(v); err != nil {
				return nil, err
			}
			r.Ward = wardAnswers(spell, v)
		}
		if spell.Wall {
			wall := b.wallAnswers(spell, choice, v)
			r.Wall = &wall
		}
		if spell.Barrier {
			r.Barrier = b.barrierAnswers(v)
		}
		if spell.Lift {
			var err error
			if r.Lift, err = b.liftAnswers(spell, v); err != nil {
				return nil, err
			}
		}
		if spell.Stays {
			of, err := uuid.Parse(v.one("of"))
			if err != nil {
				return nil, err
			}
			r.Clone = &cloneRuling{Of: of}
		}
		if spell.ID == srd521.WishSpell {
			var err error
			if r.Wish, err = b.wishAnswers(choice, v); err != nil {
				return nil, err
			}
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		ruling.Text = "The GM ruled that " + spell.Label + " can do this: “" + v.one("what") + "”."
		if v.one("possible") == no {
			ruling.Text = "The GM ruled that " + spell.Label + " can't do this: “" + v.one("what") + "”. " + sentence(v.one("why"))
		}
		return ruling, nil
	}
	// A no is an answer, and the player can ask again with something else.
	form.Needed = now == nil || !now.Possible
	return form, nil
}

// artisan says which Artisan's Tools the caster is proficient with.
func (b *sceneBuilder) artisan() string {
	var stored struct {
		Creation struct {
			Tool string `json:"tool"`
		} `json:"srd521_creation"`
	}
	if json.Unmarshal(b.pc.Stats, &stored) != nil || stored.Creation.Tool == "" {
		return "Your character's sheet names no tool proficiency."
	}
	return "Your character is proficient with " + stored.Creation.Tool + "."
}

// storyEffect is what a casting does, with who the caster is called.
func storyEffect(spell srd521.StorySpell, choice string, slot int, who string) string {
	return strings.NewReplacer("the caster", who, "The caster", capitalized(who)).Replace(spell.EffectFor(choice, slot))
}

// sentence ends text with a period.
func sentence(text string) string {
	if text == "" || strings.ContainsAny(text[len(text)-1:], ".!?") {
		return text
	}
	return text + "."
}

// StoryPlan is what a prepared story spell, or a later use of one, reads.
type StoryPlan struct {
	Spell srd521.StorySpell `json:"-"`
	// Ruling is the storyteller's answer, for a spell that asks one.
	Ruling *storyRuling
	// Live are the caster's live story spells, and Place where they are now.
	Live         []StoryMagic
	Place, Plane string
	// Replica is the second component of Secret Chest or Clone, and HeldMaterial what the spell that
	// a Contingency holds consumes.
	Replica, HeldMaterial *CohortMaterial
	Rooms                 []string
	// Load is what goes into a Secret Chest.
	Load *ChestLoad
	// Trip is where a travel spell goes, and Landing where a Tree Stride ends in
	// a fight.
	Trip    *TripPlan
	Landing *Teleport
	// Return is where a caster who ends Etherealness comes back.
	Return *etherealReturn
	// Dream is whose dreams a casting of Dream enters, or a live one enters now,
	// and Said what the messenger says there.
	Dream *DreamRecord
	Said  string
	// Spring is what sets off a ward in a fight.
	Spring *WardSpring
	// There is who stands on the ground of each Forbiddance or Hallow in a fight, and on
	// their names.
	There []GroundStand
	on    []string
	// Terrain is whom the terrain of a Mirage Arcane slows or stops in a fight, and walks
	// how the preview says it.
	Terrain *combat.Mirage
	walks   string
	// Wall is the wall that a casting makes.
	Wall *WallPlan
	// Barrier is the barrier that a casting makes.
	Barrier *BarrierRecord
	// Posts are where the player can send a Faithful Hound in a fight.
	Posts []HoundPost
	// Lift is what a use of a lift spell does.
	Lift *LiftPlan
	// Clone is the clone that a casting makes or a later use is about.
	Clone *CloneRecord
	// Shapes is the shape that each creature gets.
	Shapes *ShapePlan
	// Servant is what a casting of Planar Binding or Simulacrum makes, or a later use does.
	Servant *ServantPlan
	// Astral is what a casting of Astral Projection uses up.
	Astral *AstralPlan
	// Told is what a told spell reads besides.
	Told *ToldPlan
}

// rules says what a casting or a later use does, for its preview.
func (p *StoryPlan) rules(choice string, slot int, metamagic *CohortMetamagic) string {
	if p.Lift != nil {
		return p.liftRules(metamagic != nil && metamagic.Plan.ExtendsSpell(p.Spell.ID))
	}
	switch choice {
	case srd521.StoryEnd:
		if p.Spell.ID == srd521.PlanarAllySpell {
			return "Your ally goes back to its home plane at once. It keeps what you paid it. It takes no action."
		}
		return "End it now. It takes no action." + p.Return.rules()
	case srd521.StoryFold:
		return "As a Magic action you take hold of the edges of the cloth and fold it up. The portal closes, and you have the cloth again."
	case srd521.StoryHome:
		return "As a Magic action you dismiss the spell. Everybody it holds is back in their own body, where that lies. In a fight, the fight is over for you."
	case srd521.StoryBlinkBack:
		return "You are back from the Ethereal Plane. Choose a free space that you can see within 10 feet of the one you left, before you do anything else this turn."
	case srd521.StoryCommand:
		return "As a Bonus Action you command your servant to move up to 15 feet and interact with an object. Say in the story what it does."
	case srd521.StoryRecall:
		return "As a Magic action you touch the replica, and the chest appears in an unoccupied space on the ground within 5 feet of you. What you put in it from your inventory is back there."
	case srd521.StoryHide:
		return "As a Magic action you touch the chest and the replica, and the chest goes back to the Ethereal Plane." + p.Load.rules()
	case srd521.StoryWeather:
		return "Change the weather again. It takes 1d4 times 10 minutes to change, and no action."
	case srd521.StoryArea:
		return "Reshape another area. It takes 10 minutes to change, and no action."
	case srd521.StoryStep:
		out := "Step into the plant and out of the one it is linked with. It takes 5 feet of movement."
		switch p.Spell.ID {
		case srd521.WellOfManyWorldsID:
			out = "Go through the portal. You are at once on the other side, in the nearest unoccupied space. It takes only movement. The cloth stays where it lies."
		case srd521.GateSpell:
			out = "Go through the front of the portal. You are at once on the other plane, in the nearest unoccupied space. It takes only movement."
		case srd521.TeleportCircleSpell:
			out = "Step into the circle. You are at once within 5 feet of the circle it leads to, or in the nearest unoccupied space. It takes 5 feet of movement."
		}
		return out + p.journey()
	case srd521.StorySend:
		return "Others go through, and you stay where you are. It takes none of your actions. The storyteller says who of them goes." + p.journey()
	case srd521.StoryStride:
		out := "Enter a living tree at least your size, within 5 feet of you, and come out of another of the same kind within 500 feet. It takes 10 feet of movement, once on each of your turns."
		if p.Ruling != nil && p.Ruling.Possible {
			out += " You said: “" + p.Ruling.What + "”."
		}
		return out
	case srd521.StoryEnterDream:
		return "The messenger enters the dreams of the creature they wait for. It takes no action."
	case srd521.StorySpring:
		return p.springRules()
	case srd521.StoryGround:
		return p.groundRules()
	case srd521.StoryTerrain:
		return p.mirageRules()
	case srd521.FoesNotice:
		return "The storyteller says what each enemy makes of it. They act on that on their next turns. It takes no action."
	case srd521.StoryRoll:
		return "As an action you push against the sphere's wall and roll it. Until your turn ends, you move in it at up to half your Speed."
	case srd521.StoryHound:
		return "As a Magic action you send your hound up to 30 feet. It bites one enemy within 5 feet of it at the start of each of your turns."
	case srd521.StoryImage:
		return "As a Magic action you move your image up to 60 feet and have it gesture, speak and behave as you like. Say in the story what it does."
	case srd521.StoryWake, srd521.StoryGather:
		return p.Spell.EffectFor(choice, slot) + p.cloneRules(choice) + " It takes no action."
	case srd521.StoryShift:
		return p.shapeRules()
	case srd521.StoryOrder, srd521.StoryRepair, srd521.StoryBargain:
		return p.Spell.EffectFor(choice, slot) + p.servantRules(choice) + " It takes no action."
	}
	if srd521.JarUse(choice) {
		return p.jarRules(choice)
	}
	if p.Spell.Told {
		return p.toldRules(choice, slot, metamagic)
	}
	spell := p.Spell
	extended := metamagic != nil && metamagic.Plan.ExtendsSpell(spell.ID)
	out := spell.EffectFor(choice, max(spell.Level, slot))
	switch span := spell.Span(choice, slot, extended); {
	case spell.ID == srd521.AwakenSpell:
	case spell.Concentration > 0:
		out += " It lasts up to " + srd521.TimeLeft(span) + " while you concentrate."
	case span > 0:
		out += " It lasts " + srd521.TimeLeft(span) + "."
	case spell.Dispelled:
		out += " It lasts until dispelled."
	}
	if p.Ruling != nil && p.Ruling.Possible {
		out += " You said: “" + p.Ruling.What + "”." + p.wishNote()
	}
	return out + p.Load.rules() + p.journey() + p.Astral.rules() + p.dreamRules() + p.wardRules() + p.wallRules() + p.barrierRules() + p.cloneRules(choice) + p.servantRules(choice)
}

// journey says where a travel spell goes, or "" for any other.
func (p *StoryPlan) journey() string {
	if p.Trip == nil {
		return ""
	}
	return p.Trip.rules()
}

// storyMaterials are the priced components of the story spells.
var storyMaterials = map[string]struct {
	id, label string
	gp        int
}{
	srd521.ArcaneLockSpell:    {srd521.GoldDustID, "gold dust", srd521.ArcaneLockDustMinGP},
	srd521.SequesterSpell:     {srd521.GemDustID, "gem dust", srd521.SequesterDustMinGP},
	srd521.MagnificentMansion: {srd521.MiniatureDoorID, "a miniature door", srd521.MansionDoorMinGP},
	srd521.AwakenSpell:        {srd521.AgateID, "an agate", srd521.AwakenAgateMinGP},
	srd521.FindThePathSpell:   {srd521.DivinationToolsID, "divination tools", srd521.FindPathToolsMinGP},
	srd521.SecretChestSpell:   {srd521.RareChestID, "a rare chest", srd521.SecretChestMinGP},
	srd521.GlyphSpell:         {srd521.RestorationDustID, "diamond dust", srd521.GlyphDustMinGP},
	srd521.SymbolSpell:        {srd521.RestorationDustID, "diamond dust", srd521.SymbolDustMinGP},
	srd521.GuardsWardsSpell:   {srd521.SilverRodID, "a silver rod", srd521.SilverRodMinGP},
	srd521.ForbiddanceSpell:   {srd521.RubyDustID, "ruby dust", srd521.ForbiddanceDustMinGP},
	srd521.HallowSpell:        {srd521.IncenseID, "incense", srd521.HallowIncenseMinGP},
	srd521.ForcecageSpell:     {srd521.RubyDustID, "ruby dust", srd521.ForcecageDustMinGP},
	srd521.MagicCircleSpell:   {srd521.SilverPowderID, "powdered silver", srd521.SilverPowderMinGP},
	srd521.ProjectImageSpell:  {srd521.SelfStatuetteID, "a statuette of yourself", srd521.ProjectImageStatuette},
	srd521.ContingencySpell:   {srd521.SelfStatuetteID, "a statuette of yourself", srd521.ContingencyStatuette},
	srd521.CloneSpell:         {srd521.RevivifyDiamondID, "a diamond", srd521.CloneDiamondMinGP},
	srd521.ShapechangeSpell:   {srd521.JadeCircletID, "a jade circlet", srd521.JadeCircletMinGP},
	srd521.PlanarBindingSpell: {srd521.BindingJewelID, "a jewel", srd521.BindingJewelMinGP},
	srd521.SimulacrumSpell:    {srd521.RubyDustID, "powdered ruby", srd521.SimulacrumDustGP},
	srd521.GateSpell:          {srd521.RevivifyDiamondID, "a diamond", srd521.GateDiamondMinGP},
	srd521.MagicJarSpell:      {srd521.SoulGemID, "a gem, crystal or reliquary", srd521.SoulGemMinGP},

	srd521.MagicMouthSpell:         {srd521.MagicMouthJadeID, "jade dust", srd521.MagicMouthJadeGP},
	srd521.ProgrammedIllusionSpell: {srd521.MagicMouthJadeID, "jade dust", srd521.ProgrammedIllusionJadeGP},
	srd521.LegendLoreSpell:         {srd521.IncenseID, "incense", srd521.LegendLoreIncenseGP},
}

// prepareStory prepares a casting of a story spell, or a later use of a live
// one. It returns why that can't be done, or "".
func prepareStory(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, slot, now int, lock bool) (string, error) {
	spell, ok := srd521.AskedSpellByID(plan.Spell.ID, storyChoice(plan.Choice))
	if !ok || pc.CurrentLocationID == nil {
		return plan.Spell.Label + " needs a current location.", nil
	}
	story := &StoryPlan{Spell: plan.Item.casting().Told(spell), Live: StoryMagicOn(pc.Stats, pc.CurrentLocationID, now), Rooms: storyRooms(pc.Stats)}
	plan.Story = story
	if err := database.QueryRow(ctx, `SELECT name,COALESCE(properties->>'`+srd521.PlaneKey+`','') FROM locations WHERE id=$1 AND campaign_id=$2`, *pc.CurrentLocationID, campaign.ID).Scan(&story.Place, &story.Plane); err != nil {
		return "", fmt.Errorf("read the location: %w", err)
	}
	if spell.Lift {
		return prepareLift(ctx, database, campaign, pc, plan, self, slot, now, lock)
	}
	if spell.Told && !srd521.StoryUse(plan.Choice) {
		return prepareTold(ctx, database, campaign, pc, plan, self, slot, now, lock)
	}
	if srd521.StoryUse(plan.Choice) {
		conditions, err := casterConditions(ctx, database, campaign, pc)
		if err != nil {
			return "", err
		}
		if conditions.IsIncapacitated() && spell.ID != srd521.DreamSpell && !ofItself(spell.ID+":"+plan.Choice) {
			return "You can't do that while Incapacitated.", nil
		}
		if err := settleStory(ctx, database, campaign.ID, pc, story.Live, now); err != nil {
			return "", err
		}
		waits := 0
		for _, m := range story.Live {
			if m.Spell != spell.ID || !slices.ContainsFunc(m.uses(now), func(c srd521.SpellChoice) bool { return c.ID == plan.Choice }) {
				continue
			}
			if srd521.StoryAgain(plan.Choice) && now < m.Ready {
				waits = m.Ready - now
				continue
			}
			plan.Targets = append(plan.Targets, CohortTarget{ID: m.Cast, Kind: "effect", Name: m.label(now)})
		}
		switch {
		case waits > 0:
			return "Your last change is complete in " + srd521.TimeLeft(waits) + ". You can change it again then.", nil
		case len(plan.Targets) == 0:
			return "No " + spell.Label + " of yours is there for that.", nil
		}
		if blocked, err := prepareEtherealUse(ctx, database, campaign, pc, plan); blocked != "" || err != nil {
			return blocked, err
		}
	} else {
		plan.Targets = []CohortTarget{self}
		if srd521.GoesEthereal(spell.ID) && !srd521.BordersEthereal(story.Plane) {
			return "The Ethereal Plane doesn't border the " + srd521.PlaneName(story.Plane) + ", where you are. Cast here, the spell would end at once.", nil
		}
		if blocked, err := prepareStoryMaterials(ctx, database, campaign, pc, plan, lock); blocked != "" || err != nil {
			return blocked, err
		}
	}
	if plan.Choice == srd521.FoesNotice {
		return prepareNotice(ctx, database, campaign, pc, plan)
	}
	if spell.ID == srd521.MagicJarSpell {
		return prepareJar(ctx, database, campaign, pc, plan, self, now, lock)
	}
	if trip, ok := spell.Trip(storyChoice(plan.Choice), max(spell.Level, slot)); ok {
		if spell.ID == srd521.AstralProjectionSpell {
			return prepareAstral(ctx, database, campaign, pc, plan, trip, now, lock)
		}
		blocked, err := prepareTrip(ctx, database, campaign, pc, plan, trip, lock)
		if srd521.StoryUse(plan.Choice) && story.Trip != nil && len(plan.Targets) == 1 {
			for _, m := range story.Live {
				if m.Cast == plan.Targets[0].ID {
					story.Trip.To = m.exit
				}
			}
		}
		return blocked, err
	}
	if spell.ID == srd521.DreamSpell {
		return prepareDream(ctx, database, campaign, pc, plan, now, lock)
	}
	if plan.Choice == srd521.StorySpring {
		return prepareSpring(ctx, database, campaign, pc, plan, now)
	}
	if plan.Choice == srd521.StoryGround {
		return prepareGround(ctx, database, campaign, pc, plan, self)
	}
	if plan.Choice == srd521.StoryTerrain {
		return prepareMirage(ctx, database, campaign, pc, plan, self)
	}
	if plan.Choice == srd521.StoryHound {
		return prepareHound(ctx, database, campaign, plan)
	}
	if spell.ID == srd521.SecretChestSpell && plan.Choice != srd521.StoryRecall {
		return prepareChest(ctx, database, campaign, pc, plan, lock)
	}
	if !spell.StoryAsks(plan.Choice) {
		if spell.ID == srd521.PlanarAllySpell {
			return waitsForPeace(ctx, database, campaign.ID)
		}
		if spell.Barrier && !srd521.StoryUse(plan.Choice) {
			return prepareBarrier(ctx, database, campaign, pc, plan, lock)
		}
		return "", nil
	}
	story.Ruling = readStoryRuling(pc.Stats, pc.CurrentLocationID, spell, plan.Choice, slot)
	if spell.ID == srd521.TruePolymorphSpell {
		return prepareTruePolymorph(ctx, database, campaign, pc, plan, self, now, lock)
	}
	if spell.Shape {
		return prepareShapes(ctx, database, campaign, pc, plan, self, lock)
	}
	if spell.Serves {
		return prepareService(ctx, database, campaign, pc, plan, lock)
	}
	if spell.Ward {
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return "", err
		}
		blocked := ""
		switch {
		case spell.ID == srd521.GlyphSpell && plan.Choice == srd521.StoredGlyph:
			blocked, err = prepareSpellGlyph(ctx, database, campaign, pc, plan, sheet, slot, lock)
		case spell.ID == srd521.ContingencySpell:
			blocked, err = prepareContingency(ctx, database, campaign, pc, plan, sheet, lock)
		}
		if blocked != "" || err != nil {
			return blocked, err
		}
		if story.Ruling != nil && spell.ID == srd521.FaithfulHoundSpell {
			enc, err := ReadEncounter(ctx, database, campaign.ID)
			if err != nil {
				return "", err
			}
			if !story.Ruling.houndStands(enc) {
				story.Ruling = nil
			}
		}
	}
	if spell.Stays {
		if blocked, err := prepareClone(ctx, database, campaign, pc, plan, lock); blocked != "" || err != nil {
			return blocked, err
		}
	}
	if spell.Wall || spell.Barrier {
		// Its form asks whom it keeps apart, or who is inside.
		looksForCreatures(ctx)
	}
	if story.Ruling == nil {
		return "Say what you want to do with " + spell.Label + ", and ask the storyteller whether it can be done.", nil
	}
	if !story.Ruling.Possible {
		return "The storyteller says that can't be done: " + sentence(story.Ruling.Why), nil
	}
	if spell.Wall {
		return prepareWall(ctx, database, campaign, pc, plan, lock)
	}
	if spell.Barrier {
		return prepareBarrier(ctx, database, campaign, pc, plan, lock)
	}
	if plan.Choice == srd521.StoryStride {
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil || enc == nil || enc.Status != "active" {
			return "", err
		}
		if story.Landing, _ = readLanding(pc.Stats, pc.CurrentLocationID, strideKey, strideFeet); story.Landing.FeetFrom(enc) == nil {
			return "The storyteller has to say how far the tree you come out of is from each creature in the fight.", nil
		}
	}
	return "", nil
}

func prepareStoryMaterials(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	spell := plan.Story.Spell
	if spell.ID == srd521.SecretChestSpell && slices.ContainsFunc(plan.Story.Live, func(m StoryMagic) bool { return m.Spell == spell.ID && m.Hidden }) {
		return "Call your chest back first: a new casting would leave it on the Ethereal Plane for good.", nil
	}
	need, ok := storyMaterials[spell.ID]
	switch {
	case plan.Item != nil && plan.Item.Casting.GP > 0:
		return plan.readSupplies(ctx, database, campaign.ID, pc.ID, lock)
	case spell.ID == srd521.ClairvoyanceSpell && srd521.CastChoice(plan.Choice) == srd521.ClairvoyanceHearing:
		need.id, need.label, need.gp = srd521.ClairvoyanceHornID, "a jeweled horn", srd521.ClairvoyanceFocusGP
	case spell.ID == srd521.ClairvoyanceSpell:
		need.id, need.label, need.gp = srd521.ClairvoyanceEyeID, "a glass eye", srd521.ClairvoyanceFocusGP
	case spell.ID == srd521.IllusoryScriptSpell:
		return plan.readInk(ctx, database, campaign.ID, pc.ID, lock)
	case spell.ID == srd521.DetectThoughtsSpell:
		return plan.readCopper(ctx, database, campaign.ID, pc.ID, lock)
	case spell.ID == srd521.ScryingSpell:
		gear, err := readGear(ctx, database, campaign.ID, pc.ID, lock)
		if plan.Material = plan.scryingFocus(gear); err != nil || plan.Material != nil {
			return "", err
		}
		return noScryingFocus, nil
	case !ok:
		return "", nil
	}
	missing := func(label string, gp int) string {
		return fmt.Sprintf("%s needs %s you own recorded at %d GP or more.", spell.Label, label, gp)
	}
	var err error
	if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, need.id, need.gp, lock); err != nil {
		return "", err
	}
	if !plan.Material.Worth(need.gp) {
		return missing(need.label, need.gp), nil
	}
	second := need
	switch spell.ID {
	case srd521.LegendLoreSpell:
		return plan.readIvory(ctx, database, campaign.ID, pc.ID, lock)
	case srd521.SecretChestSpell:
		second.id, second.label, second.gp = srd521.ChestReplicaID, "a Tiny replica of the chest", srd521.SecretChestReplicaGP
	case srd521.CloneSpell:
		second.id, second.label, second.gp = srd521.SealableVesselID, "a sealable vessel", srd521.CloneVesselMinGP
	default:
		return "", nil
	}
	if plan.Story.Replica, err = plan.costly(ctx, database, campaign.ID, pc.ID, second.id, second.gp, lock); err != nil {
		return "", err
	}
	if !plan.Story.Replica.Worth(second.gp) {
		return missing(second.label, second.gp), nil
	}
	return "", nil
}

// spendStoryUse pays for a later use of a live story spell in a fight. None of
// them casts a spell.
func spendStoryUse(encounter *combat.Encounter, actor uuid.UUID, plan *CohortPlan) error {
	choice := plan.Choice
	switch choice {
	case srd521.StoryCommand:
		return encounter.Spend(actor, srd521.ConsumableUse)
	case srd521.StoryRecall, srd521.StoryHide, srd521.StoryHound, srd521.StoryImage, srd521.StoryShift, srd521.StoryToJar, srd521.StoryHome, srd521.StoryFold:
		return encounter.Spend(actor, srd521.SpellCast)
	case srd521.StoryStep:
		return encounter.SpendPassage(actor, plan.passage(), false)
	case srd521.StoryStride:
		return encounter.SpendPassage(actor, srd521.TreeStrideMovement, true)
	case srd521.StoryRoll:
		return encounter.RollSphere(actor)
	}
	if _, _, lifts := srd521.LiftChoice(choice); srd521.WaterAgain(choice) != "" || lifts && choice != srd521.FloatRise {
		return encounter.Spend(actor, srd521.SpellCast)
	}
	if encounter.Active().ID != actor || encounter.Active().IsIncapacitated() {
		return errors.New("command refused: you change or end your spells on your turn, while you are not Incapacitated")
	}
	return nil
}

// passage is how many feet of movement it takes to go through what a spell opened.
func (p *CohortPlan) passage() int {
	if p.Story != nil && p.Story.Trip != nil && p.Story.Trip.Steps > 0 {
		return p.Story.Trip.Steps
	}
	return srd521.PlantStepMovement
}

// readStoryMagic reads a character's live story spells.
func readStoryMagic(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, lock bool) (live []StoryMagic, location *uuid.UUID, stats []byte, err error) {
	query := `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	if err := database.QueryRow(ctx, query, actor, campaign).Scan(&stats, &location); err != nil {
		return nil, nil, nil, fmt.Errorf("read the character's story spells: %w", err)
	}
	return StoryMagicOn(stats, location, now), location, stats, nil
}

// storyMagicLines tell the storyteller what the character's story spells do. One
// that lasts until dispelled matters where it is.
func storyMagicLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	live, location, stats, err := readStoryMagic(ctx, database, campaign, actor, now, false)
	if err != nil {
		return nil, err
	}
	if err := settleStory(ctx, database, campaign, domain.PlayerCharacter{ID: actor, Stats: stats, CurrentLocationID: location}, live, now); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range live {
		// What Astral Projection does, astralLines say.
		if m.Servant != nil && !m.Servant.read || m.Astral != nil {
			continue
		}
		// The disk, the servant, the steed, the chest and the sense of the way go
		// where the character goes.
		here := location != nil && *location == m.Location || len(m.Held) > 0 && m.Spell != srd521.ImprisonmentSpell && m.Ward == nil || m.follows() || m.Lift != nil && m.Lift.Self || m.Servant != nil
		// What ends an Imprisonment can happen anywhere.
		if !here && (m.Contract().Endless() || m.permanent()) && len(m.Held) == 0 {
			continue
		}
		out = append(out, m.line(now, here)+m.dreamLine(now, actor))
	}
	if sanctuary := readSanctuary(stats); sanctuary != nil {
		out = append(out, "has a sanctuary for Word of Recall at "+sanctuary.Name)
	}
	bound, err := boundLines(ctx, database, campaign, actor, now)
	if err != nil {
		return nil, err
	}
	nightmares, err := nightmareLines(ctx, database, campaign, actor, now)
	return slices.Concat(out, bound, nightmares), err
}

// storyFollows are the story spells that stay with the caster.
var storyFollows = []string{srd521.AntilifeShellSpell, srd521.AntimagicFieldSpell, srd521.WindWalkSpell, srd521.FloatingDiskSpell, srd521.UnseenServantSpell, srd521.PhantomSteedSpell, srd521.SecretChestSpell, srd521.CreationSpell, srd521.AwakenSpell, srd521.FindThePathSpell, srd521.ControlWeatherSpell, srd521.TreeStrideSpell, srd521.BlinkSpell, srd521.EtherealnessSpell, srd521.DreamSpell, srd521.ProjectImageSpell, srd521.TelekinesisSpell, srd521.ContingencySpell, srd521.ShapechangeSpell, srd521.AnimalShapesSpell, srd521.TruePolymorphSpell, srd521.MagicJarSpell, srd521.AstralProjectionSpell, srd521.DisguiseSelfSpell, srd521.SeemingSpell, srd521.DancingLightsSpell, srd521.MageHandSpell, srd521.LocateObjectSpell, srd521.LocateCreatureSpell,
	srd521.ScryingSpell, srd521.MagicAuraSpell, srd521.DetectMagicID, srd521.DetectThoughtsSpell, srd521.DetectEvilGoodSpell, srd521.DetectPoisonSpell,
	srd521.SensorThoughts, srd521.SensorSuggestion}

// follows reports one that stays with the caster wherever they go.
func (m StoryMagic) follows() bool {
	return slices.Contains(storyFollows, m.Spell) || m.Contract().Follows
}

// projectStoryMagic lists a character's live story spells on the sheet, with
// what they can still do.
func projectStoryMagic(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, now int) error {
	uses, order := map[string][]srd521.SpellChoice{}, []string{}
	fight := func() (bool, error) {
		encounter, err := ReadEncounter(ctx, database, campaign)
		return encounter != nil && encounter.Status == "active", err
	}
	live := StoryMagicOn(pc.Stats, pc.CurrentLocationID, now)
	if err := settleStory(ctx, database, campaign, pc, live, now); err != nil {
		return err
	}
	for _, m := range live {
		spell := m.Contract()
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: spell.ID, Label: m.label(now), SourceID: srd521.SourceID(spell.ID)})
		if m.Barrier != nil && len(m.Barrier.Quells) > 0 {
			sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: spell.ID + "-suppresses", Label: "Suppressed until the " + spell.Label + " ends: " + joinNames(m.Barrier.Quells), SourceID: srd521.SourceID(spell.ID)})
		}
		if _, seen := uses[spell.ID]; !seen {
			order = append(order, spell.ID)
		}
		for _, use := range m.uses(now) {
			if use.ID == srd521.StorySpring || use.ID == srd521.StoryGround || use.ID == srd521.StoryTerrain {
				// Outside a fight the storyteller says what sets it off, and who is there.
				if !m.wardedAt(pc.CurrentLocationID) {
					continue
				}
				if fighting, err := fight(); err != nil {
					return err
				} else if !fighting {
					continue
				}
			}
			if use.ID == srd521.FoesNotice {
				if encounter, err := ReadEncounter(ctx, database, campaign); err != nil {
					return err
				} else if !m.illusionAt(pc.CurrentLocationID) || len(m.fooled(encounter)) == 0 {
					continue
				}
			}
			if spell.Stays || spell.Serves && (use.ID != srd521.StoryEnd || spell.ID == srd521.PlanarAllySpell) {
				if fighting, err := fight(); err != nil {
					return err
				} else if fighting {
					continue
				}
			}
			if m.Jar != nil && use.ID != srd521.StoryToJar {
				if fighting, err := fight(); err != nil {
					return err
				} else if fighting {
					continue
				}
			}
			if spell.Lift {
				if fighting, err := fight(); err != nil {
					return err
				} else if !m.liftPlays(use.ID, fighting) {
					continue
				}
			}
			if !slices.Contains(uses[spell.ID], use) {
				uses[spell.ID] = append(uses[spell.ID], use)
			}
		}
	}
	for _, id := range order {
		srd521.ProjectStoryUse(sheet, id, uses[id])
	}
	if sanctuary := readSanctuary(pc.Stats); sanctuary != nil {
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: RecallKey, Label: "Word of Recall takes you to " + sanctuary.Name, SourceID: srd521.SourceID(srd521.WordOfRecallSpell)})
	}
	return nil
}

// SaveStoryMagic stores a character's live story spells and drops the rest.
func SaveStoryMagic(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, live []StoryMagic) error {
	lasting, here := []StoryMagic{}, []StoryMagic{}
	for _, m := range live {
		if m.Contract().Here {
			here = append(here, m)
		} else {
			lasting = append(lasting, m)
		}
	}
	return errors.Join(saveMagic(ctx, database, campaign, actor, StoryMagicKey, lasting), saveMagic(ctx, database, campaign, actor, StoryHereKey, here))
}

// AddStoryMagic adds a lasting effect to the character's live ones, at the place where it
// was cast.
func AddStoryMagic(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, m StoryMagic) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, actor, now, true)
	if err != nil {
		return err
	}
	if m.Place, _, err = CircleLocation(ctx, database, campaign, m.Location, false); err != nil {
		return err
	}
	return SaveStoryMagic(ctx, database, campaign, actor, append(live, m))
}

// ForgetStoryRuling drops the answer about a casting once it has been used, so that the
// next one is asked about anew.
func ForgetStoryRuling(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) error {
	_, err := database.Exec(ctx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actor, campaign, StoryRulingKey)
	return err
}

func saveMagic(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, key string, value []StoryMagic) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	change, args := `stats-$3::text`, []any{actor, campaign, key}
	if len(value) > 0 {
		change, args = `jsonb_set(stats,ARRAY[$3::text],$4::jsonb)`, append(args, raw)
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=`+change+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, args...); err != nil {
		return fmt.Errorf("save the character's story spells: %w", err)
	}
	return nil
}

// LoseChest takes away the chest that a Secret Chest left on the Ethereal Plane.
func LoseChest(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, m StoryMagic) error {
	if !m.Hidden || m.Chest == uuid.Nil {
		return nil
	}
	if _, err := database.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0`, m.Chest, campaign, actor); err != nil {
		return fmt.Errorf("lose the chest: %w", err)
	}
	return nil
}

// endStoryMagic ends the spell at i among a character's live story spells.
func endStoryMagic(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, live []StoryMagic, i int) error {
	ended := live[i]
	if ended.Jar != nil {
		_, err := endStoryJar(ctx, database, campaign, actor, live, i)
		return err
	}
	if ended.Contract().Concentration > 0 {
		if err := EndCast(ctx, database, campaign, actor, ended.Cast); err != nil {
			return err
		}
	}
	if err := RecordCharmOver(ctx, database, campaign, actor, ended, ended.Held, 0); err != nil {
		return err
	}
	if err := LoseChest(ctx, database, campaign, actor, ended); err != nil {
		return err
	}
	if err := EndTrance(ctx, database, campaign, ended); err != nil {
		return err
	}
	if err := EndHolds(ctx, database, campaign, ended, ended.Held); err != nil {
		return err
	}
	if err := SendHome(ctx, database, campaign, ended); err != nil {
		return err
	}
	if ended.Wind != nil {
		if err := endWindWalkNow(ctx, database, campaign, ended.Cast.String()); err != nil {
			return err
		}
	}
	return SaveStoryMagic(ctx, database, campaign, actor, slices.Delete(live, i, i+1))
}

// storyMagicNamed is the one of live that spell and which name. can says what the
// tool that asks does with the ones there are.
func storyMagicNamed(live []StoryMagic, spell, which, can string) (int, error) {
	names, found := []string{}, []int{}
	for i, m := range live {
		label := m.Contract().Label
		if !slices.Contains(names, label) {
			names = append(names, label)
		}
		if strings.EqualFold(label, spell) {
			found = append(found, i)
		}
	}
	if len(found) == 0 {
		return 0, fmt.Errorf("the character has no %q working; %s %s", spell, can, strings.Join(names, ", "))
	}
	if len(found) > 1 {
		said := []string{}
		tells := func(m StoryMagic) string {
			about := m.What + " " + m.heldNames()
			if m.Clone != nil && m.Clone.Left == nil {
				about = m.Clone.Name + ": " + m.What
			}
			if m.Servant != nil {
				about = m.Servant.Name + ": " + m.What
			}
			return strings.TrimSpace(about)
		}
		same := slices.DeleteFunc(slices.Clone(found), func(i int) bool {
			said = append(said, "“"+tells(live[i])+"”")
			return which == "" || !strings.Contains(strings.ToLower(tells(live[i])), strings.ToLower(which))
		})
		// Two servants are the same to the story.
		if named := slices.ContainsFunc(found, func(i int) bool { return tells(live[i]) != "" }); named && len(same) != 1 {
			return 0, fmt.Errorf("the character has cast %s %d times; say in which one of them you mean: %s", spell, len(found), strings.Join(said, ", "))
		} else if named {
			found = same
		}
	}
	return found[0], nil
}

// EndMagic ends a lasting story spell of the character that the story broke.
func (s *StoryService) EndMagic(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd) (map[string]any, error) {
	if _, err := s.storyCharacter(ctx, campaign, actor); err != nil {
		return nil, err
	}
	now, err := ReadSpellClock(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	live, at, _, err := readStoryMagic(ctx, s.db, campaign, actor, now, true)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(strings.TrimSpace(end.Spell), srd521.AstralProjectionLabel) {
		return s.endAstral(ctx, campaign, actor, at, end, now)
	}
	if out, err := s.endLastingShape(ctx, campaign, actor, end, live, now); out != nil || err != nil {
		return out, err
	}
	if out, err := s.clearPlants(ctx, campaign, actor, end, at); out != nil || err != nil {
		return out, err
	}
	if out, err := s.liftGeas(ctx, campaign, actor, end, now); out != nil || err != nil {
		return out, err
	}
	if out, err := s.liftCurse(ctx, campaign, actor, end); out != nil || err != nil {
		return out, err
	}
	if out, err := s.destroyBody(ctx, campaign, actor, end); out != nil || err != nil {
		return out, err
	}
	if out, err := s.endStanding(ctx, campaign, actor, end, at, live, now); out != nil || err != nil {
		return out, err
	}
	if len(live) == 0 {
		return nil, errors.New("the character has no lasting spell for the story to end")
	}
	found, err := storyMagicNamed(live, end.Spell, end.Which, "end_magic can end")
	if err != nil {
		return nil, err
	}
	ended := live[found]
	if ended.Jar != nil {
		return s.endJar(ctx, campaign, actor, end, live, found)
	}
	if ended.Contract().Open {
		if err := FoldWell(ctx, s.db, campaign, actor); err != nil {
			return nil, err
		}
	}
	shapes := ended.Contract().Shape || ended.Servant != nil
	steed := ended.Spell == srd521.PhantomSteedSpell
	if len(ended.Held) > 0 || ended.Wall != nil || shapes || steed || ended.Wind != nil {
		encounter, err := ReadEncounter(ctx, s.db, campaign)
		if err != nil {
			return nil, err
		}
		if InFight(encounter, ended.Cast) || (ended.Wall != nil || shapes || steed || ended.Wind != nil) && encounter != nil && encounter.Status == "active" {
			return nil, fmt.Errorf("the fight's own rules decide when %s ends", end.Spell)
		}
	}
	if ended.Ward != nil {
		what := ""
		take := func(m *StoryMagic) ([]HeldOne, bool) { return nil, false }
		if part := ended.wardNamed(end.Which); part != "" {
			what = strings.ToLower(wardPartNames[part])
			take = func(m *StoryMagic) ([]HeldOne, bool) { return m.endWardPart(part) }
		}
		if j := slices.IndexFunc(ended.Held, func(one HeldOne) bool { return strings.EqualFold(one.Name, end.Which) }); j >= 0 {
			one := ended.Held[j]
			what = "its hold on " + one.Name
			take = func(m *StoryMagic) ([]HeldOne, bool) { return m.freed(one.ID, one.Part), false }
		}
		if what != "" {
			return map[string]any{"name": ended.Contract().Label, "reason": end.Reason, "what": what}, endWardSome(ctx, s.db, campaign, actor, live, found, take)
		}
	}
	if ended.Shape != nil {
		if j := slices.IndexFunc(ended.Shape.Ones, func(one ShapedOne) bool { return strings.EqualFold(one.Name, end.Which) }); j >= 0 {
			one := ended.Shape.Ones[j]
			if err := db.ReleasePolymorph(ctx, s.db, campaign, one.ID); err != nil {
				return nil, err
			}
			_, err := db.SettlePolymorphs(ctx, s.db, campaign, now)
			return map[string]any{"name": ended.Contract().Label, "reason": end.Reason, "what": "its hold on " + one.Name}, err
		}
	}
	if j := slices.IndexFunc(ended.Wind, func(one EtherealOne) bool { return strings.EqualFold(one.Name, end.Which) }); j >= 0 {
		return map[string]any{"name": ended.Contract().Label, "reason": end.Reason, "what": "its hold on " + ended.Wind[j].Name}, LeaveWindWalk(ctx, s.db, campaign, actor, ended.Cast.String(), ended.Wind[j].ID, now)
	}
	if one := live[found].releaseHeld(end.Which); one != nil {
		if err := RecordCharmOver(ctx, s.db, campaign, actor, ended, []HeldOne{*one}, 0); err != nil {
			return nil, err
		}
		if err := EndHolds(ctx, s.db, campaign, ended, []HeldOne{*one}); err != nil {
			return nil, err
		}
		if len(live[found].Held) == 0 {
			live = slices.Delete(live, found, found+1)
		}
		if err := SaveStoryMagic(ctx, s.db, campaign, actor, live); err != nil {
			return nil, err
		}
		return map[string]any{"name": ended.Contract().Label, "reason": end.Reason, "what": "its hold on " + one.Name}, nil
	}
	if err := endStoryMagic(ctx, s.db, campaign, actor, live, found); err != nil {
		return nil, err
	}
	if shapes {
		if _, err := db.SettlePolymorphs(ctx, s.db, campaign, now); err != nil {
			return nil, err
		}
	}
	if steed {
		// It fades for a minute.
		if _, err := db.SettleFleeting(ctx, s.db, campaign, now); err != nil {
			return nil, err
		}
	}
	out := map[string]any{"name": ended.Contract().Label, "reason": end.Reason}
	if ended.What != "" {
		out["what"] = ended.What
	}
	return out, nil
}
