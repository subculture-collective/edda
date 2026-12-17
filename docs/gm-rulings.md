# GM rulings

Some SRD 5.2.1 facts are rulings the game master makes, not facts the model
may invent: the distance, terrain and road of a travel route, and a fall. The
campaign owner acts as game master and declares them through two HTTP routes.
No model tool writes them.

| Route | Body | Writes |
| --- | --- | --- |
| `PUT /campaigns/{id}/locations/{from}/routes/{to}` | the [route facts](travel-segments.md#route-facts) object | `location_connections.srd521_route` on the one connection from `from` to `to`, or a bidirectional connection from `to` to `from` |
| `POST /campaigns/{id}/character/fall` | `actor_id` and the [declared fall](declared-fall.md#declaration) facts without `id` | `player_characters.stats.srd521_fall`, with an `id` the server assigns |

## Coin rulings

[Coin actions](coin-actions.md#gm-rulings) add owner-only routes under
`/campaigns/{id}/economy/`. Their history entries name the kind of ruling only.

## Transport rulings

[Animals, vehicles and ships](transport-actions.md#gm-rulings) add owner-only
routes under `/campaigns/{id}/transport/`. Their history entries name table rows
and, for ship damage, the amount, type and resulting Hit Points. They never name
an item, an instance or an attacker.

## Crafting rulings

[Crafting projects](crafting-actions.md#gm-rulings) add owner-only routes under
`/campaigns/{id}/crafting/rulings`. Their history entries carry no kind or value
until a ruling is disclosed.

## Checks

- Both routes sit behind the campaign ownership check: another user's campaign returns
  404 and writes nothing. A location, connection or character outside the
  campaign also returns 404.
- Rulings apply only to SRD 5.2.1 campaigns; a legacy campaign returns 422.
- Facts are decoded strictly and checked with the same code the previews use
  (`game.ParseTravelRoute` and `game.DeclaredFall.Validate`). A refusal returns
  422 with the reason and writes nothing.
- Current state returns 409: two connections between the same locations, an
  unresolved fall already declared, an active encounter, a turn in progress or
  a turn that needs recovery.

## Audit

Each route or fall ruling takes the campaign turn lock and, in the same transaction as the
fact, adds a `meta` entry to the session log. Its text states the ruling, for
example "GM ruling: the route from Gate to Wood is 5280 feet of forest terrain
with no road.", and its tool call `gm_declare_route` or `gm_declare_fall`
carries the stored facts.

## Not supported

There is no web or TUI form yet; the routes are the interface. World creation
does not declare route facts, and the model cannot propose a ruling.

## Private alignment approval

The campaign owner acting as GM can use
`PUT /campaigns/{id}/character/alignment-approval` with
`{"actor_id":"<character UUID>","alignment":"Lawful Evil","approved":true}`.
Only an active isolated creation fixture with the exact choice still open
accepts a ruling for Lawful Evil, Neutral Evil or Chaotic Evil. Repeat the
request with `false` to revoke before confirmation. Both operations return
204 on success and take the campaign turn lock without publishing a log entry.
The ruling grants no entitlement. The player still confirms through the shared
action path, which rechecks approval. The private sheet shows saved alignment
and languages, including Common, without showing the ruling.

## Published campaign backgrounds

The campaign owner acting as GM publishes one immutable version with
`PUT /campaigns/{id}/backgrounds`. For example, this Deckhand package includes
Navigator’s Tools worth 25 GP and 25 GP in coins.

```json
{
  "version_id": "b90cdb50-ec1f-4001-86cc-53483fb94dcb",
  "source_version": "5.2.1",
  "definition": {
    "name": "Deckhand",
    "abilities": ["strength", "dexterity", "wisdom"],
    "feat": "skilled",
    "skills": ["athletics", "perception"],
    "tool": "srd-5.2.1:content/items/navigators-tools/variant/standard",
    "items": [
      {"identity": "srd-5.2.1:content/items/navigators-tools/variant/standard", "quantity": 1}
    ],
    "gold": 25
  }
}
```

The GM supplies catalogue variant IDs. The server calculates the total in
copper pieces and rejects armor, Shields, Martial weapons and unlisted costs.
A successful request or exact replay returns 204. Reusing the UUID with a
changed definition returns 409. Use a fresh UUID for a revision or a customized
printed background. Existing characters keep the selected version.

Publication alone grants nothing. The isolated level-one feat fixture needs
a pending `background_choice` at version `5.2.1` with a server-supplied
`campaign.assignment` containing the score method, base scores matching the
build and any trusted rolls. The player chooses a package or 50 GP and a legal
score increase in the character action menu or through `/choices`. For example,
`/choose background/gm/b90cdb50-ec1f-4001-86cc-53483fb94dcb/a/210` previews
the package with +2 Strength and +1 Dexterity. Use `/cancel-choice` or
`/confirm-choice`. Skilled and Magic Initiate retain their existing linked
feat choices. Public character creation does not supply this fixture.

Rules adapted from SRD 5.2.1 pp. 19, 83 and 192–193 under CC BY 4.0.
See [attribution and adaptation notice](srd-5.2.1-conformance.md).
