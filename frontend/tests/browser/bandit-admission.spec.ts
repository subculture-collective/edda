import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const location = '22222222-2222-4222-8222-222222222222';
const npc = '33333333-3333-4333-8333-333333333333';
const name = 'Harrow';
const revisionAt = (hex: string) => 'bandit-admission-v1:' + hex.repeat(64);
const disclosureRevision = revisionAt('d');
const secret = 'private backend message';
const statBlocks = [
  { slug: 'bandit', name: 'Bandit', challenge_rating: '1/8', xp: 25 },
  { slug: 'skeleton', name: 'Skeleton', challenge_rating: '1/4', xp: 50 },
  { slug: 'troll', name: 'Troll', challenge_rating: '5', xp: 1800, not_played: ['Charge', 'Regeneration'] },
];

for (const { width, ally } of [{ width: 390, ally: false }, { width: 1440, ally: false }, { width: 390, ally: true }]) {
  const side = ally ? 'ally' : 'foe';
  test(`reviews exact disclosure and admission of one ${side} separately at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let disclosed = false, admitted = false, wrongActor = true, flipRevision = false, failWithdraw = false;
    let revision = revisionAt('a');
    let disclosureWrites = 0, admissionWrites = 0, startReads = 0;
    const auth = (request: { headers(): Record<string, string> }) =>
      expect(request.headers().authorization).toBe('Bearer fixture-token');
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), id: actor, level: 1, hp: 10, max_hp: 10, rules_version: 'srd-5.2.1', sheet: {
      ...fixture.sheet, scope: 'cleric-1-cure-wounds-self-fixture',
      spellcasting: { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells: [] },
    } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(root + '/rulings/bandit-disclosure?*', r => {
      auth(r.request());
      expect(r.request().method()).toBe('GET');
      expect(Object.fromEntries(new URL(r.request().url()).searchParams)).toEqual({ actor_id: actor, name });
      if (wrongActor) return r.fulfill({ json: { actor_id: npc, location_id: location, name, revision: disclosureRevision, disclosed } });
      return r.fulfill({ json: { actor_id: actor, location_id: location, name, revision: disclosureRevision, disclosed } });
    });
    await page.route(root + '/rulings/bandit-disclosure', r => {
      auth(r.request());
      expect(r.request().method()).toBe('PUT');
      expect(r.request().postDataJSON()).toEqual({ actor_id: actor, location_id: location, name, revision: disclosureRevision });
      disclosureWrites++;
      disclosed = true;
      return r.fulfill({ status: 204 });
    });
    await page.route(root + '/rulings/bandit-admission?*', r => {
      auth(r.request());
      const query = Object.fromEntries(new URL(r.request().url()).searchParams);
      expect(query.actor_id).toBe(actor);
      expect(['bandit', 'skeleton', 'troll']).toContain(query.stat_block);
      if (flipRevision) { revision = revisionAt('b'); flipRevision = false; }
      return r.fulfill({ json: { actor_id: actor, location_id: location, stat_blocks: statBlocks, level: 5,
        budget: { low: 500, moderate: 750, high: 1100 }, admitted_xp: admitted && !ally ? 50 : 0,
        candidates: disclosed ? [{ id: npc, name, revision, admitted, needs_fresh_attestation: true, ...(admitted ? { stat_block: 'skeleton', ...(ally ? { ally } : {}) } : {}) }] : [] } });
    });
    await page.route(root + '/rulings/bandit-admission', r => {
      auth(r.request());
      expect(r.request().method()).toBe('PUT');
      admissionWrites++;
      const base = { actor_id: actor, location_id: location, npc_id: npc, revision };
      if (failWithdraw) {
        expect(r.request().postDataJSON()).toEqual({ ...base, admit: false });
        return r.fulfill({ status: 409, json: { error: secret } });
      }
      expect(r.request().postDataJSON()).toEqual({ ...base, admit: true, stat_block: 'skeleton', ...(ally ? { ally } : {}), distance_feet: 17, cover: 'half', light: 'dim',
        visible: true, obscurement: 'none', clear_ground_path: true, fresh_uninjured: true });
      admitted = true;
      return r.fulfill({ status: 204 });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const params = new URL(r.request().url()).searchParams;
      if (params.get('kind') !== 'combat-start') return r.fulfill({ json: { available: false } });
      auth(r.request());
      expect(params.get('actor_id')).toBe(actor);
      startReads++;
      return r.fulfill({ json: { rules_version: 'srd-5.2.1', expected_revision: 'native-start', intent: { actor_id: actor, kind: 'combat-start' },
        available: admitted, targets: admitted ? [{ id: npc, label: name }] : [],
        options: ['Roll Initiative separately.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });

    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await page.getByRole('button', { name: 'Foes for the next fight', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Foes for the next fight' });
    const disclose = panel.getByRole('button', { name: 'Confirm player-log name disclosure' });
    const select = panel.getByLabel('Disclosed creature');
    await expect(panel.getByText('No eligible disclosed creatures in this scene.')).toBeVisible();
    await panel.getByLabel('Exact existing creature name').fill(name);
    await panel.getByRole('button', { name: 'Review name disclosure' }).click();
    await expect(panel.getByText('No exact eligible name could be reviewed here. Nothing was submitted.')).toBeVisible();
    await expect(disclose).toHaveCount(0);
    expect(disclosureWrites).toBe(0);
    wrongActor = false;
    await panel.getByRole('button', { name: 'Review name disclosure' }).click();
    await expect(panel.getByText(/Share only the name “Harrow” in the player log/)).toBeVisible();
    await disclose.click();
    await expect(panel.getByText(/Name disclosed to the player log/)).toBeVisible();
    expect(disclosureWrites).toBe(1);
    expect(admissionWrites).toBe(0);
    expect(startReads).toBe(0);

    await panel.getByRole('button', { name: 'Refresh the list' }).click();
    await expect(select.locator('option[value="' + npc + '"]')).toHaveText('Harrow (not added)');
    await expect(panel.getByText('Added: 0 of 6 foes, 0 XP. Budget for one level 5 character: low 500, moderate 750, high 1100 XP.')).toBeVisible();
    await panel.getByLabel('Stat block').selectOption('troll');
    await expect(panel.getByText('Edda does not play: Charge, Regeneration.')).toBeVisible();
    await panel.getByLabel('Stat block').selectOption('skeleton');
    await expect(panel.getByText('Edda does not play')).toHaveCount(0);
    await expect(panel.getByLabel('Stat block').locator('option:checked')).toHaveText('Skeleton (CR 1/4, 50 XP)');
    async function review() {
      await select.selectOption(npc);
      await panel.getByLabel('Side').selectOption(side);
      await panel.getByLabel('Verified distance (feet)').fill('17');
      await panel.getByLabel('Verified cover').selectOption('half');
      await panel.getByLabel('Verified light').selectOption('dim');
      await panel.getByLabel('Visible and unobscured').check();
      await panel.getByLabel('Clear ground path').check();
      await panel.getByLabel('This creature is fresh and uninjured').check();
      await panel.getByRole('button', { name: 'Review foe details' }).click();
    }
    await review();
    const confirm = panel.getByRole('button', { name: 'Confirm foe review' });
    await expect(panel.getByText(/Add Harrow as Skeleton at 17 feet/)).toBeVisible();
    flipRevision = true;
    await confirm.click();
    await expect(panel.getByText(/exact foe review changed. Nothing was submitted/)).toBeVisible();
    expect(admissionWrites).toBe(0);
    await review();
    await confirm.click();
    await expect(panel.getByText(ally ? /Ally added/ : /Foe added/)).toBeVisible();
    await expect(panel.getByText(ally ? 'Added: 0 of 6 foes, 0 XP, and 1 of 3 allies.' : 'Added: 1 of 6 foes, 50 XP.')).toBeVisible();
    expect(admissionWrites).toBe(1);
    expect(startReads).toBe(0);
    await expect(panel).not.toContainText(npc);
    await expect(panel).not.toContainText(revision);
    await expect(select.locator('option[value="' + npc + '"]')).toHaveText(ally ? 'Harrow (ally, added as Skeleton)' : 'Harrow (added as Skeleton)');

    await page.getByLabel('Character action').selectOption({ label: 'Start ordinary encounter (Cleric)' });
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByLabel('Attack target').locator('option[value="' + npc + '"]')).toHaveText(name);
    await page.getByLabel('Attack target').selectOption(npc);
    expect(startReads).toBe(1);
    expect(game.actions).toEqual([]);

    await select.selectOption(npc);
    await panel.getByLabel('Remove this ' + side).check();
    await panel.getByRole('button', { name: 'Review foe removal' }).click();
    failWithdraw = true;
    await confirm.click();
    await expect(panel.getByText(/Delivery was not confirmed.*Nothing was sent again/)).toBeVisible();
    await expect(select.locator('option[value="' + npc + '"]')).toHaveText(ally ? 'Harrow (ally, added as Skeleton)' : 'Harrow (added as Skeleton)');
    await expect(panel).not.toContainText(secret);
    expect(admissionWrites).toBe(2);
  });
}
