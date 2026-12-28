# Edda API handoff for iOS frontend

This document is for an iOS developer building a native frontend for the Edda game API.

## API basics

- Default base path: `/api/v1`
- Local default server: `http://localhost:8080`
- Production hosts currently allowed by CORS include `https://gm.subcult.tv` and `https://edda.subcult.tv`.
- Request bodies and normal responses are JSON unless an endpoint is marked as a file download.
- Dates/times are returned as ISO-8601 strings.
- IDs are UUID strings.
- List endpoints are not paginated.
- Error responses use:

```json
{ "error": "message" }
```

Recommended iOS client behavior:

- Set `Accept: application/json` for API requests.
- Set `Content-Type: application/json` when sending JSON bodies.
- Store JWTs in Keychain, not UserDefaults.
- Send `Authorization: Bearer <token>` for authenticated requests.
- Use `URLSessionWebSocketTask` for live play.

## Health checks

| Method | Path | Response |
|---|---|---|
| GET | `/healthz` | Plain text `ok` |
| GET | `/api/healthz` | `{ "status": "ok", "engine_ready": true }` |

## Authentication

The backend has two modes:

1. **JWT mode**: if the server has `JWTSecret` configured, auth endpoints are enabled and all `/api/v1` non-auth routes require a token.
2. **No-op mode**: if no JWT secret is configured, auth routes may not exist and the server uses a default user. This is mainly for local/TUI use.

Campaign ownership is enforced on every `/api/v1/campaigns/{id}` route after authentication, including actions, saves, exports, journal routes and WebSocket upgrades. Only the campaign's `created_by` user can access it. Foreign and nonexistent campaign IDs both return `404 {"error":"campaign not found"}`. A database lookup failure returns 500 and does not run the action. No-op mode applies the same ownership check using the configured default user.

Nested location, NPC and quest IDs must belong to the campaign in the URL. Quest notes and history validate their parent quest before access; note deletion also scopes the note to that quest. Journal entry deletion includes the campaign ID in its SQL predicate. Deleting an absent or differently scoped note/entry remains an idempotent 204 without changing it.

The shared engine and local TUI retain their existing campaign-ID interface; HTTP authorization lives at the router boundary. Keep future campaign endpoints in the guarded route group. Ownership is checked before a WebSocket upgrade; an open socket is closed when its token signs out (see Logout), but not when campaign ownership changes. There is no ownership transfer. Security review by a human is required before merging ownership changes.

Treat the JSON `token` field as the credential and send it in the `Authorization` header. The server no longer sets or reads a session cookie; an old `gm_token` cookie is ignored.

### Auth endpoints

#### Register

`POST /api/v1/auth/register`

Request:

```json
{
  "name": "Player Name",
  "email": "player@example.com",
  "password": "secret"
}
```

Success `201`:

```json
{
  "token": "jwt",
  "user": {
    "id": "uuid",
    "name": "Player Name",
    "email": "player@example.com"
  }
}
```

Common errors: `400`, `409` for duplicate email, `500`.

#### Login

`POST /api/v1/auth/login`

Request:

```json
{ "email": "player@example.com", "password": "secret" }
```

Success `200`: same shape as register.

Common errors: `400`, `401`, `500`.

#### Current user

`GET /api/v1/auth/me`

Success `200`:

```json
{
  "user": {
    "id": "uuid",
    "name": "Player Name",
    "email": "player@example.com"
  }
}
```

#### WebSocket ticket

`POST /api/v1/auth/ws-ticket` with `Authorization: Bearer <token>`.

Body: `{ "campaign_id": "uuid" }`, the campaign whose WebSocket the ticket will open. A body that is not valid JSON, or a `campaign_id` that is not a UUID, gets `400`. A request without a body is still accepted for web builds from before tickets named a campaign; its ticket is not tied to one campaign. New clients must send `campaign_id`.

Success `200`:

```json
{ "ticket": "opaque string", "expires_in": 30 }
```

The ticket opens one WebSocket, `GET /api/v1/campaigns/{campaign_id}/ws`, within 30 seconds, for the user and token that asked for it. It authenticates no other request, and the upgrade still checks that the user owns the campaign. A ticket for another campaign, or a used, expired or unknown ticket, or one whose token has since signed out, gets `401` at the upgrade. Ask for a new ticket for every connection and reconnection. Do not log the ticket URL.

#### Logout

`POST /api/v1/auth/logout`

Success: `204 No Content`. The server revokes the bearer token: every later request, ticket request or WebSocket upgrade with it gets `401`, and the server closes the WebSockets that token opened with close code `4401` and reason `signed out`. Other sessions of the same user keep working. Without a bearer token, logout does nothing and still replies `204`. If the server cannot record the revocation, it replies `500` and the token stays valid.

Tokens issued before tokens carried an ID (`jti`) get `401`; sign in again. If the server cannot check a token against the revoked list, an authenticated route replies `503`.

Native clients should also delete the Keychain token locally.

## Core flow for the iOS app

1. Authenticate user, if JWT mode is enabled.
2. List campaigns with `GET /campaigns`.
3. Either open an existing campaign or run startup wizard:
   - campaign interview
   - proposals/name generation, optional
   - character interview
   - world build
4. Load campaign detail panels: character, history, inventory, quests, map, NPCs, facts, journal.
5. For live gameplay, open WebSocket `/campaigns/{id}/ws` and send player actions.
6. Use REST `POST /campaigns/{id}/action` as a non-WebSocket fallback.

## Campaign endpoints

All paths below are relative to `/api/v1`.

| Method | Path | Request | Response |
|---|---|---|---|
| GET | `/campaigns` | - | `CampaignListResponse` |
| POST | `/campaigns` | `CampaignCreateRequest` | `CampaignResponse` |
| GET | `/campaigns/{id}` | - | `CampaignResponse` |
| PUT | `/campaigns/{id}` | `CampaignCreateRequest` | `CampaignResponse` |
| DELETE | `/campaigns/{id}` | - | `204 No Content` |
| GET | `/campaigns/{id}/history` | - | `SessionHistoryResponse` |

`CampaignCreateRequest`:

```json
{
  "name": "The Glass Wastes",
  "description": "A dangerous desert campaign.",
  "genre": "fantasy",
  "tone": "gritty",
  "themes": ["survival", "mystery"],
  "rules_mode": "narrative"
}
```

`rules_mode` is optional. Known modes are `narrative` and `crunch`.

`CampaignResponse`:

```json
{
  "id": "uuid",
  "name": "The Glass Wastes",
  "description": "A dangerous desert campaign.",
  "genre": "fantasy",
  "tone": "gritty",
  "themes": ["survival", "mystery"],
  "status": "active",
  "rules_mode": "narrative",
  "created_by": "uuid",
  "created_at": "2026-06-12T12:00:00Z",
  "updated_at": "2026-06-12T12:00:00Z"
}
```

## Startup wizard endpoints

These endpoints create a campaign through guided LLM interviews.

### Campaign interview

Start:

`POST /api/v1/campaigns/start/campaign-interview`

Request body: none.

Continue:

`POST /api/v1/campaigns/start/campaign-interview/{sessionID}`

Request:

```json
{ "input": "I want dark fantasy with political intrigue." }
```

Response:

```json
{
  "session_id": "uuid",
  "message": "Assistant prompt or follow-up question",
  "done": false,
  "profile": null
}
```

When `done` is `true`, `profile` is present:

```json
{
  "genre": "dark fantasy",
  "tone": "gritty",
  "themes": ["survival", "betrayal"],
  "world_type": "urban sprawl",
  "danger_level": "high",
  "political_complexity": "complex"
}
```

### Campaign proposals

`POST /api/v1/campaigns/start/proposals`

Request:

```json
{
  "genre": "fantasy",
  "setting_style": "urban gothic",
  "tone": "grim"
}
```

Response:

```json
{
  "proposals": [
    {
      "name": "Ash Under Glass",
      "summary": "Short campaign pitch.",
      "profile": { }
    }
  ]
}
```

### Generate campaign name

`POST /api/v1/campaigns/start/name`

Request:

```json
{ "profile": { } }
```

Response:

```json
{ "name": "Ash Under Glass" }
```

### Character interview

Start:

`POST /api/v1/campaigns/start/character-interview`

Request:

```json
{ "campaign_profile": { } }
```

Continue:

`POST /api/v1/campaigns/start/character-interview/{sessionID}`

Request:

```json
{ "input": "I want to play an exiled cartographer." }
```

Response shape matches campaign interview. When complete, `profile` is:

```json
{
  "name": "Mira Vale",
  "concept": "exiled cartographer",
  "background": "Former royal mapmaker accused of treason.",
  "personality": "Careful, curious, guarded.",
  "motivations": ["clear her name"],
  "strengths": ["navigation", "observation"],
  "weaknesses": ["distrustful"]
}
```

### Build world

`POST /api/v1/campaigns/start/world`

Request:

```json
{
  "name": "Ash Under Glass",
  "summary": "Short campaign summary.",
  "profile": { },
  "character_profile": { },
  "rules_mode": "narrative"
}
```

For an SRD 5.2.1 character of any class, read
`GET /api/v1/campaigns/start/creation-options` and send `rules_choices` as
[Creating a level 1 character](class-creation.md) describes.

Response:

```json
{
  "campaign": { },
  "opening_scene": {
    "narrative": "Opening scene text.",
    "choices": ["Ask the guard", "Search the alley"]
  }
}
```

## Gameplay endpoints

### Submit action over REST

`POST /api/v1/campaigns/{id}/action`

Request:

```json
{ "input": "I inspect the strange door." }
```

Response:

```json
{
  "narrative": "The door is warm to the touch...",
  "state_changes": [
    {
      "entity_type": "location",
      "entity_id": "uuid",
      "change_type": "discovered",
      "details": { }
    }
  ],
  "combat_active": false
}
```

### Checks the story asks for

Both ways of submitting an action work in an SRD 5.2.1 campaign, where the
character sheet owns every number and roll
([story turns](srd-5.2.1-story-turns.md)). When the story needs a check,
`GET /campaigns/{id}/character` returns it as `asked_check` until a later story
turn takes it up:

```json
{
  "asked_check": {
    "kind": "ability-check",
    "ability": "dexterity",
    "skill": "stealth",
    "label": "Dexterity (Stealth) check",
    "reason": "Slip past the guard unseen",
    "status": "waiting"
  }
}
```

- `kind` is `ability-check` or `saving-throw`. `skill` is absent for a saving
  throw or a plain ability check.
- `circumstances` lists what else the player knows about the check, one sentence
  each without a full stop, such as `"Advantage: a friend's steady hands"` or
  `"You use: Crowbar"`. It is absent when there is nothing. The prepared action's
  `modifier` and `options` already count them.
- To roll it, prepare and confirm a sheet action with the same `kind`,
  `ability` and `skill`. Confirm a saving throw with `target_id` set to the
  character's own ID.
- A failure that a feature can still change [waits](#a-roll-that-waits) first; `status`
  stays `waiting` until the player has chosen.
- `status` then becomes `success` or `failure`, with `total` unless a condition
  failed the check without a roll. Send the next action to continue the story.
- The DC is never sent.

The turn that asks has a `request_check` resolution event (`outcome` is
`waiting`, `details.reason`, and `details.circumstances` when there are any). The turn that takes it up has an `asked_check`
event (`outcome` is `success`, `failure` or `not rolled`, `details.total`).

A turn the character can't take returns `409` with `error`, or an `error`
envelope, that says why.

### Class features

`GET /campaigns/{id}/character` returns `class_actions` on the character sheet:
what the character's class features can do, each with `kind`, `label` and, where
the action has them, `entry_id` and `slot_level`. Show the labels as a menu and
send the other fields as the action preview's intent.

The preview says what the confirmation must name: `target_choice` (`required` or
`optional`), `max_targets` when several may be named, `share_pool` for Hit Points
to divide, and `choices` for other forms of the action.
[Using class features](class-actions.md) explains each field.

### Levels in several classes

`classes` on the sheet lists the character's classes when it has more than one.
Once the next level is earned, `class_options` lists the class levels it can be,
with what each asks for. [Levels in several classes](multiclassing.md#records-and-the-api)
describes the fields and the entry to send.

### A roll that waits

When the character fails a saving throw or an ability check, or misses with an attack,
and one of its features can still change that, the confirmed action stops there and
nothing of it applies.
Boon of Fate or Cutting Words can stop it at another creature's roll too. The result's narrative
says so, and the character sheet has `failed_save` until the player chooses:

```json
{
  "failed_save": {
    "ability": "wisdom",
    "total": 8,
    "text": "Your Wisdom saving throw against Mummy failed: total 8.",
    "choices": [
      { "kind": "failed-save-choice", "entry_id": "indomitable", "label": "Reroll it with Indomitable" },
      { "kind": "failed-save-choice", "entry_id": "accept", "label": "Accept the failure" }
    ]
  }
}
```

- `dc` is there only when the player knows it. For a missed attack or a failed check `ability` is empty;
  for another creature's roll `total` is 0 too, so show `text` rather than the numbers.
- Show `text` and the choices before anything else: every other action and every
  story turn is refused until one is confirmed.
- Preview and confirm a choice with its `kind` and `entry_id`. The confirmation
  carries out the whole action, or stops again at a later roll.
- [Failed save window](failed-save-window.md) lists the choices.

### Fights and rewards from the story

When the story puts a fight in front of the character,
`GET /campaigns/{id}/character` returns it as `staged_fight` until the player
starts it or a later story turn leaves it behind:

```json
{
  "staged_fight": {
    "foes": [{ "id": "<npc>", "name": "Reed Wolf" }],
    "allies": [{ "id": "<npc>", "name": "Mara" }],
    "distance_feet": 30,
    "light": "dim"
  }
}
```

- `light` is `bright` or `dim`.
- `underwater` is `calm` or `strong-current` when the fight is
  [underwater](underwater-combat.md). The field is absent on land.
- `allies` fight beside the character. The field is absent when there are none.
- To start it, prepare a sheet action with `kind` `combat-start`, then confirm the
  previewed intent with any of the foes as `target_id`. All of them join, and so do
  the allies. A
  character who needs a weapon gets the first equipped one that can start the
  fight; the preview's `intent.entry_id` names it.
- To leave it, send the next action.

A story turn can have these resolution events:

| `type` | `outcome` | `details` |
|---|---|---|
| `stage_fight` | the foes' names | `allies` (the names of those who fight beside the character, when there are any) |
| `award_experience` | `75 XP` | `level_ready` (enough XP for the next level), `quest` (a completed quest's title) |
| `give_coins` | `5 GP, 3 SP` | `reason` |
| `ask_payment` | the price, such as `5 SP` | `reason` (what it is for) |
| `offer_goods` | the names of up to six things for sale | `buys` (how many things they buy from the character) |
| `give_item`, `take_item` | the item's name, and `× 3` when there are several (`label` names a person who carries it for the character: `Handed to Mara`, `Back from Mara`) | `reason` |
| `end_magic` | the name of the character's spell, or of the curse on the character, that ended, or whose body was destroyed before it rose as a Wight's Zombie (`label` says which) | `reason` |
| `spring_ward` | the name of the character's spell that took effect, such as a ward that went off | `reason`, `results` (a sentence for each creature: its save, damage and conditions) |
| `harm_wall` | the name of the character's wall that changed | `reason`, `results` (what a section has left, or a sentence for each creature that got to its other side) |
| `place_object` | the things that the storyteller put in the scene or changed, such as `Glass Bottle, 20 feet away; Rope, gone` ([things in the scene](scene-objects.md)) | |

A turn that gives or takes coins or items also has an `inventory_item` state
change.

### Prices and shops from the story

`economy` on the character's rules sheet lists what the player can pay or trade.
`charge.story` and `offers[].story` are true for what the story opened:

```json
{
  "charge": { "id": "<record>", "label": "the ferry crossing", "price_cp": 50, "story": true },
  "offers": [{ "id": "<record>", "direction": "sells", "name": "Rope", "price_cp": 100, "story": true }]
}
```

- `direction` names what the other party does: the character buys what they
  `sells`.
- To pay, preview `kind` `coin-payment` with the charge's ID as `entry_id`. To
  trade, preview `trade-buy` or `trade-sell` with the offer's ID.
- A preview without coins picks some and returns them in its `intent`. Confirm that
  intent. A sale also needs the item's ID from `targets` as `target_id`.
- The charge is gone after the next story turn. The offers stay at the location.

To write spells in a book, preview `spellbook-copy` with `entry_id`
`<item ID>=<spell>,<spell>`, choosing from `wizard_book.spells` of the inventory
item. When `wizard_book.use` is true, `<item ID>=use` makes that book the current
spellbook. For a scroll, `entry_id` is the item's ID alone.

### Magic items with choices

- A `spell-cast` with `into_item` set to an item with `magic_item.stores` puts the spell
  into that item instead of casting it. `slot_level` is the spell slot, as usual.
- A `spell-cast` with an `item_id` can carry `fast_hands: true` for a Thief, who then uses
  the item with the Bonus Action.
- When `magic_item.heavy_load` is there, offer `item-use` with `entry_id` `<item ID>:laden`
  too, for flying with more than that many pounds.

[Magic items with powers of their own](magic-item-powers.md#for-clients) has the rest.

### Casting from another space

While a Warlock is linked to a companion with Gaze of Two Minds, the preview of a
spell that can start from either space carries `origins`: `id`, `label` and
`unavailable_reason`. The caster's own space has the ID
`00000000-0000-0000-0000-000000000000`. To cast from the other one, preview again
with `cast_from` set to its `id` and confirm the intent of that preview. A scene
form made for it carries `cast_from` too; send it back with the answers.

### Questions about the scene

A preview of a spell or power that depends on the scene carries `scene_form`
([fields and the owner's own answers](gm-rulings.md#what-a-spell-asks-about-the-scene)).
`POST /campaigns/{id}/rulings/spell-scene/ask` has the storyteller answer it:

```json
{
  "actor_id": "<character>",
  "location_id": "<location>",
  "spell": "fireball",
  "slot_level": 3,
  "revision": "<the form's revision>",
  "note": "Catch the two by the door"
}
```

- `note` is what the player is trying to do, up to 400 characters. When the form
  has `asks`, it is required, and `asks` is its label.
- Send `values` for the fields with `player: true`. The storyteller answers the rest.
- 204 means the answers are saved. Preview the action again. They aren't
  returned, because some are secrets the spell reveals. The call can take as long
  as a story turn.
- 409 means the scene changed: preview again and ask again. 422 means the answers
  or the note can't be used. 428 means the player has no model connected, as for a
  story turn. 502 means the model gave no usable answer. In all these cases
  nothing is saved.

### Live gameplay WebSocket

`GET /api/v1/campaigns/{id}/ws`

Use `ws://` for HTTP and `wss://` for HTTPS.

Auth:

- Preferred native approach: send `Authorization: Bearer <token>` on the upgrade request. `URLSessionWebSocketTask` accepts a `URLRequest` with headers.
- Otherwise, ask for a ticket (see WebSocket ticket) and open `/campaigns/{id}/ws?ticket=<ticket>`. This is what the web app does, because browsers cannot set headers on a WebSocket.
- Close code `4401` (reason `signed out`) means the token was revoked. Do not reconnect with it; return to sign-in.

Client sends:

```json
{
  "type": "action",
  "payload": { "input": "I draw my blade." }
}
```

Server envelopes:

```json
{
  "type": "chunk",
  "payload": { "text": "The blade rings..." },
  "timestamp": "2026-06-12T12:00:00Z"
}
```

```json
{
  "type": "status",
  "payload": {
    "stage": "combat_start",
    "tool": "optional-tool-name",
    "description": "Resolving combat..."
  },
  "timestamp": "2026-06-12T12:00:00Z"
}
```

```json
{
  "type": "result",
  "payload": {
    "narrative": "Full final turn response.",
    "state_changes": [],
    "combat_active": true
  },
  "timestamp": "2026-06-12T12:00:00Z"
}
```

```json
{
  "type": "error",
  "payload": { "error": "message" },
  "timestamp": "2026-06-12T12:00:00Z"
}
```

Recommended UX:

- Render `chunk` text as streaming narrative.
- Show `status.description` as a progress label.
- Treat `result` as the authoritative final state for the turn.
- Disable the action composer while awaiting a result.
- Reconnect with exponential backoff after unexpected close.

## Campaign detail endpoints

| Method | Path | Response |
|---|---|---|
| GET | `/campaigns/{id}/character` | `CharacterResponse` |
| PUT | `/campaigns/{id}/character/name` | Body `character_id`, `name`; 204. A name that shows nothing (spaces, controls, invisible characters) or is over 64 Unicode code points after trimming gets `400` with `error`; world build applies the same rule to `character_profile.name`. Offer it only when `CharacterResponse.needs_name` is true or the server is known to have it |
| GET | `/campaigns/{id}/character/inventory` | `ItemResponse[]` |
| GET | `/campaigns/{id}/character/wish-spells?actor_id={character}` | `WishSpellsResponse`: the spells that the character's Wish can duplicate, and the `item_id` that a `spell-cast` action then names. Add `item_id={item}` for a Spell Scroll of Wish or a Ring of Three Wishes |
| GET | `/campaigns/{id}/character/abilities` | `CharacterAbility[]` |
| GET | `/campaigns/{id}/character/feats` | `FeatResponse[]` |
| GET | `/campaigns/{id}/character/skills` | `SkillResponse[]` |
| GET | `/campaigns/{id}/locations` | `LocationResponse[]` |
| GET | `/campaigns/{id}/locations/{lid}` | `LocationResponse` |
| GET | `/campaigns/{id}/npcs` | `NPCResponse[]` |
| GET | `/campaigns/{id}/npcs/{nid}` | `NPCResponse` |
| GET | `/campaigns/{id}/npcs/encountered` | `EncounteredNPCResponse[]` |
| GET | `/campaigns/{id}/npcs/{nid}/dialogue` | `DialogueEntry[]` |
| GET | `/campaigns/{id}/quests` | `QuestResponse[]` |
| GET | `/campaigns/{id}/quests?type=main&status=active` | `QuestResponse[]` filtered |
| GET | `/campaigns/{id}/quests/{qid}` | `QuestResponse` |
| GET | `/campaigns/{id}/facts` | `FactResponse[]` |
| GET | `/campaigns/{id}/relationships` | `RelationshipResponse[]` |
| GET | `/campaigns/{id}/codex/languages` | `LanguageResponse[]` |
| GET | `/campaigns/{id}/codex/cultures` | `CultureResponse[]` |
| GET | `/campaigns/{id}/codex/beliefs` | `BeliefSystemResponse[]` |
| GET | `/campaigns/{id}/codex/economies` | `EconomicSystemResponse[]` |
| GET | `/campaigns/{id}/map` | `MapDataResponse` |

## Quest notes and history

| Method | Path | Request | Response |
|---|---|---|---|
| GET | `/campaigns/{id}/quests/{qid}/notes` | - | `QuestNoteResponse[]` |
| POST | `/campaigns/{id}/quests/{qid}/notes` | `{ "content": "note" }` | `QuestNoteResponse` |
| DELETE | `/campaigns/{id}/quests/{qid}/notes/{noteID}` | - | `204 No Content` |
| GET | `/campaigns/{id}/quests/{qid}/history` | - | `QuestHistoryEntry[]` |

## Saves and campaign time

| Method | Path | Request | Response |
|---|---|---|---|
| GET | `/campaigns/{id}/saves` | - | `SavePointResponse[]` |
| POST | `/campaigns/{id}/saves` | `{ "name": "Before the fight" }` | `SavePointResponse` |
| POST | `/campaigns/{id}/start-over` | - | `204 No Content` |
| GET | `/campaigns/{id}/time` | - | `CampaignTimeResponse` |

Default time, when not initialized, is day `1`, hour `8`, minute `0`.

## Journal endpoints

| Method | Path | Request | Response |
|---|---|---|---|
| GET | `/campaigns/{id}/journal/summaries` | - | `SessionSummaryResponse[]` |
| GET | `/campaigns/{id}/journal/entries` | - | `JournalEntryResponse[]` |
| POST | `/campaigns/{id}/journal/entries` | `{ "title": "optional", "content": "required" }` | `JournalEntryResponse` |
| DELETE | `/campaigns/{id}/journal/entries/{eid}` | - | `204 No Content` |
| POST | `/campaigns/{id}/journal/summarize` | `{ "from_turn": 1, "to_turn": 10 }` or `{}` | `SessionSummaryResponse` or `{ "message": "no unsummarized turns found" }` |

## Export endpoints

These are authenticated file downloads.

| Method | Path | Content-Type | Notes |
|---|---|---|---|
| GET | `/campaigns/{id}/export/json` | `application/json` | Attachment `campaign-{id}.json` |
| GET | `/campaigns/{id}/export/transcript` | `text/markdown; charset=utf-8` | Attachment `transcript-{id}.md` |
| GET | `/campaigns/{id}/export/character` | `text/markdown; charset=utf-8` | Attachment `character-{id}.md` |

Use a download flow or share sheet rather than trying to decode all export responses as normal API JSON.

## Response model reference

Use optional Swift properties for fields marked optional here. `stats`, `properties`, and `details` are arbitrary JSON dictionaries.

```ts
interface CharacterResponse {
  asked_check?: AskedCheck; // see Checks the story asks for
  staged_fight?: StagedFight; // see Fights and rewards from the story
  id: string;
  campaign_id: string;
  user_id: string;
  name: string;
  description: string;
  stats: Record<string, unknown>;
  hp: number;
  max_hp: number;
  experience: number;
  level: number;
  status: string;
  abilities: CharacterAbility[];
  current_location_id?: string;
}

interface CharacterAbility {
  name: string;
  description?: string;
}

interface LocationResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  region: string;
  location_type: string;
  properties: Record<string, unknown>;
  connections: LocationConnectionResponse[];
}

interface LocationConnectionResponse {
  from_location_id?: string;
  to_location_id: string;
  description: string;
  bidirectional: boolean;
  travel_time: string;
}

interface NPCResponse {
  id: string;
  campaign_id: string;
  name: string;
  description: string;
  personality: string;
  disposition: number;
  faction_id?: string;
  faction?: string;
  alive: boolean;
  hp?: number;
  stats: Record<string, unknown>;
  properties: Record<string, unknown>;
}

interface QuestResponse {
  id: string;
  campaign_id: string;
  parent_quest_id?: string;
  title: string;
  description: string;
  quest_type: string;
  status: string;
  objectives: QuestObjectiveResponse[];
}

interface QuestObjectiveResponse {
  id: string;
  description: string;
  completed: boolean;
  order_index: number;
}

interface ItemResponse {
  id: string;
  campaign_id: string;
  player_character_id?: string;
  name: string;
  description: string;
  item_type: string;
  rarity: string;
  properties: Record<string, unknown>;
  equipped: boolean;
  quantity: number;
  magic_item?: {
    id: string; // "cloak-of-protection"
    gives: string; // "+1 to Armor Class and saving throws while you wear it; …"
    worn: boolean; // put on and taken off
    held: boolean; // held in a hand and put away
    needs_attunement: boolean;
    attuned: boolean;
    usable: boolean; // has an action of its own (item-use)
    heavy_load?: number; // pounds above which a broom or carpet flies slower
    stores?: { levels: number; room: number; spells: string[] }; // stores spells
  };
  wizard_book?: { // a book or notes a Wizard can work with
    work?: "new" | "backup" | "add" | "write" | "found";
    spells?: Array<{ id: string; name: string; level: number; hours: number; price_cp: number }>;
    use?: boolean; // another spellbook of the Wizard's own
    holds?: string[]; // the names of the spells in it
    reason?: string; // why there is nothing to do
  };
}

interface SessionHistoryResponse {
  entries: Array<{
    turn_number: number;
    player_input: string;
    input_type: string;
    llm_response: string;
    choices?: string[];
    created_at: string;
  }>;
}

interface MapDataResponse {
  locations: Array<{
    id: string;
    campaign_id: string;
    name: string;
    description: string;
    region: string;
    location_type: string;
    player_visited: boolean;
    player_known: boolean;
  }>;
  connections: LocationConnectionResponse[];
}

interface SavePointResponse {
  id: string;
  campaign_id: string;
  name: string;
  turn_number: number;
  is_auto: boolean;
  created_at: string;
}

interface CampaignTimeResponse {
  day: number;
  hour: number;
  minute: number;
}
```

## Swift implementation notes

For snake_case JSON, either set a decoder strategy:

```swift
let decoder = JSONDecoder()
decoder.keyDecodingStrategy = .convertFromSnakeCase
decoder.dateDecodingStrategy = .iso8601
```

or define explicit `CodingKeys` if you want Swift property names to stay close to API field names.

Represent arbitrary JSON fields with a custom `JSONValue` enum, for example:

```swift
enum JSONValue: Codable, Equatable {
    case string(String)
    case number(Double)
    case bool(Bool)
    case object([String: JSONValue])
    case array([JSONValue])
    case null
}
```

Recommended modules/classes:

- `APIClient`: base URL, JSON encoding/decoding, auth header injection, error decoding.
- `AuthStore`: Keychain-backed token storage.
- `CampaignService`: campaign CRUD and detail-panel endpoints.
- `StartupService`: startup interview/proposal/world-build endpoints.
- `GameplaySocket`: WebSocket connection, reconnection, envelope parsing.
- `ExportService`: authenticated file downloads.

## Known integration cautions

- No pagination exists yet; avoid assuming cursor/page metadata.
- The WebSocket result payload is the final turn state, while `chunk` events are incremental display text.
- Some endpoints return raw arrays, while campaign list returns `{ "campaigns": [...] }`.
- Export endpoints should not use the normal JSON-only request path.
- Startup interview sessions are in-memory; if the backend restarts, continue calls may return `404` and the app should restart the relevant interview.
- `GET /api/v1/auth/me` returns `{ "user": ... }` and no token.
