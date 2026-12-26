# Wizard level-zero spell qualification

This finite qualification covers the fifteen cantrips printed in the Wizard
list on SRD 5.2.1 page 79. It is evidence for #2013 and #2014 under the
Wizard decision. The list is source metadata and this document does not grant
class admission, catalogue readiness, Full Rules status, or general play.

`TestWizardPrintedCantripsAreAnExecutableCompleteRoster` verifies each
printed identity, school, casting time, special flag, page and an isolated
resolver. Light uses the carried-object action. The other fourteen spells
use the cohort casting path. The PostgreSQL tests below cover the 22 required
outputs on their own class fixtures. Test files are in `internal/handlers/`.

| Printed spell | School | Flag | Required outputs | PostgreSQL tests |
| --- | --- | --- | --- | --- |
| Acid Splash | Evocation | — | #694 | `evoker_potent_save_integration_test.go` — `TestIntegrationEvokerAcidSplashSuccessfulSave` and `TestIntegrationCircleAreaDamage` in `circle_spells_integration_test.go` |
| Chill Touch | Necromancy | — | #1264 | `arcane_spells_wave1_integration_test.go` — `TestIntegrationChillTouchBlocksHealing` |
| Dancing Lights | Illusion | Concentration | #1281 | `wizard_cantrips_integration_test.go` — `TestIntegrationDancingLights` |
| Elementalism | Transmutation | — | #1051, #1052, #1053 | `ranger_spells_wave2_integration_test.go` — `TestIntegrationRangerDruidcraftAndElementalism` |
| Fire Bolt | Evocation | — | #678 | `sorcerer_metamagic_integration_test.go` — `TestIntegrationSeekingAndEmpoweredFireBolt` |
| Light | Evocation | — | #967 | `light_spell_integration_test.go` — `TestIntegrationLightOnCarriedObject` |
| Mage Hand | Conjuration | — | #1366, #1367 | `wizard_cantrips_integration_test.go` — `TestIntegrationMageHand` |
| Mending | Transmutation | — | #955 | `spell_cohort_integration_test.go` — `TestIntegrationSpellCohort` |
| Message | Transmutation | — | #1070 | `spell_message_integration_test.go` — `TestIntegrationRangerMessage` |
| Minor Illusion | Illusion | — | #1375, #1376 | `minor_illusion_integration_test.go` — `TestIntegrationMinorIllusionSoundStudy`, `TestIntegrationMinorIllusionImageContactAndStudy` |
| Poison Spray | Necromancy | — | #1075 | `ranger_spells_integration_test.go` — `TestIntegrationRangerPoisonSpray` |
| Prestidigitation | Transmutation | — | #1384, #1385, #1386 | `arcane_spells_wave3_integration_test.go` — `TestIntegrationPrestidigitation` |
| Ray of Frost | Evocation | — | #684 | `evoker_potent_attack_integration_test.go` — `TestIntegrationEvokerPotentMissDoesNotApplyRayRider` and `TestIntegrationBestowCurse` in `spell_coverage3_integration_test.go` |
| Shocking Grasp | Evocation | — | #689 | `circle_spells_integration_test.go` — `TestIntegrationCircleEncounter` |
| True Strike | Divination | — | #1429, #1430 | `true_strike_integration_test.go` — `TestIntegrationTrueStrikeWeapon`, `TestIntegrationTrueStrikeTotalLevelAndTypedDamage` |

## Placing the lights and the hand

This is about ruling on the two spells by hand. Without such a ruling
[the storyteller plays them](spell-cohort.md#older-spells-the-storyteller-plays).

On an entitled Wizard or Sorcerer fixture, the campaign owner records one
placement with `PUT /api/v1/campaigns/{id}/character/cantrip-ruling`. Send either
`dancing_lights` or `mage_hand` with the current `actor_id` and `location_id`.
Set `clear_path` to true only when the path is clear. The server assigns revisions.
Players select a spell option, review the cost and confirm using their
own character as the target. Every option uses zero spell slots.

- **Dancing Lights** uses a signed axis in feet from the caster. Supply
  `mode` and an ordered `lights` array. For `lights`, place up to four
  torch-sized lights within 120 feet. Each must be within 20 feet of
  another when there are several. For `form`, supply one position for
  four lights combined into a Medium humanlike shape. Optional `targets`
  bind known `target_id` and `position_feet` pairs to current scene facts.
  Sight checks within 10 feet of a light treat darkness as Dim Light.
  For example, after casting at `[5,15,25,45]`, rule `[50,60,70,90]` and
  choose `move-lights` to move each light 45 feet as a Bonus Action.
  Each light can move up to 60 feet. A light vanishes if it leaves range.
  The spell ends when concentration breaks or one minute passes.
- **Mage Hand** uses `point_distance_feet` from 0 to 30. Choose `manifest`
  for an empty hand or `use` to act immediately. An operation requires a
  known `object_id` and an `operation` of `open-door`, `open-container`,
  `stow`, `retrieve` or `pour`. Edda checks current lock, contents and
  ownership facts for the selected operation. It refuses unknown facts,
  loads over 10 pounds, attacks and magic item activation. A later
  `control-hand` costs a Magic action. Supply the measured `move_feet`
  for movement up to 30 feet. The hand vanishes beyond 30 feet, on recast
  or after one minute. It needs no concentration.

Approach and retreat change distances along the declared axis. Travel
clears scene placements. The browser tests exercise all six choices at
desktop and phone widths with simulated responses. The PostgreSQL tests
exercise the real preview, confirmation, rollback and replay paths.

Adapted from the System Reference Document 5.2.1, pages 79, 121 and 145,
under CC-BY-4.0.
See [SRD conformance](srd-5.2.1-conformance.md) for attribution and the pinned
source hash.
