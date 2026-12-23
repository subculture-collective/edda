//go:build integration

package handlers_test

import (
	"fmt"
	"os"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// place adds a known location to the campaign.
func (f *featureTable) place(name, kind string) (id uuid.UUID) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO locations(campaign_id,name,location_type,player_known,player_visited) VALUES($1,$2,$3,true,true) RETURNING id`, f.campaign, name, kind).Scan(&id))
	return id
}

// component gives the caster a costly component worth so many GP.
func (f *featureTable) component(id string, worth int) uuid.UUID {
	f.t.Helper()
	return f.item(id, fmt.Sprintf(`{"srd521_id":%q,"value_gp":%d}`, id, worth), false)
}

// watcher is someone else in the room, who can watch an illusion or be charmed.
func (f *featureTable) watcher() (id uuid.UUID) {
	f.t.Helper()
	raw, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	f.must(err)
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id) VALUES($1,$2,'Watcher',$3,12,12,1,'active','[]',$4) RETURNING id`, f.campaign, testUserID, raw, f.location()).Scan(&id))
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, id, encodeJSON(f.t, map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 10, "line_of_sight": true, "cover": "none", "willing": false}))
	return id
}

func (f *featureTable) rulingScene() *game.RulingScene {
	f.t.Helper()
	s, err := f.featureEngine().RulingScene(f.t.Context(), f.campaign, testUserID, f.actor)
	f.must(err)
	return s
}

func stageFeet(n int) *int { return &n }
func stageBody(height int) srd521.DisguiseBody {
	return srd521.DisguiseBody{HeightInches: height, Arrangement: "two-arms-two-legs"}
}

func (f *featureTable) stageImage(spell string) srd521.MajorImageRuling {
	yes := true
	r := srd521.MajorImageRuling{Spell: spell, Scene: f.location(), Point: "Doorway", Distance: stageFeet(30), ClearPath: &yes, Visible: &yes, Kind: "object", Dimensions: []int{5, 5, 5}, Appearance: "A stone lion", Observers: []uuid.UUID{f.watcher()}}
	if spell == "" {
		r.Sound, r.Smell, r.Temperature = "A low growl", "Dust", "cool"
	}
	return r
}

// spellStage is what the GM rules before a spell can be cast at a table with no
// encounter: the entry that then casts it, its level, and the ruling.
type spellStage struct {
	entry string
	level int
	rule  func(*featureTable)
}

// stagedSpells are the spells that need a GM ruling of their own.
func stagedSpells() map[string]spellStage {
	yes, no := true, false
	feet, body := stageFeet, stageBody
	disguise := srd521.DisguiseRuling{Actual: body(66), Apparent: body(70), Appearance: "A tall merchant", Build: "same"}
	lore, question := uuid.New(), uuid.New()
	return map[string]spellStage{
		srd521.DancingLightsSpell: {"dancing-lights:lights", 0, func(f *featureTable) {
			f.must(f.featureEngine().DeclareDancingLights(f.t.Context(), f.campaign, testUserID, game.DancingLightsRuling{Actor: f.actor, Location: f.location(), Mode: "lights", ClearPath: &yes, Lights: []int{5, 15, 25, 45}}))
		}},
		srd521.MageHandSpell: {"mage-hand:manifest", 0, func(f *featureTable) {
			f.must(f.featureEngine().DeclareMageHand(f.t.Context(), f.campaign, testUserID, game.MageHandRuling{Actor: f.actor, Location: f.location(), PointDistance: 5, ClearPath: true}))
		}},
		srd521.MinorIllusionSpell: {"minor-illusion:" + srd521.MinorIllusionSound, 0, func(f *featureTable) {
			f.must(f.featureEngine().SetMinorIllusionRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.MinorIllusionRuling{Scene: f.location(), Point: "Old archway", Sound: "A bell", Volume: "loud", Distance: feet(30), ClearPath: &yes, Pattern: "discrete", Offsets: []int{0, 30}, Observers: []uuid.UUID{f.watcher()}}))
		}},
		srd521.MessageSpell: {"message", 0, func(f *featureTable) {
			f.spellRuled(f.target)
			e := f.featureEngine()
			f.must(e.SetMessagePath(f.t.Context(), f.campaign, testUserID, f.actor, game.MessagePathInput{Recipient: f.target, Distance: feet(5), Silence: &no, Barrier: "open", Inches: feet(0), Familiar: &no, KnownBeyond: &no}))
			f.must(e.SetMessageDraft(f.t.Context(), f.campaign, testUserID, f.actor, "Watch the stair."))
		}},
		srd521.DisguiseSelfSpell: {"disguise-self", 1, func(f *featureTable) {
			d := disguise
			d.Scene = f.location()
			f.must(f.featureEngine().SetDisguiseSelfRuling(f.t.Context(), f.campaign, testUserID, f.actor, d))
		}},
		srd521.SilentImageSpell: {"silent-image", 1, func(f *featureTable) {
			f.must(f.featureEngine().SetSilentImageRuling(f.t.Context(), f.campaign, testUserID, f.actor, f.stageImage(srd521.SilentImageSpell)))
		}},
		srd521.FlamingSphereSpell: {"flaming-sphere", 2, func(f *featureTable) {
			f.must(f.featureEngine().DeclareFlamingSphere(f.t.Context(), f.campaign, testUserID, game.FlamingSphereRuling{Actor: f.actor, Location: f.location(), Revision: f.rulingScene().FlamingSphereRevision, Distance: feet(30), Diameter: 5, Ground: &yes, Unoccupied: &yes, ClearPath: &yes, Contacts: []uuid.UUID{}, LightTargets: []game.SphereLightTarget{}}))
		}},
		srd521.ConjureAnimalsSpell: {"conjure-animals", 3, func(f *featureTable) {
			f.must(f.featureEngine().DeclareSpectralPack(f.t.Context(), f.campaign, testUserID, game.PackRuling{Actor: f.actor, Scene: f.location(), Revision: f.rulingScene().SpectralPackRevision, Distance: feet(5), Unoccupied: &yes, Visible: &yes, Clear: &yes, Form: "birds"}))
		}},
		srd521.SendingSpell: {"sending", 3, func(f *featureTable) {
			f.spellRuled(f.target)
			e := f.featureEngine()
			f.must(e.SetSendingContact(f.t.Context(), f.campaign, testUserID, f.actor, game.SendingContact{Recipient: f.target, Met: &yes, SamePlane: &yes, Recognizes: &no}))
			f.must(e.SetSendingDraft(f.t.Context(), f.campaign, testUserID, f.actor, "Meet us at dawn."))
		}},
		srd521.MajorImageSpell: {"major-image", 3, func(f *featureTable) {
			f.must(f.featureEngine().SetMajorImageRuling(f.t.Context(), f.campaign, testUserID, f.actor, f.stageImage("")))
		}},
		srd521.DimensionDoorSpell: {"dimension-door", 4, func(f *featureTable) {
			_, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
			f.must(err)
			_, err = f.featureEngine().DeclareDimensionDoor(f.t.Context(), f.campaign, testUserID, srd521.DimensionDoorRuling{Actor: f.actor, Origin: f.location(), Arrival: f.place("Mapped point", "room"), Revision: game.DoorPose(pc), Mode: "mapped", Offset: &srd521.DoorVector{0, 0, -200}, Free: &yes})
			f.must(err)
		}},
		srd521.SeemingSpell: {"seeming", 5, func(f *featureTable) {
			d := disguise
			d.Scene = f.location()
			f.must(f.featureEngine().SetSeemingRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.SeemingRuling{Scene: f.location(), Recipients: []srd521.SeemingRecipient{{Recipient: f.actor, Disguise: d}}}))
		}},
		srd521.TeleportCircleSpell: {"teleportation-circle", 5, func(f *featureTable) {
			north, south := f.place("North Circle", "room"), f.place("South Circle", "room")
			e := f.featureEngine()
			f.must(e.SetCircleTeleport(f.t.Context(), f.campaign, testUserID, f.actor, srd521.CircleRuling{Initial: []srd521.CircleSigil{{Location: north, Sequence: "alpha", Permanent: true, Plane: "material"}, {Location: south, Sequence: "beta", Permanent: true, Plane: "material"}}}))
			f.must(e.SetCircleTeleport(f.t.Context(), f.campaign, testUserID, f.actor, srd521.CircleRuling{Placement: &srd521.CirclePlacement{Scene: f.location(), Plane: "material", Distance: 10, Radius: 5, Ground: true, Destination: north}}))
		}},
		srd521.SummonDragonSpell: {"summon-dragon:cold-fire", 5, func(f *featureTable) {
			f.must(f.featureEngine().SetSummonDragonPlacement(f.t.Context(), f.campaign, testUserID, f.actor, srd521.DragonPlacement{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{5, 10, 15}, Side: 10}, Distance: feet(60), ClearPath: &yes, Visible: &yes, Unoccupied: &yes}))
		}},
		srd521.ArcaneEyeSpell: {"arcane-eye", 4, func(f *featureTable) {
			f.must(f.featureEngine().SetArcaneEyeRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ArcaneEyeRuling{Location: f.location(), DistanceFeet: feet(30), SightFeet: feet(30), Visible: true, Light: "dark", Obscurement: "none", Observation: "a sealed vault"}))
		}},
		srd521.ArcaneSwordSpell: {"arcane-sword", 7, func(f *featureTable) {
			f.spellRuled(f.target)
			f.must(f.featureEngine().SetArcaneSwordRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ArcaneSwordPoint{Scene: f.location(), Point: uuid.New(), Target: f.target, OriginDistance: feet(90), ClearOrigin: &yes, TargetDistance: feet(5), Cover: "none"}))
		}},
		srd521.ClairvoyanceSpell: {"clairvoyance:seeing", 3, func(f *featureTable) {
			f.must(f.featureEngine().SetClairvoyanceRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ClairvoyanceRuling{Profile: "clairvoyance-location-v1", CasterLocation: f.location(), Destination: f.place("Known distant grove", "room"), DistanceFeet: feet(5280), Familiarity: "visited"}))
		}},
		srd521.ContactOtherPlaneSpell: {"contact-other-plane", 5, func(f *featureTable) {
			f.must(f.featureEngine().SetContactRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ContactRuling{Profile: srd521.ContactRulingProfile, EntityID: uuid.New(), EntityKind: "long-dead-sage", OtherPlane: &yes, Questions: []srd521.ContactQuestionRuling{{ID: question, Question: "Is it open?", Answer: "Yes"}}}))
		}},
		srd521.IdentifySpell: {"identify", 1, func(f *featureTable) {
			cloak := f.item("A cloak", fmt.Sprintf(`{"srd521_id":%q}`, srd521.CloakOfProtectionID), false)
			f.must(f.featureEngine().SetIdentifyRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.IdentifyRuling{Profile: srd521.IdentifyTouchProfile, Location: f.location().String(), Items: []srd521.IdentifyTouch{{ItemID: cloak, Seconds: feet(60), Continuous: &yes}}}))
		}},
		srd521.LegendLoreSpell: {"legend-lore:subject-" + lore.String(), 5, func(f *featureTable) {
			f.must(f.featureEngine().SetLegendLoreRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.LegendLoreRuling{Profile: srd521.LegendLoreProfile, Location: f.location().String(), Subjects: []srd521.LegendLoreSubject{{ID: lore.String(), Subject: "Bronze crown", Kind: "object", Famous: &yes, Summary: "It last belonged to a queen."}}}))
		}},
		srd521.MagicAuraSpell: {"arcanists-magic-aura:mask-as-fey", 2, func(f *featureTable) {
			f.rosterFoe(srd521.FoeSkeleton)
			f.spellRuled(f.target)
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,willing}','true') WHERE id=$1`, f.target)
			f.must(f.featureEngine().SetMagicAuraTouch(f.t.Context(), f.campaign, testUserID, f.actor, game.MagicAuraTouchInput{Target: f.target, Kind: "creature", Touch: &yes}))
		}},
		srd521.MagicMouthSpell: {"magic-mouth", 2, func(f *featureTable) {
			bell := f.item("A bell", `{"srd521_id":"bell"}`, false)
			f.must(f.featureEngine().SetMagicMouthRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.MagicMouthDeclaration{Profile: "magic-mouth-declaration-v1", Location: f.location(), Object: bell, Distance: feet(30), Visible: &yes, CarriedByOther: &no, Spoken: &yes, Message: "Turn back.", DeliverySeconds: 600, TriggerSense: "audible", Trigger: "a silver bell rings", Repeat: &yes}))
		}},
		srd521.MisleadSpell: {"mislead", 5, func(f *featureTable) {
			f.must(f.featureEngine().SetMisleadSpace(f.t.Context(), f.campaign, testUserID, f.actor, srd521.MisleadSpace{Scene: f.location(), Point: uuid.New(), Occupied: &yes}))
		}},
		srd521.ScryingSpell: {"scrying:" + srd521.ScryingLocationChoice, 5, func(f *featureTable) {
			f.must(f.featureEngine().SetScryingLocation(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ScryingLocationRuling{Profile: "scrying-seen-location-v1", CasterLocation: f.location(), Location: f.place("Seen hall", "room"), Seen: &yes, SamePlane: &yes}))
		}},
		srd521.PrivateSanctumSpell: {"private-sanctum", 4, func(f *featureTable) {
			f.must(f.featureEngine().SetPrivateSanctumPlacement(f.t.Context(), f.campaign, testUserID, f.actor, game.SanctumPlacementInput{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{-50, -110, 13}, Side: 100}, Distance: feet(120), Known: &yes, ClearPath: &yes}))
		}},
		srd521.ProgrammedIllusionSpell: {"programmed-illusion", 6, func(f *featureTable) {
			sound := "A bell"
			f.must(f.featureEngine().SetProgrammedIllusionDeclaration(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ProgrammedDeclaration{Site: srd521.IllusionSite{Scene: f.location(), Point: uuid.New(), Corner: []int{0, 2, 6}, Side: 30}, Known: &yes, ClearPath: &yes, Distance: feet(60), Phenomenon: "creature", Appearance: "A brass raven", Behavior: "It bows three times", Sounds: &sound, Seconds: 300, Sense: "audible", Trigger: "a silver bell rings"}))
		}},
		srd521.IllusoryScriptSpell: {"illusory-script", 1, func(f *featureTable) {
			parchment := f.item("Parchment", `{"srd521_id":"parchment"}`, false)
			f.must(f.featureEngine().SetScriptRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.ScriptDeclaration{Profile: "illusory-script-declaration-v1", Location: f.location(), Material: parchment, TouchSeconds: 60, Suitable: &yes, Original: "The gate opens at dawn.", Readers: []uuid.UUID{f.watcher()}, Mode: "alternate", Alternate: "A shopping list", Handwriting: "Careful letters", Language: "Common"}))
		}},
		srd521.HallucinatoryTerrainSpell: {"hallucinatory-terrain", 4, func(f *featureTable) {
			f.exec(`UPDATE locations SET location_type='field' WHERE id=$1`, f.location())
			f.must(f.featureEngine().SetHallucinatoryTerrain(f.t.Context(), f.campaign, testUserID, f.actor, &srd521.HallucinatoryPlacement{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{0, 0, 0}, Side: 150}, Distance: feet(300), ClearPath: &yes, Natural: "field", Apparent: "pond"}, nil))
		}},
		srd521.DetectThoughtsSpell: {"detect-thoughts:read", 2, func(f *featureTable) {
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_sense}',$2::jsonb) WHERE id=$1`, f.target, encodeJSON(f.t, map[string]any{"profile": "sense-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 30, "direction": "east", "barrier": "wood:1", "sense": "thoughts", "kind": "telepathy"}))
			f.spellRuled(f.target)
			f.must(f.featureEngine().SetSurfaceThought(f.t.Context(), f.campaign, testUserID, f.actor, game.SurfaceThoughtRuling{Target: f.target, Text: "The red pennant is the signal."}))
		}},
		srd521.InstantSummonsSpell: {"instant-summons", 6, func(f *featureTable) {
			gem, chain := f.component(srd521.InstantSummonsSapphireID, 1000), f.item("A chain", `{"srd521_id":"chain"}`, false)
			touch := func(id uuid.UUID) srd521.IdentifyTouch {
				return srd521.IdentifyTouch{ItemID: id, Seconds: feet(60), Continuous: &yes}
			}
			f.must(f.featureEngine().SetInstantSummonsRuling(f.t.Context(), f.campaign, testUserID, f.actor, srd521.SummonsTouchRuling{Profile: "instant-summons-touch-v1", Location: f.location(), Sapphires: []srd521.IdentifyTouch{touch(gem)}, Objects: []srd521.SummonsObjectTouch{{Touch: touch(chain), LongestInches: feet(6)}}}))
		}},
	}
}
