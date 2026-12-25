# Equipment and magic-item reconciliation (#278)

Observed 2026-12-02 against main `1497922a`. This spike, part of tracker #2163,
reconciles every SRD 5.2.1 equipment and magic-item variant and every required
mechanic key against the resolvers that run today. It is the item-side twin of
the [spell reconciliation](issue-277-spell-reconciliation.md) (#277). It adds no
playable support, and closing it qualifies nothing: gate #280 still decides
qualification.

The data is in [issue-278-item-reconciliation.json](issue-278-item-reconciliation.json).
`TestItemReconciliation` (`internal/rules/srd521/item_reconciliation_test.go`)
checks it against the 38 item source batches (`testdata/items_225.json` to
`items_262.json`) and the Potion of Healing contract family
(`testdata/item-families.json`): 413 families, 513 variants. The test fails when
any of these happens:

- a record or key drifts from the data (name, family, kind, page, data file or
  required keys);
- a cited code or test symbol disappears;
- a weapon marked supported or partial stops resolving through `LookupWeapon`,
  or becomes refused by `WeaponPlayableReason`;
- a status or key count is wrong;
- an unsupported record or key has no owner;
- an owner does not block gate #280.

## Status rules

A record is one variant, such as `spell-scroll/variant/level-1`.

| Status | Record | Mechanic key |
| --- | --- | --- |
| supported | A resolver plays every required key, its code and tests are cited, and no document names a gap | Every record that requires it is supported |
| partial | It resolves with a named gap, or only in a bounded fixture or crafting procedure | Some of its records resolve |
| unavailable | Nothing resolves it; the record is catalogue data only | None of its records resolve |

Supported does not mean Full Rules. Buying, selling or crafting an item does
not make it supported: those belong to the economy (#275) and crafting (#276)
decisions.

## Counts

| | Supported | Partial | Unavailable | Total |
| --- | ---: | ---: | ---: | ---: |
| Variants | 203 | 76 | 234 | 513 |
| Mechanic keys | 298 | 329 | 708 | 1,335 |

What runs today:

- **Weapons** go through the shared weapon attack
  ([weapon-mastery-and-dodge.md](../weapon-mastery-and-dodge.md)). Thirty-seven
  are supported: every weapon of the table except the Dagger,
  including the Thrown and Versatile weapons, the Whip, the bows and the Sling,
  and the six Loading weapons with their ammunition (I01, I02 and I04, and the
  weapon part of I03 and I05). The Dagger is partial only because the bounded
  Dagger item #1719 still owns it. The Lance uses the confirmed Riding Horse
  relation for its one-handed exception (I05).
- **Ammunition** (I03). Purchases yield the printed bundles of pieces, with stores
  bought separately. A shot spends one matching piece; a one-minute battlefield
  search recovers half of the pieces spent during that fight, rounded down per
  type. Quivers hold 20 arrows and crossbow cases hold 20 bolts. The three
  printed Pouch ammunition types use their exact piece weights and GM-measured
  occupied volumes within both Pouch limits (6 lb. and 1/5 cubic foot). Other
  Pouch contents and general container support still belong to I13.
- **Armor** (I06): all 13 are supported. Every class can put on and take off any
  armor and the Shield, with the printed Armor Class, times and penalties
  ([action-previews.md](../action-previews.md#armor-penalties)).
- **Tools** (I07). All 37 variants use their printed Utilize tasks, ability and
  DC. The 20 with outstanding Craft entries remain partial under #2121.
- **Gear that helps an ability check** (I11, I12,
  [srd-5.2.1-story-turns.md](../srd-5.2.1-story-turns.md)): the Blanket, Book, Costume, Crowbar,
  Map and Portable Ram are supported. The storyteller names the item with the check
  and Edda applies its printed bonus or Advantage. The Magnifying Glass (without lighting
  fires), Perfume (without its hour) and Pole (without its 10-foot touch) are partial.
- **Other gear**: the Signal Whistle and the three Holy Symbol variants (Bless's priced
  component only) are partial.
- **Potions of Healing** (I31): all four are partial. Edda doesn't play an
  Unconscious or unwilling NPC target, an NPC's own potion or an ally inside an
  encounter, and a bought Superior or Supreme potion can't be drunk.
- **Potions and oils** (I31–I33,
  [item-activation.md](../item-activation.md#potions-and-oils)):
  - supported: Elixir of Health and the Potions of Climbing, Diminution, Flying, Gaseous Form, Giant
    Strength (all five), Growth, Heroism, Invisibility, Invulnerability, Resistance,
    Speed, Vitality and Water Breathing;
  - partial: Oil of Sharpness and Oil of Slipperiness.
- **Magic items** ([item-activation.md](../item-activation.md)):
  - supported: Weapon, Armor and Shield +1 to +3, Cloak of Protection, Ring of
    Protection, Ring of Jumping, Amulet of Health, the three Manuals and three
    Tomes that raise an ability score, Headband of Intellect, Gauntlets of Ogre Power,
    the Belts of Giant Strength, the Belt of Dwarvenkind, Bracers of Defense, the Wands of Magic Missiles,
    Binding, Fear, Fireballs, Lightning Bolts, Paralysis, Polymorph, the War Mage and Web, the
    Staffs of Fire, Frost and Healing, the Rod of Resurrection, Cape of the Mountebank, Chime of Opening, Circlet of Blasting,
    Crystal Ball, Eyes of Charming, Hat of Disguise, Helms of Comprehending
    Languages and Teleportation, Medallion of Thoughts, Rings of Animal Influence, Feather Falling,
    Swimming, Telekinesis and Water Walking, Adamantine and Mithral Armor, Elven Chain, the Sentinel Shield, Boots of
    Elvenkind and of Levitation, Eyes of the Eagle, Eyes of Minute Seeing, Gloves of Swimming and Climbing,
    Gloves of Thievery, Goggles of Night, the
    Luckstone, the Boots of Striding and Springing, Bracers of Archery, Pearl of
    Power, the Periapts of Health and Wound Closure, Winged Boots, Wings of Flying,
    the Cloak and the Ring of Invisibility, the Vicious Weapon, Dragon Slayer, Giant Slayer, Mace of Smiting,
    Nine Lives Stealer, Scimitar of Speed, the Swords of Life Stealing and Wounding,
    and all ten Spell Scrolls. A scroll casts every spell Edda plays, and a Wizard
    can copy it into a spellbook. A spell Edda doesn't play yet stays with that
    spell's own item;
  - partial, because the damage type must be recorded on the item: Ring of
    Resistance and Armor of Resistance;
  - partial because they cast their spells and lack something else: the Crystal
    Balls of Mind Reading, Telepathy and True Seeing, the Helm of Telepathy, and the
    Staffs of Charming, Swarming Insects and the Woodlands;
  - partial because they are worn and lack one of their properties: Dwarven Plate,
    Glamoured Studded Leather, Cloak of Elvenkind, Boots of the Winterlands, Brooch
    of Shielding, Periapt of Proof against Poison, Robe of Eyes, Robe of Stars, the
    Slippers of Spider Climbing, the Rope of Climbing, and the Ioun
    Stones of Agility, Awareness, Fortitude, Insight, Intellect, Leadership,
    Protection, Regeneration and Strength;
  - partial because they are rings that miss a case: Evasion (declared saves outside
    encounters only), Free Action (not in overland travel), Regeneration (no lost
    body parts) and Warmth (no extreme cold);
  - partial because they are weapons that lack one of their properties: Defender,
    Flame Tongue, Frost Brand, Holy Avenger, Mace of Disruption, Sword of Sharpness,
    Vorpal Sword and Weapon of Warning;
  - partial for other gaps: Wand of Magic Detection.

- **Equipment packs and clothing** (I14). Unpacking consumes one pack and grants its listed stacks in the same transaction. Clothing traits describe admission requirements without granting entry. Scholar’s Pack still needs Warlock qualification (#1724).

Each partial record quotes its gap in the JSON.

## Owners

Every partial or unavailable record has at least one owner, and every key
inherits the owners of its records that are not supported. Existing open
tracker items come first:

- the Warlock shared gear items #1719–#1731 (Dagger, Orb focus,
  Book, Scholar's Pack, Backpack, writing supplies, Lamp and Oil, Tinderbox,
  Glass Bottle), all under gate #1747;
- the Druidic Focus item #984 and #2121 for every tool's Craft entries.

34 partial or unavailable records have an existing owner. The Backpack, Lamp, Oil and
Tinderbox records are still marked unavailable although
[item-activation.md](../item-activation.md) describes what plays today; refresh
them with the next change to that gear. The rest, and the gaps the
existing owners do not cover, are owned by 49 new one-PR items in tracker
[#2357](https://github.com/subculture-collective/edda/issues/2357)
(Tracker: SRD equipment and magic item follow-ups from #278):

| Item | Scope |
| --- | --- |
| I01–I05 | Weapons: Thrown, Versatile, ammunition, Loading, Whip and mounted Lance |
| I06 | Wear any armor from the Armor table |
| I07 | Tool Utilize checks for every tool |
| I08–I15 | Adventuring gear: splash gear and coatings, area gear and restraints, light sources, survival gear, check-bonus gear, containers, packs and clothing, spellcasting focuses |
| I16 | Ability-score items |
| I17–I18 | Magic armor and shields |
| I19–I22 | Magic weapons |
| I23–I24 | Wands |
| I25–I27 | Staffs and rods |
| I28–I30 | Rings |
| I31–I33 | Potions and oils, including the stronger Potions of Healing |
| I34–I48 | Wondrous items by mechanic, including Ioun Stones (I48) |
| I49 | Cast spells from Spell Scrolls and copy them into a spellbook |

The item titles, scopes, pages and record lists are in the JSON `followups`
array and in the tracker.

## Deduplication

- #181 (Find Familiar) and #185 (spell-created creatures) own no item records.
  The summoning items (I40, I41) reuse #185's creature control.
- The condition, timing and rest children (#268–#272) own no item records. Dawn
  recharge reuses the item-activation dawn events and the rest exceptions of
  #2072.
- Mount and vehicle facts for the Lance and flying items come from #274.

## Qualification gate

`qualification_gate` in the JSON lists every owner as a blocker of #280: 15
tracker items, the follow-up items that still own a record (I01, I02, I03, I04 and I05
were removed once their records were supported) and tracker #2357. Read back on
2026-12-02, #280 already has 100 native blocked-by relations, which is GitHub's
limit; adding #2357 natively failed with "Source issue cannot have more than
100 blocked-by relations". The JSON keeps the 100 native relations as read and
is the mapping of record; a comment on #280 points to it. Unknown: whether the
follow-up items will be split further when taken. Each split inherits its
parent's gate edge.

## Maintaining it

When a pull request resolves an item or gap, update that record's status,
evidence and owners in the JSON, and its keys, then run
`go test ./internal/rules/srd521 -run TestItemReconciliation`. The checker does
not fail when new support lands while a record is still marked unavailable, so
concurrent item pull requests stay independent. Refresh the record then.

This work includes material from the System Reference Document 5.2.1 ("SRD
5.2.1") by Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd,
licensed under the Creative Commons Attribution 4.0 International License
(https://creativecommons.org/licenses/by/4.0/legalcode). The JSON adapts only
names, page numbers and mechanic key identifiers; see the
[pin, license and attribution](../srd-5.2.1-conformance.md).
