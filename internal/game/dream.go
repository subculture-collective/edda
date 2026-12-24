package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	dreamRulingKey     = "srd521_dream_ruling"
	dreamRulingProfile = "dream-v1"
	// dreamRulingSeconds is how long an answer about somebody's sleep holds.
	dreamRulingSeconds = 3600
	dreamHoursMax      = 12
	// dreamersOffered is how many creatures the form names.
	dreamersOffered = 60

	dreamAsleep = "asleep"
	dreamAwake  = "awake"
	dreamBeyond = "beyond"

	tranceReason = "You are in the trance of Dream. Dismiss the spell to leave it."
)

// DreamRecord is whose dreams a live Dream enters, and who lies in the trance.
type DreamRecord struct {
	Dreamer       uuid.UUID `json:"dreamer_id"`
	Name          string    `json:"dreamer"`
	Messenger     uuid.UUID `json:"messenger_id"`
	MessengerName string    `json:"messenger"`
	// Wakes is the campaign second at which the sleeper wakes, or 0 for one who
	// was awake.
	Wakes int `json:"wakes,omitempty"`
	// StatBlock and Version say what the dreamer is, for a nightmare's save.
	StatBlock string `json:"stat_block,omitempty"`
	Version   string `json:"version,omitempty"`
}

// Asleep reports a dreamer the messenger is with.
func (d *DreamRecord) Asleep(now int) bool { return d.Wakes > now }

// Block is the dreamer's stat block, or nil when the pinned one has changed.
func (d *DreamRecord) Block() *srd521.Monster {
	if block := blockRuled(d.StatBlock, d.Version); block != nil {
		return &block.monster
	}
	return nil
}

// TranceID is the ID of the condition that a cast of Dream gives its messenger.
func TranceID(cast uuid.UUID) string { return srd521.DreamSpell + ":" + cast.String() }

// EndTrance wakes the messenger of a Dream. It does nothing for another spell.
func EndTrance(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, m StoryMagic) error {
	if m.Dream == nil {
		return nil
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions,instances}',(SELECT COALESCE(jsonb_agg(i.value ORDER BY i.n),'[]'::jsonb) FROM jsonb_array_elements(stats#>'{srd521_conditions,instances}') WITH ORDINALITY i(value,n) WHERE i.value->>'id'<>$3)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND jsonb_typeof(stats#>'{srd521_conditions,instances}')='array'`, m.Dream.Messenger, campaign, TranceID(m.Cast)); err != nil {
		return fmt.Errorf("end the trance: %w", err)
	}
	return nil
}

// dreamLabel says for the player where a Dream stands, or is "".
func (m StoryMagic) dreamLabel(now int) string {
	switch {
	case m.Dream == nil:
		return ""
	case m.Dream.Asleep(now):
		return ", in the dreams of " + m.Dream.Name
	}
	return ", waiting for " + m.Dream.Name + " to sleep"
}

// dreamLine tells the storyteller where a Dream stands, or is "".
func (m StoryMagic) dreamLine(now int, caster uuid.UUID) string {
	d := m.Dream
	if d == nil {
		return ""
	}
	who := "The character"
	if d.Messenger != caster {
		who = d.MessengerName
	}
	out := ". " + who + " lies in the trance now"
	if d.Asleep(now) {
		return out + " and is in the dreams of " + d.Name + ", who sleeps for " + srd521.TimeLeft(d.Wakes-now) + " more. Play " + d.Name + " in the dream"
	}
	return out + ". " + d.Name + " is awake as far as they know. Say it in the story when " + d.Name + " falls asleep: the player can enter the dream then"
}

// dreamRuling is whose dreams a casting enters and what for, with what the
// storyteller says of that creature. For a live Dream, Cast names it.
type dreamRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Choice   string    `json:"choice"`
	Cast     uuid.UUID `json:"cast_id"`
	At       int       `json:"at"`
	Who      uuid.UUID `json:"who"`
	// Messenger is who falls into the trance.
	Messenger uuid.UUID `json:"messenger"`
	What      string    `json:"what"`
	State     string    `json:"state"`
	Hours     int       `json:"hours"`
	Why       string    `json:"why"`
	StatBlock string    `json:"stat_block"`
	Version   string    `json:"version"`
}

// Wakes is when the creature wakes, or 0 for one that is awake.
func (r *dreamRuling) Wakes() int {
	if r.State != dreamAsleep {
		return 0
	}
	return r.At + r.Hours*3600
}

// readDreamRuling reads the answer about this casting, or about the live cast,
// or nil.
func readDreamRuling(stats []byte, location *uuid.UUID, choice string, cast uuid.UUID, now int) *dreamRuling {
	var stored map[string]json.RawMessage
	var r dreamRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[dreamRulingKey], "profile", "location_id", "choice", "cast_id", "at", "who", "messenger", "what", "state", "hours", "why", "stat_block", "version") || json.Unmarshal(stored[dreamRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != dreamRulingProfile || r.Location != *location || r.Choice != choice || r.Cast != cast || r.At > now || now >= r.At+dreamRulingSeconds ||
		r.State != dreamAsleep && r.State != dreamAwake && r.State != dreamBeyond || (r.State == dreamAsleep) != (r.Hours > 0) || r.Hours > dreamHoursMax {
		return nil
	}
	if cast == uuid.Nil && (r.Who == uuid.Nil || r.Messenger == uuid.Nil || r.What == "") || choice == srd521.DreamNightmare && r.State != dreamBeyond && blockRuled(r.StatBlock, r.Version) == nil {
		return nil
	}
	return &r
}

// dreamers are the living creatures on the caster's plane that the story has
// shown the caster, wherever they are.
func (b *sceneBuilder) dreamers() ([]sceneCreature, error) {
	here, err := b.place(*b.pc.CurrentLocationID)
	if err != nil || here == nil {
		return nil, err
	}
	rows, err := b.db.Query(b.ctx, `SELECT n.id,n.name,COALESCE(n.hp,0),COALESCE(n.properties,'{}'::jsonb),COALESCE(l.properties->>'`+srd521.PlaneKey+`',''),COALESCE(a.stat_block,''),COALESCE(a.bandit_version,'')
		FROM npcs n LEFT JOIN locations l ON l.id=n.location_id AND l.campaign_id=n.campaign_id LEFT JOIN srd521_bandit_admissions a ON a.campaign_id=n.campaign_id AND a.npc_id=n.id AND a.actor_id=$3 AND a.admitted
		WHERE n.campaign_id=$1 AND n.alive AND (n.hp IS NULL OR n.hp>0) AND `+knownCreature+` ORDER BY n.name,n.id LIMIT $2`, b.campaign.ID, dreamersOffered, b.pc.ID)
	if err != nil {
		return nil, fmt.Errorf("read whom the character knows: %w", err)
	}
	defer rows.Close()
	var out []sceneCreature
	for rows.Next() {
		var c sceneCreature
		var plane, slug, version string
		if err := rows.Scan(&c.ID, &c.Name, &c.HP, &c.Raw, &plane, &slug, &version); err != nil {
			return nil, err
		}
		if !srd521.SamePlane(plane, here.Plane) || !faithDisclosedCreature(c.Raw) || b.apart(c.ID) {
			continue
		}
		c.block = blockRuled(slug, version)
		out = append(out, c)
	}
	return out, rows.Err()
}

// dreamState are the storyteller's questions about the creature's sleep. The
// player reads the form, so it never says what the answers were.
func dreamState(about string) []SceneField {
	return []SceneField{
		{ID: "state", about: about, Label: "Is the creature asleep now, by the time of day and what the story says of it?", Kind: SceneOne, Options: []SceneOption{
			{ID: dreamAsleep, Label: "It is asleep"}, {ID: dreamAwake, Label: "It is awake"}, {ID: dreamBeyond, Label: "The spell can't reach it: it is dead, on another plane, or never sleeps"}}},
		{ID: "hours", about: about, When: &SceneWhen{Field: "state", Option: dreamAsleep}, Label: "How many more hours it sleeps", Kind: SceneNumber, Min: 1, Max: dreamHoursMax},
		{ID: "why", about: about, When: &SceneWhen{Field: "state", Option: dreamBeyond}, Label: "Why the spell can't reach it", Kind: SceneText, Max: storyTextMax},
	}
}

// dream is the form that asks whose dreams a casting of Dream enters, or whether
// the creature of a live one sleeps by now. It is nil where there is nothing to
// ask.
func (b *sceneBuilder) dream(s SceneSubject) (*SceneForm, error) {
	switch storyChoice(s.Choice) {
	case srd521.StoryEnterDream:
		return b.enterDream(), nil
	case srd521.DreamVisit, srd521.DreamNightmare:
	default:
		return nil, nil
	}
	known, err := b.dreamers()
	if err != nil || len(known) == 0 {
		return nil, err
	}
	party, err := b.partyHere(true)
	if err != nil {
		return nil, err
	}
	read := func(stats []byte) *dreamRuling {
		return readDreamRuling(stats, b.pc.CurrentLocationID, s.Choice, uuid.Nil, b.now)
	}
	now := read(b.pc.Stats)
	who := SceneField{ID: "who", Player: true, Label: "Whose dreams you enter", Kind: SceneOne}
	for _, c := range known {
		who.Options = append(who.Options, c.option())
	}
	messenger := SceneField{ID: "messenger", Player: true, Label: "Who falls into the trance and carries the message", Kind: SceneOne, Value: []string{b.pc.ID.String()}, Options: []SceneOption{{ID: b.pc.ID.String(), Label: b.pc.Name + " (you)"}}}
	for _, c := range party {
		messenger.Options = append(messenger.Options, c.option())
	}
	what := SceneField{ID: "what", Player: true, Label: "What you want to say, and what the dream looks like", Kind: SceneText, Max: storyTextMax}
	spell, _ := srd521.StorySpellByID(srd521.DreamSpell)
	form := &SceneForm{Title: "Whose dreams you enter", Help: storyEffect(spell, s.Choice, spell.Level, "your character")}
	if s.Choice == srd521.DreamNightmare {
		what.Label = fmt.Sprintf("The terrifying message, in no more than %d words", srd521.NightmareWords)
	}
	if now != nil {
		who.Value, messenger.Value, what.Value = []string{now.Who.String()}, []string{now.Messenger.String()}, []string{now.What}
	}
	form.Fields = []SceneField{who}
	if len(party) > 0 {
		form.Fields = append(form.Fields, messenger)
	}
	form.Fields = append(append(form.Fields, what), dreamState("what")...)
	if s.Choice == srd521.DreamNightmare {
		if err := asksBlocks(form, who.ID, known); err != nil {
			return nil, err
		}
	}
	form.own = func(v SceneAnswers) error {
		if s.Choice == srd521.DreamNightmare && v.one("what") != "" && !srd521.NightmareSays(v.one("what")) {
			return fmt.Errorf("Say it in no more than %d words.", srd521.NightmareWords)
		}
		return nil
	}
	var asleep *SceneCreatureFacts
	b.settle(form, dreamRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if err := form.own(v); err != nil {
			return nil, err
		}
		r := dreamRuling{Profile: dreamRulingProfile, Location: *b.pc.CurrentLocationID, Choice: s.Choice, At: b.now, Who: v.ids("who")[0], Messenger: b.pc.ID,
			What: v.one("what"), State: v.one("state"), Hours: v.number("hours"), Why: v.one("why")}
		if chosen := v.ids("messenger"); len(chosen) > 0 {
			r.Messenger = chosen[0]
		}
		asleep = nil
		if s.Choice == srd521.DreamNightmare {
			slug, block, err := statBlockNamed(v.one(blockField(r.Who)))
			if err != nil {
				return nil, err
			}
			r.StatBlock, r.Version = slug, block.version
			// Without Hit Points of its own the creature counts as unhurt.
			if i := slices.IndexFunc(known, func(c sceneCreature) bool { return c.ID == r.Who }); known[i].HP == 0 {
				asleep = &SceneCreatureFacts{ID: r.Who, HP: block.monster.HP.Average}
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
		if asleep != nil {
			ruling.Creatures = append(ruling.Creatures, *asleep)
		}
		name := labelOf(who.Options, v.ids("who")[0])
		ruling.Text = "The GM settled whether " + name + " is asleep. The messenger learns it when the spell is cast."
		if v.one("state") == dreamBeyond {
			ruling.Text = "The GM ruled that Dream can't reach " + name + ". " + sentence(v.one("why"))
		}
		return ruling, nil
	}
	form.Needed = now == nil || now.State == dreamBeyond
	return form, nil
}

// waitingDream is the caster's live Dream whose dreamer the messenger waits for,
// or nil.
func waitingDream(live []StoryMagic, now int) *StoryMagic {
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Dream != nil && !m.Dream.Asleep(now) })
	if i < 0 {
		return nil
	}
	return &live[i]
}

// enterDream asks whether the creature a live Dream waits for sleeps now.
func (b *sceneBuilder) enterDream() *SceneForm {
	m := waitingDream(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), b.now)
	if m == nil {
		return nil
	}
	read := func(stats []byte) *dreamRuling {
		return readDreamRuling(stats, b.pc.CurrentLocationID, srd521.StoryEnterDream, m.Cast, b.now)
	}
	now := read(b.pc.Stats)
	form := &SceneForm{Title: "Whether " + m.Dream.Name + " sleeps now", Help: "The messenger waits in the trance until " + m.Dream.Name + " falls asleep.", Fields: dreamState("")}
	b.settle(form, dreamRulingKey, "The GM settled whether "+m.Dream.Name+" is asleep now.", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		return dreamRuling{Profile: dreamRulingProfile, Location: *b.pc.CurrentLocationID, Choice: srd521.StoryEnterDream, Cast: m.Cast, At: b.now, Who: m.Dream.Dreamer, Messenger: m.Dream.Messenger,
			What: m.What, State: v.one("state"), Hours: v.number("hours"), Why: v.one("why")}, nil
	})
	// Somebody who was awake can be asleep by now.
	form.Needed = now == nil || now.State != dreamAsleep
	return form
}

// prepareDream prepares a casting of Dream, or entering the dream of a live one.
// It returns why that can't be done, or "".
func prepareDream(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	if plan.Choice == srd521.StoryEnd {
		return "", nil
	}
	story := plan.Story
	if plan.Choice == srd521.StoryEnterDream {
		m := waitingDream(story.Live, now)
		if m == nil || len(plan.Targets) == 0 {
			return "You are in that dream already.", nil
		}
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID != m.Cast })
		r := readDreamRuling(pc.Stats, pc.CurrentLocationID, plan.Choice, m.Cast, now)
		switch {
		case r == nil:
			return "Ask the storyteller whether " + m.Dream.Name + " sleeps now.", nil
		case r.State == dreamAwake:
			return m.Dream.Name + " is still awake. Ask again later.", nil
		case r.State == dreamBeyond:
			return "The storyteller says the spell can't reach " + m.Dream.Name + ": " + sentence(r.Why), nil
		}
		record := *m.Dream
		record.Wakes = r.Wakes()
		story.Dream = &record
		return "", nil
	}
	r := readDreamRuling(pc.Stats, pc.CurrentLocationID, storyChoice(plan.Choice), uuid.Nil, now)
	if r == nil {
		return "Say whose dreams you enter and what for, and ask the storyteller how it is with that creature. You can enter only the dreams of somebody the story has shown you.", nil
	}
	record := &DreamRecord{Dreamer: r.Who, Messenger: r.Messenger, MessengerName: pc.Name, Wakes: r.Wakes(), StatBlock: r.StatBlock, Version: r.Version}
	query := `SELECT name FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := database.Query(ctx, query, r.Who, campaign.ID)
	if err != nil {
		return "", fmt.Errorf("read the dreamer: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&record.Name); err != nil {
			return "", err
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	rows.Close()
	if record.Name == "" {
		return "That creature is dead. Choose another.", nil
	}
	if r.State == dreamBeyond {
		return "The storyteller says the spell can't reach " + record.Name + ": " + sentence(r.Why), nil
	}
	if r.Messenger != pc.ID {
		b := &sceneBuilder{ctx: ctx, db: database, campaign: campaign, pc: pc, lock: lock}
		party, err := b.partyHere(true)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(party, func(c sceneCreature) bool { return c.ID == r.Messenger })
		if i < 0 {
			return "Your messenger isn't here any more. Choose another.", nil
		}
		record.MessengerName = party[i].Name
		conditions, err := srd521.DecodeConditions(party[i].Raw)
		if err != nil {
			return "", err
		}
		if conditions.IsIncapacitated() {
			return record.MessengerName + " is Incapacitated and can't be the messenger.", nil
		}
	}
	story.Dream, story.Said = record, r.What
	return "", nil
}

// dreamRules say who goes where, for the preview. Whether the dreamer sleeps is
// something the messenger learns only in the trance.
func (p *StoryPlan) dreamRules() string {
	if p.Dream == nil {
		return ""
	}
	out := " " + p.Dream.MessengerName + " falls into the trance and goes to " + p.Dream.Name + "."
	if p.Said != "" {
		out += " You said: “" + p.Said + "”."
	}
	return out + " You learn whether " + p.Dream.Name + " sleeps when you cast it. The trance ends the messenger's Concentration."
}

// nightmareLines tell the storyteller of the creatures that a character's
// nightmares hurt, wherever they are.
func nightmareLines(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, now int) ([]string, error) {
	rows, err := database.Query(ctx, `SELECT name,alive,properties FROM npcs WHERE campaign_id=$1 AND properties#>>'{`+srd521.NightmareKey+`,caster_id}'=$2 ORDER BY name,id`, campaign, caster.String())
	if err != nil {
		return nil, fmt.Errorf("read who had a nightmare: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		var alive bool
		var properties []byte
		if err := rows.Scan(&name, &alive, &properties); err != nil {
			return nil, err
		}
		n, ok := srd521.DecodeNightmare(properties, now)
		if !ok {
			continue
		}
		line := "gave " + name + " a nightmare with the message “" + n.Message + "”. " + name + " gains no benefit from this rest"
		switch {
		case n.Woke == nil:
			line += ", sleeps for " + srd521.TimeLeft(max(60, n.Wakes-now)) + " more and takes " + strconv.Itoa(n.Damage) + " Psychic damage on waking. Edda deals it"
		case !alive:
			line += " and died of the " + strconv.Itoa(n.Damage) + " Psychic damage it dealt on waking"
		default:
			line += " and woke with " + strconv.Itoa(n.Damage) + " Psychic damage, which Edda has dealt. It remembers the dream perfectly"
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// inTrance reports a character who lies in the trance of a Dream.
func inTrance(conditions srd521.Conditions) bool {
	return conditions.HasFromSource(srd521.ConditionIncapacitated, srd521.DreamSource)
}

// leavesDream reports the uses of Dream, which a messenger in the trance can
// always make.
func leavesDream(intent ActionIntent) bool {
	return intent.Kind == srd521.SpellCast && slices.Contains([]string{srd521.StoryEnd, srd521.StoryEnterDream}, choiceOf(intent.EntryID, srd521.DreamSpell))
}

// choiceOf is the choice of an entry of spell, or "" for any other entry.
func choiceOf(entry, spell string) string {
	if s, choice, ok := srd521.ParseCohortEntry(entry); ok && s.ID == spell {
		return choice
	}
	return ""
}
