# Browser test contracts

The Playwright tests answer every API request with a fake reply. A fake that
differs from the server can keep a test passing while the real web app is
broken: PR #2226 found that the server never sent 0 HP receipts, while
`death-save.spec.ts` faked one and passed.

Two tests tie the fakes to real replies:

1. `TestIntegrationBrowserContracts`
   (`internal/handlers/browser_contracts_integration_test.go`) sends requests
   through the production router against PostgreSQL and compares each reply
   with a golden file in `frontend/tests/contracts/`.
2. `frontend/tests/contracts.test.ts` compares the shape of the matching fake
   with each golden file.

CI runs the first in `PostgreSQL integration` and the second in `Frontend
behavior`. A server change that alters a reply fails the first test until the
golden file is refreshed. The refreshed file then fails the second test if the
fake no longer has the same shape.

## What is covered

| Golden file | Request | Fake in `frontend/tests/fixtures/` |
| --- | --- | --- |
| `campaign-list` | `GET /campaigns` | `campaignList()` in `data.ts` |
| `campaign` | `GET /campaigns/{id}` | `campaign()` in `data.ts` |
| `character` | `GET …/character`, legacy rules | `character()` in `data.ts` |
| `character-srd` | `GET …/character`, SRD level-one Fighter | `srdCharacter()` in `data.ts` |
| `action-preview-ability-check` | `GET …/character/action-preview` | `athleticsPreview()` in `actions.ts` |
| `action-confirm-ability-check` | `POST …/action/confirm` | `athleticsResult()` in `actions.ts` |
| `action-preview-death-save` | `GET …/character/action-preview` | `deathSavePreview()` in `actions.ts` |
| `action-confirm-death-save` | `POST …/action/confirm` | `deathSaveResult()` in `actions.ts` |
| `action-preview-starting-equipment` | `GET …/character/action-preview` | `startingEquipmentPreview()` in `actions.ts` |
| `action-confirm-starting-equipment` | `POST …/action/confirm` | `startingEquipmentResult()` in `actions.ts` |

Only these shared fakes are checked. A spec that writes its own reply, or adds
fields to a shared one (for example `spellcasting` on the sheet, or another
action kind's receipt), is not checked. When a spec's fake matters, add a
scenario and move the fake into the shared fixtures.

## What "same shape" means

Both replies must have the same field paths with the same JSON types. Values may
differ, except `type`, `kind`, `event` and `rules_version`, which say which
reply this is. All items of an array are read together, and an empty array does
not match a filled one. Only the type of `stats` is compared: it is the saved
character JSON, and the web lists whatever it holds.

In the golden files, IDs, timestamps, preview revisions and the sheet's
`supported_scope` prose are replaced with fixed text, so a file changes only
when the reply does.

## Refresh the golden files

You need Docker, because the test starts its own PostgreSQL container.

```sh
task contracts:update
# without task:
UPDATE_CONTRACTS=1 go test -tags integration -run TestIntegrationBrowserContracts -count=1 ./internal/handlers
```

Then:

1. Review the diff in `frontend/tests/contracts/`. Check that you meant each
   change; the refresh accepts whatever the server sends.
2. Run `pnpm test` in `frontend/`. Fix each fake it reports. `onlyServer` lists
   paths the fake lacks, and `onlyFake` lists paths the server does not send.
3. Run `pnpm test:browser`, because the specs use the same fakes.

Do not edit a golden file by hand.

`character-srd` is built on `srd-check-sheet.json`, which
`TestCheckSheetFixture` generates (see [SRD checks](srd-checks.md)). A change to
the sheet projection usually means regenerating that file too. `srdCharacter()`
adds `economy`, which the server reads from the database.

## Add a scenario

Call `golden("<name>", reply)` in the Go test, run the refresh command, add the
fake under the same name to `fakes` in `contracts.test.ts`, and use that fake in
a spec. Both tests fail on a golden file that has no partner.
