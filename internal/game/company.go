package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// SceneCompany is who is with the caster outside a fight, for spells to
	// reach. A fight states its own creatures and distances.
	SceneCompany = "company"

	companyKey     = "srd521_company"
	companyProfile = "company-v1"
	touchFeet      = 5
	companyFeet    = 300
	// companyLimit bounds how many creatures one form asks about.
	companyLimit = 20
)

// companion is one creature the owner says the caster can see here with nothing
// in the way: at most how far away it is, whether it lets the caster cast on it,
// and the stat block that answers everything else.
type companion struct {
	StatBlock string `json:"stat_block"`
	Version   string `json:"version"`
	Distance  int    `json:"distance_feet"`
	Willing   bool   `json:"willing"`
}

type companyRuling struct {
	Profile   string                  `json:"profile"`
	Location  uuid.UUID               `json:"location_id"`
	Pose      string                  `json:"pose"`
	Creatures map[uuid.UUID]companion `json:"creatures"`
}

// companyPose is the scene a company ruling is about. A fight since then has
// moved everyone.
func companyPose(location *uuid.UUID, enc *combat.Encounter) string {
	pose := ScenePose(location, enc)
	if enc != nil && enc.Status != "active" {
		pose += fmt.Sprintf("/%v", enc.ID)
	}
	return pose
}

// readCompany is the caster's company ruling while it holds: outside a fight,
// where the caster still is, with no fight since.
func readCompany(stats []byte, location *uuid.UUID, enc *combat.Encounter) (companyRuling, bool) {
	var stored struct {
		Company companyRuling `json:"srd521_company"`
	}
	if location == nil || enc != nil && enc.Status == "active" || json.Unmarshal(stats, &stored) != nil {
		return companyRuling{}, false
	}
	r := stored.Company
	return r, r.Profile == companyProfile && r.Location == *location && r.Pose == companyPose(location, enc)
}

// companyFacts are the facts of each living creature in the company of caster,
// or of any of the campaign's characters when caster is uuid.Nil.
func companyFacts(ctx context.Context, database statedb.DBTX, campaignID, caster uuid.UUID, enc *combat.Encounter) (map[uuid.UUID]ruledSpellFacts, error) {
	rows, err := database.Query(ctx, `SELECT id,current_location_id,stats FROM player_characters WHERE campaign_id=$1 AND status='active' AND stats ? '`+companyKey+`' AND ($2::uuid=$3::uuid OR id=$2::uuid) ORDER BY id`, campaignID, caster, uuid.Nil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type member struct {
		companion
		caster, location uuid.UUID
	}
	members, ids := map[uuid.UUID]member{}, []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		var location *uuid.UUID
		var stats []byte
		if err := rows.Scan(&id, &location, &stats); err != nil {
			return nil, err
		}
		ruling, ok := readCompany(stats, location, enc)
		if !ok {
			continue
		}
		for npc, c := range ruling.Creatures {
			if _, seen := members[npc]; !seen {
				members[npc] = member{companion: c, caster: id, location: ruling.Location}
				ids = append(ids, npc)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(ids) == 0 {
		return nil, nil
	}
	living, err := database.Query(ctx, `SELECT id,hp,location_id,properties FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND alive AND hp>0 AND location_id IS NOT NULL`, campaignID, ids)
	if err != nil {
		return nil, err
	}
	defer living.Close()
	out := map[uuid.UUID]ruledSpellFacts{}
	for living.Next() {
		var id, location uuid.UUID
		var hp int
		var properties []byte
		if err := living.Scan(&id, &hp, &location, &properties); err != nil {
			return nil, err
		}
		m := members[id]
		block := servantBlock(properties)
		serves := block != nil
		if !serves {
			block = blockRuled(m.StatBlock, m.Version)
		}
		if block == nil || location != m.location || madeObject(properties) {
			continue
		}
		// Nobody asks about size, so a creature that may be of several is Medium.
		block.monster.Sizes = []string{commonSize(block.monster.Sizes)}
		own, shape := block.monster, CreatureShape(properties)
		now, err := block.shaped(shape)
		if err != nil {
			return nil, err
		}
		sight := true
		space := combat.Space{DistanceFeet: &m.Distance, LineOfSight: &sight, Cover: "none"}
		facts, err := statBlockFacts(m.caster, m.location, space, m.Willing, hp, now, combat.FoeFacts{Bandit: now.bandit, Beast: now.beast, Foe: now.foe})
		if err != nil {
			return nil, err
		}
		facts.own, facts.serves = own, serves
		out[id] = facts
	}
	return out, living.Err()
}

// CompanyFoe is the stat block of a creature in a character's company, or nil for
// any other creature. foe is set when a fight can play it.
func CompanyFoe(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID) (foe *srd521.FoeStatBlock, block *srd521.Monster, err error) {
	ruled, err := readRuledSpellFacts(ctx, database, campaignID, uuid.Nil)
	f, ok := ruled[id]
	if err != nil || !ok {
		return nil, nil, err
	}
	return f.block.foe, &f.block.monster, nil
}

// creatureBlock is the stat block of a creature, from target, the facts kept on
// it, or when it has none from the owner's rulings. It is nil when neither names
// one.
func creatureBlock(ctx context.Context, database statedb.DBTX, campaignID, id uuid.UUID, target []byte) (*srd521.Monster, error) {
	if len(target) > 0 {
		return RosterBlock(target)
	}
	_, block, err := CompanyFoe(ctx, database, campaignID, id)
	return block, err
}

// sceneCreature is a creature of the scene the character knows, living or dead.
type sceneCreature struct {
	ID   uuid.UUID
	Name string
	HP   int
	Raw  []byte
	// block is the stat block the owner's rulings give it, when they give one.
	block *ruledFoe
	// party marks another of the owner's characters, whose Raw is its stats. It
	// keeps its own ruling and needs no stat block.
	party bool
	// serves marks a creature that Planar Binding holds or Simulacrum made: Edda knows
	// its stat block.
	serves bool
}

func (c sceneCreature) option() SceneOption {
	return SceneOption{ID: c.ID.String(), Label: c.Name}
}

// knownCreature keeps an npcs row n that the story has shown the character $3.
const knownCreature = `(EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) OR EXISTS(SELECT 1 FROM srd521_bandit_disclosures d WHERE d.campaign_id=n.campaign_id AND d.actor_id=$3 AND d.npc_id=n.id))`

// knownHere lists the creatures at the caster's location that the story has
// shown it, alive or dead. A creature the server keeps its own facts about, such
// as a summoned one, is not among the living, unless it is a servant.
func (b *sceneBuilder) knownHere(alive bool) ([]sceneCreature, error) {
	locking := ""
	if b.lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := b.db.Query(b.ctx, `SELECT n.id,n.name,COALESCE(n.hp,0),COALESCE(n.properties,'{}'::jsonb),COALESCE(a.stat_block,''),COALESCE(a.bandit_version,'')
		FROM npcs n LEFT JOIN srd521_bandit_admissions a ON a.campaign_id=n.campaign_id AND a.npc_id=n.id AND a.actor_id=$3 AND a.admitted
		WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive=$4 AND (NOT $4 OR n.hp IS NULL OR n.hp>0)
		AND `+knownCreature+`
		ORDER BY n.name,n.id`+locking, b.campaign.ID, *b.pc.CurrentLocationID, b.pc.ID, alive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	allies := map[uuid.UUID]*ServantRecord{}
	for _, m := range StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now) {
		if m.free() {
			allies[m.Servant.ID] = m.Servant
		}
	}
	var out []sceneCreature
	for rows.Next() {
		var c sceneCreature
		var slug, version string
		if err := rows.Scan(&c.ID, &c.Name, &c.HP, &c.Raw, &slug, &version); err != nil {
			return nil, err
		}
		c.block = servantBlock(c.Raw)
		c.serves = c.block != nil
		if len(out) == companyLimit || !faithDisclosedCreature(c.Raw) || alive && (hasOwnFacts(c.Raw) && !c.serves || madeObject(c.Raw)) || b.apart(c.ID) {
			continue
		}
		if !c.serves {
			c.block = blockRuled(slug, version)
		}
		if ally := allies[c.ID]; ally != nil {
			c.block = blockRuled(ally.Block, ally.Version)
			c.serves = c.block != nil
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// partyHere lists the owner's other characters in the caster's scene, alive or
// dead.
func (b *sceneBuilder) partyHere(alive bool) ([]sceneCreature, error) {
	locking := ""
	if b.lock {
		locking = " FOR UPDATE"
	}
	rows, err := b.db.Query(b.ctx, `SELECT id,name,hp,stats FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND id<>$3 AND user_id=$4 AND status='active' ORDER BY name,id`+locking, b.campaign.ID, *b.pc.CurrentLocationID, b.pc.ID, b.campaign.CreatedBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sceneCreature
	for rows.Next() {
		c := sceneCreature{party: true}
		if err := rows.Scan(&c.ID, &c.Name, &c.HP, &c.Raw); err != nil {
			return nil, err
		}
		if saves, err := srd521.DecodeDeathSaves(c.Raw); err == nil && saves.Dead != alive && !b.apart(c.ID) {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// partySpace is where the ruling on another character puts it, or false when
// none holds here.
func (b *sceneBuilder) partySpace(c sceneCreature) (feet int, ok bool) {
	var stored map[string]json.RawMessage
	if json.Unmarshal(c.Raw, &stored) != nil {
		return 0, false
	}
	f, ok := parseSpellTarget(stored[spellTargetKey], b.pc.ID, b.pc.CurrentLocationID, false)
	if !ok {
		return 0, false
	}
	return *f.Distance, true
}

// partyRuling puts another character in plain view this far from the caster. The
// owner's own characters let each other cast on them.
func (b *sceneBuilder) partyRuling(feet int) map[string]any {
	return b.fact(spellTargetProfile, map[string]any{"actor_ids": []uuid.UUID{b.pc.ID}, "hidden": false, "distance_feet": feet, "line_of_sight": true, "cover": "none", "willing": true})
}

// servantBlock is the stat block of a creature that Planar Binding holds or Simulacrum
// made, or nil for any other.
func servantBlock(raw []byte) *ruledFoe {
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil {
		return nil
	}
	summon, err := srd521.DecodeSummon(props[srd521.SummonKey])
	if err != nil || summon == nil || !summon.Serves() {
		return nil
	}
	block, err := shapedBlock(summon.Roster())
	if err != nil {
		return nil
	}
	return &block
}

func hasOwnFacts(raw []byte) bool {
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil {
		return true
	}
	return slices.ContainsFunc([]string{spellTargetKey, "srd521_target", srd521.SummonKey, "srd521_draconic_spirit"}, func(key string) bool { return len(props[key]) > 0 })
}

// sceneBlock is the stat block with this slug.
func sceneBlock(slug string) (ruledFoe, error) { return readRuledFoe(slug, "") }

// blockRuled is the pinned stat block a ruling names, or nil when it has
// changed.
func blockRuled(slug, version string) *ruledFoe {
	if slug == "" {
		return nil
	}
	block, err := sceneBlock(slug)
	if err != nil || block.version != version {
		return nil
	}
	return &block
}

// statBlockNamed is the stat block with this name or slug.
func statBlockNamed(name string) (string, ruledFoe, error) {
	b, err := srd521.StatBlockNamed(name)
	if err != nil {
		return "", ruledFoe{}, err
	}
	block, err := sceneBlock(b.Slug)
	return b.Slug, block, err
}

// asksBlocks adds the question what each creature is, for one chosen in field.
func asksBlocks(form *SceneForm, field string, creatures []sceneCreature) error {
	blocks, err := srd521.StatBlocks()
	if err != nil {
		return err
	}
	for _, b := range blocks {
		form.StatBlocks = append(form.StatBlocks, b.Monster.Name)
	}
	for _, c := range creatures {
		if c.party || c.serves {
			continue
		}
		f := SceneField{ID: blockField(c.ID), Label: "What " + c.Name + " is (a stat block, such as Commoner or Guard)", Kind: SceneText, Max: 60, StatBlock: true, When: &SceneWhen{Field: field, Option: c.ID.String()}}
		if c.block != nil {
			f.Value = []string{c.block.monster.Name}
		}
		form.Fields = append(form.Fields, f)
	}
	return nil
}

func blockField(id uuid.UUID) string { return "block:" + id.String() }

// company asks who is with the caster outside a fight. It is nil in a fight and
// where the caster knows nobody.
func (b *sceneBuilder) company() (*SceneForm, error) {
	if b.fighting() {
		return nil, nil
	}
	known, err := b.partyHere(true)
	if err != nil {
		return nil, err
	}
	creatures, err := b.knownHere(true)
	if known = append(known, creatures...); err != nil || len(known) == 0 {
		return nil, err
	}
	now, stands := readCompany(b.pc.Stats, b.pc.CurrentLocationID, b.enc)
	here := SceneField{ID: "here", Label: "Creatures you can see, with nothing in the way", Kind: SceneMany}
	touch := SceneField{ID: "touch", Within: here.ID, Label: "Close enough to touch (within 5 feet)", Kind: SceneMany}
	willing := SceneField{ID: "willing", Within: here.ID, Label: "Willing to have you cast a spell on them", Kind: SceneMany}
	farthest := 0
	for i, c := range known {
		o := c.option()
		here.Options, touch.Options = append(here.Options, o), append(touch.Options, o)
		was, ok := now.Creatures[c.ID]
		if ok = ok && stands; c.party {
			was.Distance, ok = b.partySpace(c)
		} else {
			willing.Options = append(willing.Options, o)
		}
		if !ok {
			continue
		}
		if block := blockRuled(was.StatBlock, was.Version); block != nil && !c.serves {
			known[i].block = block
		}
		here.Value = append(here.Value, o.ID)
		if was.Distance <= touchFeet {
			touch.Value = append(touch.Value, o.ID)
		} else {
			farthest = max(farthest, was.Distance)
		}
		if was.Willing {
			willing.Value = append(willing.Value, o.ID)
		}
	}
	if farthest == 0 {
		farthest = 30
	}
	form := &SceneForm{company: true, party: len(known) > len(creatures), Needed: !stands, Title: "Who is with you",
		Help:   "Outside a fight your spells reach only the creatures you name here. Edda keeps no map, so say who is in plain view, how far away they are and what they are. It holds until you leave or a fight starts. A creature with no recorded Hit Points counts as unhurt.",
		Fields: []SceneField{here, touch, {ID: fieldDistance, Label: "How far away the farthest of the others is, in feet", Kind: SceneNumber, Min: touchFeet, Max: companyFeet, Value: []string{strconv.Itoa(farthest)}}}}
	if len(willing.Options) > 0 {
		form.Fields = append(form.Fields, willing)
	}
	if err := asksBlocks(form, here.ID, known); err != nil {
		return nil, err
	}
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		chosen, near, open := v.ids(here.ID), v.ids(touch.ID), v.ids(willing.ID)
		r := companyRuling{Profile: companyProfile, Location: *b.pc.CurrentLocationID, Pose: companyPose(b.pc.CurrentLocationID, b.enc), Creatures: map[uuid.UUID]companion{}}
		out := &SceneRuling{Facts: map[string]any{companyKey: r}}
		names := []string{}
		for _, c := range known {
			if !slices.Contains(chosen, c.ID) {
				if slices.Contains(near, c.ID) || slices.Contains(open, c.ID) {
					return nil, errors.New("Choose a creature among those you can see before you say more about it.")
				}
				if _, ruled := b.partySpace(c); c.party && ruled {
					out.Creatures = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Party: true, Facts: map[string]any{spellTargetKey: nil}})
				}
				continue
			}
			feet := v.number(fieldDistance)
			if slices.Contains(near, c.ID) {
				feet = touchFeet
			}
			names = append(names, fmt.Sprintf("%s within %d feet", c.Name, feet))
			if c.party {
				out.Creatures = append(out.Creatures, SceneCreatureFacts{ID: c.ID, Party: true, Facts: map[string]any{spellTargetKey: b.partyRuling(feet)}})
				continue
			}
			if c.serves {
				r.Creatures[c.ID] = companion{StatBlock: c.block.foe.Slug, Version: c.block.version, Distance: feet, Willing: slices.Contains(open, c.ID)}
				continue
			}
			slug, block, err := statBlockNamed(v.one(blockField(c.ID)))
			if err != nil {
				return nil, err
			}
			r.Creatures[c.ID] = companion{StatBlock: slug, Version: block.version, Distance: feet, Willing: slices.Contains(open, c.ID)}
			if c.HP == 0 {
				out.Creatures = append(out.Creatures, SceneCreatureFacts{ID: c.ID, HP: block.monster.HP.Average})
			}
		}
		out.Text = "The GM ruled that spells reach nobody else here."
		if len(names) > 0 {
			out.Text = "The GM ruled on who is here for spells to reach: " + strings.Join(names, ", ") + "."
		}
		return out, nil
	}
	return form, nil
}

// companyFirst is the company form while a question about creatures has nobody to
// offer because the owner hasn't said who is here.
func (b *sceneBuilder) companyFirst() (*SceneForm, error) {
	if _, stands := readCompany(b.pc.Stats, b.pc.CurrentLocationID, b.enc); stands {
		return nil, nil
	}
	form, err := b.company()
	if form != nil {
		form.first = true
	}
	return form, err
}
