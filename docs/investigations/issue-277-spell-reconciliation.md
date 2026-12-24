# Spell mechanic reconciliation (#277)

Observed 2026-12-02 against main `8d0fdfd1` (after #2347); the counts below include the fourth spell-coverage wave (Starry Wisp, Ice Knife, Flame Blade, Meteor Swarm, Fire Storm, Weird, Grease, Zone of Truth and Feather Fall) and, since 2026-12-22, every other spell a resolver now casts. This spike, part of
tracker #2163, reconciles every SRD 5.2.1 spell record and every required
mechanic key against the resolvers that run today. It adds no playable support,
and closing it qualifies nothing: gate #279 still decides qualification.

The data is in [issue-277-spell-reconciliation.json](issue-277-spell-reconciliation.json).
`TestSpellReconciliation` (`internal/rules/srd521/spell_reconciliation_test.go`)
checks it against the 29 spell data batches (`testdata/spells_196.json` to
`spells_224.json`). The test fails when any of these happens:

- a record or key drifts from the data;
- a cited code or test symbol disappears;
- a cohort spell marked supported or partial stops resolving through
  `CohortSpellByID`;
- an unsupported record or key has no owner;
- an owner does not block gate #279.

## Status rules

| Status | Record | Mechanic key |
| --- | --- | --- |
| supported | A resolver casts it, its code and tests are cited, and `docs/spell-cohort.md` names no gap for it | Every record that requires it is supported |
| partial | It resolves, but the cohort document names a gap ("Not modelled", "Not played", "Not yet resolved"), or it resolves only through a bounded fixture | Some of its records resolve |
| unavailable | Nothing resolves it; the record is catalogue data only | None of its records resolve |

Supported does not mean Full Rules. It means the cited fixtures play the spell
and the cohort document lists no gap for it. For the twenty
[story spells](../spell-cohort.md#story-spells) it means that Edda pays the cost,
keeps the time and asks what the spell needs to know, and that the storyteller
plays what the spell does. The same goes for what a
[ward](../spell-cohort.md#wards-on-places) or a [dream](../spell-cohort.md#dream) does
besides its saves, damage and conditions, and for where a
[wall](../spell-cohort.md#walls-and-cages) stands.

## Counts

| | Supported | Partial | Unavailable | Total |
| --- | ---: | ---: | ---: | ---: |
| Spell records | 233 | 64 | 42 | 339 |
| Mechanic keys | 668 | 237 | 215 | 1,120 |

Of the records that resolve, 296 go through the shared spell cohort
(`CohortSpellByID`). The other one, Bless, casts through its own code for each
class that lists it (`class-casting`). Generic keys such as
`components.material` and `concentration.source-duration` are partial: some of
the records that need them resolve and others do not.

## Owners

Every partial or unavailable record has at least one owner, and every key
inherits the owners of its records that are not supported. Existing open
tracker items come first; their numbers are in the JSON.

- 158 tracker items own records: mostly the `Resolve <spell> …` items in
  the Wizard (#2153), Sorcerer (#2151), Warlock (#2154), Ranger (#2155),
  Paladin (#2156), Cleric (#2159) and Druid (#2157) trackers, plus #382, #359,
  #2051 and #184.
- 48 records, which no open item owned, are owned by ten
  one-PR items in tracker [#2349](https://github.com/subculture-collective/edda/issues/2349):

| Item | Scope |
| --- | --- |
| F01 | Turn-tracked conditions outside encounters: Blindness/Deafness, Hold Person, Hold Monster, Power Word Stun, Sleep, Irresistible Dance |
| F02 | Riders and zone saves outside encounters: Chill Touch, Ray of Frost, Shocking Grasp, Ray of Sickness, Ice Storm, Stinking Cloud, Black Tentacles, Vitriolic Sphere, Spike Growth, Sunburst, Web |
| F03 | Targeting gaps: Chain Lightning, Chromatic Orb, Blight, Sleep, Ice Storm, Magic Missile, Shield of Faith, Conjure Minor Elementals |
| F04 | Shield against an Opportunity Attack hit, Counterspell against a foe's other spells |
| F06 | Restoration and revival: Regenerate, Reincarnate, Resurrection, True Resurrection |
| F07 | Wards and holy areas: Antilife Shell, Forbiddance, Hallow, Sanctuary |
| F08 | Summons and forms: Conjure Celestial, Conjure Fey, Planar Ally, Giant Insect, Animal Shapes |
| F09 | Storms and hazards: Call Lightning, Storm of Vengeance, Tsunami, Heat Metal |
| F10 | Mind-affecting: Calm Emotions, Compulsion, Dissonant Whispers, Phantasmal Force, Contagion |
| F11 | Travel: Wind Walk |

## Deduplication

- Find Familiar (#181) resolves through the spell cohort.
- The spell-created creatures of #185 keep their class tracker items: Animate
  Objects #1243–#1246, Find Steed #918–#921 and Summon Dragon #1437–#1443.
- Giant Insect keeps catalogue item #184 and gains implementation item F08.
- The condition, timing and rest decisions (#268–#272) own no spells here. Each
  spell that needs one of them is owned by the items above.

## Qualification gate

`qualification_gate` in the JSON lists every owner as a blocker of #279: 414
tracker items, follow-up items F01–F04 and F06–F11, and tracker #2349. Read back on
2026-12-02, #279 already has 100 native blocked-by relations, which is GitHub's
limit, so no new native edge could be added. The JSON keeps the 100 native
relations as read and is the mapping of record. Unknown: whether the class
tracker items will be split further when they are taken. Each such split
inherits its parent's gate edge.

## Maintaining it

When a pull request resolves a spell or gap, update that record's status,
evidence and owners in the JSON, and its keys, then run
`go test ./internal/rules/srd521 -run TestSpellReconciliation`. The checker
does not fail when a new cohort spell lands while its record is still marked
unavailable, so concurrent spell pull requests stay independent. Refresh the
record then.

This work includes material from the System Reference Document 5.2.1 ("SRD
5.2.1") by Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd,
licensed under the Creative Commons Attribution 4.0 International License
(https://creativecommons.org/licenses/by/4.0/legalcode). The JSON adapts only
names, page numbers and mechanic key identifiers; see the
[pin, license and attribution](../srd-5.2.1-conformance.md).
