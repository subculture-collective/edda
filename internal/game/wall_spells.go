package game

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

const (
	// How a Wall of Stone stands to the creatures it keeps apart.
	wallAround  = "around"
	wallBetween = "between"
)

func init() { cohortEncounterSpells = append(cohortEncounterSpells, srd521.ResilientSphereSpell) }

// WallRecord is whom a wall keeps apart from everybody else, and what is left of
// it.
type WallRecord struct {
	Shut []WallOne `json:"shut"`
	// Around says it closes around them. Any other wall stands between them and the
	// rest.
	Around bool `json:"around,omitempty"`
	// HP is what the section that is being broken has left, or 0 when none is. Open
	// says that one is broken.
	HP   int  `json:"hp,omitempty"`
	Open bool `json:"open,omitempty"`
	// Stays marks a Wall of Stone that its caster concentrated on for the whole
	// duration.
	Stays bool `json:"stays,omitempty"`
	// Free are the creatures that a Prismatic Wall never harms, the caster among them.
	// Gone is how many of its layers are destroyed, and HP then what is left of the
	// next one.
	Free []WallOne `json:"free,omitempty"`
	Gone int       `json:"gone,omitempty"`
}

// WallOne is one creature that a wall keeps apart.
type WallOne struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Character marks a character, and Caster the one who cast the wall.
	Character bool `json:"character,omitempty"`
	Caster    bool `json:"caster,omitempty"`
}

// Holds reports a creature inside a wall that closes around it and is whole.
func (w *WallRecord) Holds(id uuid.UUID) bool {
	return w != nil && w.Around && !w.Open && w.Has(id)
}

// Has reports a creature inside the wall, or on its far side.
func (w *WallRecord) Has(id uuid.UUID) bool {
	return slices.ContainsFunc(w.Shut, func(one WallOne) bool { return one.ID == id })
}

// WallFacts are what the wall of the spell is.
func (m StoryMagic) WallFacts() srd521.WallFacts {
	facts, _ := srd521.WallByID(m.Spell, m.Choice)
	return facts
}

// Sections are the Hit Points of a section of the wall that is being broken.
func (m StoryMagic) Sections() int {
	if m.Wall.HP > 0 {
		return m.Wall.HP
	}
	return m.WallFacts().HP
}

// rolls reports a sphere that its caster is inside.
func (m StoryMagic) rolls() bool {
	return m.Wall != nil && m.WallFacts().Rolls && slices.ContainsFunc(m.Wall.Shut, func(one WallOne) bool { return one.Caster })
}

// Cross moves a creature to the other side of the wall.
func (m *StoryMagic) Cross(one WallOne) {
	wall := *m.Wall
	if wall.Has(one.ID) {
		wall.Shut = slices.DeleteFunc(slices.Clone(wall.Shut), func(w WallOne) bool { return w.ID == one.ID })
	} else {
		wall.Shut = append(slices.Clone(wall.Shut), one)
	}
	m.Wall = &wall
}

// StrikeWall deals damage to one section of the wall. It reports how much that section
// takes, and whether it breaks.
func (m *StoryMagic) StrikeWall(amount int, damage string) (takes int, breaks bool) {
	takes = m.WallFacts().Takes(amount, damage)
	wall := *m.Wall
	if wall.HP = m.Sections() - takes; wall.HP <= 0 {
		wall.HP, wall.Open, breaks = 0, true, true
	}
	m.Wall = &wall
	return takes, breaks
}

// Walls are the walls of live that stand at a location, for a fight there.
func Walls(live []StoryMagic, location *uuid.UUID) []combat.Wall {
	var out []combat.Wall
	for _, m := range live {
		if m.Wall == nil || location == nil || m.Location != *location {
			continue
		}
		w := combat.Wall{CastID: m.Cast, Spell: m.Spell, Label: m.Contract().Label, Choice: m.Choice, Around: m.Wall.Around, HP: m.Wall.HP, Open: m.Wall.Open, DC: m.DC, Slot: m.Slot}
		for _, one := range m.Wall.Shut {
			w.Shut = append(w.Shut, one.ID)
		}
		for _, one := range m.Wall.Free {
			w.Free = append(w.Free, one.ID)
		}
		out = append(out, w)
	}
	return out
}

// Spares reports a creature that a Prismatic Wall never harms.
func (w *WallRecord) Spares(id uuid.UUID) bool {
	return slices.ContainsFunc(w.Free, func(one WallOne) bool { return one.ID == id })
}

// StrikeLayer has damage of a type, or another means, work on the next layer of a
// Prismatic Wall. It reports the layer, whether that does anything to it, and whether
// it is destroyed.
func (m *StoryMagic) StrikeLayer(amount int, damage, means string) (layer srd521.PrismaticLayer, does, breaks bool) {
	left := srd521.PrismaticLeft(m.Wall.Gone)
	if len(left) == 0 {
		return layer, false, false
	}
	layer = left[0]
	if means != "" {
		does, breaks = layer.Means == means, layer.Means == means
	} else if does = layer.Breaks != "" && layer.Breaks == strings.ToLower(damage); does {
		breaks = m.layerHP(layer) <= amount
	}
	if !does {
		return layer, false, false
	}
	wall := *m.Wall
	if wall.HP = m.layerHP(layer) - amount; breaks {
		wall.HP = 0
		wall.Gone++
	}
	m.Wall = &wall
	return layer, true, breaks
}

// layerHP is how much more of its damage destroys the next layer.
func (m StoryMagic) layerHP(layer srd521.PrismaticLayer) int {
	if m.Wall.HP > 0 {
		return m.Wall.HP
	}
	return layer.At
}

// shutNames names whom the wall keeps apart, or is "".
func (w *WallRecord) shutNames() string {
	names := []string{}
	for _, one := range w.Shut {
		names = append(names, one.Name)
	}
	return joinNames(names)
}

// wallNotes say for the player where a wall stands.
func (m StoryMagic) wallNotes() []string {
	if m.Wall == nil {
		return nil
	}
	notes := []string{}
	if m.Wall.Stays {
		notes = append(notes, "stands for good")
	}
	if names := m.Wall.shutNames(); names != "" && m.Wall.Around {
		notes = append(notes, "around "+names)
	} else if names != "" {
		notes = append(notes, "between "+names+" and the others")
	}
	if free := (&WallRecord{Shut: m.Wall.others()}).shutNames(); free != "" {
		notes = append(notes, "harmless to "+free+" too")
	}
	switch {
	case m.WallFacts().Layered && m.Wall.Gone > 0:
		notes = append(notes, "layers left: "+layerNames(m.Wall.Gone))
	case m.WallFacts().Layered:
	case m.Wall.Open:
		notes = append(notes, "a section is broken")
	case m.Wall.HP > 0:
		notes = append(notes, fmt.Sprintf("a section has %d Hit Points left", m.Wall.HP))
	}
	return notes
}

// others are the creatures besides the caster that a Prismatic Wall never harms.
func (w *WallRecord) others() []WallOne {
	return slices.DeleteFunc(slices.Clone(w.Free), func(one WallOne) bool { return one.Caster })
}

// layerNames names the layers left of a Prismatic Wall that lost the first gone.
func layerNames(gone int) string {
	names := []string{}
	for _, l := range srd521.PrismaticLeft(gone) {
		names = append(names, l.Color)
	}
	return joinNames(names)
}

// layersLine tells the storyteller how to play a Prismatic Wall.
func (m StoryMagic) layersLine() string {
	free := "The character passes"
	if others := (&WallRecord{Shut: m.Wall.others()}).shutNames(); others != "" {
		free = "The character and " + others + " pass"
	}
	out := " " + free + " through it and near it without harm."
	left := srd521.PrismaticLeft(m.Wall.Gone)
	if m.Wall.Gone > 0 {
		out += " Layers left, in order: " + layerNames(m.Wall.Gone) + "."
	}
	if len(left) > 0 {
		needs := left[0].Needs()
		if m.Wall.HP > 0 {
			needs = fmt.Sprintf("%d more %s damage", m.Wall.HP, capitalized(left[0].Breaks))
		}
		out += fmt.Sprintf(" The next layer is the %s one (AC %d), and only this destroys it: %s.", left[0].Color, m.WallFacts().AC, needs)
	}
	return out + fmt.Sprintf(" Call %s when that happens, when any other creature goes through the wall, and when one that can see it comes within %d feet of it or stays there.", domain.HarmWallTool, srd521.PrismaticNear)
}

// wallLine tells the storyteller how to play a wall, or is "".
func (m StoryMagic) wallLine() string {
	if m.Wall == nil {
		return ""
	}
	out, facts := "", m.WallFacts()
	if names := m.Wall.shutNames(); names != "" && m.Wall.Around {
		out += " Inside it: " + names + "."
	} else if names != "" {
		out += " On its other side, apart from everybody else: " + names + "."
	}
	if facts.Layered {
		return out + m.layersLine()
	}
	tool, too := domain.HarmWallTool, ""
	if m.Wall.Open {
		too = " too"
	}
	switch {
	case m.Wall.Open && m.Spell == srd521.WallOfIceSpell:
		out += fmt.Sprintf(" A section of it is destroyed, and frigid air hangs there. Call %s when a creature goes through that air.", tool)
	case m.Wall.Open:
		out += fmt.Sprintf(" A section of it is destroyed, and creatures can go through there. Call %s when one does.", tool)
	}
	if facts.HP > 0 {
		out += fmt.Sprintf(" Call %s%s when something damages it: the section that is hit has AC %d and %d Hit Points.", tool, too, facts.AC, m.Sections())
	}
	switch {
	case m.Spell == srd521.ForcecageSpell && !m.Wall.Open:
		out += fmt.Sprintf(" Call %s when a creature tries to leave it by teleportation or travel between planes. Nothing else gets one out.", tool)
	case !facts.Rolls:
		out += fmt.Sprintf(" Call %s when a creature teleports to its other side.", tool)
	}
	if m.Wall.Stays {
		out += " The character concentrated on it for the whole time, so it stands for good, and nothing can dispel it."
	}
	return out
}

// wallsBefore are the caster's walls that can stand before the destination of a
// teleport kept under key. The caster sees that space, so nothing opaque is before
// it, and what a Blink goes through on the Ethereal Plane is no wall of force.
func (b *sceneBuilder) wallsBefore(key string) []SceneOption {
	if key == blinkKey {
		return nil
	}
	unseen := key == doorKey // It can end where the caster doesn't see.
	var out []SceneOption
	for _, m := range StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now) {
		if facts := m.WallFacts(); m.Wall == nil || m.Wall.Open || m.Location != *b.pc.CurrentLocationID || facts.Opaque && !unseen || facts.Rolls {
			continue
		}
		label := m.Contract().Label
		if m.What != "" {
			label += ": “" + m.What + "”"
		}
		out = append(out, SceneOption{ID: m.Cast.String(), Label: label})
	}
	return out
}

// wallRuling is whom a casting of a wall keeps apart.
type wallRuling struct {
	Who []uuid.UUID `json:"who"`
	// Cuts are the creatures whose space a Wall of Ice cuts through.
	Cuts []uuid.UUID `json:"cuts"`
	// Free are those that a Prismatic Wall doesn't harm, besides the caster.
	Free   []uuid.UUID `json:"free,omitempty"`
	Around bool        `json:"around"`
	Pose   string      `json:"pose"`
}

// stands reports an answer about creatures that are still where they were.
func (w wallRuling) stands(location *uuid.UUID, enc *combat.Encounter) bool {
	return w.Pose == ScenePose(location, enc)
}

// prismaticHalf is how far a Prismatic Wall reaches from its middle.
const prismaticHalf = 45

// wallCreatures are the creatures that a wall of spell can keep apart: everybody
// here within its range, the caster among them. A Prismatic Wall reaches farther.
func wallCreatures(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, enc *combat.Encounter, spell srd521.StorySpell, lock bool) ([]WallOne, error) {
	out := []WallOne{}
	if spell.ID == srd521.PrismaticWallSpell {
		spell.RangeFeet += prismaticHalf
	}
	if enc != nil && enc.Status == "active" {
		for _, a := range enc.Actors {
			if a.HP <= 0 && !a.Player || enc.Away(a.ID) {
				continue
			}
			if s := enc.SpaceOf(a.ID); !a.Player && s != nil && s.DistanceFeet != nil && *s.DistanceFeet > spell.RangeFeet {
				continue
			}
			out = append(out, WallOne{ID: a.ID, Name: a.Name, Character: a.Player, Caster: a.ID == pc.ID})
		}
		return out, nil
	}
	found, err := areaCreatures(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range found {
		if t.Kind == "self" || t.Distance <= spell.RangeFeet {
			out = append(out, WallOne{ID: t.ID, Name: t.Name, Character: t.Kind != "creature", Caster: t.ID == pc.ID})
		}
	}
	return out, nil
}

// wallFields are the questions of a wall's casting beyond the player's words. The
// player answers them, and the storyteller says whether the wall can do it.
func (b *sceneBuilder) wallFields(spell srd521.StorySpell, choice string, now *storyRuling) ([]SceneField, error) {
	creatures, err := wallCreatures(b.ctx, b.db, b.campaign, b.pc, b.enc, spell, b.lock)
	if err != nil {
		return nil, err
	}
	who := SceneField{ID: "who", Player: true, Label: "Whom it keeps apart from everybody else", Kind: SceneMany, Optional: true}
	facts, _ := srd521.WallByID(spell.ID, choice)
	if facts.Around {
		who.Label = "Who is inside it"
	}
	for _, c := range creatures {
		label := c.Name
		if c.ID == b.pc.ID {
			label += " (you)"
		}
		who.Options = append(who.Options, SceneOption{ID: c.ID.String(), Label: label})
	}
	if now != nil {
		who.Value = idStrings(now.Wall.Who)
	}
	fields := []SceneField{who}
	switch spell.ID {
	case srd521.WallOfStoneSpell:
		around := SceneField{ID: "around", Player: true, Label: "How it stands to them", Kind: SceneOne, Value: []string{wallBetween}, Options: []SceneOption{
			{ID: wallBetween, Label: "Between them and everybody else"}, {ID: wallAround, Label: "It surrounds them on all sides"}}}
		if now != nil && now.Wall.Around {
			around.Value = []string{wallAround}
		}
		fields = append(fields, around)
	case srd521.WallOfIceSpell:
		cuts := SceneField{ID: "cuts", Player: true, Label: "Whose spaces it cuts through, if any", Kind: SceneMany, Optional: true, Options: slices.Clone(who.Options)}
		if now != nil {
			cuts.Value = idStrings(now.Wall.Cuts)
		}
		fields = append(fields, cuts)
	case srd521.PrismaticWallSpell:
		free := SceneField{ID: "free", Player: true, Label: "Who besides you can pass through it and be near it without harm", Kind: SceneMany, Optional: true}
		free.Options = slices.DeleteFunc(slices.Clone(who.Options), func(o SceneOption) bool { return o.ID == b.pc.ID.String() })
		if now != nil {
			free.Value = idStrings(now.Wall.Free)
		}
		fields = append(fields, free)
	}
	return fields, nil
}

// wallAnswers reads the player's answers to wallFields.
func (b *sceneBuilder) wallAnswers(spell srd521.StorySpell, choice string, v SceneAnswers) wallRuling {
	facts, _ := srd521.WallByID(spell.ID, choice)
	return wallRuling{Who: append([]uuid.UUID{}, v.ids("who")...), Cuts: append([]uuid.UUID{}, v.ids("cuts")...), Free: v.ids("free"), Around: facts.Around || v.one("around") == wallAround, Pose: ScenePose(b.pc.CurrentLocationID, b.enc)}
}

// WallPlan is the wall that a prepared casting makes.
type WallPlan struct {
	Record WallRecord
	// Cuts are the creatures whose space it cuts through.
	Cuts []WallOne
}

// prepareWall checks that the creatures a wall is for are still there. It returns
// why it can't be cast, or "".
func prepareWall(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	ruling, again := plan.Story.Ruling.Wall, "The creatures are no longer where they were. Say again whom the wall keeps apart, and ask the storyteller whether it can."
	if !ruling.stands(pc.CurrentLocationID, enc) {
		return again, nil
	}
	creatures, err := wallCreatures(ctx, database, campaign, pc, enc, plan.Story.Spell, lock)
	if err != nil {
		return "", err
	}
	named := func(ids []uuid.UUID) ([]WallOne, bool) {
		out := []WallOne{}
		for _, id := range ids {
			i := slices.IndexFunc(creatures, func(c WallOne) bool { return c.ID == id })
			if i < 0 {
				return nil, false
			}
			out = append(out, creatures[i])
		}
		return out, true
	}
	shut, here := named(ruling.Who)
	cuts, there := named(ruling.Cuts)
	free, near := named(ruling.Free)
	if !here || !there || !near {
		return again, nil
	}
	record := WallRecord{Shut: shut, Around: ruling.Around}
	if plan.Story.Spell.ID == srd521.PrismaticWallSpell {
		record.Free = append([]WallOne{{ID: pc.ID, Name: pc.Name, Character: true, Caster: true}}, free...)
	}
	plan.Story.Wall = &WallPlan{Record: record, Cuts: cuts}
	return "", nil
}

// wallRules say whom a casting of a wall keeps apart, for the preview.
func (p *StoryPlan) wallRules() string {
	if p.Wall == nil {
		return ""
	}
	out, names := "", p.Wall.Record.shutNames()
	switch {
	case names == "":
		out = " It keeps nobody apart."
	case p.Wall.Record.Around:
		out = " Inside it: " + names + "."
	default:
		out = " It keeps " + names + " apart from everybody else."
	}
	if cuts := (&WallRecord{Shut: p.Wall.Cuts}).shutNames(); cuts != "" {
		out += " It cuts through the space of " + cuts + "."
	}
	if free := (&WallRecord{Shut: p.Wall.Record.others()}).shutNames(); free != "" {
		out += " It doesn't harm " + free + "."
	}
	return out
}

// StoneCast is a Wall of Stone that its caster concentrated on when an action
// began. Done says its time had run out by then.
type StoneCast struct {
	Caster, Cast uuid.UUID
	Until        int
	Done         bool
}

// ReadStone returns the campaign's stone walls that their casters concentrate on.
// It changes nothing: what an action changes before it is confirmed would make its
// preview stale.
func ReadStone(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int) ([]StoneCast, error) {
	casters, err := readMagicWith(ctx, database, campaign, "wall", true)
	if err != nil {
		return nil, err
	}
	var out []StoneCast
	for _, h := range casters {
		for _, m := range h.Magic {
			if c := h.Concentration; m.Wall != nil && !m.Wall.Stays && m.WallFacts().Stays && c != nil && c.ID == m.Cast.String() {
				out = append(out, StoneCast{Caster: h.Caster, Cast: m.Cast, Until: c.ExpiresAt, Done: c.ExpiresAt <= now})
			}
		}
	}
	return out, nil
}

// KeepStone keeps for good the walls of stone whose time ran out by now. A caster
// whose concentration broke before has lost the wall already (DropStone).
func KeepStone(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, stone []StoneCast, now int) error {
	for _, s := range stone {
		if now < s.Until {
			continue
		}
		if err := changeWall(ctx, database, campaign, s.Caster, s.Cast, func(h HeldMagic, m *StoryMagic) bool {
			if c := h.Concentration; m.Wall.Stays || !s.Done && c != nil && c.ID != s.Cast.String() {
				return false
			}
			m.standForGood()
			return true
		}); err != nil {
			return err
		}
	}
	return nil
}

func (m *StoryMagic) standForGood() {
	wall := *m.Wall
	wall.Stays = true
	m.Wall, m.Until = &wall, 0
}

// changeWall changes a character's record of one wall, if it is still there and
// change says so.
func changeWall(ctx context.Context, database statedb.DBTX, campaign, caster, cast uuid.UUID, change func(HeldMagic, *StoryMagic) bool) error {
	casters, err := readMagicWith(ctx, database, campaign, "wall", true)
	if err != nil {
		return err
	}
	for _, h := range casters {
		i := slices.IndexFunc(h.Magic, func(m StoryMagic) bool { return m.Cast == cast && m.Wall != nil })
		if h.Caster == caster && i >= 0 && change(h, &h.Magic[i]) {
			return SaveHeldMagic(ctx, database, campaign, h)
		}
	}
	return nil
}

// DropStone ends the Wall of Stone that a character concentrated on, when that
// concentration broke at now. One whose time had run out by then stays.
func DropStone(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, broke *srd521.Concentration, now int) error {
	if broke == nil || broke.Spell != srd521.WallOfStoneSpell {
		return nil
	}
	h, _, _, err := ReadCasterMagic(ctx, database, campaign, caster)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(h.Magic, func(m StoryMagic) bool { return m.Cast.String() == broke.ID && m.Wall != nil })
	switch {
	case i < 0 || h.Magic[i].Wall.Stays:
		return nil
	case broke.ExpiresAt <= now:
		h.Magic[i].standForGood()
	default:
		h.Magic = slices.Delete(h.Magic, i, i+1)
	}
	return SaveHeldMagic(ctx, database, campaign, h)
}

// LeaveWalls takes creatures that went elsewhere out of the record of every wall and
// barrier.
func LeaveWalls(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, gone ...uuid.UUID) error {
	casters, err := readMagicWith(ctx, database, campaign, "wall", true)
	if err != nil {
		return err
	}
	for _, h := range casters {
		changed := false
		for i := range h.Magic {
			m := &h.Magic[i]
			if m.Wall == nil {
				continue
			}
			for _, one := range slices.Clone(m.Wall.Shut) {
				if slices.Contains(gone, one.ID) {
					m.Cross(one)
					changed = true
				}
			}
		}
		if !changed {
			continue
		}
		if err := SaveHeldMagic(ctx, database, campaign, h); err != nil {
			return err
		}
	}
	// A character can have a wall and a barrier, so these are read after that.
	if casters, err = readMagicWith(ctx, database, campaign, "barrier", true); err != nil {
		return err
	}
	for _, h := range casters {
		if !leaveBarriers(&h, gone) {
			continue
		}
		if err := SaveHeldMagic(ctx, database, campaign, h); err != nil {
			return err
		}
	}
	return nil
}

// SaveWall stores what the fight or the story changed of a character's wall.
func SaveWall(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, wall StoryMagic) error {
	return changeWall(ctx, database, campaign, caster, wall.Cast, func(_ HeldMagic, m *StoryMagic) bool {
		m.Wall = wall.Wall
		return true
	})
}

// Enclosed is the wall in the campaign that closes around a creature and holds it, or
// nil. A creature can walk through a Prismatic Wall, so that one holds nobody.
func Enclosed(ctx context.Context, database statedb.DBTX, campaign, creature uuid.UUID, now int) (*StoryMagic, error) {
	casters, err := readMagicWith(ctx, database, campaign, "wall", false)
	if err != nil {
		return nil, err
	}
	for _, h := range casters {
		for _, m := range h.Magic {
			if m.Wall.Holds(creature) && !m.WallFacts().Layered && m.Live(h.Concentration, now) {
				return &m, nil
			}
		}
	}
	return nil, nil
}

// EnclosedRefusal is why a character inside a wall can't go away on foot, or "".
func EnclosedRefusal(ctx context.Context, database statedb.DBTX, campaign, creature uuid.UUID, now int) (string, error) {
	m, err := Enclosed(ctx, database, campaign, creature, now)
	if err != nil || m == nil {
		return "", err
	}
	return "The " + m.Contract().Label + " holds you.", nil
}

// ReadyWall is a wall, a circle or an Arcane Hand of the character that something in the story changes, with the
// creatures that get to its other side.
type ReadyWall struct {
	Magic     StoryMagic
	Now       int
	Creatures []WardCreature
}

// ReadyWall finds the wall and the creatures that plan names, and checks that what
// the story does with it can happen.
func (s *StoryService) ReadyWall(ctx context.Context, campaign, actor uuid.UUID, plan tools.WallHarm) (*ReadyWall, error) {
	pc, err := s.storyCharacter(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, s.db, campaign)
	if err != nil {
		return nil, fmt.Errorf("read encounter: %w", err)
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, errors.New("a fight is under way, and Edda plays the walls in it")
	}
	now, err := ReadSpellClock(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	live, _, _, err := readStoryMagic(ctx, s.db, campaign, actor, now, true)
	if err != nil {
		return nil, err
	}
	walls := slices.DeleteFunc(live, func(m StoryMagic) bool {
		return m.Wall == nil && m.Hand == nil && (m.Barrier == nil || m.Spell != srd521.MagicCircleSpell)
	})
	if len(walls) == 0 {
		return nil, errors.New("the character has no wall, circle or hand that stands")
	}
	i, err := storyMagicNamed(walls, plan.Spell, plan.Which, domain.HarmWallTool+" can change")
	if err != nil {
		return nil, err
	}
	ready := &ReadyWall{Magic: walls[i], Now: now}
	if ready.Magic.Hand != nil {
		if plan.Damage < 1 {
			return nil, errors.New("the hand can only take damage")
		}
		return ready, nil
	}
	wall, facts := ready.Magic.Wall, ready.Magic.WallFacts()
	label := ready.Magic.Contract().Label
	switch {
	case (plan.Means != "" || plan.Near) && !facts.Layered:
		return nil, fmt.Errorf("only a Prismatic Wall has layers, and only it harms creatures near it. This is the %s", label)
	case plan.Means != "" || facts.Layered && plan.Damage > 0:
		return ready, nil
	case ready.Magic.Barrier != nil && (plan.Damage > 0 || plan.Collapses):
		return nil, fmt.Errorf("nothing damages the %s", label)
	case ready.Magic.Barrier != nil:
	case plan.Damage > 0 && facts.HP == 0:
		return nil, fmt.Errorf("nothing damages the %s", label)
	case plan.Damage > 0:
		return ready, nil
	case plan.Collapses && (ready.Magic.Spell != srd521.WallOfStoneSpell || !wall.Open):
		return nil, errors.New("only a Wall of Stone with a destroyed section can fall down")
	case plan.Collapses:
		return ready, nil
	case facts.Layered:
	case facts.Rolls:
		return nil, fmt.Errorf("nothing gets through the %s, in or out", label)
	case !plan.Teleports && !wall.Open:
		return nil, fmt.Errorf("no section of the %s is destroyed, so a creature gets to its other side only by teleportation or travel between planes", label)
	}
	places := []uuid.UUID{ready.Magic.Location}
	for _, c := range plan.Creatures {
		creature, err := s.wardCreature(ctx, campaign, places, c)
		if err != nil {
			return nil, err
		}
		ready.Creatures = append(ready.Creatures, creature)
	}
	if plan.Character {
		if pc.CurrentLocationID == nil || *pc.CurrentLocationID != ready.Magic.Location {
			return nil, fmt.Errorf("the character isn't at %s, where the %s is", ready.Magic.Place, label)
		}
		ready.Creatures = append(ready.Creatures, WardCreature{ID: pc.ID, Name: pc.Name})
	}
	return ready, nil
}

// lastingWall reports a wall that Dispel Magic can't end now. It ends a Prismatic Wall
// only once nothing but the violet layer is left.
func (m StoryMagic) lastingWall() bool {
	facts := m.WallFacts()
	return facts.Lasts || m.Wall.Stays || facts.Layered && len(srd521.PrismaticLeft(m.Wall.Gone)) > 1
}
