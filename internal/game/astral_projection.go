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
)

// AstralPlan is what a casting of Astral Projection uses up: a jacinth and a silver bar for
// each of its targets.
type AstralPlan struct {
	Targets int
	Uses    []MaterialShare
}

// MaterialShare is how many pieces a casting takes from one record of a component.
type MaterialShare struct {
	CohortMaterial
	Component string
	Take      int
}

// astralNeeds are the components that each target of the spell uses up.
var astralNeeds = []struct {
	id, one, more string
	gp            int
}{
	{srd521.JacinthID, "jacinth", "jacinths", srd521.JacinthMinGP},
	{srd521.SilverBarID, "silver bar", "silver bars", srd521.SilverBarMinGP},
}

// prepareAstral prepares a casting of Astral Projection. It returns why it can't be done,
// or "".
func prepareAstral(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, trip srd521.Trip, now int, lock bool) (string, error) {
	story := plan.Story
	if srd521.IsAstral(story.Plane) {
		return "You are on the " + srd521.PlaneName(story.Plane) + " already. Cast here, the spell would end at once.", nil
	}
	if reason, err := ownBodyReason(ctx, database, campaign.ID, pc, now, story.Spell.Label); reason != "" || err != nil {
		return reason, err
	}
	// Whoever has nothing to cast it with needs no storyteller to hear that.
	if reason, err := offerAstral(ctx, database, campaign.ID, pc.ID, plan, 1, lock); reason != "" || err != nil {
		return reason, err
	}
	if reason, err := prepareTrip(ctx, database, campaign, pc, plan, trip, lock); reason != "" || err != nil {
		return reason, err
	}
	return offerAstral(ctx, database, campaign.ID, pc.ID, plan, 1+len(story.Trip.Who), lock)
}

// offerAstral finds the components for a number of targets among what the caster owns, the
// cheapest first. An item casts without any.
func offerAstral(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, plan *CohortPlan, targets int, lock bool) (string, error) {
	offer := &AstralPlan{Targets: targets}
	plan.Story.Astral = offer
	if plan.Item != nil {
		return "", nil
	}
	short, owned := false, []string{}
	for _, need := range astralNeeds {
		pieces, err := readCostlyItems(ctx, database, campaign, caster, need.id, need.gp, lock)
		if err != nil {
			return "", err
		}
		left, has := targets, 0
		for _, m := range pieces {
			has += m.Quantity
			if take := min(left, m.Quantity); take > 0 {
				offer.Uses = append(offer.Uses, MaterialShare{CohortMaterial: m, Component: need.id, Take: take})
				left -= take
			}
		}
		short = short || left > 0
		owned = append(owned, counted(has, need.one, need.more))
	}
	if !short {
		return "", nil
	}
	return fmt.Sprintf("%s uses up a jacinth worth %d+ GP and a silver bar worth %d+ GP for you and for each creature that goes along. For %s you need as many of each. You own %s recorded at that worth.",
		plan.Story.Spell.Label, srd521.JacinthMinGP, srd521.SilverBarMinGP, counted(targets, "target", "targets"), joinNames(owned)), nil
}

func counted(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}

// rules say in the preview what the casting uses up.
func (p *AstralPlan) rules() string {
	if p == nil || len(p.Uses) == 0 {
		return ""
	}
	return fmt.Sprintf(" It uses up %s and %s.", counted(p.Targets, "jacinth", "jacinths"), counted(p.Targets, "silver bar", "silver bars"))
}

// costs are what the casting uses up.
func (p *AstralPlan) costs() (out []ActionCost) {
	if p == nil || len(p.Uses) == 0 {
		return nil
	}
	for _, need := range astralNeeds {
		out = append(out, ActionCost{ResourceID: need.id, Amount: p.Targets})
	}
	return out
}

// projectable are those of a company who can send out an astral form, and why the others
// can't.
func (b *sceneBuilder) projectable(company []Traveller) (can []Traveller, cannot []string, err error) {
	for _, t := range company {
		var stored []byte
		var hp int
		query := `SELECT COALESCE(properties,'{}'::jsonb),COALESCE(hp,1) FROM npcs WHERE id=$1 AND campaign_id=$2`
		if t.Party {
			query = `SELECT stats,hp FROM player_characters WHERE id=$1 AND campaign_id=$2`
		}
		if err := b.db.QueryRow(b.ctx, query, t.ID, b.campaign.ID).Scan(&stored, &hp); err != nil {
			return nil, nil, fmt.Errorf("read who goes along: %w", err)
		}
		reason := ""
		switch {
		case hp < 1:
			reason = t.Name + " is at 0 Hit Points."
		case hasSummon(stored):
			reason = t.Name + " is there by a spell, and Edda can't give it an astral form."
		default:
			if reason, err = b.bodyReason(t, stored); err != nil {
				return nil, nil, err
			}
		}
		if reason == "" {
			can = append(can, t)
			continue
		}
		cannot = append(cannot, reason)
	}
	return can, cannot, nil
}

// bodyReason is why a creature with these stats or properties isn't in its own body and
// shape, or "".
func (b *sceneBuilder) bodyReason(t Traveller, stored []byte) (string, error) {
	shape := CreatureShape(stored)
	if t.Party {
		shape = CharacterShape(stored)
	}
	switch {
	case srd521.AstralOf(stored) != nil:
		return t.Name + " is an astral form already.", nil
	case shape != nil:
		return t.Name + " isn't in its own shape.", nil
	case srd521.WindWalkOn(stored, b.now) != nil:
		return "Wind Walk holds " + t.Name + ".", nil
	case !t.Party:
		return "", nil
	case jarOn(stored) != nil:
		return t.Name + "'s soul has left its body.", nil
	}
	mist, err := GaseousFormOn(b.ctx, b.db, b.campaign.ID, t.ID, b.now)
	if err != nil {
		return "", err
	}
	if mist != nil || srd521.DecodeMelded(stored, b.now) != nil || srd521.InWildShape(stored, b.now) {
		return t.Name + " isn't in its own shape.", nil
	}
	return "", nil
}

// hasSummon reports the properties of a creature that a spell called or made, or that
// serves by one.
func hasSummon(properties []byte) bool {
	var stored map[string]json.RawMessage
	return json.Unmarshal(properties, &stored) == nil && len(stored[srd521.SummonKey]) > 0
}

// AstralCompany are the targets of a casting: its caster and who goes along.
func AstralCompany(pc domain.PlayerCharacter, who []Traveller) []EtherealOne {
	out := []EtherealOne{{ID: pc.ID, Name: pc.Name, Party: true, Recorded: true, Caster: true}}
	for _, t := range who {
		out = append(out, EtherealOne{ID: t.ID, Name: t.Name, Party: t.Party, Recorded: t.Recorded})
	}
	return out
}

// ProjectAstral gives one target of the casting m its astral form. Its record is about that
// from now on, and remembers the body as it is.
func ProjectAstral(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, m StoryMagic, one EtherealOne) error {
	form := srd521.AstralForm{CastID: m.Cast.String(), Caster: caster.String(), Location: m.Location.String(), Place: m.Place, Since: m.At}
	var stored []byte
	var hp, maxHP int
	if one.Party {
		if err := database.QueryRow(ctx, `SELECT p.stats,p.hp,p.max_hp,(SELECT COALESCE(jsonb_agg(to_jsonb(i) ORDER BY i.id),'[]'::jsonb) FROM items i WHERE i.campaign_id=p.campaign_id AND i.player_character_id=p.id AND i.quantity>0) FROM player_characters p WHERE p.id=$1 AND p.campaign_id=$2 FOR UPDATE OF p`, one.ID, campaign).Scan(&stored, &hp, &maxHP, &form.Items); err != nil {
			return fmt.Errorf("read the body of %s: %w", one.Name, err)
		}
		stats, err := srd521.EnterAstral(stored, form, hp, maxHP)
		if err != nil {
			return err
		}
		if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, one.ID, campaign, stats); err != nil {
			return fmt.Errorf("project %s: %w", one.Name, err)
		}
		return nil
	}
	if err := database.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb),COALESCE(hp,0) FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive FOR UPDATE`, one.ID, campaign).Scan(&stored, &hp); err != nil {
		return fmt.Errorf("read the body of %s: %w", one.Name, err)
	}
	properties, err := srd521.EnterAstralCreature(stored, form, hp)
	if err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE npcs SET properties=$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, one.ID, campaign, properties); err != nil {
		return fmt.Errorf("project %s: %w", one.Name, err)
	}
	return nil
}

// AstralCreature is a creature whose astral form is out.
type AstralCreature struct {
	ID    uuid.UUID
	Name  string
	Party bool
	Form  srd521.AstralForm
	// up says that the form has Hit Points left, or that nobody has said how many it has.
	up bool
	// at, place and plane are where the form is.
	at           *uuid.UUID
	place, plane string
}

// readAstral are the creatures of a campaign whose astral forms are out, the characters
// first.
func readAstral(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]AstralCreature, error) {
	rows, err := database.Query(ctx, `SELECT c.id,c.name,c.party,c.up,c.at,COALESCE(l.name,''),COALESCE(l.properties->>'`+srd521.PlaneKey+`',''),c.form FROM (
  SELECT id,name,true AS party,hp>0 AS up,current_location_id AS at,stats->'`+srd521.AstralFormKey+`' AS form FROM player_characters WHERE campaign_id=$1 AND stats ? '`+srd521.AstralFormKey+`'
  UNION ALL SELECT id,name,false,alive AND COALESCE(hp,1)>0,location_id,properties->'`+srd521.AstralFormKey+`' FROM npcs WHERE campaign_id=$1 AND properties ? '`+srd521.AstralFormKey+`') c
 LEFT JOIN locations l ON l.id=c.at ORDER BY c.party DESC,c.name,c.id`, campaign)
	if err != nil {
		return nil, fmt.Errorf("read the astral forms: %w", err)
	}
	defer rows.Close()
	var out []AstralCreature
	for rows.Next() {
		var c AstralCreature
		var form []byte
		if err := rows.Scan(&c.ID, &c.Name, &c.Party, &c.up, &c.at, &c.place, &c.plane, &form); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(form, &c.Form); err != nil {
			return nil, fmt.Errorf("read the astral form of %s: %w", c.Name, err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// astralFate is what ends an astral form.
type astralFate int

const (
	// astralStays: the form is on the Astral Plane, and the spell holds it.
	astralStays astralFate = iota
	// astralCut: its cord is cut.
	astralCut
	// astralDown: its body dropped to 0 Hit Points.
	astralDown
	// astralDropped: the form dropped to 0 Hit Points.
	astralDropped
	// astralLeft: the form left the Astral Plane.
	astralLeft
	// astralOver: the spell is over for it.
	astralOver
)

// fate is what becomes of a creature now. casts are the live castings.
func (c AstralCreature) fate(casts []HeldMagic) astralFate {
	switch {
	case c.Form.Cut:
		return astralCut
	case c.Form.Down:
		return astralDown
	case !c.up:
		return astralDropped
	case c.at != nil && !srd521.IsAstral(srd521.PlaneName(c.plane)):
		return astralLeft
	}
	for _, h := range casts {
		if h.Caster.String() != c.Form.Caster {
			continue
		}
		if slices.ContainsFunc(h.Magic, func(m StoryMagic) bool {
			return m.Cast.String() == c.Form.CastID && slices.ContainsFunc(m.Astral, func(one EtherealOne) bool { return one.ID == c.ID })
		}) {
			return astralStays
		}
	}
	return astralOver
}

// AstralReturn is a creature whose astral form is over.
type AstralReturn struct {
	ID    uuid.UUID
	Name  string
	Party bool
	// Down says that the body it is in again dropped to 0 Hit Points.
	Down bool
}

// SettleAstral puts every creature back into its body whose astral form is over, and says
// what became of whom. Magic that takes the creature off the Astral Plane, a drop to 0 Hit
// Points and the end of the spell all come out here.
func SettleAstral(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) ([]AstralReturn, string, error) {
	all, err := readAstral(ctx, database, campaign)
	if err != nil || len(all) == 0 {
		return nil, "", err
	}
	now, err := ReadSpellClock(ctx, database, campaign)
	if err != nil {
		return nil, "", err
	}
	casts, err := readMagicWith(ctx, database, campaign, "astral", true)
	if err != nil {
		return nil, "", err
	}
	var back []AstralReturn
	said, together, order := []string{}, map[string][]string{}, []string{}
	for _, c := range all {
		fate := c.fate(casts)
		if fate == astralStays {
			continue
		}
		stays, err := c.wake(ctx, database, campaign, now, fate)
		if err != nil {
			return nil, "", err
		}
		back = append(back, AstralReturn{ID: c.ID, Name: c.Name, Party: c.Party, Down: fate == astralDown})
		switch fate {
		case astralCut:
			said = append(said, fmt.Sprintf("%s's silver cord is cut. Body and astral form are both dead, and the body lies in %s.", c.Name, c.Form.Place))
		case astralDown:
			end := "is in it again, Unconscious, in " + c.Form.Place
			if !c.Party {
				end = "is dead, in " + c.Form.Place
			}
			said = append(said, fmt.Sprintf("%s's own body dropped to 0 Hit Points. %s ends for %s, who %s.", c.Name, srd521.AstralProjectionLabel, c.Name, end))
		case astralDropped:
			said = append(said, fmt.Sprintf("%s's astral form is gone. %s ends for %s, who is back in their own body in %s.", c.Name, srd521.AstralProjectionLabel, c.Name, c.Form.Place))
		default:
			how := "Back in their own body in " + c.Form.Place
			if fate == astralLeft {
				how = "Off the Astral Plane, the body follows the silver cord. In their own body again, in " + c.place
			}
			if together[how] == nil {
				order = append(order, how)
			}
			together[how] = append(together[how], c.Name)
		}
		if len(stays) > 0 {
			said = append(said, "On the Astral Plane stays what "+c.Name+" picked up there: "+strings.Join(stays, ", ")+".")
		}
	}
	for _, how := range order {
		said = append(said, how+": "+joinNames(together[how])+".")
	}
	for _, h := range casts {
		if err := leaveAstral(ctx, database, campaign, h.Caster, now, back); err != nil {
			return nil, "", err
		}
	}
	// Time went by for the bodies as well.
	return back, strings.Join(said, " "), errors.Join(db.ExpireAid(ctx, database, campaign), db.ExpirePotions(ctx, database, campaign), db.ExpireTimedConditions(ctx, database, campaign))
}

// leaveAstral takes creatures out of a caster's castings of Astral Projection. One that
// holds nobody is over.
func leaveAstral(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, now int, back []AstralReturn) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, caster, now, true)
	if err != nil {
		return err
	}
	for i := range live {
		live[i].Astral = slices.DeleteFunc(slices.Clone(live[i].Astral), func(one EtherealOne) bool {
			return slices.ContainsFunc(back, func(r AstralReturn) bool { return r.ID == one.ID })
		})
	}
	return SaveStoryMagic(ctx, database, campaign, caster, slices.DeleteFunc(live, func(m StoryMagic) bool { return m.Spell == srd521.AstralProjectionSpell && len(m.Astral) == 0 }))
}

// wake ends one astral form. The creature is in its body as that was left. It returns what
// stays on the Astral Plane.
func (c AstralCreature) wake(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int, fate astralFate) (stays []string, err error) {
	// What holds the form has no hold on the body.
	if err := db.ReleasePolymorph(ctx, database, campaign, c.ID); err != nil {
		return nil, err
	}
	if _, err := db.SettlePolymorphs(ctx, database, campaign, now); err != nil {
		return nil, err
	}
	if walk, err := ReadWindWalk(ctx, database, campaign, c.ID, now); err != nil {
		return nil, err
	} else if walk != nil {
		if caster, err := uuid.Parse(walk.Caster); err == nil {
			if err := LeaveWindWalk(ctx, database, campaign, caster, walk.Cast, c.ID, now); err != nil {
				return nil, err
			}
		}
	}
	body, err := uuid.Parse(c.Form.Location)
	if err != nil {
		return nil, fmt.Errorf("read where the body of %s lies: %w", c.Name, err)
	}
	if !c.Party {
		return nil, c.wakeCreature(ctx, database, campaign, body, now, fate)
	}
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, c.ID, campaign).Scan(&stats); err != nil {
		return nil, fmt.Errorf("read the astral form of %s: %w", c.Name, err)
	}
	stats, form, err := srd521.LeaveAstral(stats, now)
	if err != nil {
		return nil, err
	}
	hp := form.Own.HP
	if fate == astralDown {
		hp = 0
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=$3,hp=$4,max_hp=$5,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, c.ID, campaign, stats, hp, form.Own.MaxHP); err != nil {
		return nil, fmt.Errorf("wake %s: %w", c.Name, err)
	}
	if stays, err = wearOwnThings(ctx, database, campaign, c.ID, form.Items, fate == astralLeft); err != nil {
		return nil, err
	}
	switch fate {
	case astralLeft:
		return stays, nil
	case astralCut:
		return stays, dieWithoutBody(ctx, database, campaign, c.ID, body, now)
	}
	return stays, MakeTrip(ctx, database, campaign, c.ID, body, nil)
}

// wakeCreature is wake for a creature that isn't one of the owner's characters. One whose
// body dropped to 0 Hit Points is dead.
func (c AstralCreature) wakeCreature(ctx context.Context, database statedb.DBTX, campaign, body uuid.UUID, now int, fate astralFate) error {
	var stored []byte
	if err := database.QueryRow(ctx, `SELECT properties FROM npcs WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, c.ID, campaign).Scan(&stored); err != nil {
		return fmt.Errorf("read the astral form of %s: %w", c.Name, err)
	}
	properties, form, err := srd521.LeaveAstralCreature(stored, now)
	if err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE npcs SET properties=$3,hp=NULLIF($4::int,0),alive=true,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, c.ID, campaign, properties, form.Own.HP); err != nil {
		return fmt.Errorf("wake %s: %w", c.Name, err)
	}
	if fate == astralLeft {
		return nil
	}
	if err := MakeTrip(ctx, database, campaign, uuid.Nil, body, []Traveller{{ID: c.ID, Name: c.Name}}); err != nil || fate != astralCut && fate != astralDown {
		return err
	}
	cause := srd521.DeathByDamage
	if fate == astralCut {
		cause = srd521.DeathByInstantEffect
	}
	death, err := json.Marshal(srd521.NewDeathRecord(now, cause))
	if err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE npcs SET hp=0,alive=false,properties=jsonb_set(properties,'{`+srd521.DeathRecordKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, c.ID, campaign, death); err != nil {
		return fmt.Errorf("%s dies: %w", c.Name, err)
	}
	return nil
}

// itemColumns are what the record of a body's item holds. A column that a later version adds
// gets its default.
const itemColumns = `id,campaign_id,player_character_id,name,description,item_type,rarity,properties,equipped,quantity,created_at,updated_at`

// wearOwnThings gives a character the possessions of its body back, as items has them: what
// its astral form did with them, it did with their likeness. With left the form left the
// Astral Plane, and what it found there comes along. Otherwise that stays there, and stays
// names it.
func wearOwnThings(ctx context.Context, database statedb.DBTX, campaign, character uuid.UUID, items json.RawMessage, left bool) (stays []string, err error) {
	var own []struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(items, &own); err != nil {
		return nil, fmt.Errorf("read what the body carries: %w", err)
	}
	ids := make([]uuid.UUID, len(own))
	for i, one := range own {
		ids[i] = one.ID
	}
	purse, _, err := ReadCoinHolding(ctx, database, campaign, character, true)
	if err != nil {
		return nil, err
	}
	quantity := `EXCLUDED.quantity`
	if left {
		quantity = `CASE WHEN items.player_character_id=EXCLUDED.player_character_id THEN GREATEST(items.quantity,EXCLUDED.quantity) ELSE EXCLUDED.quantity END`
	} else if _, stays, err = handOver(ctx, database, `UPDATE items SET player_character_id=NULL,equipped=false,properties=properties-'`+srd521.ItemAttunedKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND NOT id=ANY($3) RETURNING id,name`, campaign, character, ids); err != nil {
		return nil, fmt.Errorf("leave what the astral form found: %w", err)
	}
	if _, err := database.Exec(ctx, `UPDATE items SET equipped=false,properties=properties-'`+srd521.ItemAttunedKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND (equipped OR properties ? '`+srd521.ItemAttunedKey+`')`, campaign, character); err != nil {
		return nil, fmt.Errorf("put down what the astral form held: %w", err)
	}
	if _, err := database.Exec(ctx, `INSERT INTO items(`+itemColumns+`) SELECT `+itemColumns+` FROM jsonb_populate_recordset(NULL::items,$1::jsonb) WHERE campaign_id=$2
 ON CONFLICT (id) DO UPDATE SET player_character_id=EXCLUDED.player_character_id,name=EXCLUDED.name,description=EXCLUDED.description,item_type=EXCLUDED.item_type,rarity=EXCLUDED.rarity,properties=EXCLUDED.properties,equipped=EXCLUDED.equipped,quantity=`+quantity+`,updated_at=clock_timestamp()
 WHERE items.campaign_id=EXCLUDED.campaign_id`, []byte(items), campaign); err != nil {
		return nil, fmt.Errorf("give the body its possessions back: %w", err)
	}
	if !left || purse == nil {
		return stays, nil
	}
	// The coins of the richer purse come along.
	has, _, err := ReadCoinHolding(ctx, database, campaign, character, true)
	if err != nil || has == nil {
		return stays, err
	}
	had, err := purse.Coins.ValueCP()
	if err != nil {
		return stays, err
	}
	if value, err := has.Coins.ValueCP(); err != nil || value >= had {
		return stays, err
	}
	if written, err := WriteCoinHolding(ctx, database, campaign, character, has, purse.Coins); err != nil || !written {
		return stays, cmp.Or(err, errors.New("the character's coins changed"))
	}
	return stays, nil
}

// astralReason is why a character can't do this in its astral form, or "".
func astralReason(pc domain.PlayerCharacter, intent ActionIntent) string {
	if (intent.Kind == srd521.AdvanceLevel || srd521.IsCreationChoice(intent.Kind)) && srd521.AstralOf(pc.Stats) != nil {
		return "This is your astral form. That waits until you are back in your own body."
	}
	return ""
}

// projectAstral says on a character's sheet where its body is.
func projectAstral(stats []byte, sheet *srd521.CharacterSheet) {
	if form := srd521.AstralOf(stats); form != nil {
		sheet.Capabilities = append(sheet.Capabilities, srd521.Capability{ID: srd521.AstralFormKey, Label: form.Note(), SourceID: srd521.SourceID(srd521.AstralProjectionSpell)})
	}
}

const astralEnds = "Call end_magic for Astral Projection with which “Name's body” if something drops the body of one of them to 0 Hit Points, with “Name's cord” only if an effect says that it cuts the silver cord, which kills body and form, and with “Name” if the spell ends for that one alone. Without which it ends for all of them"

// astralLines tell the storyteller about the character's astral form, and about the bodies
// that lie where the character is.
func astralLines(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, at *uuid.UUID) ([]string, error) {
	all, err := readAstral(ctx, database, campaign)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	named := func(c AstralCreature) string {
		if c.Party {
			return c.Name
		}
		return fmt.Sprintf("%s (npc_id %s)", c.Name, c.ID)
	}
	if i := slices.IndexFunc(all, func(c AstralCreature) bool { return c.ID == actor }); i >= 0 {
		form, others := all[i].Form, []string{}
		for _, c := range all {
			if c.ID != actor && c.Form.CastID == form.CastID {
				others = append(others, named(c))
			}
		}
		out := "is an astral form on the Astral Plane (Astral Projection). Their own body lies in " + form.Place + ", Unconscious and in suspended animation: it needs no food or air and doesn't age. The form has the same statistics and possessions, and a silvery cord trails from between its shoulder blades and fades from view after 1 foot. What happens to the form doesn't happen to the body, or the other way round"
		if len(others) > 0 {
			out += ". In astral forms by the same spell: " + joinNames(others)
		}
		out += ". Whoever leaves the Astral Plane is in their own body again where they arrive: call move_player when the character goes, and update_npc for anybody else. At 0 Hit Points a form is gone and its creature wakes in its body, which Edda settles. " + astralEnds
		return []string{out}, nil
	}
	lie, away := map[string][]string{}, map[string][]string{}
	for _, c := range all {
		if at != nil && c.Form.Location == at.String() {
			lie[c.Form.Place] = append(lie[c.Form.Place], named(c))
		} else if c.Form.Caster == actor.String() {
			away[c.Form.Place] = append(away[c.Form.Place], named(c))
		}
	}
	var out []string
	for place, names := range lie {
		out = append(out, "is in "+place+", where the own bodies of these creatures lie Unconscious in suspended animation while Astral Projection has their astral forms on the Astral Plane: "+joinNames(names)+". They don't wake while it lasts. "+astralEnds)
	}
	for place, names := range away {
		out = append(out, "has cast Astral Projection, which still has these creatures on the Astral Plane while their own bodies lie in "+place+": "+joinNames(names)+". "+astralEnds)
	}
	slices.Sort(out)
	return out, nil
}

// endAstral ends an Astral Projection in the story: for everybody, for one creature, or
// because something happened to its body or its cord. SettleAstral then says what becomes
// of whom.
func (s *StoryService) endAstral(ctx context.Context, campaign, actor uuid.UUID, at *uuid.UUID, end tools.MagicEnd, now int) (map[string]any, error) {
	if waits, err := waitsForPeace(ctx, s.db, campaign); waits != "" || err != nil {
		return nil, cmp.Or(err, fmt.Errorf("the fight's own rules decide when %s ends", srd521.AstralProjectionLabel))
	}
	all, err := readAstral(ctx, s.db, campaign)
	if err != nil {
		return nil, err
	}
	// The castings that concern the character: their own, one that holds them, and one whose
	// bodies lie where they are.
	casts := map[string]bool{}
	for _, c := range all {
		if c.ID == actor || c.Form.Caster == actor.String() || at != nil && c.Form.Location == at.String() {
			casts[c.Form.CastID] = true
		}
	}
	all = slices.DeleteFunc(all, func(c AstralCreature) bool { return !casts[c.Form.CastID] })
	if len(all) == 0 {
		return nil, errors.New("no Astral Projection that concerns the character is working")
	}
	out := map[string]any{"name": srd521.AstralProjectionLabel, "reason": end.Reason}
	which := strings.ToLower(strings.TrimSpace(end.Which))
	gone, names := astralNamed(all, which, actor), []string{}
	for _, c := range gone {
		names = append(names, c.Name)
	}
	mark := ""
	switch {
	case len(gone) == 0:
		for _, c := range all {
			names = append(names, c.Name)
		}
		return nil, fmt.Errorf("say in which whom you mean: %s", joinNames(names))
	case strings.Contains(which, "cord"):
		mark, out["what"] = "cut", "the silver cord of "+joinNames(names)
	case strings.Contains(which, "body"):
		mark, out["what"] = "down", "the life of the own body of "+joinNames(names)+", which dropped to 0 Hit Points"
	case which != "":
		out["what"] = "for " + joinNames(names)
	}
	for _, c := range gone {
		if mark == "" {
			caster, err := uuid.Parse(c.Form.Caster)
			if err != nil {
				return nil, fmt.Errorf("read who cast the spell: %w", err)
			}
			if err := leaveAstral(ctx, s.db, campaign, caster, now, []AstralReturn{{ID: c.ID}}); err != nil {
				return nil, err
			}
			continue
		}
		query := `UPDATE npcs SET properties=jsonb_set(properties,ARRAY['` + srd521.AstralFormKey + `',$3::text],'true'),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
		if c.Party {
			query = `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['` + srd521.AstralFormKey + `',$3::text],'true'),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`
		}
		if _, err := s.db.Exec(ctx, query, c.ID, campaign, mark); err != nil {
			return nil, fmt.Errorf("note what happened to %s: %w", c.Name, err)
		}
	}
	return out, nil
}

// astralNamed are the creatures that the storyteller's words mean: all of them when it says
// nothing, or the only one there is.
func astralNamed(all []AstralCreature, which string, actor uuid.UUID) []AstralCreature {
	if which == "" {
		return all
	}
	said := func(c AstralCreature) bool { return strings.Contains(which, strings.ToLower(c.Name)) }
	named := slices.DeleteFunc(slices.Clone(all), func(c AstralCreature) bool {
		return !said(c) || slices.ContainsFunc(all, func(o AstralCreature) bool {
			// “Ashley's body” isn't Ash's.
			return said(o) && len(o.Name) > len(c.Name) && strings.Contains(strings.ToLower(o.Name), strings.ToLower(c.Name))
		})
	})
	if len(named) > 0 {
		return named
	}
	if strings.Contains(which, "character") {
		return slices.DeleteFunc(slices.Clone(all), func(c AstralCreature) bool { return c.ID != actor })
	}
	if len(all) == 1 && (strings.Contains(which, "cord") || strings.Contains(which, "body")) {
		return all
	}
	return nil
}
