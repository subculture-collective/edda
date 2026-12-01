# Isolated Bard and Barbarian fixtures (#516, #447)

Two stored test builds exercise one class feature each. No creation,
advancement, import or public API writes them, and catalogue records grant
nothing, so no production player has one. Neither adds class eligibility. Source
facts are adapted from SRD 5.2.1 PDF pp. 23, 28–32 and 92.

Both live in `stats.srd521` with an entitlement object that needs its exact
`profile` and `isolated_entitlement: true`. Proficiency Bonus, maximum Hit
Points (fixed value after level 1) and Experience Points must match the level.
Casting, Fighter and Wizard state, a Shield, other armor and other levels are
refused. Neither fixture can make a weapon attack, cast, rest or advance.

## Jack of All Trades

- **Entitlement.** `class: "bard"`,
  `bard.profile: "bard-jack-of-all-trades-isolated-v1"`. Levels 1, 2, 5 and 9,
  unarmored. Fixture:
  [`bard5_jack_of_all_trades.json`](../internal/rules/srd521/testdata/bard5_jack_of_all_trades.json).
- **Rule.** From level 2, half the Proficiency Bonus, rounded down, is added to
  every skill the build is not proficient in. Proficient and Expertise skills
  already use the bonus. Saving throws, checks without a skill, Initiative and
  attacks never get it. The source says the Bard "can" add it; Edda always does.
  Edda supports no tool or other check that could add the Proficiency Bonus to
  an untrained skill.
- **Use.** A skill check goes through the existing preview and confirmation. The
  saved receipt keeps the die, the term and its source. The web offers this;
  the terminal shows the skill values and says it has no skill check command.

## Fast Movement

- **Entitlement.** `class: "barbarian"`,
  `barbarian.profile: "barbarian-fast-movement-isolated-v1"`. Levels 4 and 5, no
  Shield, with `armor` `none` or `chain-mail` (Strength 13 or higher). Fixture:
  [`barbarian5_fast_movement.json`](../internal/rules/srd521/testdata/barbarian5_fast_movement.json).
- **Supplied Armor Class.** The entitlement states `unarmored_armor_class`
  (10–25). Edda does not derive it: Unarmored Defense (#438) is not
  implemented.
- **Rule.** The sheet's `speed` is 30 feet (the fixture is Human), plus 10 from
  level 5 unless it wears chain mail. At 0 Hit Points or Unconscious it is 0. It
  is derived from the saved armor and conditions, never stored, so it cannot
  stack. Other sheets derive no Speed and keep the 30-foot encounter default.
- **Untrained Heavy armor.** A Barbarian lacks Heavy armor training. The source
  gives Disadvantage on Strength and Dexterity D20 Tests; Edda does not apply
  that, so those checks, saves and Initiative are unavailable in chain mail.
- **Equipment.** The shared equipment action can remove the chain mail (five
  minutes), and the receipt records Speed before and after. Donning any armor or
  a Shield is unavailable.
- **Movement.** Without chain mail, the fixture can start the two-actor
  encounter with no weapon. Its Speed becomes the turn's movement and the Dash
  amount. A blocked or unresolved path still refuses the step. The web offers
  these actions; the terminal shows the Speed and says it has no Barbarian
  movement or armor command.
- **Advancement.** Level 4 may take the shared level 5 advancement once
  ([character advancement](character-advancement.md)). Only level 5 may carry a
  saved advancement.
