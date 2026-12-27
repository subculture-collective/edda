# Dropping to 0 HP

Tracker #2164. SRD 5.2.1 PDF pp. 17–18 ("Dropping to 0 Hit Points", "Death
Saving Throws", "Stabilizing a Character"), p. 181 ("Death Saving Throw"),
p. 188 ("Stable") and p. 191 ("Unconscious"). This covers the player character only.
It is partial evidence, not Full Rules support. A player's melee hit can leave a
foe Unconscious at 1 HP instead of dead; see [knocking out a
creature](source-bound-conditions.md#knocking-out-a-creature-2066).

## Damage

Falls and NPC attacks (Bandit, Wolf, Brown Bear and the fixture foe) pass each
damage source through one engine function in the confirmation transaction:

- Damage that drops the character from above 0 HP to 0 HP kills it when the
  remaining damage is at least its HP maximum. Otherwise the character gains
  the Unconscious condition through `ApplyConditionChange`, which also makes it
  Prone, drops known held items, and ends Concentration. The sheet
  derives the Shield's AC from the build, so the build's Shield goes even when
  no item record holds it. The receipt's `dropped` lists item records only.
  See [Held items](#held-items).
- A Mummy's [Rotting Fist](mummy-glare.md#rotting-fist) that drops the character to
  0 HP kills it and turns it to dust, whatever damage remains.
- Damage at 0 HP is one Death Saving Throw failure, or two from a Critical
  Hit. Damage of at least the HP maximum kills. Damage ends Stable.
- Each Multiattack attack is a separate damage source. Each one rolls against
  the AC the player has then, so a Shield or Shield of Faith that an earlier
  attack removed no longer counts.

## Held items

SRD 5.2.1 p. 191: an Unconscious creature drops whatever it is holding.
Dropped items are unequipped and stay in the inventory, because Edda has no
objects on the ground.

- Equipped weapons and Shields drop. An armor record without `srd521_id`
  (older or hand-made rows) is a Shield when its name contains "shield";
  other armor counts as worn and stays equipped.
- For a single equipped misc item, the server derives held or worn from
  the saved SRD identity and existing item rules. Wands of Magic Detection
  and Magic Missiles drop. A Cloak of Protection, Gauntlets of Ogre Power,
  Ring of Jumping or Ring of Protection stays worn. Attunement and charges
  are unchanged. Item names and free-form held or worn flags cannot supply
  this classification.
- Any other equipped item (misc, consumable or quest, such as a torch or an
  amulet) may be held or worn, and Edda cannot tell which. It stays equipped,
  and the condition receipt lists it in `unclassified` with a `note` that the
  0 HP receipt's reason repeats. Damage and the repair still apply; an item's
  classification never blocks them.
- An active Light keeps shining from a dropped object, as the SRD's Light
  does on any object. The emitter needs the object in the caster's inventory,
  not equipped, so a dropped lit weapon still lights the character's space.
- The repair preview names what drops and what stays unclassified. It
  mentions a Shield only when the character has one. It announces the end
  of Concentration only for the actor’s own active cast at campaign time.
  Replacing a held item invalidates the preview even if its name is unchanged.

## Attacks against an Unconscious player

NPC attacks against an Unconscious player have Advantage. Within 5 feet every
hit is a Critical Hit (the receipt's `auto_critical` names why). A Prone
player gives Advantage within 5 feet and Disadvantage beyond it, so a Bandit's
Light Crossbow at range rolls one d20 when the two cancel.

## Death Saving Throws

`stats.srd521_death_saves` holds `successes`, `failures`, `stable` and `dead`.
It is decoded strictly: an unknown field or impossible count makes every action
unavailable with an adjudication reason.

- **In an encounter** the server rolls the save when the player's turn starts
  at 0 HP and the character is neither Stable nor dead. It runs in the same
  confirmation as the NPC turn that hands the turn back. The player can only
  end the turn while Unconscious.
- **Outside an encounter** Edda has no turn order, so the player confirms each
  save with the `death-save` action (web action menu, TUI `/death-save`). Each
  save stands for the start of one turn and advances campaign time 6 seconds.
  A Stable character uses the same action to wait 1d4 hours and regain 1 HP.

A d20 of 10 or more succeeds and below 10 fails. A 1 counts as two failures.
A 20 regains 1 HP, which ends Unconscious and leaves Prone. Three successes
make the character Stable and reset the counts. Three failures kill it.
Regaining HP clears the counts.

A dead character has no available actions. Only a supported revival, the
isolated spell cohort's [Revivify](spell-cohort.md), brings it back. An
encounter completes when the player dies and hands its conditions back to the
character. Each death the server resolves also saves `stats.srd521_death` with
its campaign second and cause.

A [Death Ward](spell-cohort.md) replaces the first drop to 0 HP with a drop to
1 HP. An ally that starts its turn at 0 HP in an Aura of Life regains 1 HP
instead of making a save or waiting out its Stable recovery.

## Free-text turns

A character that is dead, at 0 HP or Unconscious cannot act, so a free-text
turn never reaches the model. The web story and the TUI show the reason and
point to the `death-save` action (or, in an encounter, to ending the turn).
The check reads the same `srd521_death_saves` and condition state as the
rules actions. A [pending Counterspell decision](counterspell-window.md) comes
first. [Story turns](srd-5.2.1-story-turns.md#when-a-story-turn-is-refused)
lists the other reasons. Edda has no mode in which the model narrates the world while the player waits.

## Characters left at 0 HP by older builds

Before #2211, a fall or NPC attack could leave a character at 0 HP without
the Unconscious condition. Every other action is unavailable for that
character, and its reason says what to do next. Outside an encounter the only
choice is `death-save`. Inside an active encounter `death-save` is refused;
the character can end its turn, or decline a pending opportunity attack (an
older build could offer one, and the turn cannot end while it waits).
Confirming `death-save` once applies Unconscious through
`ApplyConditionChange`, which makes it Prone, drops known held items
(see [Held items](#held-items)), and ends Concentration. It rolls nothing and takes no time; its `srd_death_save` receipt has the event
`unconscious-repair`. The next `death-save` rolls the first save. A repair on
load would write state from a read, and a data migration could not end
Concentration or drop held items, so the repair is an explicit action.

Inside an active encounter the repair runs when the player's turn starts, in
the same confirmation, before that turn's Death Saving Throw. It applies
Unconscious to the encounter's player actor through `ApplyConditionChange`
and rolls nothing; the encounter result carries its receipt as
`unconscious_repair` beside `death_save`. The save that follows uses the
ordinary rules.

The API sends the encounter's `unconscious_repair` and `death_save`, and the
`receipt` of an `srd_death_save` call, as `srd_death_save` resolution events,
live and in history. The web shows each as a 0 HP receipt.

Resolution events are listed in the order the engine resolved them, and the web
shows them in that order. In an encounter turn, each NPC attack comes before the
Concentration saves it caused (`concentration_after_attack` records which attack
caused each one), then the 0 HP receipts, then any effect the clock expired.
Turns saved without that field list their saves after all the attacks.
The turn's narrative text names them in the same order. Narrative that earlier
builds saved is not rewritten.

Every roll is in a durable receipt (`zero_hp` on fall and NPC attack receipts,
`death_save` on the encounter result, `srd_death_save` for the explicit
action). Previews never roll or write. Replays return the saved result.

## Help from an ally

In a fight, companions tend you on their own turns, and those who fought beside you can
help right after it without a ruling: see [Help in a fight](help-in-fights.md).

Outside an encounter a trusted ally NPC can help the Unconscious player with
the `ally-aid` action (web action menu, "At 0 HP"). The player takes no
action; the ally does. Sources: PDF p. 10 and p. 18 (the Help action can
stabilize a creature at 0 HP with a DC 10 Wisdom (Medicine) check), p. 99
(Potion of Healing: a Bonus Action to administer it to a creature within
5 feet) and p. 204 ("Using a Potion").

- **Who can help.** An NPC whose `properties.srd521_ally` holds the
  `aid-player-v1` profile: the shared ally facts from
  [the Cure Wounds ally slice](spell-actions.md#willing-adjacent-ally-263)
  plus `medicine_modifier`, an integer from -5 to +28. The ruling names the
  player (`actor_id`) and the current location, and the NPC is within 5 feet,
  in sight, without cover. Missing, extra, null or mistyped facts leave the NPC
  out. Model tools cannot write the `srd521_ally` namespace.
- **Medicine** (`entry_id: "medicine"`). The ally rolls d20 plus its
  modifier against DC 10. Success makes the player Stable and resets the
  counts. Failure changes nothing. A 20 or a 1 on this check has no special
  effect. It is not offered to a Stable player.
- **Potion** (`entry_id: <item id>`). The ally takes one of the player's own
  Potions of Healing and gives it to the player.
  The helper needs separate authorization to administer it. The player regains 2d4 + 2 HP
  from 0. Unconscious ends through `ApplyConditionChange`, Prone remains, and
  the counts clear. One potion is used. A Stable player can also be healed.
- **Its own potion** (`entry_id: "own-potion"`). A companion who fought beside the
  player in the fight that ended gives a Potion of Healing that it carries.
- **One round.** Each confirmation stands for one 6-second round and advances
  campaign time by 6 seconds. The ally acts first. If the player is still
  dying afterwards (failed Medicine), the round's Death Saving Throw is rolled
  in the same transaction, so repeated attempts are not free.

The confirmation names the helper as `target_id`. Only an ally offered by the
locked, revalidated preview crosses it. The receipt is a `srd_death_save`
tool call with event `ally-stabilize` or `ally-healing`, the check or the
Potion, and any following save as `death_save`. Purchased Potion receipts
show the effect without exposing the private helper ruling or purchase. Previews never
roll or write; replays return the saved receipt; a history failure rolls back
HP, counts, conditions, the potion and the clock. Evidence:
`internal/rules/srd521/ally_aid_test.go`,
`internal/handlers/ally_aid_integration_test.go`,
`internal/handlers/public_medicine_helper_integration_test.go`,
`internal/handlers/public_potion_helper_integration_test.go` and
`frontend/tests/browser/death-save.spec.ts`.

### Author a Medicine helper on the web or in the trusted TUI

In the current character's **GM rulings**, choose **Medicine helper ruling**.
This is available for an eligible level-one Human Fighter (Soldier) or
Cleric (Acolyte) who is Unconscious at 0 HP and not Stable or dead. Select
a disclosed, conscious, willing Priest Acolyte in the same scene. Verify
line of sight and a clear path with no cover within 5 feet. Review and
confirm the ruling. This neither rolls Medicine nor stabilizes the
patient. The ruling authorizes **Medicine only**, not a Potion or a
Healer's Kit.

In the trusted TUI, run `/gm` and then `/gm medicine` to list helpers for
the current scene. After checking the conditions above, enter
`/gm medicine HELPER-ID FEET conscious-willing-clear` with the listed ID
and the distance in feet. Use `/confirm-gm` to save the ruling or
`/cancel-gm` to discard it. The player still chooses whether to request aid.

In the web **Character action** panel, preview **An ally tries to stabilize
you** and select the helper. In the trusted TUI, `/ally-aid medicine` lists
current authorized helpers. Enter `/ally-aid medicine ALLY-ID` to preview
with the selected helper. Use `/confirm-ally-aid` or `/cancel-ally-aid`.
A failed attempt that leaves the patient dying advances one round and
rolls the next Death Saving Throw. If aid is still needed, refresh and
record a new current ruling.

### Author purchased Potion aid on the web; administer it in the TUI

1. While the patient can trade, [enable magic-item trading and open a basic
   Potion of Healing sell offer](basic-potion-market.md). Buy that copy
   with the patient's own coins. Keep it in accessible carried inventory;
   a Potion packed in a Backpack or loaded as animal or vehicle cargo does
   not qualify.
2. When that character is living and Unconscious at 0 HP outside an active
   encounter, open **GM rulings → Purchased Potion help for trusted TUI**.
   Stable patients can use this too. Select the exact purchased Potion and a
   disclosed same-scene helper. Verify a clear path of 0–5 feet and that the
   helper is conscious, willing and able to handle and administer that
   Potion. Review and confirm the ruling. This spends nothing and does not
   heal. Edda does not invent a helper's free hands or grant NPC inventory.
3. Copy the command the web shows into the trusted TUI, or use
   `/ally-aid potion` to list eligible purchased Potion IDs for your current
   character and `/ally-aid potion POTION-ID` to list authorized helpers.
   Use `/ally-aid potion POTION-ID ALLY-ID` to preview the exact selection.
   Review, then `/confirm-ally-aid` to use one Potion or `/cancel-ally-aid`
   to use none. Purchased Potions are **not** administered directly from
   the web character sheet.

A confirmed Potion restores 2d4 + 2 HP, capped by the patient's maximum,
ends Unconscious, leaves Prone in place, and clears the Death Save counts.
The purchased authorization is for that copy and helper only; refresh the
web ruling if the patient, helper, scene or item changes. This does not
enable unassisted use or higher Potion tiers.

### Author purchased Healer’s Kit aid on the Web; apply it in the trusted TUI

1. While the patient can trade, [buy the ordinary listed Healer’s
   Kit](coin-actions.md#player-controls) for **500 Copper Pieces (5 GP)** with
   that character’s own coins. The patient must still carry that exact Kit
   with a use remaining. A helper’s Kit, NPC inventory, or a Kit without the
   matching purchase receipt does not qualify.
2. For a living, Unconscious, unstable patient at 0 HP outside an encounter,
   open **GM rulings → Healer’s Kit helper ruling**. Choose that Kit and a
   disclosed helper in the same scene. Verify a clear path of 0–5 feet and
   that the helper is conscious, willing, and able to use the Kit on this
   patient. Choose **Review Kit helper ruling**, then **Confirm Kit helper
   ruling**. This records private permission for the exact selection.
   The Web form does not display the private authorization token or ask you
   to copy it. Recording permission spends no Kit use and does not stabilize
   the patient.
3. Copy the displayed command into the trusted TUI:
   `/as ACTOR-UUID /purchased-healers-kit KIT-ID ALLY-ID`. Review the exact
   actor, Kit and helper, then use `/confirm-purchased-healers-kit` or
   `/cancel-purchased-healers-kit`. Confirmation spends one use and leaves
   the patient **Stable at 0 HP**, with no roll and no healing. Cancellation
   spends nothing. This does not enable encounter aid.

If delivery is uncertain and the same terminal session still has the exact
action pending, use `/confirm-purchased-healers-kit` again to retry that
request, not to start a fresh preview. This does not promise recovery across
a restart. The legacy `/healers-kit` command remains a separate path; it
does not use this purchased Kit permission.

### TUI selection, cancellation and retry

Replace `POTION-ID` and `ALLY-ID` with the IDs shown by the private TUI
lists or the copied web command. For a different owned character, prefix
the discovery or preview command with `/as NAME`. Confirmation and
cancellation keep the character selected in the preview.

Already-authorized legacy basic Potions can still use the same exact-item
command; the **Inventory** tab shows IDs for recognized legacy stock.
For an existing authorized Healer's Kit, use `/healers-kit KIT-ID` to list
helpers or `/healers-kit KIT-ID ALLY-ID` to preview. Follow with
`/confirm-healers-kit` or `/cancel-healers-kit`. Kit aid uses one Kit use
rather than rolling Medicine.

Cancel dismisses the preview without rolling or spending. If confirmation
delivery is uncertain and the same preview remains pending **in this TUI
session**, repeat its confirmation command. That resends the same action,
not a fresh try. After fully restarting the TUI, check the saved result
before preparing a new action; the pending command is not restored across
processes.

## Not supported

- An ally casting Cure Wounds or Spare the Dying. No stat block of a companion has them;
  a Priest Acolyte casts [Healing Word](help-in-fights.md#companions-and-the-wounded).
- The Unconscious player still cannot drink a potion or cast Cure Wounds.
  `ResolveHealingPotion` refuses 0 HP; `ResolveAdministeredPotion` accepts it
  for a potion given by another creature.
- Falls while at 0 HP, monster death saves, Temporary Hit Points and HP
  maximum reduction.
