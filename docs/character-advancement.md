# Supported level advancement

Issue #73 adds one transition: the supported SRD 5.2.1 Fighter from level 1 to
level 2 at 300 earned XP. The sheet offers fixed HP (6 + Constitution, minimum
1) or a d10 roll + Constitution (minimum 1). Preview is inert; confirmation
saves the choice and result, level, maximum HP, additional d10 Hit Die and
history together. A replay after reload reads the saved result without another
roll or increase. If the transaction fails, no result is committed or shown; a
retry can roll again. Current HP and spent Second Wind uses do not reset.

The transition retains Defense and the three recorded weapon mastery choices.
Replacing them, multiclassing and later levels are unavailable. Proficiency
stays +2; the next XP threshold is 900. Action Surge has one use and supports explicit preview and confirmation on the
Fighter’s owned active ordinary encounter turn; it grants one extra Action
except Magic. Tactical Mind remains read only. Other level-one feature effects
retain their existing boundaries. This progression fixture does not qualify
full Fighter support.

XP must already have been earned and recorded by a trusted source. This PR does
not add an XP award button or infer rewards from narrative or defeated targets;
encounter XP remains #149. Legacy XP, skill points, abilities and tools are not
converted; the legacy mutation guard still applies to versioned campaigns.
There is no migration or production data mutation.

Sources: the [pinned SRD 5.2.1](srd-5.2.1-conformance.md), level advancement and
fixed HP p. 23, Fighter table and retain/replace fighting style p. 47, mastery,
Action Surge and Tactical Mind p. 48. This is an adaptation under the attribution
and license linked there.

Rules tests exercise fixed/rolled HP, threshold and choice rejection and
unsupported further advancement. Isolated PostgreSQL tests exercise rollback
on history failure, idempotent receipt replay, reload, stale requests and
unchanged unrelated stats/skill points. Browser fixtures exercise desktop and
phone choice, preview, confirmation and refreshed level/HP. These tests do not
qualify XP award generation, live providers, real device keyboards or deployment.

## Shared transaction and the isolated Barbarian (#429)

The same `advance-level` transaction also takes the isolated level 4 Barbarian
Fast Movement fixture ([class fixtures](class-fixtures.md)) to level 5 at 6,500
earned XP (PDF p. 23). Each supported transition names its class, the level it
leaves, its Hit Die and fixed HP; nothing else advances, and no level is
skipped. The Barbarian gains one d12 Hit Die and either 7 + Constitution or a
d12 roll + Constitution (minimum 1). Preview never rolls or writes; confirm
revalidates the revision and saves the level, maximum HP, Hit Die, the saved
choice and history together, and a replay returns the saved receipt.

The saved choice keeps the d12 value, not the gain: the projection adds
Constitution again each time, so a later Constitution change moves maximum HP
by the modifier change once per level. Proficiency Bonus (+3), Fast Movement and
the next XP threshold (14,000) are derived from the new level. Current HP does
not change. No feature effect, class eligibility or production creation is
granted. The web offers both choices on this fixture; the terminal has no
advancement command for either class.

Rules tests cover both choices, the Constitution change, missing XP and
choices, forged levels and invalid saved choices. Isolated PostgreSQL tests
cover rollback at every write, replay, reload, stale and concurrent
confirmations.

## Fighter, Bard, Cleric, Druid and Monk fixtures (#731, #507, #552, #633, #783)

The same transaction takes an isolated Fighter, Bard, Cleric or Druid [class
feature fixture](class-resources.md), or the isolated [Monk
fixture](monk-and-unarmed-strike.md), up one level once, from any level 1 to 19. It needs
the next level's XP (PDF p. 23). The Fighter gains one d10 Hit Die and either
6 + Constitution or a d10 roll + Constitution; the others gain one d8 Hit Die
and either 5 + Constitution or a d8 roll + Constitution (minimum 1; PDF pp. 31,
36, 41, 47 and 49). Each class uses its own die; none uses the Barbarian's d12.

As for the Barbarian, the saved choice keeps the die value and the level it
gave, and the projection adds the current Constitution modifier once per level.
Proficiency Bonus, Hit Dice, class resources, capacities and the level's
features are derived from the new level. Current HP and spent feature uses do
not change. No subclass, spell, Ability Score Improvement or other level choice
is made, and the fixture still grants no class eligibility. A Barbarian or the
Evasion Monk on the shared feature fixture does not advance.

These fixtures can be first-level class fixtures, so the transition is always
from a first class: a later class's level 1 (multiclassing) is not supported.
The web lists both choices on these fixtures once the XP is earned, and labels
the receipt with the class and die. The terminal still has no advancement
command.

Rules tests cover each class, both choices, the Constitution change, missing XP
and choices, level 20, forged levels and invalid saved choices. Isolated
PostgreSQL tests cover each class with rollback at every write, two racing
confirmations, replay and refusal to advance again.
