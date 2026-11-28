# Model providers: owners and bring your own key

Edda serves two kinds of accounts.

- **Owner accounts** use the providers configured for the server under `llm.*`
  (`EDDA_LLM_*`): for example the `claudecode` bridge on the owner's Claude
  subscription, a server ChatGPT credentials file, or server Anthropic and
  OpenRouter keys, with any fallback and per-flow profiles.
- **Every other account** uses only the provider it saved itself. Until it saves
  one, each action that needs a model fails with "connect a model provider in
  Settings to use AI features" (HTTP 428, `code: llm_provider_required`).
  Actions that need no model keep working.

A request from a non-owner never reaches a server provider: not through the
fallback provider, a background summary, world creation, a chapter, a retry or
semantic-memory embeddings. Embeddings use the server's endpoint, so semantic
memory is off for non-owner accounts: turns skip the memory lookup and record no
memories without a warning, and `search_memory` says it is not available.

## Who is an owner

The owner set is fixed at startup:

| Setting | Meaning |
| --- | --- |
| `EDDA_SERVER_OWNERUSERIDS` | Comma-separated account IDs. Use this form: an ID cannot be claimed or confused. |
| `EDDA_SERVER_OWNEREMAILS` | Comma-separated emails, matched to existing accounts at startup, ignoring surrounding space and letter case. An email that matches no account, or several accounts that differ only in case, is skipped with a warning. |
| JWT auth off only | The bootstrap user. With `EDDA_SERVER_JWTSECRET` unset, every request runs as this user, so a local server keeps working as before. With JWT auth on, the bootstrap user cannot sign in and is never an owner. |

Registration refuses every email listed in `EDDA_SERVER_OWNEREMAILS`, in any
letter case, so nobody else can claim an owner email that has no account yet.
It also refuses the bootstrap user's name, `Player`. Create the owner account
first, then list its ID: the `id` that `GET /api/v1/auth/me` returns when the
owner is signed in.

Edda never treats the first user, or any user it guesses, as an owner. With JWT
auth on and no owner resolved, the server logs an error naming
`EDDA_SERVER_OWNERUSERIDS` and `EDDA_SERVER_OWNEREMAILS` at startup, and the
owner gets the same "connect a model provider" error as everyone else.

## What other accounts can save

In the web app, open the user menu and choose **Model provider** (`/settings`).
The campaign list, the campaign wizard and the play view show a "Connect a
provider" prompt while the account has none.

The API:

`PUT /api/v1/me/llm-provider` with `{"provider", "model", "api_key"}`:

| `provider` | Key | Default model |
| --- | --- | --- |
| `claude` | Anthropic API key | `claude-sonnet-5-5` |
| `openrouter` | OpenRouter API key | `openai/gpt-4o-mini` |
| `openai` | OpenAI API key (Chat Completions) | `gpt-4o-mini` |

`GET /api/v1/me/llm-provider` returns whether the account is an owner, whether
it can make model calls now, whether the server can store keys, the providers
above, and the saved provider, model and the key's last four characters. No
endpoint returns a saved key. `DELETE /api/v1/me/llm-provider` removes it.

Owner accounts cannot save a provider (HTTP 409); they always use the server's.
A saved provider has no fallback: a failed call is not retried elsewhere.

A saved provider gets the same game-mastering skills as the server: for each
flow whose server profile has `skills: true` (`.env.production.example` sets it
for the GM turn), the account's own model gets `load_skill` and
`read_skill_file` for the files in `llm.skillsdir`. Each account keeps its own
skill reads. The account pays for them: the model can add up to three calls
before it answers, and up to 32 KB of skill text it has read is added to later
requests, on top of the context budget below. These replies arrive whole, not
streamed. With `EDDA_LLM_PROVIDER=none` there are no server profiles, so no
account gets skills.

Turns on a saved provider assemble context to that provider's budget, 8,000
tokens by default, never to the server model's budget: the account pays for
those tokens. `EDDA_SERVER_USERCONTEXTTOKENBUDGET` sets one budget for every
saved provider.

## Encryption at rest

Saved keys are encrypted with AES-256-GCM under `EDDA_SERVER_SECRETKEY`
(base64 of 32 bytes: `openssl rand -base64 32`). The ciphertext is bound to its
account and provider, so a row copied to another account does not decrypt.
Without `EDDA_SERVER_SECRETKEY` the server starts, owners work, and other
accounts cannot save a key (HTTP 503).

To rotate the key:

1. Generate a new key. Set it as `EDDA_SERVER_SECRETKEY` and move the old one to
   `EDDA_SERVER_PREVIOUSSECRETKEYS` (comma-separated).
2. Restart the API. At startup it re-encrypts every saved key under the new key
   and logs how many it rewrote.
3. Remove the old key from `EDDA_SERVER_PREVIOUSSECRETKEYS` and restart.

Losing every key that wrote a row makes that row unreadable: model routes answer
HTTP 428 asking the account to save its provider key again.

## Default server provider

`llm.provider` defaults to `none`: no server provider. Set `EDDA_LLM_PROVIDER`
to give owners one. `ollama` still works but is no longer the default, and the
legacy Ollama embedding defaults apply only when it is set explicitly.
