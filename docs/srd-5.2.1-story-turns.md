# Story turns in an SRD 5.2.1 campaign

In an SRD 5.2.1 campaign you write what your character does, as in a legacy
campaign, and the storyteller (the model) answers. The rules engine keeps the
character: every number, roll, spell, item, rest and fight is resolved on the
character sheet and never by the storyteller.

## What the storyteller can change

| It can | It can't |
|---|---|
| Create and move people, places, peoples and quests | Change Hit Points, conditions or levels |
| Record facts and lore, search past events | Cast spells |
| Move the party between places, with its travel time | Decide that someone is hurt or dies |
| Advance the clock | Finish a rest |
| Ask for one ability check or saving throw | Roll a die or tell you the DC |
| Put a fight in front of you | Start or play the fight |
| Give experience, coins, items and magic items, within limits | Take coins, or an item you didn't part with |
| Put things in the scene that you can aim a spell at | Decide what a spell does to them |
| Name a price and open a shop | Pay, buy or sell for you |

`internal/tools/rules_guard.go` lists the tools it may call. The registry
refuses every other tool, whatever the model asks for, and the storyteller's
own instructions are in `internal/prompt/gamemaster_srd.txt`. When you write
something that belongs on the sheet, such as casting a spell, the storyteller
ends with a short note that says so.

When the story moves the party to another place, everyone travelling with the
character moves too, and what depended on the old place ends as it does for
travel on the sheet (`internal/game/story_move.go`). A creature that the
narration names at the scene counts as met, so the sheet can then target it.

## Checks the story asks for

The storyteller calls `request_check` with an ability check or saving throw, a
DC and a reason.

1. The web app shows a card with the check and the reason. The TUI prints them.
2. Select **Roll for it** (TUI: `/roll`) to prepare the roll, then confirm it
   (TUI: `/confirm-roll`). It is an ordinary sheet roll. You can also make the same
   roll from the sheet yourself. The first matching roll counts. If it fails and one
   of your features can still change that, such as Tactical Mind, Indomitable or a
   Bardic Inspiration die, you [choose first](failed-save-window.md) (TUI: `/answer`).
3. The card shows success or failure with your total. Select **Continue**, or
   write your next move, and the storyteller takes the outcome up.

You don't have to roll. If you write something else instead, the story goes on
without the roll.

The storyteller can also say what matters about the attempt. The card and the
TUI show it, and the roll you prepare already counts it
(`internal/game/check_circumstances.go`):

| What it says | What the sheet does |
|---|---|
| What an ability check involves: climbing, swimming, sight, hearing, a look at something within 1 foot, dealing with dwarves or duergar, or finding the creature under your Hunter's Mark | adds what your worn items, a Potion of Climbing or Hunter's Mark give for that. A check that needs sight fails while you are Blinded, and one that needs hearing fails while you are Deafened |
| Which condition a saving throw is against: Charmed, Frightened or Poisoned | gives the Advantage of a species trait, a worn item or Protection from Poison |
| That a saving throw is made in extreme cold or heat | a worn item that keeps the cold away, such as Boots of the Winterlands, succeeds without a roll |
| That a saving throw is against a spell, or against Necromancy or an Undead | gives the Advantage of an item such as a Mantle of Spell Resistance, or lets a [Scarab of Protection](failed-save-window.md) turn a failure into a success |
| One item you use | applies the item's rule or your tool proficiency (below) |
| A reason for Advantage or Disadvantage, such as a friend's help or an icy ledge | rolls with it and names the reason in the result |

Items that count when you use them, each only for the checks its SRD rule names:

- Advantage: Crowbar, Costume, Magnifying Glass, Pole, a knotted Rope of
  Climbing, a Blanket on a saving throw against extreme cold, and Perfume for the
  hour after you applied it on the sheet.
- No roll at all: in a Bedroll you succeed automatically on a saving throw against
  extreme cold.
- A bonus: Book +5, Map +5, Portable Ram +4.
- Any tool: your Proficiency Bonus when you are proficient with it, and Advantage
  when you are also proficient in the skill the check uses.

The storyteller decides whether the item fits, such as whether the map shows this
place. The server refuses an item you don't have or one that is loaded on an
animal or a vehicle, an item whose rule doesn't cover the check, any item while
you are in a Wild Shape form, a marked quarry without a live Hunter's Mark, and a
saving throw against a condition a worn item makes you immune to. The storyteller
then corrects the request before you see it. If you lose the item before you roll,
the preview says that it isn't applied.

You never see the DC. The character response carries the open check as
`asked_check`, and the turn that asked for it and the turn that used it have
`request_check` and `asked_check` resolution events
([API](ios-api-handoff.md#checks-the-story-asks-for)).

## Fights the story brings

When creatures are about to fight your character, or you attack someone, the
storyteller calls `stage_fight` with one or more creatures, a stat block for
each, a distance from 5 to 80 feet and the light (`internal/tools/stage_fight.go`).
It can also put the fight [underwater](underwater-combat.md).

1. The web app shows a card with the creatures' names, the distance, the
   light and whether the fight is underwater. The TUI prints them.
   Companions who fight beside your character are named separately ("Beside you").
2. Select **Roll Initiative** (TUI: `/fight TARGET-ID`) to prepare the start,
   then confirm it (TUI: `/confirm-fight`). Every creature on the card joins, and
   the [rules engine](gm-rulings.md#add-foes-to-a-fight) plays the fight.
3. You can write something else instead: talk, run or hide. The storyteller then
   either keeps the creatures in front of you or lets the fight go. A fight it
   doesn't call for again is gone after that turn.

What the server checks (`internal/game/story_fight.go`):

- A creature uses any of the 330 stat blocks of SRD 5.2.1. The storyteller can
  give it any name and look, and is told what the fight
  [leaves out](foe-roster.md#every-other-stat-block) of the stat block, such as a
  dragon's breath.
- A Commoner can be given the one skill it is trained in (`training`). It adds its
  Proficiency Bonus and has Advantage on checks with that skill, and keeps the skill: a
  different one is refused later. You aren't told.
- Together the creatures are worth no more XP than the high
  [budget](encounter-budgets.md) of one character of your level, with companions or
  without. A Mummy always stands alone.
- Up to three creatures can fight beside you. They are worth no more XP together than
  that same budget, start 5 feet from you and give no XP. Edda
  [plays their turns](multi-creature-encounters.md#allies). The storyteller is told to
  choose only creatures who are truly willing, and none that you summoned: those join by
  themselves.
- A creature who is already there needs to be alive, with no more Hit Points than
  the stat block's average. New creatures get that average.
- A staged fight replaces foes the owner had added for the same character and
  who have not fought yet.

An owner's own ruling lapses when the character changes. A staged fight doesn't:
you can drink a potion first and then start it. Leaving the place ends it.

Whoever plays never sees a stat block's name, only the creature's.

## Experience and coins from the story

A fight on the sheet [gives its XP by itself](character-advancement.md). The
storyteller can add more with `award_experience`, once per turn:

- **For a completed quest**, once per quest. The storyteller calls it low,
  moderate or high, and the server gives the XP budget of a fight of that
  difficulty for one character of your level. The size is Edda's rule; the SRD
  sets no XP for quests.
- **For creatures from a staged fight that you got past without fighting.** Each
  gives the XP of its stat block, once, whether you fight it later or not.

You still choose when to advance on the sheet. The turn says when you have
enough XP for the next level.

`give_coins` puts coins you find or are paid in your purse, once per turn. One
gift is worth at most 100 GP at levels 1 to 4, 1,000 GP at levels 5 to 10,
10,000 GP at levels 11 to 16 and 50,000 GP from level 17. These caps are Edda's.
Each gift has a private receipt like the ones of [coin actions](coin-actions.md).

Both appear under the narration, on the web and in the TUI.

## Prices, shops and items

**A price to pay.** When your character agrees to pay for something, the
storyteller calls `ask_payment` with the price and what it is for.

1. The web app shows a card with the price. The TUI prints it.
2. Select **Pay** (TUI: `/pay`) to prepare the payment, then confirm it (TUI:
   `/confirm-coins`). Edda picks coins that fit, and you can
   [name others](coin-actions.md#player-controls).
3. You can write something else instead: refuse, haggle or leave. A price that
   the storyteller doesn't name again is gone after that turn.

The storyteller can't ask for more than your coins are worth. It learns that you
paid from the sheet, and only then hands over what you paid for.

**A shop.** `offer_goods` sets what the people at this place sell and what they
would buy from you, up to 20 things each.

1. The web app shows a card that opens the list. The TUI prints it.
2. Select **Buy** or **Sell** next to a line (TUI: `/coins`, then `/buy N` or
   `/sell N`) and confirm.

The names come from the SRD equipment list and the
[spell components](#spell-components-with-a-price). The price is the listed one,
or half of it for what you sell; the storyteller can't set it. The list stays at that
place when you leave and come back, until the storyteller changes it. Magic items
can't be on it.

**Items.** `give_item` puts something in your inventory when your character takes
it:

- Equipment from the SRD list, or a Potion of Healing. It works like your
  starting equipment. One gift holds at most 10 of an item, or 50 pieces of
  ammunition, and is worth no more than a [gift of coins](#experience-and-coins-from-the-story)
  at your level.
- A magic item that Edda plays: the ones [you wear and
  hold](item-activation.md#magic-items-you-wear-and-hold), Greater, Superior and
  Supreme Potions of Healing, and Spell Scrolls of most spells Edda plays. You put
  it on, hold it, attune to it, drink it or
  [cast from it](item-activation.md#casting-from-a-spell-scroll) on the sheet. The
  storyteller is told when your character can't cast a scroll's spell. It is also told
  what each magic item you carry does. Items such as a Wand of Wonder, a Bag of Holding or
  an Immovable Rod are among them; for [many of their
  powers](magic-item-powers.md#who-decides-what), the sheet asks the storyteller what
  happens.
- A [spell component](#spell-components-with-a-price), within the same limit of
  worth.
- An object that matters only to the story, such as a letter or a key. It has a
  name and a description you can read, weighs nothing and has no effect in the
  rules.
- A page or notes with up to 20 Wizard spells, for a Wizard to
  [copy](wizard-and-sorcerer.md#spellbooks-as-items-1767-1770-to-1772), or another
  Wizard's spellbook, which your character can read after casting Identify on it.
- Your own spellbook, when your character gets back one that it gave away.

The SRD leaves treasure to the GM, so these limits on magic items are Edda's:

| Rarity | From character level |
|---|---|
| Uncommon | 1 |
| Rare | 5 |
| Very rare | 11 |
| Legendary, artifact | 17 |

The story gives lasting magic items one at a time, and never more of them than the
character has levels. One gift holds at most two potions, two copies of a scroll or 20
pieces of magic ammunition. When the storyteller
names a magic item that Edda doesn't play, the server refuses it and says why.

`take_item` removes something you give away, use up, leave behind or drop in what
you write. The server refuses it for what you wear, hold or are attuned to, what is packed away or
loaded on an animal, coins, and anything else the rules engine keeps track of. You
part with those on the sheet first.

A companion can carry things for your character. When you hand something to a person who
stays with you, the storyteller names them in `take_item`'s `to`, and in `give_item`'s
`from` when they hand it back. A companion with a Potion of Healing
[uses it](help-in-fights.md#companions-and-the-wounded) when somebody needs it.

Each gift and loss has a private receipt. The code is `internal/game/story_goods.go`.

### Spell components with a price

A spell that names a component with a price, such as Revivify's diamond worth
300+ GP, needs that object; a Component Pouch or Focus can't replace it. The SRD
equipment list has none of them, so Edda sells and gives them under a name with
their worth: Diamond (300 GP). The price is the worth, and it can be any whole
number of GP from what the cheapest spell asks up to 25,000 GP.

The storyteller is told which ones your character's spells need. It can put them
in a shop with `offer_goods` or hand them over with `give_item`. Ask for one in
the story when you need it.

- The least valuable one that is good enough is used. A spell that consumes it
  takes one away.
- A gem, gem dust or art object sells for its full value (SRD p. 89). Incense,
  divinatory tokens, mushroom powder and rare inks sell for half.
- They weigh nothing, because the SRD gives them no weight.
- Holy Water (Protection from Evil and Good) and ink (Illusory Script) are on the
  equipment list and count at their listed price.

The table is in `internal/rules/srd521/spell_components.go`.

## Spells the storyteller plays out

Some spells change the world and nobody's Hit Points: a servant, a door that
stays shut, a hut for the night, rain. You cast them on the sheet like any other
spell. Edda pays the slot and the component, keeps the time and tells the
storyteller what the spell does. You say in the story how you use it.

These spells work this way: Arcane Lock, Awaken, Control Weather, Create or
Destroy Water, Creation, Demiplane, Fabricate, Find the Path, Floating Disk,
Magnificent Mansion, Mirage Arcane, Move Earth, Passwall, Phantom Steed, Rope
Trick, Secret Chest, Sequester, Stone Shape, Tiny Hut and Unseen Servant.

1. Choose the spell on the sheet. If it asks what you want to do, write that down,
   such as "The north wall, 5 feet deep".
2. Choose **Ask the storyteller** (TUI: `/gm ask`), or answer yourself whether it
   can be done. A no gives the reason and costs nothing; write something else to
   ask again.
3. Cast it.

While the spell lasts, the sheet lists it with the time it has left and what you
said of it. From there you can also:

- dismiss it, for a spell with a time span;
- command your servant (a Bonus Action in a fight);
- change the weather or the ground again, once the last change is complete;
- call your chest back and send it away. What you put in from your inventory leaves it
  while the chest is gone, and comes back with it;
- in a fight, ride your **Phantom Steed**: choose **Mount and control** in the action menu
  (TUI: `/mount ride`). Your steps are then the steed's, up to 100 feet a turn. If it takes any damage,
  the spell ends and you have one minute to dismount;
- in a fight on the ground of your **Mirage Arcane**, ask the storyteller whom the terrain
  slows or stops.

Dispel Magic ends most of them: cast it where the spell works and choose the spell as
the target. A spell cast with a higher slot needs an ability check. When something in
the story ends one early, such as a blow that destroys the servant, the storyteller ends it with
`end_magic`, and the story shows that. Your hut ends when you go to another
location. The rules are in [the spell notes](spell-cohort.md#story-spells).

## Illusions, errands and far sight

These spells work the same way: Animal Messenger, Arcane Eye, Arcanist's Magic Aura,
Clairvoyance, Commune with Nature, Contact Other Plane, Dancing Lights, Detect Evil and
Good, Detect Magic, Detect Poison and Disease, Detect Thoughts, Disguise Self, Find Traps,
Hallucinatory Terrain, Illusory Script, Knock, Legend Lore, Locate Creature, Locate Object,
Mage Hand, Magic Mouth, Major Image, Mending, Message, Minor Illusion, Mislead, Programmed
Illusion, Scrying, Seeming, Sending and Silent Image.

1. Choose the spell and write what it asks: what the image shows, whom you whisper to,
   which door you open. Messages have a line of their own, up to 25 words.
2. Choose **Ask the storyteller** (TUI: `/gm ask`). What it finds out for you, such as an
   answer to your Sending or what your Arcane Eye sees, you read once you cast the spell.
3. Cast it. Dancing Lights, Detect Magic and an empty Mage Hand ask nothing.

- **Later uses** are on the sheet while the spell lasts: move the image, send the eye on,
  sense again, switch between seeing and hearing.
- **Legend Lore** works only for something famous. You find that out by casting it.
- **An Animal Messenger** may refuse. The sheet says how long its way takes, and tells you
  if the spell ends before that; a higher slot lasts longer.
- **Detect Magic** asks once it is up: sense what is around you as often as you like, or
  take a Magic action to see one aura and its school.
- **Detect Thoughts** counts the minds around you or reads one. After you have read a mind,
  probe deeper. If the creature resists, the spell ends.
- **Scrying** asks how well you know the creature and what you have of it. If it resists,
  you see nothing and can't try it again for 24 hours.
- **Contact Other Plane** takes an Intelligence saving throw first. If you fail it, you get
  no answer and can't act until you have finished a Long Rest.
- **Arcanist's Magic Aura** lasts until dispelled once you have cast it on the same target
  for 30 days in a row.
- **Seeming** asks who looks different. Somebody who doesn't want it makes a Charisma
  saving throw.

In a fight the storyteller also says what each enemy makes of an illusion:

- it fights on;
- it takes the illusion for real and spends its next turn on it;
- it doubts it and spends its next turn examining it, with an Intelligence (Investigation)
  check against your spell save DC;
- it goes at the image or touches it, which costs its next turn and shows it what the image
  is.

Move the image to give your enemies something new to believe, or choose **Ask what your
enemies make of it** on a later turn; that takes no action. An enemy that has seen through
the illusion stays wise to it. The rules are in
[the spell notes](spell-cohort.md#older-spells-the-storyteller-plays).

**Alter Self** asks what you look and sound like each time you change your appearance. Your
size and your basic shape stay the same. **Enthrall** also works outside a fight, on
everybody you can see within 60 feet.

## Spells that take you to another place

Teleport, Dimension Door, Plane Shift, Transport via Plants, Word of Recall, Tree Stride
and Gate work on the sheet too, in and out of a fight. Teleportation Circle takes a
minute, so it works only outside a fight.

1. Choose the spell. Pick a place from the story as the destination, or choose
   **Another place** and describe it. Then pick who comes along.
2. Choose **Ask the storyteller** (TUI: `/gm ask`). It says whether the place can be
   reached, how well your character knows it and who is willing. When only your own
   characters and summoned creatures come along, there is nothing to ask: answer and
   save.
3. Check the preview. It says where the spell goes, who goes and, for Teleport, the
   chances of ending up elsewhere.
4. Cast it. Everyone who goes is at the new place at once, and the next story turn
   starts there.

- **Teleport** can go wrong. A mishap hurts everyone and rolls again; other rolls end at
  a place like the one you meant, or miles away from it.
- **Dimension Door** goes to an exact spot up to 500 feet away: one you see, one you can
  picture, or one you describe, such as "200 feet straight down". Pick **Another spot in
  this place** to stay where the scene is; in a fight you then keep fighting from there.
  One willing creature beside you can come along. If the spot turns out to be taken, you
  both take damage and go nowhere.
- **Plane Shift** needs a forked metal rod worth 250+ GP. The first casting attunes a new
  rod to the plane you go to, and it takes you only there afterwards.
- **Transport via Plants** opens a way for one minute. Step through it from the sheet.
- **Word of Recall** needs a sanctuary: cast it once in the place you want to return to.
- **Tree Stride** lasts while you concentrate. In a fight you can go from tree to tree
  once on each of your turns, for 10 feet of movement.
- **Gate** needs a diamond worth 5,000+ GP, which it doesn't use up. It opens a portal to a
  place on another plane while you concentrate, for up to a minute. Go through it from the
  sheet, or send others and stay. You can also name a creature on another plane: the portal
  opens beside it and brings it to you. You have no power over it, and it can attack you.
- **Teleportation Circle** uses up rare inks worth 50+ GP. First the storyteller says which
  two permanent circles you learned with the spell. Then draw a circle that leads to one of
  them. It stays open until the end of your next turn: step into it at once, or send others.
  Where you find the sigils of another permanent circle, choose **Study the
  sigils of a circle** and spend a minute to learn them.

If you leave during a fight, the fight is over for you. The foes are not defeated, and
weapons you threw stay behind. The rules are in
[the spell notes](spell-cohort.md#travel-spells).

## The Ethereal Plane and stopped time

- **Etherealness** takes your character to the Ethereal Plane for up to 8 hours, and out
  of any fight. You see the place you left, but you and it can't affect each other: the
  sheet offers no targets there. With a level 8 or 9 slot, willing creatures come along.
  To come back, choose **Dismiss Etherealness**, say where you are, and ask the
  storyteller whether that space is free. If it isn't, you are pushed to the nearest free
  one, for 2 Force damage a foot.
- **Blink** rolls a d6 as each of your turns in a fight ends. On a 4 or higher you are
  out of everyone's reach until your next turn starts. You are then back where you were.
  To come back in another space within 10 feet, choose that before you do anything else
  on that turn.
- **Time Stop** gives you 2 to 5 turns in a row after the one in which you cast it. End
  each turn as usual. The extra turns are over as soon as something you do hurts or
  changes somebody else. Outside a fight, the sheet says how many turns you have, and you
  say in the story what you do.

The rules are in
[the spell notes](spell-cohort.md#etherealness-blink-and-time-stop).

## Travel as a cloud

**Wind Walk** makes your character and up to ten willing creatures within 30 feet wisps
of cloud for 8 hours. You fly 300 feet a turn, or about 30 miles in an hour: say in the
story where you go. Weapons do half damage to a cloud, and it can't be knocked Prone. All
it can do besides moving is Dash, or take its own shape again.

- **Take your own shape again** takes 1 minute, and you are Stunned until it is done. In a
  fight that is ten rounds. Outside one, **Take your own shapes again** does it for
  everybody who is with you.
- **Become a cloud again** also takes 1 minute, as often as you like while the spell
  lasts. You are not Stunned meanwhile.
- Land first. If you have your own shape again in the air, you fall. When the 8 hours run
  out, or the caster dismisses the spell, you sink up to 600 feet gently and fall the
  rest.

In the terminal use `/fight cloud turn`, and `/fight cloud turn all` for everybody. The
rules are in [the spell notes](spell-cohort.md#wind-walk).

## Spells that hold a creature

Charm Person, Charm Monster, Dominate Beast, Person and Monster, Suggestion, Mass
Suggestion, Modify Memory, Imprisonment, Hold Person, Hold Monster, Sleep,
Blindness/Deafness, Power Word Stun and Irresistible Dance work in the story as well as in
a fight.

1. Outside a fight, say first who is here with **Ask the storyteller**, as for any spell
   that targets others.
2. Suggestion, Mass Suggestion, Modify Memory and Imprisonment ask for your words: what
   you suggest, the memory, or what ends the prison. The storyteller says whether that
   can work. A no costs nothing.
3. Cast it. The creature makes its save. Power Word Stun gives none at first.

While the spell lasts, the sheet lists whom it holds, and the storyteller plays that
creature accordingly. Tell a dominated creature what to do in the story. In a fight,
command it from the sheet.

- The hold goes along into a fight and out of it again.
- When a charm or a suggestion holds everyone left in a fight, when they are asleep, or
  when True Polymorph made objects of them, choose **End the fight** (TUI: `/fight stop`). Nobody counts as
  defeated.
- Damage from you or your allies ends a charm or a suggestion. A dominated creature saves
  again each time it takes damage.
- Whoever you paralyze, blind, deafen, stun or make dance saves again on each turn. In the
  story that is about every 6 seconds of game time. The game rolls it and tells you when
  the creature gets free.
- **Sleep** gives its second save at once in the story. Whoever fails both sleeps for up
  to a minute. Damage wakes a sleeper, and so does somebody who shakes it.
- Once Charm Person or Charm Monster is over, the creature knows that you charmed it.
- A creature that has done what you suggested is free. The storyteller ends the spell.
- **Modify Memory** in a fight takes two turns: cast it, then end your concentration on a
  later turn. Remove Curse or Greater Restoration gives the true memory back.
- **Imprisonment** needs a statuette worth 5,000+ GP, which you keep. A creature that
  saves is safe from the spell for 24 hours. The prison lasts until what you named
  happens or somebody casts Dispel Magic with a level 9 slot.

The rules are in [the spell notes](spell-cohort.md#held-spells).

## Areas that last

Web, Entangle, Black Tentacles, Spike Growth, Stinking Cloud, Cloudkill, Incendiary Cloud,
Sleet Storm, Insect Plague, Moonbeam, Flaming Sphere, Gust of Wind, Blade Barrier, Wall of Fire
and Wall of Thorns go on working in the story while you concentrate on them.

1. Cast the spell. The storyteller says who is in its area.
2. To see what it does to whoever stays in it or walks into it, choose **Let 6 seconds pass for
   whoever is there**. It costs nothing.
3. The storyteller says who is there then. The game rolls the saves and the damage.

- **Entangle** catches only who is there when you cast it, so it has no later turns.
- Whoever webs, plants or tentacles hold tries to break free about every 6 seconds of game
  time. The game tells you when it gets free. In a fight a foe that has nobody to attack takes
  its action for it.
- **Spike Growth** hurts whoever moves over it, 2d4 for every 5 feet. The thorns look like
  natural ground. Someone who didn't see you cast the spell can search the ground first and
  stay off it.
- **Ice Storm** leaves hailstones on the ground for 6 seconds.

A hit with Ray of Frost, Shocking Grasp, Chill Touch or Ray of Sickness also counts in the story
for the next 6 seconds, and Sunburst blinds for up to a minute.

The rules are in [the spell notes](spell-cohort.md#riders-and-areas-outside-a-fight).

## A phantasm in one mind

Phantasmal Force makes one creature perceive something that isn't there, in the story or
in a fight. Bards, Sorcerers and Wizards can prepare it.

1. Say whom you deceive and what it perceives: an object, a creature or something else, no
   larger than a 10-foot Cube.
2. The storyteller says whether that can work and whether the phantasm is dangerous: a
   cage of fire stays in its place, a hunting wolf follows. It also decides whether the
   creature would examine the phantasm or fight on.
3. Cast it. The creature makes an Intelligence save.

- A dangerous phantasm deals 2d8 Psychic damage at once and as each of your turns starts.
  One that stays in its place stops hurting once the creature has got away from it.
- A creature that examines the phantasm uses its action for an Intelligence
  (Investigation) check against your spell save DC. If it succeeds, the spell ends.
- The spell lasts up to 1 minute while you concentrate.

The rules are in [the spell notes](spell-cohort.md#phantasmal-force).

## Dreams

**Dream** sends a messenger, you or a willing creature you touch, into the sleep of
someone your character knows.

1. Choose whether the messenger talks with the sleeper or gives a nightmare. Then say who,
   and what the message is. A nightmare has room for 10 words.
2. **Ask the storyteller** whether that creature sleeps now, and for how long.
3. Cast it. The messenger lies in a trance: they can't act or move, and their
   concentration ends.

If the creature is awake, the messenger can wait up to 8 hours. Choose **Enter the dream**
later to ask again, or dismiss the spell. In a dream you say in the story what the messenger
does. A creature that fails its save against a nightmare gets nothing from its rest and
takes 3d6 Psychic damage when it wakes.

The rules are in [the spell notes](spell-cohort.md#dream).

## Wards

Glyph of Warding, Symbol, Guards and Wards, Antipathy/Sympathy and Private Sanctum guard a
place.

1. Choose the spell and its effect. Say where it is, what sets it off and who doesn't. A
   spell glyph also asks which of your prepared spells it holds, and spends a slot and any
   costly component for that spell too. It can hold any spell that is for one creature or
   for an area, and it lasts its full time without your Concentration.
2. **Ask the storyteller** whether it can be done there, then cast it.
3. Go on with the story. When a creature does what sets the ward off, the storyteller sets
   it off with `spring_ward`. Edda rolls the saves, deals the damage and keeps the
   conditions, and the story shows the result.

In a fight you set it off yourself, on your turn and without an action: choose
**Something sets off your Glyph of Warding** (or another ward), say what your foes do, and
ask the storyteller whether that is enough.

- The sheet lists every ward with whom it holds. Dispel Magic ends one. You can also
  dismiss a ward from the sheet, except a glyph or a symbol: those stay until something
  sets them off.
- **Symbol** goes on for 10 minutes after something sets it off, for everyone who comes
  near. That can be you.
- **Guards and Wards** and **Private Sanctum** last 24 hours. Cast one on the same area
  every day for 365 days and it stays until somebody dispels it.
- **Private Sanctum** keeps out what you choose: sound, sight, magical sensors,
  Divination spells, teleporting or travel between planes.

The rules are in [the spell notes](spell-cohort.md#wards-on-places).

### Holy ground

Clerics cast **Forbiddance** and **Hallow** on the ground itself.

1. Choose the kind of damage, or Hallow's extra effect. Say where the area is, how far it
   reaches and which types of creatures it works against. For Forbiddance, add a password if
   you want one.
2. **Ask the storyteller** whether it can be done there, then cast it. Hallow takes 24
   hours.
3. Outside a fight the storyteller plays it from then on. Creatures that Forbiddance hurts
   take its damage when they come in or stay.

In a fight, choose **Say who is on the ground of your Hallow** (or Forbiddance) and ask the
storyteller. It takes no action. From then on Edda follows who enters and leaves: Forbiddance
deals its damage, and Hallow keeps creatures out and does its extra effect. Say it again when
somebody new joins the fight.

- Forbiddance lasts a day. Cast it on the same area for 30 days in a row and it stays until
  somebody dispels it.
- Hallow stays until somebody dispels it.
- Nobody teleports into a Forbiddance, and that includes you.

The rules are in [the spell notes](spell-cohort.md#holy-ground).

## Storms, waves and red-hot metal

Druids cast **Storm of Vengeance** and **Tsunami**, which do something else on each of your
later turns.

1. Say where the cloud or the wave appears, and how high the wave is. **Ask the storyteller**
   who is there, then cast the spell.
2. In a fight the next turn of the spell comes by itself when your turn starts. Outside one,
   choose **Let 6 seconds pass, to the storm's next turn** or **Let 6 seconds pass while the
   wave rolls on**.
3. On the storm's third turn six bolts of lightning strike. Before that, choose whom they
   hit.

You can stand under your own storm. It spares nobody.

**Call Lightning** deals 1d10 more with every bolt if you cast it outdoors in a storm. The
storyteller says whether you do.

**Heat Metal** works on any metal object that you can see within 60 feet, in a fight or
outside one. Choose **Heat another metal object you can see**, name it, and ask the
storyteller who touches it. They all burn. Whoever holds it saves or drops it, and whoever
keeps it has Disadvantage until your next turn. Later in that minute you can burn them again
without another slot.

The rules are in the spell notes: [storms and waves](spell-cohort.md#storm-of-vengeance-and-tsunami)
and [red-hot objects](spell-cohort.md#heat-metal-on-any-object).

## Spells you direct

Control Water, Faithful Hound and Project Image go on doing something after you cast them,
and you direct them with a Magic action.

- **Control Water** does one of five things to an area of water: it rises, sends a wave,
  parts, flows another way or turns into a whirlpool. Say which water, ask the storyteller,
  then cast it. Choose **again** on a later turn to repeat the effect or change it, which
  takes no spell slot.
- The storyteller rolls for the creatures in the whirlpool and the boats that the wave
  strikes. In a fight you say yourself who is in the whirlpool, on your turn, and ask the
  storyteller whether that is so.
- **Faithful Hound** stays for 8 hours. In a fight you choose whom it stands beside. At the
  start of each of your turns it bites one foe within 5 feet of it. **Move your hound**
  sends it up to 30 feet.
- **Project Image** needs a statuette of yourself worth 5 GP or more, which you keep. Your
  image appears in a place that you have seen. In the story you say what it does there. A
  creature that examines it can see through it, and any damage ends it.

The rules are in [the spell notes](spell-cohort.md#directed-spells).

## A spell that waits for you

Contingency holds a second spell for you for up to 10 days, and that spell takes effect on
you the moment something you named happens.

1. Get a gem-encrusted statuette of yourself worth 1,500 GP or more.
2. Choose Contingency. Say what sets it off, such as falling into deep water, and choose
   the prepared spell it holds. **Ask the storyteller** whether that is one clear event,
   then cast it. You spend the slots of both spells, and what the second one consumes.
3. When it happens in the story, the storyteller sets it off, whether or not you want it
   to. In a fight you set it off yourself, on your turn and without an action: choose
   **What sets off your Contingency happens**, and ask the storyteller whether it did. That
   works at 0 Hit Points too.

- You have one at a time. A new one ends the old one.
- It also ends when you lose the statuette, and when somebody dispels it.
- The spell has level 5 or lower, takes an action to cast and works on you alone. The form
  lists the ones you can choose.
- If you can't concentrate, a spell that needs it ends at once.

The rules are in [the spell notes](spell-cohort.md#contingency).

## A second body

Clone grows a copy of a living creature. If that creature dies later, its soul goes to the
copy and it lives on.

1. Get a diamond worth 1,000 GP or more and a sealable vessel worth 2,000 GP or more, such as
   an urn or a coffin.
2. Choose Clone, and whether the copy is as old as the creature or younger. Choose whom you
   clone: yourself, one of your other characters with you, or somebody you met in the story.
   For somebody elsewhere you need a small piece of their flesh.
3. Say where the vessel stands and **ask the storyteller**, then cast it. The diamond is
   used up, and the vessel stays there.
4. The clone is finished after 120 days. Your sheet counts them down.
5. When the creature dies after that, and no fight is going on, choose Clone and **The soul
   of the dead goes to the clone**. You can do this when the dead one is you. Ask the
   storyteller, then confirm.

- They wake where the vessel stands, with all their Hit Points and none of their equipment.
- What they carried lies with the old body. Go there with them and choose **Take back what the
  old body carried**, unless somebody was there first.
- Nothing brings the old body back to life.
- Someone who dies before the clone is finished gains nothing from it.
- The clone is lost if somebody disturbs the vessel.

The rules are in [the spell notes](spell-cohort.md#clone).

## In somebody else's body

Magic Jar sends your soul into a gem, and from there into the body of a Humanoid.

1. Get a gem, crystal or reliquary worth 500 GP or more. The spell uses it up.
2. Cast Magic Jar where your body will be safe. It lies there without moving, with all that you
   carry. Your soul is in the gem now. From there you can only possess somebody or go
   back.
3. Choose **Possess a Humanoid you can see within 100 feet**, and **ask the storyteller** who
   is near. The creature makes a Charisma saving throw. If it resists, you can't try it again
   for 24 hours.
4. In its body you have its Hit Points, strength, speed, senses and gear. Your mind, your
   spells and your skills are still yours.

- The gem stays where it is until you choose **Take the container with you**. Keep it near:
  you can only go back to it from the same place.
- **Go back to the container** gives the creature its body back. In a fight, that takes you out
  of it.
- If the body you are in drops to 0 Hit Points, it dies. A Charisma saving throw brings
  you back to the gem if that is near. Otherwise you die too.
- **Return to your own body** ends the spell. It works from the gem, where your body lies.
- When the spell ends in any other way, such as a broken gem, every soul goes back to its own
  body. A soul whose body is dead or somewhere else dies.
- You can't possess a player's character, or a creature that a Magic Circle protects.

The rules are in [the spell notes](spell-cohort.md#magic-jar).

## On the Astral Plane

Astral Projection sends you and up to eight others to the Astral Plane as astral forms. Your
bodies stay behind, asleep and safe from hunger, thirst and age.

1. Get a jacinth worth 1,000 GP or more and a silver bar worth 100 GP or more for each of you.
   The spell uses them up.
2. Choose Astral Projection, say who goes along, and **ask the storyteller** who is willing and
   whether it works here.
3. Cast it. That takes an hour. You are on the Astral Plane then, with the same numbers, spells
   and gear.

- Nothing that happens to your astral form happens to your body. If the form drops to
  0 Hit Points, you wake in your body, as it was when you left.
- If you leave the Astral Plane, by a portal or by a spell, your body comes after you. You are
  in it again where you arrive, with your gear and what you found.
- **Dismiss the spell** (a Magic action) wakes all of you where your bodies lie. What you found
  on the Astral Plane stays there.
- Leave your bodies somewhere safe. If one of them is brought to 0 Hit Points, the spell ends
  for its owner, who is dying there.
- Few things can cut the silver cord between you and your body. One that does kills you.

The rules are in [the spell notes](spell-cohort.md#astral-projection).

## A Wish

Wish is the mightiest spell there is. Its safest use is to **duplicate another spell** of level
8 or lower:

1. Choose Wish, then the spell under **Spell to duplicate**. In the terminal, use
   `/spell wish:<spell>`.
2. Answer what the spell asks, as if you cast it yourself. You need none of its components, and
   it takes a single action.

It can also do something greater. Leave **Spell to duplicate** empty and choose one:

- **An object.** Say what you want, up to 25,000 GP and without magic, and **ask the
  storyteller**. If you can carry it, it goes into your inventory.
- **Instant Health.** You and up to 20 creatures you see have all their Hit Points again. Their
  curses, Exhaustion and everything else that Greater Restoration can end are gone.
- **Resistance.** Up to 10 creatures you see resist one kind of damage from now on.
- **Spell Immunity.** Name one spell. Up to 10 creatures you see are immune to it for 8 hours,
  whoever casts it. Choose **Another spell or magical effect** for anything that isn't on the
  list, such as a dragon's breath: the storyteller then plays the immunity.
- **Sudden Learning.** Trade one of your feats for another one that you are eligible for. You
  lose all that the old feat gave you.
- **Roll Redo.** One roll of the last round is made again, and the better result for you counts.
  In a fight, pick a foe's hit on you or an ally, or a saving throw that one of you failed: if it
  turns out otherwise, the damage and everything else it did is undone. An ally who died of it
  never died. For any other roll choose the second Roll Redo, say which roll you mean and whether
  you want it higher or lower, and **ask the storyteller**.
- **Something else.** Put your wish into words and **ask the storyteller**. The greater it is,
  the likelier it goes wrong. You learn how it turned out only when you have cast it.

Each of these puts you under stress:

- Until you finish a Long Rest, every spell you cast hurts you: 1d10 Necrotic damage for each of
  its levels, whatever protects you.
- Your Strength is 3 for 2d4 days. **Rest for a day** takes 2 days off that.
- One time in three you can never cast Wish again.

A **Ring of Three Wishes** grants three of them to whoever wears it, and is an ordinary ring
after the last. In the terminal, use `/spell item:<item ID>:<spell>` to duplicate a spell and
`/spell item:<item ID>:wish:health`, for example, for something greater.

A level 20 Cleric can cast Wish with Divine Intervention, which then takes 2d4 Long Rests to
come back.

The rules are in [the spell notes](spell-cohort.md#wish).

## Another shape

Polymorph turns you, a companion or a foe into a Beast for up to an hour, while you
concentrate.

1. Choose Polymorph and the Beast. Its Challenge Rating can be no higher than the creature's,
   or than the level of a character. The preview says who can become it.
2. Choose the creature and cast the spell. You and your own characters don't resist. Others
   make a Wisdom save, unless the storyteller has said that they are willing.
3. The creature has the Beast's numbers and attacks and gains its Hit Points as Temporary Hit
   Points. It has its own shape again when they are gone, when you stop concentrating or after
   an hour.

- As a Beast you fight with the actions under **Your Beast's shape** in the action list. You
  can't cast, speak or use your gear, and you can't rest until you have your own shape again.
- If you turned yourself into the Beast, damage can break your Concentration. End it yourself
  with **End concentration**.
- Some Beasts take a creature down after a straight run of 20 feet or more: approach it, then
  attack in the same turn.
- The storyteller knows who is in which shape. What a small bird can carry or a snake can slip
  through is for the story.

**Shapechange** makes you another creature that your character has seen, up to a Challenge
Rating equal to your level, for an hour of Concentration. You need a jade circlet worth
1,500 GP.

1. Choose Shapechange and name the creature. Say whether your gear changes with you or falls.
2. Ask the storyteller whether your character has seen one, then cast the spell. Edda remembers a
   yes.
3. You have the creature's body and attacks and its Hit Points as Temporary Hit Points. You keep
   your mind, your voice and your spells.
4. To become something else, choose Shapechange again and **Take another shape**. It takes a
   Magic action and no slot.

**Animal Shapes** turns you and any willing companions into Beasts for a day. Name a Beast for
each, Large or smaller and of Challenge Rating 4 or lower, and leave out whoever stays as they
are.

- You can transform them all again with a Magic action, even while you are a Beast yourself.
- To leave your own shape, choose **End Animal Shapes on yourself** in the action list. In the
  terminal that is `/fight shape end`, in a fight or not.
- Neither spell ends when the Temporary Hit Points are gone.

**True Polymorph** turns a creature into any other creature or into an object, or an object into a
creature, for an hour of Concentration.

1. Choose True Polymorph and what turns into what. Name the creature or the object it becomes.
2. When an object is involved, **ask the storyteller** what it is like. Then cast the spell.
3. A creature you made of an object obeys you for an hour. In a fight it acts right after you.
   Give it orders from the action list.

- A creature can become one of a Challenge Rating no higher than its own, or than its level. An
  object can become one of Challenge Rating 9 at most and no larger than the object.
- A creature that is an object is out of the fight. It remembers nothing of that time afterwards.
- If you concentrate for the whole hour, the change stays until somebody dispels it. You can tell
  the storyteller that you end it.

The rules are in the spell notes for [Polymorph](spell-cohort.md#polymorph), for
[Shapechange and Animal Shapes](spell-cohort.md#shapechange-and-animal-shapes) and for
[True Polymorph](spell-cohort.md#true-polymorph).

## Creatures that serve you

**Planar Binding** makes a Celestial, an Elemental, a Fey or a Fiend obey you. You need a jewel
worth 1,000 GP or more, which the spell uses up even when it fails.

1. Have the creature within 60 feet, and say so under **Who is with you**.
2. Choose Planar Binding. Name the creature and your first order, and say whether it comes along
   when you leave.
3. **Ask the storyteller** whether the creature stays that near for the whole hour, then cast the
   spell. An unwilling creature makes a Charisma save.

- It serves you for a day. A level 6 slot makes that 10 days, level 7 makes it 30, level 8 makes it
  180 and level 9 makes it 366.
- It follows your orders as well as it can, but it likes you no better than before. A hostile one
  twists your words.
- Cast the spell again before the time is up to keep it longer.

**Simulacrum** makes a copy of a Beast or a Humanoid out of snow. You need powdered ruby worth 1,500
GP or more and twelve hours with the creature within 10 feet of you.

- The copy has the creature's statistics and half its Hit Points. It is your friend and obeys you.
- Potions, spells and rests don't heal it. Right after you finish a Long Rest you can choose
  Simulacrum and **Repair it**: each Hit Point costs 100 GP.
- It melts at 0 Hit Points, and when you cast the spell again.
- Edda can't copy a player's character.

To give either of them another order, choose the spell and **Give it another order**. In a fight,
order it to attack or to dodge from the action list. It dodges until you do.

**Planar Ally** asks a god or another power to send you help. It takes 10 minutes and no material.

1. Choose Planar Ally and say whom you beseech. You can ask for a creature by name.
2. **Ask the storyteller** whether anything comes, then cast the spell. What comes is a Celestial,
   an Elemental or a Fiend, and it doesn't have to help you.
3. Choose **Ask your ally for a service**. Say what you want it to do, and whether it comes along. The
   storyteller says whether it agrees, for how long and what it wants for that. You pay the gold at
   once.

- A task that takes minutes costs about 100 GP a minute, hours 1,000 GP an hour, and days 10,000 GP a
  day. It can ask for less, or for something else.
- Once it has agreed, it fights beside you as a bound creature does. It goes home when the time is
  over.
- You can choose **Send your ally home** before that.

The rules are in the spell notes for
[Planar Binding and Simulacrum](spell-cohort.md#planar-binding-and-simulacrum) and for
[Planar Ally](spell-cohort.md#planar-ally).

## Areas that you move, and a globe that you keep

You can roll a Flaming Sphere, move a Moonbeam, the pillar of a Conjure Celestial or the pack of a
Conjure Animals, and turn a Gust of Wind after the cast.

1. Choose the spell's second entry in the action list, such as rolling the sphere.
2. Say who is where it goes, and **ask the storyteller**.
3. Confirm the move. It takes the Bonus Action or the action that the preview names. The pillar and
   the pack take neither, but in a fight you can move them only on a turn on which you moved.

For the pillar you also say whom its light heals. It burns the others. For the pack you also say
whether you stand beside it: that gives you Advantage on Strength saving throws until you move.

Freezing Sphere can wait in your hand. Choose to hold the globe when you cast it. Your sheet
then lists what you can do with it: throw it, hand it over, set it down or take it back.
After a minute it explodes wherever it is.

The rules are in the spell notes, under
[areas that move](spell-cohort.md#areas-that-move),
[Conjure Celestial](spell-cohort.md#conjured-spirits-and-a-giant-insect) and
[Freezing Sphere](spell-cohort.md#freezing-sphere).

## Walls

Wall of Force, Forcecage, Wall of Stone, Wall of Ice, Resilient Sphere and Prismatic Wall
keep creatures apart, in a fight and in the story.

1. Choose the spell and its shape. Say where the wall stands and who is inside it or on
   its far side.
2. **Ask the storyteller** whether it can stand there, then cast it.
3. In a fight Edda plays the wall: nobody walks or attacks through it, and foes strike
   stone and ice to get out. In the story the storyteller says what happens to it, and Edda
   rolls the damage and the saves.

- **Resilient Sphere** asks no questions: choose who it encloses. If that is you, take an
  action to roll it before you move.
- **Forcecage** lets a creature out only by teleportation or travel between planes, after a
  Charisma save. When you teleport, say in the form that the cage is between you and the
  space.
- **Wall of Stone** stays for good if you concentrate on it for the full 10 minutes.
- **Disintegrate** destroys a wall of force or a part of a stone one. Choose the wall as its
  target.
- **Prismatic Wall** lets creatures through, but each of its seven layers harms them on the
  way. You and the creatures that you name pass freely. In the story, layers fall in order
  to the damage or the magic that each one names. In a fight they all stay up, and few foes
  dare to walk in.

Four spells put a barrier 10 feet around a point instead:

- **Magic Circle** keeps the types of creatures that you choose out, or in. Say who is
  inside, and **ask the storyteller** whether that can be. It takes a minute to cast, so do
  it before a fight.
- **Antilife Shell** moves with you and keeps living creatures away. Don't walk up to one:
  pressing the shell against it ends the spell.
- **Globe of Invulnerability** stays where you cast it. Spells of level 5 or lower from
  outside do nothing to you while you are in it, and yours do nothing to a creature in it
  while you are outside.
- **Antimagic Field** moves with you and stops all magic, your own too: no spells, no magic
  items, and no Hit Points from an Aid. The preview lists what you would give up. It works
  again when the field ends, if it has time left. End your Concentration to cast again.

The rules are in [the spell notes](spell-cohort.md#walls-and-cages).

## Things you can aim at

The storyteller can put a bottle, a rope or a stack of papers in the scene. The turn then
shows **In the scene: Glass Bottle, 20 feet away**, and your spells offer it as a target.
Edda keeps its Hit Points, and a thing that catches fire burns until somebody puts it out.
If something you want to break isn't offered, ask about it in the story first. The rules
are in [things in the scene](scene-objects.md).

## Questions about the scene

Some spells and powers need to know what only the story can say: who stands in
the Fireball, whether the wounded guard lets you touch them, what the dead
answer. The sheet asks, and you can answer yourself or let the storyteller do it
with **Ask the storyteller** (TUI: `/gm ask`). It isn't a story turn: no time
passes and nothing is narrated. See
[Let the storyteller answer](gm-rulings.md#let-the-storyteller-answer).

## When a story turn is refused

A refused turn never reaches the model and saves nothing. The reason is shown
in the story. A turn is refused while:

- a [Counterspell decision](counterspell-window.md) is pending;
- the character is [dead, at 0 HP or Unconscious](zero-hp.md#free-text-turns);
- a fight is active, because the rules engine runs it turn by turn;
- the campaign has no character yet.

## If the model fails

Until a turn is narrated it holds every action on the sheet. After the last
narration attempt fails, the turn ends with a plain line about what its tools
already did, so the sheet never stays locked.

## One phrase that prepares a roll

The exact text **Make an Athletics check** opens a prepared Athletics check
instead of a story turn. See [that request](srd-5.2.1-text-actions.md).

## Not yet

The storyteller can give only the magic items that Edda plays. It
answers the sheet's questions about a scene only when you ask it to. Creatures it
stages stand in the open with no cover, and nobody is surprised.
