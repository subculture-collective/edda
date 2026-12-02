# Bard Expertise and College of Lore Bonus Proficiencies (#515, #518)

SRD 5.2.1 PDF pp. 32 and 35; adapted, see [SRD 5.2.1
conformance](srd-5.2.1-conformance.md).

Both run on the isolated Bard class feature fixture (`class-features-isolated-v1`),
which no player can reach. Like the Ranger's Expertise, they are rules and unit
tests only: no action, web control or TUI command records them yet.

## Expertise (#515)

From Bard level 2 the sheet lists Expertise. `srd521.ChooseBardExpertise`
records two skills the Bard is proficient in and has no Expertise in; from
level 9 it records two more, four in all. Each Expertise skill adds twice the
Proficiency Bonus, once: at Proficiency Bonus +3 that is +6, never +9 or +12.
The choice is saved in the build's `expertise` list. A projection refuses a
saved count the level does not allow (anything but 0 or 2 before level 9, or
0, 2 or 4 from level 9), an unproficient skill and a repeat. Performance and
Persuasion are the source's suggestion (`BardExpertiseRecommended`), not a
requirement.

## Bonus Proficiencies (#518)

A College of Lore Bard (`features.subclass`) of level 3 or more lists Bonus
Proficiencies. `srd521.ChooseLoreBonusSkills` records three distinct skills, once,
in `features.lore_skills`, and returns each with its provenance (`subclass`,
the Bonus Proficiencies source). A skill the Bard is already proficient in is
refused, not counted twice: the source has no rule to replace a duplicate. The
sheet derives each Lore skill with a "College of Lore Bonus Proficiencies"
term, so the Proficiency Bonus is added once and its source is named. A Lore
skill counts as proficient for Expertise. A projection refuses Lore skills
without the College of Lore or level 3, a count other than three, a skill
already among the Bard's own, and Lore skills on another class.

## Not covered

A confirmed action that records either choice, with its preview, receipt and
history, and the web and TUI controls for it.
