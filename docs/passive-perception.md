# Passive Perception (#2094)

Every projected SRD 5.2.1 sheet has `passive_perception`: 10 plus the Wisdom
(Perception) check modifier (SRD 5.2.1 PDF pp. 22 and 186). Its terms are the
base 10 and then each term of the sheet's Perception skill, with sources. It
therefore includes proficiency, Expertise and any bonus another rule adds to
that skill, such as Jack of All Trades.

The score is derived on each read. Nothing stores it, no client sends it, and it
has no command, die or cost. A change to an input shows on the next read of
committed state, and a rolled-back change leaves the old score.

`ProjectPassivePerception` adds 5 for Advantage and subtracts 5 for
Disadvantage, each once, so one of each cancels. It takes only sources that
apply to Wisdom (Perception) checks generally. No supported feature supplies one
yet. Situational circumstances, such as a lightly obscured target, belong to the
adjudication that uses the score. A source with any other effect is listed in
`unavailable` and left out of the total.

The web and terminal character sheets show the score, its terms and sources.
This covers the player character's own score only: it reveals no hidden DC,
creature or outcome, and monster scores stay with their stat blocks.
