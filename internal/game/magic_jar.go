package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JarRecord is where the souls of a Magic Jar are. The caster's own body lies where the
// spell was cast (StoryMagic.Location). The container is in no inventory while the spell
// lasts: with the soul inside it is where the character is.
type JarRecord struct {
	// Host is the creature whose body the caster's soul is in, or uuid.Nil while the soul
	// is in the container.
	Host uuid.UUID `json:"host_id,omitzero"`
	Name string    `json:"host,omitempty"`
	// Carried says that the host has the container on it. Otherwise it stands at At.
	Carried bool      `json:"carried,omitempty"`
	At      uuid.UUID `json:"at,omitzero"`
	Where   string    `json:"where,omitempty"`
	// Lost says that the caster's own body is dead.
	Lost bool `json:"lost,omitempty"`
	// Left lies with the own body while the soul is in a host. Worn are the things in it
	// that the caster wore or held, and Attuned the ones they were attuned to.
	Left    *LeftBehind `json:"left,omitempty"`
	Worn    []uuid.UUID `json:"worn,omitempty"`
	Attuned []uuid.UUID `json:"attuned,omitempty"`
	// Gear is what the host had on it.
	Gear []uuid.UUID `json:"gear,omitempty"`

	// near says that the container is within 100 feet of the character, and home that the
	// own body lives and is (settleJar).
	near, home bool
}

func (j *JarRecord) hosted() bool { return j != nil && j.Host != uuid.Nil }

const (
	possessedReason = "Its soul is in the container of a Magic Jar, out of reach of the spell."
	// jarBody names the caster's own body for end_magic.
	jarBody = "body"
)

// settleJar works out what the soul of a live Magic Jar has in reach. The caster is pc.
func settleJar(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, live []StoryMagic) error {
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Jar != nil })
	if i < 0 || pc.CurrentLocationID == nil {
		return nil
	}
	ethereal, err := etherealCreatures(ctx, database, campaign)
	if err != nil {
		return err
	}
	m, here, away := live[i], *pc.CurrentLocationID, ethereal[pc.ID]
	m.Jar.near = !m.Jar.hosted() || m.Jar.Carried || !away && here == m.Jar.At
	m.Jar.home = !m.Jar.Lost && !away && here == m.Location
	return nil
}

// jarOn is the Magic Jar that a character with these stats has going, or nil.
func jarOn(stats []byte) *StoryMagic {
	var stored struct {
		Magic []StoryMagic `json:"srd521_story_magic"`
	}
	if json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	if i := slices.IndexFunc(stored.Magic, func(m StoryMagic) bool { return m.Jar != nil }); i >= 0 {
		return &stored.Magic[i]
	}
	return nil
}

// InJar reports a character whose soul is in the container of a Magic Jar.
func InJar(stats []byte) bool {
	m := jarOn(stats)
	return m != nil && !m.Jar.hosted()
}

// soulKinds are what a soul in the container still does: its senses and its mind work.
var soulKinds = []string{srd521.EndConcentration, srd521.AbilityCheck, srd521.SavingThrow, srd521.SaveDamageResolve, srd521.FailedSaveChoice, srd521.FallResolve, srd521.DeathSave}

// jarReason is why a character whose soul is out of its body can't do this, or "".
func jarReason(pc domain.PlayerCharacter, intent ActionIntent) string {
	m := jarOn(pc.Stats)
	switch {
	case m == nil:
		return ""
	case m.Jar.hosted():
		if intent.Kind == srd521.AdvanceLevel || srd521.IsCreationChoice(intent.Kind) {
			return "You are in the body of " + m.Jar.Name + ". That waits until you are back in your own."
		}
		return ""
	case intent.Kind == srd521.SpellCast && ofSoul(intent.EntryID), slices.Contains(soulKinds, intent.Kind):
		return ""
	}
	return "Your soul is in the container of Magic Jar. From there you can only possess a Humanoid or go back to your own body."
}

// ofSoul reports what a soul in the container does without its body.
func ofSoul(entry string) bool {
	return entry == srd521.MagicJarSpell+":"+srd521.StoryPossess || entry == srd521.MagicJarSpell+":"+srd521.StoryReturn
}

// uses reports a later use that the soul has from where it is.
func (j *JarRecord) uses(choice string) bool {
	switch choice {
	case srd521.StoryPossess, srd521.StoryReturn:
		return !j.hosted()
	case srd521.StoryToJar:
		return j.hosted()
	case srd521.StoryTakeJar:
		return j.hosted() && !j.Carried && j.near
	case srd521.StoryLeaveJar:
		return j.hosted() && j.Carried
	}
	return true
}

// jarNotes say for the player where everything is.
func (m StoryMagic) jarNotes() []string {
	j := m.Jar
	if j == nil {
		return nil
	}
	body := "your own body lies in " + m.Place
	if j.Lost {
		body = "your own body is dead"
	}
	if !j.hosted() {
		return []string{"your soul is in the container", body}
	}
	jar := "the container is in " + j.Where
	if j.Carried {
		jar = "you have the container with you"
	}
	return []string{"you are in the body of " + j.Name, jar, body}
}

// jarLine tells the storyteller where everything is, as what the character has.
func (m StoryMagic) jarLine() string {
	j := m.Jar
	body := "Their own body lies in " + m.Place + ", catatonic, with all it carried. If somebody kills it, call end_magic with which “" + jarBody + "”"
	if j.Lost {
		body = "Their own body is dead, so they die when the spell ends"
	}
	over := " If the container is destroyed or somebody dispels the spell, call end_magic: every soul then goes back to its own body, if that is near and alive, or dies"
	if !j.hosted() {
		return "has cast Magic Jar, and their soul is in the container (“a gem, crystal or reliquary”), which is where the character is now. The soul is aware of what is around the container, but can't speak, move, act or take Reactions. The player possesses a Humanoid or goes back to the body on the character sheet: don't let either happen in the story by itself. When somebody carries the container to another place, call move_player. " + body + "." + over
	}
	jar := "stands in " + j.Where
	if j.Carried {
		jar = "is with the character"
	}
	return fmt.Sprintf("has cast Magic Jar, and is in the body of %s (npc_id %s). Everybody sees %s there. The character controls that body with their own mind and spells. The soul of %s is trapped in the container, which %s: it is aware of what is around it, but can do nothing. Don't have %s act or speak, and don't move them. The player leaves the body on the character sheet. At 0 Hit Points it dies, and Edda settles what becomes of the character. %s.%s", j.Name, j.Host, j.Name, j.Name, jar, j.Name, body, over)
}

// jarRules say in a preview what a later use does.
func (p *StoryPlan) jarRules(choice string) string {
	name := ""
	if i := slices.IndexFunc(p.Live, func(m StoryMagic) bool { return m.Jar != nil }); i >= 0 {
		name = p.Live[i].Jar.Name
	}
	switch choice {
	case srd521.StoryPossess:
		return "As an action your soul goes for the body of a Humanoid that you can see within 100 feet of the container. It makes a Charisma saving throw. On a success it resists, and you can't try it again for 24 hours. On a failure you control its body: you have its Hit Points, Hit Point Dice, Strength, Dexterity, Constitution, Speed and senses, and what it wears and carries. The rest of your sheet stays yours. Your own things stay with your own body."
	case srd521.StoryReturn:
		return "As an action your soul goes back to your own body. The spell ends, and the container is destroyed."
	case srd521.StoryToJar:
		return "As a Magic action you go back to the container, and " + name + " has their body back, with the Hit Points that you leave them. In a fight, the fight is over for you."
	case srd521.StoryTakeJar:
		return "You take the container with you, and " + name + "'s soul in it. It takes no action."
	case srd521.StoryLeaveJar:
		return "You leave the container here, and " + name + "'s soul in it. You can go back to it only from here. It takes no action."
	}
	return ""
}

// prepareJar prepares a casting of Magic Jar, or a later use of the soul that is out of its
// body. It returns why that can't be done, or "".
func prepareJar(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int, lock bool) (string, error) {
	story := plan.Story
	i := slices.IndexFunc(story.Live, func(m StoryMagic) bool { return m.Jar != nil })
	if !srd521.StoryUse(plan.Choice) {
		return ownBodyReason(ctx, database, campaign.ID, pc, now, story.Spell.Label)
	}
	if i < 0 {
		return "", nil
	}
	m := story.Live[i]
	switch plan.Choice {
	case srd521.StoryPossess:
		return preparePossession(ctx, database, campaign, pc, plan, self, now, lock)
	case srd521.StoryReturn:
		if m.Jar.Lost {
			return "Your own body is dead.", nil
		}
		if !m.Jar.home {
			return "Your own body lies in " + m.Place + ", more than 100 feet from the container.", nil
		}
	case srd521.StoryToJar:
		if !m.Jar.near {
			return "The container is in " + m.Jar.Where + ", more than 100 feet from you.", nil
		}
	default:
		return waitsForPeace(ctx, database, campaign.ID)
	}
	return "", nil
}

// ownBodyReason is why a character can't leave its body, as that is now, by the spell with
// this label, or "".
func ownBodyReason(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, label string) (string, error) {
	switch shape := CharacterShape(pc.Stats); {
	case jarOn(pc.Stats) != nil:
		return "Your soul has left your body already. Go back to it first.", nil
	case srd521.AstralOf(pc.Stats) != nil:
		return "This is your astral form. Go back to your own body first.", nil
	case shape != nil:
		return label + " needs your own body. Wait until " + shape.Label() + " ends.", nil
	case srd521.WindWalkOn(pc.Stats, now) != nil:
		return label + " needs your own body in its own shape. Wait until Wind Walk no longer holds you.", nil
	}
	ethereal, err := etherealCreatures(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	if ethereal[pc.ID] {
		return "Your body would stay behind there. Come back from the Ethereal Plane first.", nil
	}
	mist, err := GaseousFormOn(ctx, database, campaign, pc.ID, now)
	if err != nil {
		return "", err
	}
	if mist != nil || srd521.DecodeMelded(pc.Stats, now) != nil {
		return label + " needs your own body in its own shape.", nil
	}
	return "", nil
}

// preparePossession finds the creatures whose bodies the soul can go for.
func preparePossession(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int, lock bool) (string, error) {
	if waits, err := waitsForPeace(ctx, database, campaign.ID); waits != "" || err != nil {
		return waits, err
	}
	all, refused, err := shapeable(ctx, database, campaign, pc, self, cohortNeeds{rangeFeet: srd521.MagicJarFeet, visible: true}, lock)
	if err != nil {
		return "", err
	}
	plan.MaxTargets, plan.Targets = 1, nil
	for _, t := range all {
		if t.Shape.Own == nil {
			continue
		}
		reason, err := hostReason(ctx, database, campaign.ID, pc.ID, t, now)
		if err != nil {
			return "", err
		}
		if reason == "" {
			plan.Targets = append(plan.Targets, t)
			continue
		}
		refused = append(refused, reason)
	}
	plan.Form = refused
	if len(plan.Targets) == 0 {
		return strings.Join(append(refused, "No Humanoid you know of is within 100 feet of the container and in sight. Edda can't put you in the body of a player's character."), " "), nil
	}
	return "", nil
}

// hostBlock is the stat block of a creature that a soul goes for.
func hostBlock(t CohortTarget) (srd521.StatBlock, error) {
	if t.Shape == nil || t.Shape.Own == nil {
		return srd521.StatBlock{}, fmt.Errorf("no stat block for %s", t.Name)
	}
	return srd521.StatBlockNamed(t.Shape.Own.ID[strings.LastIndex(t.Shape.Own.ID, "/")+1:])
}

// hostReason is why a caster's soul can't go for the body of a creature, or "".
func hostReason(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, t CohortTarget, now int) (string, error) {
	if t.Shape.Own.Type != "humanoid" {
		return t.Name + " isn't a Humanoid.", nil
	}
	if reason := t.Shape.heldElsewhere(t.Name); reason != "" {
		return reason, nil
	}
	if t.Shape.Serves {
		return t.Name + " serves by a spell, and Edda can't give their body to another soul.", nil
	}
	if _, err := hostBlock(t); err != nil {
		return "Edda has no stat block to play the body of " + t.Name + " with.", nil
	}
	var properties []byte
	if err := database.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb) FROM npcs WHERE id=$1 AND campaign_id=$2`, t.ID, campaign).Scan(&properties); err != nil {
		return "", fmt.Errorf("read the creature: %w", err)
	}
	if left := srd521.JarResisted(properties, caster.String(), now); left > 0 {
		return fmt.Sprintf("%s resisted you. You can try to possess them again in %s.", t.Name, srd521.TimeLeft(left)), nil
	}
	if srd521.AstralOf(properties) != nil {
		return t.Name + " is an astral form, and Edda can't give that to another soul.", nil
	}
	if conditions, err := srd521.DecodeConditions(properties); err != nil || !conditions.IsZero() {
		return t.Name + " is under a condition, and Edda can't play a body that is.", nil
	}
	held, err := ReadHeldMagic(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	circles, err := readMagicWith(ctx, database, campaign, "barrier", true)
	if err != nil {
		return "", err
	}
	for _, h := range append(held, circles...) {
		for _, m := range h.Magic {
			if slices.ContainsFunc(m.Held, func(one HeldOne) bool { return one.ID == t.ID }) {
				return t.Name + " is under " + m.Contract().Label + ". End that spell first.", nil
			}
			if m.Spell == srd521.MagicCircleSpell && m.Barrier != nil && m.Barrier.Has(t.ID) && !m.Ended(now) {
				return "A Magic Circle wards " + t.Name + " against possession.", nil
			}
		}
	}
	return "", nil
}

// Possess puts a caster's soul into the body of target, whose soul goes into the container
// of m. The caster's things stay with their own body.
func Possess(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m *StoryMagic, target CohortTarget) error {
	block, err := hostBlock(target)
	if err != nil {
		return err
	}
	carries, err := block.HostCarries()
	if err != nil {
		return err
	}
	var stats []byte
	var hp, maxHP int
	j := *m.Jar
	if err := database.QueryRow(ctx, `SELECT p.stats,p.hp,p.max_hp,l.id,l.name FROM player_characters p JOIN locations l ON l.id=p.current_location_id AND l.campaign_id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 FOR UPDATE OF p`, caster, campaign).Scan(&stats, &hp, &maxHP, &j.At, &j.Where); err != nil {
		return fmt.Errorf("read the body the soul leaves: %w", err)
	}
	average, left := block.Monster.HP.Average, 0
	if err := database.QueryRow(ctx, `UPDATE npcs SET hp=COALESCE(hp,$3),location_id=NULL,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive AND COALESCE(hp,$3)>0 RETURNING hp`, target.ID, campaign, average).Scan(&left); err != nil {
		return fmt.Errorf("take the body of %s: %w", target.Name, err)
	}
	if err := WithdrawImprisoned(ctx, database, campaign, target.ID); err != nil {
		return err
	}
	if err := database.QueryRow(ctx, `SELECT COALESCE(array_agg(id ORDER BY id) FILTER (WHERE equipped),'{}'),COALESCE(array_agg(id ORDER BY id) FILTER (WHERE properties->'`+srd521.ItemAttunedKey+`'='true'::jsonb),'{}') FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0`, campaign, caster).Scan(&j.Worn, &j.Attuned); err != nil {
		return fmt.Errorf("read what the body wears: %w", err)
	}
	if j.Left, _, err = LeaveBelongings(ctx, database, campaign, caster); err != nil {
		return err
	}
	if j.Left != nil {
		j.Left.Location, j.Left.Place = m.Location, m.Place
	}
	stats, _, err = srd521.EnterHost(stats, srd521.Host{CastID: m.Cast.String(), Creature: target.ID.String(), Name: target.Name, Block: block.Slug, MaxHP: max(left, average)}, hp, maxHP)
	if err != nil {
		return err
	}
	gear, armor, shield, err := hostGear(ctx, database, campaign, caster, carries)
	if err != nil {
		return err
	}
	j.Gear = gear
	if stats, err = srd521.WearInHost(stats, armor, shield); err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=$3,hp=$4,max_hp=$5,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, caster, campaign, stats, left, max(left, average)); err != nil {
		return fmt.Errorf("enter the body of %s: %w", target.Name, err)
	}
	j.Host, j.Name, j.Carried = target.ID, target.Name, false
	m.Jar = &j
	return nil
}

// hostGear makes items of what a host carries. It wears its armor and its Shield, and holds
// the first of its weapons that its hands are free for.
func hostGear(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, carries []srd521.HostGear) (made []uuid.UUID, armor string, shield bool, err error) {
	armor = "none"
	shield = slices.ContainsFunc(carries, func(g srd521.HostGear) bool { return g.ID == "shield" })
	held := false
	for _, g := range carries {
		properties := map[string]any{"srd521_id": g.ID}
		if g.ComponentGP > 0 {
			properties["value_gp"] = g.ComponentGP
		}
		raw, err := json.Marshal(properties)
		if err != nil {
			return nil, "", false, err
		}
		equipped := g.Worn
		if weapon, ok := srd521.LookupWeapon(g.ID); ok && !held && g.Quantity == 1 && (!shield || !weapon.TwoHanded()) {
			equipped, held = true, true
		}
		if g.Worn && g.ID != "shield" {
			armor = g.ID
		}
		var id uuid.UUID
		if err := database.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,'common',$5,$6,$7) RETURNING id`, campaign, caster, g.Name, g.ItemType, equipped, g.Quantity, raw).Scan(&id); err != nil {
			return nil, "", false, fmt.Errorf("take %s of the body: %w", g.Name, err)
		}
		made = append(made, id)
	}
	return made, armor, shield, nil
}

// leaveHost takes a caster's soul out of its host, whose own soul lives or dies with the
// body. The caster has their own Hit Points and things again, wherever their soul is now.
// What they picked up as the host stays with it, unless their own body is near: stays names
// that.
func leaveHost(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m *StoryMagic, now int, lives bool) (stays []string, err error) {
	if err := db.ReleasePolymorph(ctx, database, campaign, caster); err != nil {
		return nil, err
	}
	if _, err := db.SettlePolymorphs(ctx, database, campaign, now); err != nil {
		return nil, err
	}
	var stats []byte
	var hp int
	var here uuid.UUID
	if err := database.QueryRow(ctx, `SELECT stats,hp,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, caster, campaign).Scan(&stats, &hp, &here); err != nil {
		return nil, fmt.Errorf("read the body the soul leaves: %w", err)
	}
	stats, own, err := srd521.LeaveHost(stats, now)
	if err != nil {
		return nil, err
	}
	if _, err := database.Exec(ctx, `UPDATE items SET quantity=0,equipped=false,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND id=ANY($3)`, campaign, caster, m.Jar.Gear); err != nil {
		return nil, fmt.Errorf("leave the host's things: %w", err)
	}
	if here != m.Location {
		if _, stays, err = LeaveBelongings(ctx, database, campaign, caster); err != nil {
			return nil, err
		}
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=$3,hp=$4,max_hp=$5,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, caster, campaign, stats, own.HP, own.MaxHP); err != nil {
		return nil, fmt.Errorf("leave the host: %w", err)
	}
	if _, err := database.Exec(ctx, `UPDATE items SET equipped=false,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND equipped`, campaign, caster); err != nil {
		return nil, fmt.Errorf("put down what the host held: %w", err)
	}
	if m.Jar.Left != nil {
		if _, err := GatherBelongings(ctx, database, campaign, caster, *m.Jar.Left); err != nil {
			return nil, err
		}
		if _, err := database.Exec(ctx, `UPDATE items SET equipped=equipped OR id=ANY($3),properties=CASE WHEN id=ANY($4) THEN jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.ItemAttunedKey+`}','true'::jsonb) ELSE properties END,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND (id=ANY($3) OR id=ANY($4)) AND quantity>0`, campaign, caster, m.Jar.Worn, m.Jar.Attuned); err != nil {
			return nil, fmt.Errorf("wear the own things again: %w", err)
		}
	}
	if lives && hp > 0 {
		_, err = database.Exec(ctx, `UPDATE npcs SET hp=$3,location_id=$4,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, m.Jar.Host, campaign, hp, here)
	} else {
		var death []byte
		if death, err = json.Marshal(srd521.NewDeathRecord(now, srd521.DeathByDamage)); err != nil {
			return nil, err
		}
		_, err = database.Exec(ctx, `UPDATE npcs SET hp=0,alive=false,location_id=$3,properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.DeathRecordKey+`}',$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, m.Jar.Host, campaign, here, death)
	}
	if err != nil {
		return nil, fmt.Errorf("give %s their body back: %w", m.Jar.Name, err)
	}
	// Time went by for the body as well.
	return stays, errors.Join(db.ExpireAid(ctx, database, campaign), db.ExpirePotions(ctx, database, campaign), db.ExpireTimedConditions(ctx, database, campaign))
}

// LeaveHost puts a caster's soul back into the container of m. The host has its body back,
// or is dead when that is. It says what became of everybody.
func LeaveHost(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m *StoryMagic, now int, lives bool) (string, error) {
	if !m.Jar.hosted() {
		return "", fmt.Errorf("the soul is in no other body")
	}
	stays, err := leaveHost(ctx, database, campaign, caster, m, now, lives)
	if err != nil {
		return "", err
	}
	j := *m.Jar
	said := j.Name + " has their body back"
	if !lives {
		said = j.Name + " is dead"
	}
	if len(stays) > 0 {
		said += ". With that body stays what you picked up: " + strings.Join(stays, ", ")
	}
	m.Jar = &JarRecord{Lost: j.Lost}
	return said, nil
}

// EndJar ends a Magic Jar that is no longer among its caster's spells. The container is
// destroyed, and each soul goes back to its own body, if that is near and alive, or dies.
// hostDied says that the host's body died and the caster's soul found no way back into the
// container, so the caster dies as well. It says what became of everybody.
func EndJar(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m StoryMagic, now int, hostDied bool) (string, error) {
	var pc domain.PlayerCharacter
	if err := database.QueryRow(ctx, `SELECT id,name,stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, caster, campaign).Scan(&pc.ID, &pc.Name, &pc.Stats, &pc.CurrentLocationID); err != nil {
		return "", fmt.Errorf("read the caster: %w", err)
	}
	if err := settleJar(ctx, database, campaign, pc, []StoryMagic{m}); err != nil {
		return "", err
	}
	home, said := m.Jar.home && !hostDied, []string{}
	if m.Jar.hosted() {
		lives := m.Jar.near && !hostDied
		stays, err := leaveHost(ctx, database, campaign, caster, &m, now, lives)
		if err != nil {
			return "", err
		}
		switch {
		case lives:
			said = append(said, m.Jar.Name+" is back in their own body.")
		case hostDied:
			said = append(said, m.Jar.Name+" is dead.")
		default:
			said = append(said, m.Jar.Name+" dies: their body is too far from the container.")
		}
		if len(stays) > 0 {
			said = append(said, "With that body stays what "+pc.Name+" picked up: "+strings.Join(stays, ", ")+".")
		}
	}
	if home {
		return strings.Join(append(said, pc.Name+" is back in their own body."), " "), nil
	}
	if err := dieWithoutBody(ctx, database, campaign, caster, m.Location, now); err != nil {
		return "", err
	}
	return strings.Join(append(said, pc.Name+"'s soul finds no way back to a living body, and "+pc.Name+" dies. The body lies in "+m.Place+"."), " "), nil
}

// LoseJar ends the Magic Jar of a caster whose host died and whose soul didn't get back into
// the container. The caster dies.
func LoseJar(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m StoryMagic, now int) (string, error) {
	live, _, _, err := readStoryMagic(ctx, database, campaign, caster, now, true)
	if err != nil {
		return "", err
	}
	if err := SaveStoryMagic(ctx, database, campaign, caster, slices.DeleteFunc(live, func(l StoryMagic) bool { return l.Cast == m.Cast })); err != nil {
		return "", err
	}
	return EndJar(ctx, database, campaign, caster, m, now, true)
}

// JarOver says what became of everybody in a Magic Jar that is no longer live.
func JarOver(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, was JarOf) (string, error) {
	var lives bool
	if err := database.QueryRow(ctx, `SELECT hp>0 OR COALESCE(stats#>>'{srd521_death_saves,dead}','')<>'true' FROM player_characters WHERE id=$1 AND campaign_id=$2`, was.Caster, campaign).Scan(&lives); err != nil {
		return "", fmt.Errorf("read the caster: %w", err)
	}
	said := []string{was.Name + "'s Magic Jar is over, and the container is destroyed."}
	fate := func(name string, lives bool) {
		if lives {
			said = append(said, name+" is back in their own body.")
			return
		}
		said = append(said, name+" is dead: no living body was near enough for the soul.")
	}
	if was.Hosted() {
		var host bool
		if err := database.QueryRow(ctx, `SELECT alive FROM npcs WHERE id=$1 AND campaign_id=$2`, was.Magic.Jar.Host, campaign).Scan(&host); err != nil {
			return "", fmt.Errorf("read the host: %w", err)
		}
		fate(was.Magic.Jar.Name, host)
	}
	fate(was.Name, lives)
	return strings.Join(said, " "), nil
}

// dieWithoutBody kills a character whose soul has no body to go to. The body lies at a place.
func dieWithoutBody(ctx context.Context, database statedb.DBTX, campaign, id, at uuid.UUID, now int) error {
	death, err := json.Marshal(srd521.NewDeathRecord(now, srd521.DeathByInstantEffect))
	if err != nil {
		return err
	}
	if err := MakeTrip(ctx, database, campaign, id, at, nil); err != nil {
		return err
	}
	h, _, _, err := ReadCasterMagic(ctx, database, campaign, id)
	if err != nil {
		return err
	}
	if err := DropStone(ctx, database, campaign, id, h.Concentration, now); err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET hp=0,stats=(stats#-'{srd521,casting,concentration}')||jsonb_build_object('srd521_death_saves','{"dead":true}'::jsonb,'`+srd521.DeathRecordKey+`',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, id, campaign, death); err != nil {
		return fmt.Errorf("the character dies: %w", err)
	}
	return SteedVanishes(ctx, database, campaign, id)
}

// SteedVanishes removes the dead caster's steed (Find Steed's "if you die").
func SteedVanishes(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID) error {
	_, err := database.Exec(ctx, `UPDATE npcs SET alive=false,hp=0,location_id=NULL,updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'=$2 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$3 AND alive`, campaign, srd521.FindSteedSpell, caster.String())
	return err
}

// JarOf is a character's Magic Jar: who cast it, and whether they are in a host.
type JarOf struct {
	Caster uuid.UUID
	Name   string
	HP     int
	Magic  StoryMagic
	// At is where the character is.
	At *uuid.UUID
}

// Hosted says that the caster's soul is in another body.
func (j JarOf) Hosted() bool { return j.Magic.Jar.hosted() }

// Near says that the container is within 100 feet of the character.
func (j JarOf) Near() bool { return j.Magic.Jar.near }

// ReadJars are the live castings of Magic Jar of a campaign.
func ReadJars(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]JarOf, error) {
	rows, err := database.Query(ctx, `SELECT id,name,hp,current_location_id,stats FROM player_characters WHERE campaign_id=$1 AND stats->'`+StoryMagicKey+`' @> '[{"spell":"`+srd521.MagicJarSpell+`"}]' ORDER BY id`, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the live Magic Jars: %w", err)
	}
	var out []JarOf
	for rows.Next() {
		var j JarOf
		var stats []byte
		if err := rows.Scan(&j.Caster, &j.Name, &j.HP, &j.At, &stats); err != nil {
			rows.Close()
			return nil, err
		}
		if m := jarOn(stats); m != nil {
			j.Magic = *m
			out = append(out, j)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, j := range out {
		if err := settleJar(ctx, database, campaign, domain.PlayerCharacter{ID: j.Caster, CurrentLocationID: j.At}, []StoryMagic{j.Magic}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// awayFromBody are the creatures that no spell reaches because a Magic Jar has their souls:
// each host, and each caster in a container that isn't where their own body lies.
func awayFromBody(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]uuid.UUID, error) {
	jars, err := ReadJars(ctx, database, campaign)
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, j := range jars {
		if j.Hosted() {
			out = append(out, j.Magic.Jar.Host)
		} else if j.At == nil || *j.At != j.Magic.Location {
			out = append(out, j.Caster)
		}
	}
	return out, nil
}

// endStoryJar ends the Magic Jar at i among a character's live story spells.
func endStoryJar(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, live []StoryMagic, i int) (string, error) {
	ended := live[i]
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return "", err
	}
	if err := SaveStoryMagic(ctx, database, campaign, actor, slices.Delete(slices.Clone(live), i, i+1)); err != nil {
		return "", err
	}
	return EndJar(ctx, database, campaign, actor, ended, now, false)
}

// endJar ends a Magic Jar that the story broke, or kills the body that waits for its soul.
func (s *StoryService) endJar(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd, live []StoryMagic, i int) (map[string]any, error) {
	if waits, err := waitsForPeace(ctx, s.db, campaign); waits != "" || err != nil {
		return nil, cmp.Or(err, fmt.Errorf("the fight's own rules decide when %s ends", end.Spell))
	}
	out := map[string]any{"name": live[i].Contract().Label, "reason": end.Reason}
	if strings.EqualFold(strings.TrimSpace(end.Which), jarBody) {
		live = slices.Clone(live)
		j := *live[i].Jar
		j.Lost, live[i].Jar = true, &j
		out["what"] = "the life of the character's own body, not the spell. Their soul lives on where it is"
		return out, SaveStoryMagic(ctx, s.db, campaign, actor, live)
	}
	said, err := endStoryJar(ctx, s.db, campaign, actor, live, i)
	out["then"] = said
	return out, err
}

// SaveJar stores what changed of a character's Magic Jar.
func SaveJar(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m StoryMagic, now int) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, caster, now, true)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(live, func(l StoryMagic) bool { return l.Cast == m.Cast })
	if i < 0 {
		return pgx.ErrNoRows
	}
	live[i] = m
	return SaveStoryMagic(ctx, database, campaign, caster, live)
}
