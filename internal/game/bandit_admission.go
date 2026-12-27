package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// MaxAdmittedFoes is how many admitted creatures may join one encounter.
const MaxAdmittedFoes = 6

// MaxAdmittedAllies is how many admitted creatures may fight beside the
// character in one encounter.
const MaxAdmittedAllies = 3

// admittedGroup is the encounter group of the creatures admitted together.
const admittedGroup = "srd521-admitted-foes"

type BanditAdmissionChoice struct {
	ID                    uuid.UUID `json:"id"`
	Name                  string    `json:"name"`
	Revision              string    `json:"revision"`
	Admitted              bool      `json:"admitted"`
	NeedsFreshAttestation bool      `json:"needs_fresh_attestation"`
	// StatBlock is the admitted creature's ruled stat block.
	StatBlock string `json:"stat_block,omitempty"`
	// Ally says that the admitted creature fights beside the character.
	Ally  bool `json:"ally,omitempty"`
	basis string
	hp    int
	shape *srd521.Polymorphed
	// uses is the creature's record of the daily uses it spent.
	uses map[string]json.RawMessage
}

// HP is the creature's recorded Hit Points, 0 when uninitialized.
func (q BanditAdmissionChoice) HP() int { return q.hp }

type BanditAdmissionScene struct {
	ActorID    uuid.UUID               `json:"actor_id"`
	LocationID uuid.UUID               `json:"location_id"`
	Candidates []BanditAdmissionChoice `json:"candidates"`
	StatBlocks []RuledStatBlock        `json:"stat_blocks"`
	// Level and Budget are the character's level and the XP budget of an
	// encounter against them alone (docs/encounter-budgets.md). AdmittedXP
	// totals the admitted creatures. Neither limits what may be admitted.
	Level      int                     `json:"level"`
	Budget     srd521.EncounterBudgets `json:"budget"`
	AdmittedXP int                     `json:"admitted_xp"`
}

type BanditAdmissionDeclaration struct {
	ActorID        uuid.UUID `json:"actor_id"`
	LocationID     uuid.UUID `json:"location_id"`
	NPCID          uuid.UUID `json:"npc_id"`
	Revision       string    `json:"revision"`
	Admit          *bool     `json:"admit"`
	FreshUninjured *bool     `json:"fresh_uninjured"`
	Distance       *int      `json:"distance_feet"`
	Visible        *bool     `json:"visible"`
	Cover          string    `json:"cover"`
	Obscurement    string    `json:"obscurement"`
	Light          string    `json:"light"`
	ClearGround    *bool     `json:"clear_ground_path"`
	// StatBlock is one of RuledFoeSlugs. A request without it is the earlier
	// one-foe ruling: it means the Bandit and replaces any other admission.
	StatBlock string `json:"stat_block,omitempty"`
	// Ally puts the creature on the character's side.
	Ally bool `json:"ally,omitempty"`
}

func (d BanditAdmissionDeclaration) Valid() bool {
	if d.ActorID == uuid.Nil || d.LocationID == uuid.Nil || d.NPCID == uuid.Nil || d.Revision == "" || d.Admit == nil ||
		d.StatBlock != "" && !slices.Contains(RuledFoeSlugs(), d.StatBlock) || d.Ally && (!*d.Admit || d.StatBlock == "") {
		return false
	}
	if !*d.Admit {
		return d.FreshUninjured == nil && d.Distance == nil && d.Visible == nil && d.Cover == "" && d.Light == "" && d.Obscurement == "" && d.ClearGround == nil
	}
	return d.Distance != nil && *d.Distance >= 0 && *d.Distance <= 80 &&
		d.Visible != nil && *d.Visible && d.Obscurement == "none" && d.ClearGround != nil && *d.ClearGround &&
		slices.Contains([]string{"none", "half", "three-quarters"}, d.Cover) && slices.Contains([]string{"bright", "dim"}, d.Light)
}

type banditAdmission struct {
	joined                                  *uuid.UUID
	fresh                                   bool
	npc, location, revision                 uuid.UUID
	basis, version, cover, light, statBlock string
	water                                   string
	distance                                int
	admitted, ally                          bool
}

// readBanditAdmissions reads the character's private rulings by creature.
func readBanditAdmissions(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) (map[uuid.UUID]banditAdmission, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, "SELECT npc_id,location_id,revision,basis,bandit_version,cover,light,stat_block,distance_feet,admitted,fresh_uninjured,joined_encounter_id,ally,water FROM srd521_bandit_admissions WHERE campaign_id=$1 AND actor_id=$2 ORDER BY npc_id"+suffix, campaign, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]banditAdmission{}
	for rows.Next() {
		var a banditAdmission
		if err := rows.Scan(&a.npc, &a.location, &a.revision, &a.basis, &a.version, &a.cover, &a.light, &a.statBlock, &a.distance, &a.admitted, &a.fresh, &a.joined, &a.ally, &a.water); err != nil {
			return nil, err
		}
		out[a.npc] = a
	}
	return out, rows.Err()
}

func banditAdmissionDigest(values ...any) string {
	data, _ := json.Marshal(values)
	return fmt.Sprintf("bandit-admission-v1:%x", sha256.Sum256(data))
}

func banditRulingActor(c domain.Campaign, pc domain.PlayerCharacter) bool {
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil {
		return false
	}
	_, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	return err == nil
}

// BanditAdmissionChoices lists the disclosed creatures here that have at most
// maxHP Hit Points, and every admitted one. It returns nil for an ineligible
// character or during an encounter.
func BanditAdmissionChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, maxHP int, lock bool) (*BanditAdmissionScene, error) {
	if !banditRulingActor(c, pc) {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil || (enc != nil && enc.Status == "active") {
		return nil, err
	}
	rulings, err := readBanditAdmissions(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	scene, err := banditAdmissionChoices(ctx, db, c, pc, rulings, nil, maxHP, lock)
	if err != nil {
		return nil, err
	}
	if scene.StatBlocks, err = ruledStatBlocks(); err != nil {
		return nil, err
	}
	if scene.Budget, err = encounterBudget(pc.Level); err != nil {
		return nil, err
	}
	scene.Level = pc.Level
	for _, q := range scene.Candidates {
		if q.Admitted && !q.Ally {
			for _, b := range scene.StatBlocks {
				if b.Slug == q.StatBlock {
					scene.AdmittedXP += b.XP
				}
			}
		}
	}
	return scene, nil
}

// banditAdmissionChoices reads the candidates, or only the named ones.
func banditAdmissionChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, rulings map[uuid.UUID]banditAdmission, only []uuid.UUID, maxHP int, lock bool) (*BanditAdmissionScene, error) {
	// Disclosures and candidate revisions are bound to the Bandit's revision
	// whatever stat block is ruled.
	_, witnessVersion, err := srd521.BanditRecord()
	if err != nil {
		return nil, err
	}
	limit, err := MaxRuledFoeHP()
	if err != nil {
		return nil, err
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF n,l"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,COALESCE(n.hp,0),n.updated_at::text,n.properties,n.stats,l.updated_at::text
       FROM npcs n JOIN locations l ON n.location_id=l.id AND n.campaign_id=l.campaign_id
       WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND (n.hp IS NULL OR n.hp BETWEEN 1 AND $4)
       AND ($3::uuid[] IS NULL OR n.id=ANY($3))
       ORDER BY n.id`+suffix, c.ID, *pc.CurrentLocationID, only, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	size := srd521.CharacterSize(pc.Stats)
	out := &BanditAdmissionScene{ActorID: pc.ID, LocationID: *pc.CurrentLocationID, Candidates: []BanditAdmissionChoice{}}
	for rows.Next() {
		var q BanditAdmissionChoice
		var npcRev, locRev string
		var raw, stats []byte
		if err := rows.Scan(&q.ID, &q.Name, &q.hp, &npcRev, &raw, &stats, &locRev); err != nil {
			return nil, err
		}
		if !eligibleBanditCandidate(raw) || !ordinaryBanditNPCData(stats) || madeObject(raw) {
			continue
		}
		q.shape = CreatureShape(raw)
		if err := json.Unmarshal(raw, &q.uses); err != nil {
			return nil, err
		}
		a := rulings[q.ID]
		q.NeedsFreshAttestation = q.hp == 0
		q.basis = banditRulingBasis(c, pc, locRev, q.ID, npcRev, witnessVersion)
		// What the storyteller staged doesn't lapse with the next change.
		if staged := storyFightBasis(c.ID, pc.ID, out.LocationID, q.ID); a.admitted && a.basis == staged {
			q.basis = staged
		}
		q.Revision = banditAdmissionDigest(q.basis, a.revision)
		if a.admitted && a.location == out.LocationID && a.basis == q.basis && a.joined == nil && a.fresh == q.NeedsFreshAttestation {
			if block, err := readRuledFoe(a.statBlock, size); err == nil && block.version == a.version {
				q.Admitted, q.StatBlock, q.Ally = true, a.statBlock, a.ally
			}
		}
		if !q.Admitted && q.hp > maxHP {
			continue
		}
		out.Candidates = append(out.Candidates, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	qualified := out.Candidates[:0]
	for _, q := range out.Candidates {
		witnessed, err := banditWitness(ctx, db, c.ID, pc.ID, out.LocationID, q.ID, q.basis, q.Name)
		if err != nil {
			return nil, err
		}
		if witnessed {
			qualified = append(qualified, q)
		}
	}
	out.Candidates = qualified
	return out, nil
}

func eligibleBanditCandidate(raw []byte) bool {
	if !faithDisclosedCreature(raw) {
		return false
	}
	return ordinaryBanditNPCData(raw)
}

// SaveBanditAdmission requires the caller's campaign/actor lock and matching reviewed basis.
func SaveBanditAdmission(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, d BanditAdmissionDeclaration, q BanditAdmissionChoice) error {
	slug := d.StatBlock
	if slug == "" {
		slug = BanditStatBlock
	}
	block, err := readRuledFoe(slug, "")
	if err != nil {
		return err
	}
	dist, cover, light := 0, "none", "bright"
	if *d.Admit {
		dist, cover, light = *d.Distance, d.Cover, d.Light
	}
	_, err = db.Exec(ctx, `INSERT INTO srd521_bandit_admissions(campaign_id,actor_id,location_id,npc_id,revision,basis,bandit_version,admitted,distance_feet,cover,light,fresh_uninjured,stat_block,ally)
      VALUES($1,$2,$3,$4,$5,$6,$7,$8, $9,$10,$11,$12,$13,$14)
      ON CONFLICT(campaign_id,actor_id,npc_id) DO UPDATE SET location_id=EXCLUDED.location_id,
      revision=EXCLUDED.revision,basis=EXCLUDED.basis,bandit_version=EXCLUDED.bandit_version,admitted=EXCLUDED.admitted,
      distance_feet=EXCLUDED.distance_feet,cover=EXCLUDED.cover,light=EXCLUDED.light,
      fresh_uninjured=EXCLUDED.fresh_uninjured,stat_block=EXCLUDED.stat_block,ally=EXCLUDED.ally,water='',joined_encounter_id=NULL`, campaign, d.ActorID, d.LocationID, d.NPCID, uuid.New(), q.basis, block.version, *d.Admit, dist, cover, light, *d.Admit && q.NeedsFreshAttestation, slug, d.Ally)
	if err != nil || d.StatBlock != "" || !*d.Admit {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE srd521_bandit_admissions SET admitted=false,fresh_uninjured=false,revision=gen_random_uuid()
      WHERE campaign_id=$1 AND actor_id=$2 AND npc_id<>$3 AND admitted AND joined_encounter_id IS NULL`, campaign, d.ActorID, d.NPCID)
	return err
}

// readAdmittedBandit keeps a pending ruling out of all readers except the
// explicit initiative path. Once joined, the saved encounter owns geometry
// and the exact profile; ordinary HP/condition writes do not orphan a foe.
func readAdmittedBandit(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock, start bool) ([]MartialTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	rulings, err := readBanditAdmissions(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	admitted := []uuid.UUID{}
	for id, a := range rulings {
		if a.admitted && a.location == *pc.CurrentLocationID {
			admitted = append(admitted, id)
		}
	}
	if len(admitted) == 0 {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	size := srd521.CharacterSize(pc.Stats)
	if enc != nil && enc.Status == "active" {
		if start || !slices.ContainsFunc(enc.Actors, func(x combat.EncounterActor) bool { return x.Player && x.ID == pc.ID }) {
			return nil, nil
		}
		var result []MartialTarget
		for _, f := range slices.Concat(joinedFoes(enc, rulings, size, false), joinedFoes(enc, rulings, size, true)) {
			if !slices.Contains(admitted, f.actor.ID) {
				continue
			}
			profile, err := encounterTargetProfile(f.facts, f.block.monster.Sizes)
			if err != nil {
				return nil, err
			}
			result = append(result, MartialTarget{ID: f.actor.ID, Name: f.actor.Name, HP: f.actor.HP, Ally: f.actor.Ally, Space: f.space, Bandit: f.facts.Bandit, Beast: f.facts.Beast, Foe: f.facts.Foe, targetFacts: profile})
		}
		return result, nil
	}
	if !start {
		return nil, nil
	}
	scene, err := banditAdmissionChoices(ctx, db, c, pc, rulings, admitted, 0, lock)
	if err != nil {
		return nil, err
	}
	foes, allies := 0, 0
	joining := slices.DeleteFunc(scene.Candidates, func(q BanditAdmissionChoice) bool {
		switch {
		case !q.Admitted:
			return true
		case q.Ally:
			allies++
			return allies > MaxAdmittedAllies
		}
		foes++
		return foes > MaxAdmittedFoes
	})
	if foes == 0 {
		return nil, nil
	}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	var result []MartialTarget
	for _, q := range joining {
		a := rulings[q.ID]
		block, err := readRuledFoe(a.statBlock, size)
		if err != nil {
			return nil, err
		}
		yes, distance := true, a.distance
		space := combat.Space{DistanceFeet: &distance, LineOfSight: &yes, Cover: a.cover, Light: a.light, Obscurement: "none", GroundPath: &yes, Revision: strings.TrimPrefix(banditAdmissionDigest(q.Revision, a.distance, a.cover, a.light), "bandit-admission-v1:")}
		// A lone Wolf has no pack; several admitted foes are each other's.
		if block.beast != nil && block.beast.PackTactics() && (foes == 1 || q.Ally) {
			no := false
			space.PackAlly = &combat.PackAlly{Present: &no}
		}
		hp, average := q.hp, block.monster.HP.Average
		if q.NeedsFreshAttestation {
			hp = average
		}
		profile, err := encounterTargetProfile(combat.FoeFacts{Bandit: block.bandit, Beast: block.beast, Foe: block.foe}, block.monster.Sizes)
		if err != nil {
			return nil, err
		}
		target := MartialTarget{targetFacts: profile, ID: q.ID, Name: q.Name, HP: hp, Ally: q.Ally, Space: space, Bandit: block.bandit, Beast: block.beast, Foe: block.foe, BanditAdmission: &BanditAdmissionJoin{
			Actor: pc.ID, NPC: q.ID, Location: *pc.CurrentLocationID, Revision: a.revision, Basis: q.basis, StatBlock: a.statBlock, Version: block.version, Average: average, Fresh: q.NeedsFreshAttestation, HP: hp, Water: a.water,
		}}
		target.SpentUses = spentUses(q.uses, now)
		if q.shape != nil {
			if target.Shape, err = BeastFacts(q.shape, block.monster); err != nil {
				return nil, err
			}
		}
		if len(joining) > 1 {
			target.Group = admittedGroup
		}
		result = append(result, target)
	}
	return result, nil
}

// matches reports encounter facts that still name the ruled stat block.
func (r ruledFoe) matches(f combat.FoeFacts) bool {
	switch {
	case r.bandit != nil:
		return f.Bandit != nil && *f.Bandit == *r.bandit
	case r.beast != nil:
		// The target size is the one recorded when the encounter started.
		return f.Beast != nil && f.Beast.Version == r.version && f.Beast.ActionID == r.beast.ActionID
	}
	return f.Foe != nil && f.Foe.Slug == r.foe.Slug && f.Foe.Version == r.version && f.Foe.Size == r.foe.Size
}

// BanditAdmissionJoin never enters a public preview or encounter snapshot.
// It binds the exact selected, locked private ruling to native initiative.
type BanditAdmissionJoin struct {
	Actor, NPC, Location, Revision uuid.UUID
	Basis, StatBlock, Version      string
	Average                        int
	Fresh                          bool
	HP                             int
	// Water is the water that the fight takes place in, or "".
	Water string
}
