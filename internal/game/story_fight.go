package game

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// StoryService does what the storyteller's tools may do to the rules state of
// an SRD 5.2.1 campaign: stage a fight, give experience, coins and items, and
// ask for payment.
type StoryService struct{ db statedb.DBTX }

// NewStoryService returns the service that writes through db.
func NewStoryService(db statedb.DBTX) *StoryService { return &StoryService{db: db} }

// storyFightPrefix starts the basis of every admission the storyteller made.
// The owner's own ruling lapses when the character or the creature changes. A
// staged fight holds until the story moves on.
const storyFightPrefix = "story-fight-v1:"

// stagedNameLimit is how many creatures of one name a campaign can have.
const stagedNameLimit = 99

func storyFightBasis(campaign, actor, location, npc uuid.UUID) string {
	return fmt.Sprintf("%s%x", storyFightPrefix, sha256.Sum256([]byte(strings.Join([]string{campaign.String(), actor.String(), location.String(), npc.String()}, " "))))
}

// StagedFight is the fight the storyteller put in front of a character. The
// player starts it on the sheet.
type StagedFight struct {
	Foes []StagedFoe
	// Allies fight beside the character.
	Allies       []StagedFoe
	DistanceFeet int
	Light        string
	// Water says that the fight takes place underwater, and in which water, or is "".
	Water string
}

// StagedFoe is one creature of a staged fight.
type StagedFoe struct {
	ID        uuid.UUID
	Name      string
	StatBlock string
}

// StagedFightBlocks are the stat blocks a staged creature can fight with.
func StagedFightBlocks() ([]tools.FightStatBlock, error) {
	ruled, err := ruledStatBlocks()
	if err != nil {
		return nil, err
	}
	blocks := make([]tools.FightStatBlock, len(ruled))
	for i, b := range ruled {
		blocks[i] = tools.FightStatBlock{Name: b.Name, ChallengeRating: b.CR, XP: b.XP}
	}
	return blocks, nil
}

// StageFight replaces the character's waiting fight with the planned one. Each
// creature is written as if the owner had shown it to the character and
// admitted it to the next fight.
func (s *StoryService) StageFight(ctx context.Context, campaign, actor uuid.UUID, plan tools.FightPlan) (map[string]any, error) {
	c, pc, err := ReadActionSnapshot(ctx, s.db, campaign, actor, uuid.Nil, true)
	if err != nil {
		return nil, fmt.Errorf("read the character: %w", err)
	}
	if !banditRulingActor(c, pc) {
		return nil, errors.New("the character can't fight now")
	}
	if InJar(pc.Stats) {
		return nil, errors.New("the character's soul is in the container of Magic Jar, and nobody can fight it there")
	}
	encounter, err := ReadEncounter(ctx, s.db, campaign)
	if err != nil {
		return nil, fmt.Errorf("read encounter: %w", err)
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, errors.New("a fight is already under way on the character sheet")
	}
	ethereal, err := etherealCreatures(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	if ethereal[actor] {
		return nil, errors.New("the character is on the Ethereal Plane, where no creature here can fight them")
	}
	imprisoned, err := imprisonedCreatures(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	creatures := slices.Concat(plan.Foes, plan.Allies)
	blocks := make([]ruledFoe, len(creatures))
	var used []uuid.UUID
	for id, prison := range imprisoned {
		if srd521.PrisonHides(prison) {
			used = append(used, id)
		}
	}
	objects, err := objectCreatures(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	for id := range objects {
		used = append(used, id)
	}
	// xp is what the foes are worth, beside what the allies are.
	var xp, beside int64
	for i, foe := range creatures {
		if objects[foe.NPCID] {
			return nil, fmt.Errorf("the creature with the npc_id %s is an object now, by True Polymorph, and can't fight", foe.NPCID)
		}
		if imprisoned[foe.NPCID] == srd521.PrisonJar {
			return nil, fmt.Errorf("the soul of the creature with the npc_id %s is in the container of Magic Jar, and it can't fight", foe.NPCID)
		}
		if slices.Contains(used, foe.NPCID) {
			return nil, fmt.Errorf("the creature with the npc_id %s is imprisoned by Imprisonment and can't fight", foe.NPCID)
		}
		if blocks[i], err = readRuledFoe(foe.StatBlock, ""); err != nil {
			return nil, err
		}
		if i >= len(plan.Foes) {
			beside += int64(blocks[i].monster.XP)
			continue
		}
		if foe.StatBlock == srd521.FoeMummy && len(creatures) > 1 {
			return nil, errors.New("a mummy fights alone; stage it without other creatures")
		}
		xp += int64(blocks[i].monster.XP)
	}
	budget, err := encounterBudget(pc.Level)
	if err != nil {
		return nil, err
	}
	if xp > budget.High {
		return nil, fmt.Errorf("these creatures are worth %d XP, more than the %d XP of a high-difficulty fight for this character alone; stage fewer or weaker ones", xp, budget.High)
	}
	if beside > budget.High {
		return nil, fmt.Errorf("the allies are worth %d XP, more than the %d XP of a high-difficulty fight for this character, and would win it alone; choose fewer or weaker ones", beside, budget.High)
	}

	if err := s.withdrawFights(ctx, campaign, actor); err != nil {
		return nil, err
	}
	location := *pc.CurrentLocationID
	if err := releaseUndead(ctx, s.db, campaign, location); err != nil {
		return nil, err
	}
	staged := make([]map[string]any, len(creatures))
	for i, foe := range creatures {
		ally := i >= len(plan.Foes)
		id, name, err := s.stageCreature(ctx, campaign, location, foe, blocks[i], ally, used)
		if err != nil {
			return nil, err
		}
		used = append(used, id)
		if foe.Training != "" {
			if err := s.train(ctx, campaign, id, name, foe.Training); err != nil {
				return nil, err
			}
		}
		if err := s.admitStaged(ctx, campaign, actor, location, id, name, foe.StatBlock, blocks[i].version, ally, plan); err != nil {
			return nil, err
		}
		staged[i] = map[string]any{"npc_id": id.String(), "name": name, "stat_block": foe.StatBlock}
		if foe.Training != "" {
			staged[i]["training"] = foe.Training
		}
		if !ally {
			staged[i]["xp"] = blocks[i].monster.XP
		}
		if body := blocks[i].foe.Body(); body != nil && len(body.Unplayed()) > 0 {
			staged[i]["fight_leaves_out"] = body.Unplayed()
		}
	}
	answer := map[string]any{
		"foes": staged[:len(plan.Foes)], "distance_feet": plan.DistanceFeet, "light": plan.Light,
		"xp": xp, "difficulty": fightDifficulty(budget, xp),
	}
	if plan.Water != "" {
		answer["underwater"] = plan.Water
	}
	if len(plan.Allies) > 0 {
		answer["allies"] = staged[len(plan.Foes):]
	}
	return answer, nil
}

// encounterBudget is the XP budget of a fight against one character alone.
func encounterBudget(level int) (srd521.EncounterBudgets, error) {
	budget, err := srd521.CalculateEncounterBudget([]srd521.EncounterPartyGroup{{Level: level, Count: 1}}, nil)
	return budget.Budgets, err
}

func fightDifficulty(budget srd521.EncounterBudgets, xp int64) string {
	switch {
	case xp <= budget.Low:
		return "low"
	case xp <= budget.Moderate:
		return "moderate"
	}
	return "high"
}

// ClearStagedFight withdraws the fight the storyteller staged, when the story
// has moved on without it. It leaves the owner's own rulings alone.
func ClearStagedFight(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) error {
	return NewStoryService(database).withdrawFights(ctx, campaign, uuid.Nil)
}

// withdrawFights takes every staged creature out of the next fight, and the
// ones the owner admitted for actor.
func (s *StoryService) withdrawFights(ctx context.Context, campaign, actor uuid.UUID) error {
	_, err := s.db.Exec(ctx, `UPDATE srd521_bandit_admissions SET admitted=false,fresh_uninjured=false,revision=gen_random_uuid()
 WHERE campaign_id=$1 AND admitted AND joined_encounter_id IS NULL AND (actor_id=$2 OR starts_with(basis,$3))`,
		db.ToPgUUID(campaign), actor, storyFightPrefix)
	if err != nil {
		return fmt.Errorf("withdraw the waiting fight: %w", err)
	}
	return nil
}

// stagedCreature is a creature of the campaign that may join a staged fight.
type stagedCreature struct {
	id                uuid.UUID
	name              string
	here, alive       bool
	hp                *int
	properties, stats []byte
}

// ready reports why the creature can't fight with block, or "".
func (c stagedCreature) ready(block ruledFoe) string {
	switch {
	case !c.here || !c.alive || c.hp != nil && *c.hp <= 0:
		return "is not alive at the character's location"
	case !eligibleBanditCandidate(c.properties) || !ordinaryBanditNPCData(c.stats):
		return "has rules facts of its own and can't be given a stat block"
	case c.hp != nil && *c.hp > block.monster.HP.Average:
		return fmt.Sprintf("has %d Hit Points, more than the %d of that stat block; choose a stronger one", *c.hp, block.monster.HP.Average)
	}
	return ""
}

// What a new creature of a staged fight thinks of the character.
const (
	stagedFoeDisposition  = -100
	stagedAllyDisposition = 50
)

// stageCreature finds or makes the creature of one planned foe or ally and gives
// it Hit Points when it has none.
func (s *StoryService) stageCreature(ctx context.Context, campaign, location uuid.UUID, foe tools.PlannedFoe, block ruledFoe, ally bool, used []uuid.UUID) (uuid.UUID, string, error) {
	disposition := stagedFoeDisposition
	if ally {
		disposition = stagedAllyDisposition
	}
	if foe.NPCID != uuid.Nil {
		found, err := s.creatures(ctx, campaign, location, foe.NPCID, "")
		if err != nil {
			return uuid.Nil, "", err
		}
		if len(found) == 0 {
			return uuid.Nil, "", fmt.Errorf("no creature has the npc_id %s", foe.NPCID)
		}
		if reason := found[0].ready(block); reason != "" {
			return uuid.Nil, "", fmt.Errorf("%s %s", found[0].name, reason)
		}
		return found[0].id, found[0].name, s.fillHP(ctx, campaign, found[0].id, block)
	}
	for number := 1; number <= stagedNameLimit; number++ {
		name := foe.Name
		if number > 1 {
			name = fmt.Sprintf("%s %d", foe.Name, number)
		}
		if !ValidBanditDisclosureName(name) {
			return uuid.Nil, "", fmt.Errorf("the name %q must be at most 80 letters, digits, spaces, hyphens and apostrophes", foe.Name)
		}
		found, err := s.creatures(ctx, campaign, location, uuid.Nil, name)
		if err != nil {
			return uuid.Nil, "", err
		}
		// Staging the same creatures again finds the ones that wait already.
		if at := slices.IndexFunc(found, func(c stagedCreature) bool { return !slices.Contains(used, c.id) && c.ready(block) == "" }); at >= 0 {
			return found[at].id, found[at].name, s.fillHP(ctx, campaign, found[at].id, block)
		}
		if len(found) > 0 {
			continue
		}
		var id uuid.UUID
		if err := s.db.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,description,disposition,location_id,hp) VALUES($1,$2,$3,$6,$4,$5) RETURNING id`,
			db.ToPgUUID(campaign), name, foe.Description, location, block.monster.HP.Average, disposition).Scan(&id); err != nil {
			return uuid.Nil, "", fmt.Errorf("create %s: %w", name, err)
		}
		return id, name, nil
	}
	return uuid.Nil, "", fmt.Errorf("too many creatures are called %q; use another name", foe.Name)
}

// creatures locks the campaign's creature with this id, or every one with this
// name in any case.
func (s *StoryService) creatures(ctx context.Context, campaign, location, id uuid.UUID, name string) ([]stagedCreature, error) {
	var byID any
	if id != uuid.Nil {
		byID = id
	}
	rows, err := s.db.Query(ctx, `SELECT id,name,COALESCE(location_id=$2,false),alive,hp,properties,stats FROM npcs
 WHERE campaign_id=$1 AND (id=$3 OR $3::uuid IS NULL AND lower(name)=lower($4)) ORDER BY id FOR UPDATE`, db.ToPgUUID(campaign), location, byID, name)
	if err != nil {
		return nil, fmt.Errorf("read creatures: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (stagedCreature, error) {
		var c stagedCreature
		err := row.Scan(&c.id, &c.name, &c.here, &c.alive, &c.hp, &c.properties, &c.stats)
		return c, err
	})
}

func (s *StoryService) fillHP(ctx context.Context, campaign, id uuid.UUID, block ruledFoe) error {
	if _, err := s.db.Exec(ctx, `UPDATE npcs SET hp=$1,updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=$3 AND hp IS NULL`,
		block.monster.HP.Average, db.ToPgUUID(campaign), id); err != nil {
		return fmt.Errorf("set Hit Points: %w", err)
	}
	return nil
}

// allyFeet is how far from the character the allies of a staged fight stand.
const allyFeet = 5

// admitStaged shows the creature to the character and admits it to the next
// fight.
func (s *StoryService) admitStaged(ctx context.Context, campaign, actor, location, npc uuid.UUID, name, slug, version string, ally bool, plan tools.FightPlan) error {
	distance := plan.DistanceFeet
	if ally {
		distance = allyFeet
	}
	basis := storyFightBasis(campaign, actor, location, npc)
	if _, err := s.db.Exec(ctx, `INSERT INTO srd521_bandit_disclosures(campaign_id,actor_id,location_id,npc_id,basis,name) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(campaign_id,actor_id,location_id,npc_id,basis) DO UPDATE SET name=EXCLUDED.name`, db.ToPgUUID(campaign), actor, location, npc, basis, name); err != nil {
		return fmt.Errorf("show %s: %w", name, err)
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO srd521_bandit_admissions(campaign_id,actor_id,location_id,npc_id,revision,basis,bandit_version,admitted,distance_feet,cover,light,fresh_uninjured,stat_block,ally,water)
 VALUES($1,$2,$3,$4,gen_random_uuid(),$5,$6,true,$7,'none',$8,false,$9,$10,$11)
 ON CONFLICT(campaign_id,actor_id,npc_id) DO UPDATE SET location_id=EXCLUDED.location_id,revision=EXCLUDED.revision,basis=EXCLUDED.basis,
  bandit_version=EXCLUDED.bandit_version,admitted=true,distance_feet=EXCLUDED.distance_feet,cover='none',light=EXCLUDED.light,
  fresh_uninjured=false,stat_block=EXCLUDED.stat_block,ally=EXCLUDED.ally,water=EXCLUDED.water,joined_encounter_id=NULL`,
		db.ToPgUUID(campaign), actor, location, npc, basis, version, distance, plan.Light, slug, ally, plan.Water); err != nil {
		return fmt.Errorf("stage %s: %w", name, err)
	}
	return nil
}

// ReadStagedFight returns the fight the storyteller staged for actor and the
// player has not started, or nil. Leaving the place or the creature's death
// takes it away.
func ReadStagedFight(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) (*StagedFight, error) {
	rows, err := database.Query(ctx, `SELECT n.id,n.name,a.stat_block,a.bandit_version,a.distance_feet,a.light,a.ally,a.water FROM srd521_bandit_admissions a
 JOIN npcs n ON n.id=a.npc_id AND n.campaign_id=a.campaign_id AND n.location_id=a.location_id AND n.alive AND n.hp>0
 JOIN player_characters p ON p.id=a.actor_id AND p.campaign_id=a.campaign_id AND p.current_location_id=a.location_id
 WHERE a.campaign_id=$1 AND a.actor_id=$2 AND a.admitted AND a.joined_encounter_id IS NULL AND starts_with(a.basis,$3)
  AND EXISTS(SELECT 1 FROM srd521_bandit_disclosures d WHERE d.campaign_id=a.campaign_id AND d.actor_id=a.actor_id AND d.location_id=a.location_id AND d.npc_id=a.npc_id AND d.basis=a.basis AND d.name=n.name)
 ORDER BY n.name,n.id`, db.ToPgUUID(campaign), actor, storyFightPrefix)
	if err != nil {
		return nil, fmt.Errorf("read the staged fight: %w", err)
	}
	defer rows.Close()
	fight := &StagedFight{}
	for rows.Next() {
		var foe StagedFoe
		var version, light, water string
		var distance int
		var ally bool
		if err := rows.Scan(&foe.ID, &foe.Name, &foe.StatBlock, &version, &distance, &light, &ally, &water); err != nil {
			return nil, fmt.Errorf("read the staged fight: %w", err)
		}
		// The sheet doesn't offer a creature whose stat block has changed since.
		if blockRuled(foe.StatBlock, version) == nil {
			continue
		}
		if ally {
			fight.Allies = append(fight.Allies, foe)
			continue
		}
		fight.DistanceFeet, fight.Light, fight.Water = distance, light, water
		fight.Foes = append(fight.Foes, foe)
	}
	// Allies alone are no fight.
	if err := rows.Err(); err != nil || len(fight.Foes) == 0 {
		return nil, err
	}
	encounter, err := ReadEncounter(ctx, database, campaign)
	if err != nil {
		return nil, fmt.Errorf("read encounter: %w", err)
	}
	if encounter != nil && encounter.Status == "active" {
		return nil, nil
	}
	return fight, nil
}

// PreviewFightAction previews an action as PreviewStoredAction does. A fight
// started without a weapon uses the first equipped one that can start it when
// the character needs one.
func PreviewFightAction(ctx context.Context, database statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	p, err := PreviewStoredAction(ctx, database, c, pc, intent)
	if err != nil || p.Preview.Available || intent.Kind != combat.EncounterStart || intent.EntryID != "" {
		return p, err
	}
	rows, err := database.Query(ctx, `SELECT id::text FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='weapon' AND equipped AND quantity>0 ORDER BY name,id`, db.ToPgUUID(c.ID), db.ToPgUUID(pc.ID))
	if err != nil {
		return nil, err
	}
	weapons, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, id := range weapons {
		intent.EntryID = id
		armed, err := PrepareStoredAction(ctx, database, c, pc, intent, false)
		if err != nil {
			return nil, err
		}
		if armed.Preview.Available {
			return armed, nil
		}
	}
	return p, nil
}
