# Manage a basic Potion of Healing offer

These controls are for the authorized owner of an active SRD 5.2.1 campaign.
They manage a single **Potion of Healing (basic)** offer for the selected
direction in the current character's scene. They don't spend coins, grant a
Potion, or administer one. They don't manage other magic items or generic
offers.

## Turn on trade and check the offer

1. In the current character's sheet, open **GM rulings → Magic-item trade
   policy**. If the campaign policy is off, choose **Review turning on
   magic-item trade**, then **Confirm magic-item trade policy**. The policy
   applies to the whole campaign. Turning it on doesn't open an offer; turning
   it off prevents trade but doesn't withdraw an existing offer.
2. Return to **GM rulings → Check basic magic-item offer** for the intended
   character. Choose **Vendor sells to the character** to let that character
   buy, or **Vendor buys from the character** to let them sell. Select **Check
   offer status**. Edda checks this character's current scene; there is no
   separate scene picker. Recheck after changing character, scene, or direction.

## Open or withdraw

- **No open offer:** Enter the GM's own price under **Price in Copper Pieces
  (CP)**. Use digits only, from 1 to 1,000,000,000,000 CP; no price is filled in
  for you. Select **Review new offer**, check the direction and amount, then
  **Confirm new offer**. Edda checks the same selection again before sending.
  If it isn't confirmed inactive, no creation request is sent.
- **Open offer:** Check the displayed offer ID. Select **Review withdrawal**,
  then **Confirm withdrawal** for that exact offer, or **Cancel withdrawal**.
  You can still withdraw a saved offer after turning the policy off. A
  replacement needs a fresh check and its own review; it is not withdrawn by
  a request for the old offer.

## If a response is lost

Check the policy or use **Check offer status** again. **Creation confirmed**
includes the acknowledged offer ID; **Withdrawal confirmed for the reviewed
offer** acknowledges that exact withdrawal. A later status by itself only
says what is open now. An open offer doesn't prove your request created it or
that it uses your attempted price. No open offer doesn't prove your withdrawal
succeeded. The Web controls don't automatically repeat an unconfirmed request.
Review the current state before deciding whether to act again.

To actually buy or sell, use the separate [player coin
controls](coin-actions.md#player-controls) and confirm the trade. For aid at
0 HP, see [authorizing purchased Potion help on the Web and administering it in
the trusted TUI](zero-hp.md#author-purchased-potion-aid-on-the-web-administer-it-in-the-tui).
Authorizing a helper doesn't heal the character or use the Potion.

## Check the campaign policy in the trusted TUI

As the campaign owner, run `/gm magic-item-policy` without `/as`. It checks
the current campaign, not a character or scene. The terminal reports whether
the policy is on, off, or unavailable. It doesn't show an ID or price,
change the policy, or confirm, cancel, or replace a pending GM action.

## Manage an offer in the trusted TUI

As the authorized campaign owner, run `/as NAME /gm potion-offer sells` to
check where the vendor sells to that character, or
`/as NAME /gm potion-offer buys` to check where the vendor buys from them.
Name the character explicitly. The TUI checks only that character's current
scene and reports whether the basic Potion offer is open and, if so, its offer
ID. It doesn't show the price or make any changes. If a GM action is already
pending, handle that action before checking. The lookup does not confirm,
cancel, or replace it.

With the campaign trade policy on, use
`/as NAME /gm potion-offer create sells PRICE-CP` (or `create buys PRICE-CP`)
to review a new offer. Enter a whole price of 1 to 1,000,000,000,000 CP, using
digits without commas. Edda only opens review for an inactive slot for that
character, current scene, and direction. Check the reviewed direction and
price, then use `/confirm-gm` without switching characters or `/cancel-gm` to
leave it unchanged. If Edda no longer confirms that same slot is inactive, it
doesn't send the creation request.

To review a withdrawal, use
`/as NAME /gm potion-offer withdraw sells OFFER-ID` (or `withdraw buys OFFER-ID`)
with the exact ID from a fresh check. Review the character, direction, and ID.
Use `/confirm-gm` without switching characters, or `/cancel-gm` to leave it
unchanged. Edda rechecks the same character, scene, direction, and ID before
submitting; it will not withdraw a replacement offer.

**Creation confirmed** shows the acknowledged offer ID; **Withdrawal confirmed
for the reviewed Potion offer** acknowledges that exact withdrawal. If the
terminal says a request wasn't confirmed, check the same selection again and
review it before acting. It won't automatically retry. A found offer doesn't
prove who created it or what price was saved; an empty slot doesn't prove a
withdrawal succeeded.
