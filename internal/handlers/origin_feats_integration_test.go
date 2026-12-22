//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// createdPlayer makes a level 1 Human through the creation endpoint and
// confirms an equipment package.
func createdPlayer(t *testing.T, class, background, pack string) *circleEnv {
	t.Helper()
	return createdSpecies(t, class, background, pack, "human", "")
}

// createdSpecies does the same for any species. An empty lineage takes the
// species' first one.
func createdSpecies(t *testing.T, class, background, pack, species, lineage string) *circleEnv {
	t.Helper()
	api := newCreationAPI(t)
	catalogue := api.options()
	entry := catalogue.Classes[slices.IndexFunc(catalogue.Classes, func(c srd521.ClassCreation) bool { return c.ID == class })]
	rec := api.create(entry.Name, strings.ToUpper(background[:1])+background[1:], firstPicks(catalogue, species, lineage, class, background))
	if rec.Code != http.StatusOK {
		t.Fatalf("creation: %d %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	e.must(json.Unmarshal(rec.Body.Bytes(), &response))
	e.campaign = response.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), "DELETE FROM campaigns WHERE id=$1", e.campaign) })
	rows, err := api.queries.GetPlayerCharacterByCampaign(t.Context(), db.ToPgUUID(e.campaign))
	e.must(err)
	e.mira, e.location = db.FromPgUUID(rows[0].ID), db.FromPgUUID(rows[0].CurrentLocationID)
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.ChooseStartingEquipment, EntryID: pack}))
	return e
}

func (e *circleEnv) chooseFeat(entry string) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: srd521.SelectFeat, EntryID: entry}
}

// feats is the saved feat list of the class record.
func (e *circleEnv) feats() string {
	return e.scalar(`SELECT COALESCE(stats#>'{srd521,features,feats}',stats#>'{srd521,monk,feats}')::text FROM player_characters WHERE id=$1`, e.mira)
}

func (e *circleEnv) resource(id string) string {
	e.t.Helper()
	for _, r := range e.sheetOf(e.mira).Resources {
		if r.ID == id {
			return strconv.Itoa(r.Current) + "/" + strconv.Itoa(r.Maximum)
		}
	}
	return ""
}

// playerText fails on words that name a test record.
func playerText(t *testing.T, v string) {
	t.Helper()
	for _, word := range []string{"isolated", "fixture", "qualified", "test character", "cohort"} {
		if strings.Contains(strings.ToLower(v), word) {
			t.Errorf("a player reads %q: %s", word, v)
		}
	}
}

func TestIntegrationBackgroundGivesItsOriginFeat(t *testing.T) {
	for _, tc := range []struct{ class, background, pack, feat, list string }{
		{"rogue", "criminal", "a", "alert", ""},
		{"fighter", "soldier", "a", "savage-attacker", ""},
		{"monk", "criminal", "a", "alert", ""},
		{"cleric", "acolyte", "a", "magic-initiate", "cleric"},
		{"wizard", "sage", "a", "magic-initiate", "wizard"},
	} {
		t.Run(tc.class+"/"+tc.background, func(t *testing.T) {
			e := createdPlayer(t, tc.class, tc.background, tc.pack)
			sheet := e.sheetOf(e.mira)
			if len(sheet.FeatGrants) != 1 || sheet.FeatGrants[0].Grant != "background" {
				t.Fatalf("grants %+v", sheet.FeatGrants)
			}
			grant := sheet.FeatGrants[0]
			if tc.list == "" {
				if grant.Feat != tc.feat || !srd521.HasFeat(sheet, tc.feat) || len(sheet.CreationChoices) != 0 || e.feats() != `[{"feat": "`+tc.feat+`", "grant": "background"}]` {
					t.Fatalf("%+v, saved %s", grant, e.feats())
				}
				// A record saved before this feat existed has it from its background.
				e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,feats}' #- '{srd521,monk,feats}' WHERE id=$1`, e.mira)
				if old := e.sheetOf(e.mira); !srd521.HasFeat(old, tc.feat) || len(old.CreationChoices) != 0 {
					t.Fatalf("an older record: %+v", old.FeatGrants)
				}
				return
			}
			if grant.Feat != "" || len(grant.InitiateSpells) != 1 || grant.InitiateSpells[0].List != tc.list || len(grant.InitiateSpells[0].Cantrips) < 2 || len(grant.InitiateSpells[0].Spells) < 2 {
				t.Fatalf("open grant %+v", grant)
			}
			if len(sheet.CreationChoices) != 1 || sheet.CreationChoices[0].EntryID != "background/magic-initiate" {
				t.Fatalf("choices %+v", sheet.CreationChoices)
			}
			playerText(t, sheet.CreationChoices[0].Label)
			// Every offered spell can be chosen, for both of its places.
			offer := grant.InitiateSpells[0]
			for i, spell := range offer.Spells {
				first, second := offer.Cantrips[i%len(offer.Cantrips)].ID, offer.Cantrips[(i+1)%len(offer.Cantrips)].ID
				entry := "background/magic-initiate/list=" + tc.list + "+ability=charisma+cantrips=" + first + "," + second + "+spell=" + spell.ID
				if p := e.prepare(e.chooseFeat(entry)); !p.Available {
					t.Errorf("%s: %s", entry, p.Reason)
				}
			}
		})
	}
}

func TestIntegrationBackgroundAlertRaisesInitiative(t *testing.T) {
	e := createdPlayer(t, "rogue", "criminal", "a")
	e.startRoster("Bones", "skeleton", 20, 30)
	dexterity := e.sheetOf(e.mira).Abilities["dexterity"].Modifier.Value
	if got := e.actorOf(e.mira).Initiative; got != 18+dexterity+2 {
		t.Fatalf("Initiative %d, want 18 + %d + Alert's 2", got, dexterity)
	}
}

func TestIntegrationBackgroundSavageAttackerRollsTwice(t *testing.T) {
	e := createdPlayer(t, "fighter", "soldier", "a")
	foe := e.startRoster("Bones", "skeleton", 50, 5)
	sword := uuid.MustParse(e.scalar(`SELECT id::text FROM items WHERE player_character_id=$1 AND name='Greatsword'`, e.mira))
	e.exec(`UPDATE items SET equipped=(id=$2 OR item_type='armor') WHERE player_character_id=$1`, e.mira, sword)
	strike := attackIntent(sword)
	strike.ActorID = e.mira
	e.dice.queue = []int{15, 1, 2, 6, 5}
	hit := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(strike, foe)))
	if hit.SavageAttacker == nil || len(hit.SavageAttacker.Rolls) != 2 {
		t.Fatalf("one damage roll: %+v", hit)
	}
	pick := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDamageChoice, EntryID: srd521.SavageSecond}
	final := receiptAs[srd521.AttackReceipt](t, e.confirm(e.request(pick)))
	if want := 11 + e.sheetOf(e.mira).Abilities["strength"].Modifier.Value; final.Damage != want || e.npcHP(foe) != 50-want {
		t.Fatalf("damage %d, want %d", final.Damage, want)
	}
}

// Each class chooses Magic Initiate on its sheet, casts the level 1 spell once
// without a slot and gets that back on a Long Rest.
func TestIntegrationBackgroundMagicInitiateCasts(t *testing.T) {
	const cleric = "background/magic-initiate/list=cleric+ability=wisdom+cantrips=sacred-flame,guidance+spell=cure-wounds"
	for _, tc := range []struct {
		class, background, pack, entry, cantrip, spell, list string
		slots                                                bool
	}{
		{"fighter", "acolyte", "c", cleric, "sacred-flame", "cure-wounds", "cleric", false},
		{"monk", "acolyte", "a", cleric, "sacred-flame", "cure-wounds", "cleric", false},
		{"cleric", "acolyte", "b", "background/magic-initiate/list=cleric+ability=charisma+cantrips=resistance,spare-the-dying+spell=guiding-bolt", "", "guiding-bolt", "cleric", true},
		{"wizard", "sage", "a", "background/magic-initiate/list=wizard+ability=intelligence+cantrips=fire-bolt,ray-of-frost+spell=magic-missile", "ray-of-frost", "magic-missile", "wizard", true},
		{"warlock", "sage", "a", "background/magic-initiate/list=wizard+ability=charisma+cantrips=fire-bolt,ray-of-frost+spell=magic-missile", "fire-bolt", "magic-missile", "wizard", true},
	} {
		t.Run(tc.class, func(t *testing.T) {
			e := createdPlayer(t, tc.class, tc.background, tc.pack)
			foe := e.creature("Ogre", 100, 30, "none")
			target := foe
			if tc.spell == "cure-wounds" {
				target = e.mira
				e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
			}
			// Another list, a repeated cantrip and a spell Edda can't cast this
			// way are refused.
			for entry, want := range map[string]string{
				strings.Replace(tc.entry, "list="+tc.list, "list=druid", 1): "",
				strings.Replace(tc.entry, "+spell="+tc.spell, "", 1):        "",
				map[string]string{"cleric": strings.Replace(tc.entry, tc.spell, "command", 1), "wizard": strings.Replace(tc.entry, tc.spell, "find-familiar", 1)}[tc.list]: "can't be cast with Magic Initiate in Edda yet",
			} {
				p := e.prepare(e.chooseFeat(entry))
				if p.Available || !strings.Contains(p.Reason, want) {
					t.Errorf("%s: %+v", entry, p)
				}
				playerText(t, p.Reason)
			}
			chosen := e.confirm(e.request(e.chooseFeat(tc.entry)))
			playerText(t, chosen.Narrative)
			sheet := e.sheetOf(e.mira)
			if len(sheet.CreationChoices) != 0 || e.resource("magic-initiate-"+tc.list) != "1/1" {
				t.Fatalf("after the choice: %+v %+v", sheet.CreationChoices, sheet.Resources)
			}
			ids := map[string]int{}
			for _, s := range sheet.Spellcasting.Spells {
				if ids[s.ID]++; ids[s.ID] > 1 {
					t.Errorf("%s is listed twice", s.ID)
				}
			}
			if ids[tc.spell] != 1 || tc.cantrip != "" && ids[tc.cantrip] != 1 {
				t.Fatalf("spells %v", ids)
			}
			if tc.cantrip != "" {
				e.cast(tc.cantrip, 0, foe)
			}
			before := e.resource("spell-slot-1")
			free := e.spell(tc.spell+":initiate-"+tc.list, 1)
			// The web app and /spell name no slot for a cast that spends none.
			offered := e.prepare(e.spell(free.EntryID, 0))
			if !offered.Available || offered.Intent.SlotLevel != 1 {
				t.Fatalf("free cast preview %+v", offered)
			}
			playerText(t, offered.Reason+strings.Join(offered.Options, " "))
			result := e.confirm(e.request(free, target))
			playerText(t, result.Narrative)
			receipt := receiptAs[srd521.CohortCastReceipt](t, result)
			if !strings.Contains(receipt.Reason, "Magic Initiate at level 1, no spell slot") || receipt.SlotsBefore != receipt.SlotsAfter || e.resource("spell-slot-1") != before || e.resource("magic-initiate-"+tc.list) != "0/1" {
				t.Fatalf("free cast %+v", receipt)
			}
			e.unavailable(tc.spell+":initiate-"+tc.list, 1, "since your last Long Rest")
			if tc.slots {
				paid := e.cast(tc.spell, 1, target)
				if paid.SlotsAfter != paid.SlotsBefore-1 || e.resource("spell-slot-1") == before {
					t.Fatalf("slot cast %+v, slots %s", paid, e.resource("spell-slot-1"))
				}
			} else {
				e.unavailable(tc.spell, 1, "No level 1 spell slot remains.")
			}
			e.setClock(24 * 3600)
			rested := e.rest("")
			playerText(t, rested.Narrative)
			if e.resource("magic-initiate-"+tc.list) != "1/1" || e.resource("spell-slot-1") != before {
				t.Fatalf("after a Long Rest: %+v", e.sheetOf(e.mira).Resources)
			}
			if target == e.mira {
				e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
			}
			e.confirm(e.request(free, target))
		})
	}
}

// A Barbarian can't cast the feat's spells while Raging.
func TestIntegrationMagicInitiateWaitsForRageToEnd(t *testing.T) {
	e := createdPlayer(t, "barbarian", "acolyte", "a")
	e.confirm(e.request(e.chooseFeat("background/magic-initiate/list=cleric+ability=wisdom+cantrips=sacred-flame,guidance+spell=healing-word")))
	e.startRoster("Bones", "skeleton", 50, 30)
	if p := e.prepare(e.spell("healing-word:initiate-cleric", 1)); !p.Available {
		t.Fatalf("before the Rage: %s", p.Reason)
	}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterRage}))
	e.unavailable("healing-word:initiate-cleric", 1, "while Raging")
	e.unavailable("sacred-flame", 0, "while Raging")
}

// The first release's Cleric keeps Magic Initiate, and its spent free cast,
// on the class record it gets at level 2.
func TestIntegrationFirstReleaseClericKeepsMagicInitiate(t *testing.T) {
	c := newClassTable(t, "first_release_cleric.json", 1, 10, 300, nil)
	p := &playthrough{classTable: c}
	c.confirm(c.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: p.levelEntry("fixed", c.sheet(), 2)}, uuid.Nil))
	e := &circleEnv{t: t, campaign: c.campaign, location: c.location, mira: c.actor, dice: &cohortDice{face: 3}}
	sheet := e.sheetOf(e.mira)
	if len(sheet.FeatGrants) != 1 || sheet.FeatGrants[0].Feat != "magic-initiate" || e.resource("magic-initiate-cleric") != "1/1" {
		t.Fatalf("grants %+v", sheet.FeatGrants)
	}
	e.cast("detect-magic:initiate-cleric", 1, e.mira)
	e.unavailable("detect-magic:initiate-cleric", 1, "since your last Long Rest")
	// The new level lets the feat change one of its spells.
	e.confirm(e.request(e.chooseFeat("replace/magic-initiate/list=cleric+drop=light+add=resistance")))
	if feats := e.feats(); !strings.Contains(feats, `"resistance"`) || strings.Contains(feats, `"light"`) || !strings.Contains(feats, `"used": true`) {
		t.Fatalf("saved %s", feats)
	}
	if p := e.prepare(e.chooseFeat("replace/magic-initiate/list=cleric+drop=mending+add=thaumaturgy")); p.Available || !strings.Contains(p.Reason, "already replaced a spell") {
		t.Fatalf("a second change at one level: %+v", p)
	}
}
