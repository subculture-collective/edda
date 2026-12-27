# Help in a fight, and what companions do for you

Source: SRD 5.2.1, the Help action (Rules Glossary), the Potion of Healing, Find Familiar and
the Priest Acolyte's stat block. Code: `internal/combat/help.go`,
`internal/game/companion_aid.go` and `internal/engine/companion_aid.go`.

## The Help action

`combat-help` takes your action and names an enemy within 5 feet of you. The next attack
roll that one of your allies makes against it has Advantage. The first such roll uses the
opening up, and it ends at the start of your next turn. Your own attacks never use it.
Without an ally who can still fight, the action is refused.

In the web, choose **Help** among the actions of your turn. In the terminal, type
`/fight help`, or `/fight help TARGET-ID` among several enemies in reach.

## A familiar's help

A familiar can't attack, but it can Help. The order `help` stands until you give another:
each turn the familiar goes to its foe and distracts it, and the opening then serves you or
any other ally. You may name the foe. Without one, or when that foe is gone or out of reach,
the familiar takes the nearest it can get to. An Owl has Flyby, so it flies back toward you
afterwards. The other forms stay beside the foe.

The order `stay` sends the familiar beside a foe, where it Dodges.

**Touch spells.** A familiar beside a creature, within 100 feet of you and with its Reaction
left, can deliver your touch to that creature. In a fight this works for Bestow Curse, Chill
Touch, Contagion, Cure Wounds, Inflict Wounds, Remove Curse and Shocking Grasp. The preview
marks the targets that only the familiar can touch. An attack roll counts as made from beside
the target, so cover between you and the target doesn't matter, but you still have to see it.
A spell with Distant Spell isn't a touch and doesn't use the familiar.

## Companions and the wounded

A companion tends you when it is a Humanoid that no spell summoned or raised. It does so on
its own turn, before it fights:

1. **You are at 0 Hit Points.** A Priest Acolyte casts Healing Word from up to 60 feet (2d4 + 2,
   once until its Long Rest). Any companion gives you a Potion of Healing: its own if it carries
   one, otherwise the weakest you have at hand. Both take a Bonus Action, so it can still attack.
   With neither, it takes the Help action to stabilize you: a DC 10 Wisdom (Medicine) check, with
   Advantage for a Commoner trained in Medicine. A companion too far away takes the Dash action
   toward you.
2. **It is Bloodied itself**, and you are up. It casts Healing Word on itself or drinks a potion
   that it carries. It doesn't take yours.

A potion in your Backpack, on an animal or in a vehicle isn't at hand. While you are Stable,
companions still heal you but make no Medicine check. The end-turn preview says who can tend you.

**After the fight.** If the fight left you at 0 Hit Points, those who fought beside you and can
still act come to you. They appear under `ally-aid` ([Zero Hit Points](zero-hp.md#help-from-an-ally))
without a ruling: `medicine`, one of your potions, or `own-potion` for one that they carry.

## Things a companion carries

In a story turn, hand a companion something and the storyteller calls `take_item` with the
person's id in `to`. Ask for it back and it calls `give_item` with the id in `from`. The item stays
in the campaign with `srd521_holder` naming the companion, and nobody owns it meanwhile. The
companion must be alive and present to receive it. When it hands something back it only has to be
present, so you can search a fallen companion.

The storyteller sees what each person carries for you. In a fight a companion uses only Potions
of Healing. Other things stay with it until you ask for them.

## Not done

- Help with an ally's ability check during a fight. The storyteller can give Advantage on a check
  outside one.
- Companions use no Healer's Kit, and cast Healing Word only in a fight.
- A familiar delivers no other touch spells in a fight. Those that Edda plays there, such as
  Invisibility, reach only their caster.
