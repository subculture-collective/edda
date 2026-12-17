# Travel and environmental hazards

Decision for #150 under #2164 and #2274, continuing #54 and #47. Each row
is one independently reviewable implementation task. Publish the rows as
one checklist under [the current workflow](../issue-workflow.md). A checked
decision supplies no runtime support. Keep the family unsupported through
the final world qualification (#183).

This is an adaptation of the [pinned SRD 5.2.1 under CC BY 4.0](../srd-5.2.1-conformance.md).
Page numbers refer to the printed PDF, SHA-256
`8974902d109d6e63672d7c490bde9ccf052410503d9cfa768237154fbc5e3d87`.

## How to implement a row

Start from #144's declared route, actor and day in `internal/game/travel.go`
and `internal/rules/srd521/travel.go`, or #147's explicit fall in
`internal/game/fall.go`. Ordinary movement and advances of the legacy clock
prove neither travel nor exposure. Keep good roads and terrain caps already
resolved by #144. A declaration must bind the campaign, source, affected
actors, location or area, interval and revision. Never derive a party from
co-location. Use #2063 for Exhaustion levels and #2064 before claiming
downstream penalties. Require #77's concentration, duration and recovery owners and #80's actual item, spell and removal owners wherever named.
Keep an interaction unavailable while any such input or rule is missing.

For each row, preview without dice or writes. On confirmation lock and
revalidate the affected records. Commit costs, elapsed time, source-specific
effects and history together. Test each boundary below on both sides with
fixed dice, competing confirmations, failed history rollback, retry and
reload. Show the same choices and receipts on web and TUI. Reject foreign
actors, invented operands and stale declarations without exposing secret
DCs, unseen hazards or private results. Require Go race, vet and isolated
PostgreSQL evidence plus desktop and phone reconnect for changed clients.

## Travel and movement

ID | Pages | Requires | Acceptance fixture
---|---|---|---
T01 | 12, 192 | #144, explicitly enrolled roster and normal/current Speed | Lock one party position and clock. At half Speed force Slow even on a good road. Just above half retain the route cap. Leave absentees in place.
T02 | 12, 192 | T01, shared check modifiers | Compare Fast, Normal and Slow at minute, hour and day scale. Fast gives 400 ft, 4 mi and 30 mi respectively. Check Perception, Survival and Stealth separately at each pace.
T03 | 192 | #144, #2063, individual travel history | No save through hour eight. At hours nine and ten use DC 11 and 12 Constitution respectively, one level per failure. Split segments and day rollover must preserve the boundary.
T04 | 192 | T01, sustained Speed source and expiry | Speed 60 gives 6 mph and 48 miles in eight hours, 64 Fast or 32 Slow. Floor daily fractions. Test the terrain exception with and without qualifying movement.
T05 | 12 | T01, #2076 and a durable travelling mount and rest record | Double one mounted hour. Reject reuse until that mount finishes a Short or Long Rest. Encounter control alone gives no travel permission.
T06 | 12, 192 | #2075, #2079 and vehicle journey ownership | Use vessel speed without a pace selector and verify crew limits. Page 12 permits ordinary land vehicle pace while 192 generalizes fixed speed. Require an explicit ruling before admitting land vehicles.
T07 | 192 | #144 and a declared navigation check | In forest use Navigation DC 15. Test totals 14 and 15. Only reveal a destination authorized by the route owner.
T08 | 192 | #144 and a known trail with a declared Search check | Forest Search DC 15 applies to Search. Require an explicit tracking ruling for a trail. No automatic Search-to-tracking conversion or hidden destination.
T09 | 192 | #144 and declared yield with inventory capacity | Forest Foraging DC 10. Compare 9 and 10 and grant the authorized yield once. A terrain DC supplies no quantity.
T10 | 14, 181 | encounter movement budget and terrain segments | Charge an extra foot per foot of Difficult Terrain once even with overlapping causes. Refuse overspend before moving.
T11 | 178, 189 | T10 and movement mode | Compare climbing and swimming with and without the matching Speed, including Difficult Terrain. Require a ruling for surfaces or water needing a check.
T12 | 183, 184 | T10, Strength, run-up and legal landing | Compare standing and running high and long jumps at 9 and 10 feet of run-up. Limit by remaining movement and resolve landing separately.

## Exposure

ID | Pages | Requires | Acceptance fixture
---|---|---|---
E01 | 12, 185 | #2063, size and food ledger | Compare half a ration with less than half eaten (DC 10 Constitution). With no food test days four, five and six and the printed recovery restriction.
E02 | 12, 181 | #2063, size and drinking ledger | Below half the daily water requirement add one level at day end. Exactly half avoids it. Require a full day's water before removing dehydration levels.
E03 | 12, 189 | #2063, turn boundaries and air access | Use 1 + Constitution modifier minutes, minimum 30 seconds. Test choking, one level per suffocating turn end and recovery of only these levels when breathing resumes.
E04 | 12, 178 | turn damage and flame state | Test Burning at the start of a turn and extinguishing before the next tick. Preserve independent fire damage.
E05 | 195 | #2063 and temperature history | Compare 1°F and 0°F at hour end. DC 10 Constitution or one level. Cold Resistance or Immunity succeeds automatically.
E06 | 195 | E02, actual armor and Fire defenses | Compare 99°F and 100°F without drinkable water. Test DC 5 then 6, Medium or Heavy armor Disadvantage, automatic Fire defense success and accessible water.
E07 | 195 | T03 and altitude history | At 10,000 feet count two travel hours per actual hour. Compare 29 and 30 days. Above 20,000 feet require native status for acclimation.
E08 | 195 | T11, #2063 | At 100 feet no deep-water save. Below that depth after an hour swimming require DC 10 Constitution or one level unless the creature has a Swim Speed.
E09 | 195 | #2063 and immersion history | Allow Constitution score minutes in frigid water. Each additional minute test DC 10 Constitution or one level. Cover natural adaptation and Cold defenses.
E10 | 195 | T10, #2061 | Slippery Ice costs Difficult Terrain movement. Test DC 10 Dexterity against Prone on first entry per turn and at turn start. Re-entry must not duplicate the first-entry save.
E11 | 195 | E09, area occupancy and load | Persist 3d10 × 10 lb tolerance per 10-foot square of Thin Ice. Equality holds. Excess breaks it and immerses every occupant once.
E12 | 195 | weapon attack and fog owners, #2062, open flames | Strong Wind disadvantages ranged weapon attacks, disperses fog and extinguishes open flames. Verify landing or falling at flying turn end and the separately declared desert sandstorm.
E13 | 195 | visibility, Perception and flame owners | Heavy rain and snowfall lightly obscure and disadvantage Wisdom (Perception). Rain alone extinguishes open flames.

## Curses and contagions

Page 193 distinguishes cursed creatures, magic items, narrative curses and
environmental curses. Bind origin and GM decisions separately. Never infer a
cure from a descriptive label. Page 196 fear and mental stress require their
own declared triggers and confer no automatic curse.

ID | Pages | Requires | Acceptance fixture
---|---|---|---
C01 | 193 | #80 spell identity and condition links | Bestow Curse and Remove Curse must resolve by source instance. Compare spell removal with a narrative suppression ruling, a cursed creature (including a werewolf) and a cursed item. Leave unrelated sources intact.
C02 | 193 | D20 and controller events, C01 | Demonic Possession uses DC 15 Charisma. A rolled 1 hands over control. Later turn-end success restores control while Long Rest success ends possession. Test Dispel Evil and Good independently.
C03 | 194 | rest history and infection identity | Test three days of recuperation, DC 15 Constitution and 24 hours of Advantage on saves against the infection after success. The infection persists.
C04 | 194 | C03 and damage and proximity events | Cackle Fever uses 1d4 days of incubation. Test DC 13 after non-Psychic damage, three successful Long Rest saves, DC 10 turn-start spread within 10 feet, gnome immunity and the 24-hour source-specific exception.
C05 | 194 | C03, #2063, Hit Dice and rest | Sewer Plague requires eligible Humanoid exposure. Test DC 11 infection, 1d4 days of delay and daily DC 11 dawn saves (+1 level on failure, −1 on success, end at zero). Check reduced Hit Dice healing and blocked Long Rest recovery while exhausted.
C06 | 194 | C03, #80 cures and Herbalism Kit | Sight Rot requires tainted water and an eligible Beast or Humanoid. Test DC 15, Blinded, immediate magical cure and three ointment doses totaling 72 hours of suppression.

## Poisons

All rows require a source-bound dose, a confirmed delivery route and
Constitution saves. Check an invalid delivery before spending a dose.
Keep #80 Basic Poison separate. Purchasing and harvesting do not follow
from knowing a price.

ID | Pages | Requires | Acceptance fixture
---|---|---|---
P01 | 197 | #80 inventory, creature state | Separate legal purchase from harvesting. Test DC 20 Intelligence, tool eligibility and the printed failed-harvest exposure boundary.
P02 | 197 | dose and Poisoned | Ingested Assassin’s Blood DC 10. Compare damage and 24-hour Poisoned on failure with the successful save.
P03 | 197 | inhalation and turn start | Burnt Othur Fumes DC 13. Check initial damage and repeated failed saves through the printed stop condition.
P04 | 197–198 | contact and condition links | Crawler Mucus DC 13 links Paralyzed for one minute. Oil of Taggit DC 13 links Unconscious for 24 hours. Test removal of each parent.
P05 | 197 | inhalation and condition links | Essence of Ether DC 15 links Unconscious for eight hours. Malice DC 15 links Blinded for one hour. Waking from Ether by damage or shaking must leave Malice alone.
P06 | 197–198 | ingestion and midnight event | Midnight Tears DC 17 triggers only at midnight. Neutralizing beforehand cancels the pending consequence.
P07 | 198 | ingestion and healing | Pale Tincture DC 16. Test daily repeated damage, the healing restriction and the required successful saves to recover.
P08 | 198 | injury and damage | Purple Worm Poison DC 21, Serpent Venom DC 11 and Wyvern Poison DC 14. Check each printed dice pool and half damage on success.
P09 | 198 | injury and condition links | Spider’s Sting DC 13. Test both sides of the failure margin for Unconscious and the wake condition.
P10 | 198 | ingestion and Poisoned | Torpor DC 15 halves Speed for 4d6 hours. Truth Serum DC 11 prevents knowing lies for one hour. Never reveal private beliefs or invent dialogue.

## Traps

Each task needs a declared trap instance with the printed level band,
trigger, hidden detection and disarm facts, duration and reset. Test a
successful disarm, a miss and a repeated trigger. A failed search reveals
no hidden geometry.

ID | Pages | Requires | Acceptance fixture
---|---|---|---
R01 | 199 | T10 and area damage | Collapsing Roof uses the level table for damage and save DC. Test affected and adjacent creatures and persist the rubble.
R02 | 199 | restraint and object damage | Falling Net targets the first trip-wire crossing. Test DC 10 Dexterity, automatic success for Huge or larger and DC 10 Athletics escape, retaining unrelated restraints.
R03 | 199–200 | area and turn reset | Fire-Casting Statue chooses the printed area and dice by level. Verify the next-turn reset and a target just outside.
R04 | 200 | #147 and T11 | Hidden Pit binds lid, depth and landing. Apply the fall once and verify escape with and without climbing support.
R05 | 200 | weapon attack and poison damage | Poisoned Darts uses the printed attack count and target selection. Test a miss, a hit and excluded targets.
R06 | 200–201 | lock and poison save | Poisoned Needle binds the trapped lock and level table. Compare successful save with failed save and Poisoned duration.
R07 | 201 | T10, initiative and object damage | Rolling Stone rolls initiative at +8. Test 60-foot movement, successive 15-foot reductions, collision and destruction against its threshold.
R08 | 201 | R04 and damage | Spiked Pit uses its own depth and damage table. Verify the spike consequence without duplicating the underlying fall.
