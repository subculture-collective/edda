# Cleric casting and Life Domain features (#503, #556, #557, #560, #565, #566, #571, #574, #575, #579, #581, #582)

Part of #2159. These run on the isolated [class feature fixtures](class-features.md):
an entitled Cleric of any level from 1 to 20, built as in [class
resources](class-resources.md). No player can reach one, and nothing here adds
class creation, production multiclass entry or other production eligibility.
Source facts are adapted from SRD 5.2.1 PDF pp. 36-40 and 97-106.

## Spellcasting (#556, #503)

A Cleric of the class feature fixture casts through the same [spell
cohort](spell-cohort.md) preview and confirmation path as the Druid and Paladin
(see [Druid features](druid-features.md#spellcasting-637)). It is not the spell
cohort Cleric, which has its own profile and slot ledger. The entitlement is
`stats.srd521.casting.spell_cohort` with profile `cleric-cast-isolated-v1`,
`isolated_entitlement` and the prepared `spells`, beside `verbal`, `somatic` and
`focus` (the Holy Symbol). It holds no slots and no public API writes it.

| Rule | Cleric |
|---|---|
| Ability | Wisdom. Spell attack bonus is Proficiency Bonus plus Wisdom; save DC is 8 plus both. |
| Slots | The full caster table in the class feature ledger. |
| List | The printed Cleric list: 109 entries, `testdata/cleric_spell_list.json`, built from the spell records (#503). Identity is the exact spell ID: an alias or a source-version prefix is not a member. Membership is selection data and grants no casting; a listed spell with no cohort effect can't be prepared. |
| Prepared | Distinct cohort spells on the list: 3, 4 or 5 cantrips (levels 1, 4, 10) and `ClericPreparedCount(level)` leveled spells (4 at level 1, 9 at level 5, 22 at level 20), each of a level the Cleric has slots for. |
| Life Domain spells | A Life Domain Cleric's domain spells are always prepared, outside both counts, and are Cleric spells. See below. |
| Focus | The Holy Symbol replaces only a Material component that has no price and isn't consumed. |
| Rituals | A prepared spell with the Ritual tag casts as a Ritual: no slot, 10 minutes longer, no upcast. |
| No free casts | Spell Mastery and Signature Spells are the Wizard's, Natural Recovery the Druid's. |

## Choosing and changing spells (#557)

The `cleric-choice` action changes the saved prepared spells through the same
preview, confirmation and receipt as [creation choices](creation-choices.md).
The entry is composed by the player:

| Entry | Effect |
|---|---|
| `learn-cantrip/<spell>` | prepare a Cleric cantrip while fewer than the table's count (plus a Thaumaturge's extra one) are held |
| `learn-spell/<spell>` | prepare a Cleric spell of a level the Cleric has slots for while fewer than the table's count are held |
| `swap-cantrip/<old>/<new>` | replace one cantrip, once for each Cleric level (`cleric_cantrip_replaced_at`) |
| `prepare-spells/<a>,<b>,…` | replace the whole list of prepared leveled spells at once, once for each completed Long Rest (`spells_prepared_rest` is the `last_long_rest` it followed) |

A Life Domain spell is never learned, replaced or counted, and a spell another
source prepared is not touched. A preview writes nothing; a confirmation
revalidates the saved build, so a stale preview is refused, and a replay returns
the saved receipt.

## Life Domain spells (#578 mechanism)

From Cleric level 3 the domain's spells are always prepared: Aid, Bless, Cure
Wounds and Lesser Restoration; at 5 Mass Healing Word and Revivify; at 7 Aura of
Life and Death Ward; at 9 Greater Restoration and Mass Cure Wounds. Only those
that are cohort spells can be cast, and [Bless](bless-recipients.md) has its own
casting. #578 is not claimed: it waits for #621.

## Healing features (#579, #581, #582)

- **Disciple of Life** (Life Domain, level 3): a spell cast with a slot that
  restores Hit Points to a creature adds 2 plus the slot's level to what it
  regains. It applies to Cure Wounds, Mass Cure Wounds, Mass Healing Word and
  Prayer of Healing. A Ritual, Divine Intervention, Channel Divinity, a feat and
  Aid (which raises the maximum) get none, and the bonus never repeats on a later
  turn.
- **Blessed Healer** (level 6): after such a spell restored Hit Points to at least
  one other creature, the Cleric regains 2 plus the slot's level, once for the
  cast and not for each creature. Healing only yourself, or an ally already at
  full Hit Points, does not trigger it.
- **Supreme Healing** (level 17): each healing die of a spell or Divine Spark's
  healing is its largest face. The receipt shows the dice at their maximum;
  damage dice are never maximized.

## Potent Spellcasting (#571)

Blessed Strikes' `potent-spellcasting` adds the Wisdom modifier once to the
damage of a Cleric cantrip. The only Cleric cantrip that deals damage is Sacred
Flame. A save that stops the damage gets none, a negative modifier lowers the
damage to at least 0, and leveled spells, healing and other classes' cantrips
get nothing. Divine Strike chosen instead gives none.

## Improved Blessed Strikes (#573)

A Cleric of level 14 with Potent Spellcasting chosen can also give
Temporary Hit Points when Sacred Flame damages a creature. The sheet lists the
row `cleric-improved-potent-spellcasting` and offers two Sacred Flame options:

| Entry | Recipient |
|---|---|
| `sacred-flame:potent-self` | the Cleric |
| `sacred-flame:potent-ally` | one of the caster's characters within 60 feet; the creature the cantrip targets comes first in `target_ids`, the recipient second |

The amount is twice the Wisdom modifier, with no minimum: a modifier of 0 or less
gives none, and the options are then unavailable. A save that stops the damage
gives none. The grant follows the shared Temporary Hit Points rule, so a
recipient that already has a pool keeps it and the new grant waits as an offer
for its keep-or-replace choice. The grant is once for the cast and is the second
entry of the receipt's `results`, with the source
`srd-5.2.1:mechanic/cleric/improved-blessed-strikes/potent-spellcasting`.

Only Sacred Flame is a Cleric cantrip that damages a creature. In an encounter
only `potent-self` is offered: the encounter holds one player character.
Divine Strike chosen instead, or a level under 14, offers neither option.

## Divine Intervention (#574, #575)

A Cleric of level 10 has one use (`divine_intervention_spent`, resource
`divine-intervention`). The entry `<spell>:intervention` casts, at the spell's
own level, a Cleric spell that the Cleric did not need to prepare, with no slot
and no Material component; Verbal and Somatic components, the Magic action or
Bonus Action, targets and effects are the ordinary ones. The spell must be a
cohort spell on the Cleric list of level 1 to 5 whose casting time is an action
or a Bonus Action, with no option of its own to choose and no costly or consumed
Material component. A Long Rest restores the use; a Short Rest does not.

## Greater Divine Intervention (#577)

A level 20 Cleric can cast [Wish](spell-cohort.md#wish) with Divine Intervention: as an
action, with spoken words and no slot. It duplicates a spell or does one of the greater
things, with the same stress as any other Wish. The sheet lists it as "Wish, with Divine
Intervention".

Divine Intervention then comes back only after 2d4 Long Rests, rolled with the cast and kept
in `intervention_rests`. Used for a Cleric spell, it still comes back after one. A
Cleric who has lost Wish to its stress can't cast it this way either.

## Thaumaturge (#560)

`features.divine_order` is `protector` or `thaumaturge`. A Thaumaturge prepares
one more cantrip than the table gives and adds its Wisdom modifier, at least +1,
to Intelligence (Arcana) and Intelligence (Religion) checks, and to no others.
A Protector can wear Heavy armor ([armor and
Shields](action-previews.md#armor-and-shields)); its weapon training is recorded
and not played.

## Turn Undead movement and Sear Undead (#565, #566)

See [Channel Divinity](channel-divinity.md).

## Not covered

- #578 Life Domain spells as an item (waits for #621).
- Divine Intervention casts no spell with a costly or consumed Material
  component (Revivify, Greater Restoration, Raise Dead, Continual Flame) and none
  that needs a choice (Guidance, Lesser Restoration, Locate Object).
- The web and terminal clients don't list the Cleric's choices as a menu; the
  `cleric-choice` entries are API intents, and `/choose` in the terminal takes
  them composed.
