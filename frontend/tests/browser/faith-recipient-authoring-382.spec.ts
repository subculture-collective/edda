import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const routePath = root + '/rulings/faith-recipients';
const actor = '11111111-1111-4111-8111-111111111111';
const location = '22222222-2222-4222-8222-222222222222';
const guard = '33333333-3333-4333-8333-333333333333';
const hidden = '44444444-4444-4444-8444-444444444444';
const foreign = '55555555-5555-4555-8555-555555555555';
const secret = 'PRIVATE diagnostic outside sheet';
const rulingToken = '66666666-6666-4666-8666-666666666666';
const revisionAt = (value: string) => 'faith-recipient-v1:' + value.repeat(64);
const ruledPreview = 'public-faith-v1:' + 'c'.repeat(64);
const castReason = 'Shield of Faith on selected known creature; +2 AC once; one level 1 slot and Bonus Action.';
const intent = { actor_id: actor, kind: 'spell-cast', entry_id: 'shield-of-faith', slot_level: 1 };
const spellcasting = { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells: [{
  id: 'shield-of-faith', label: 'Shield of Faith', known: true, prepared: true, playable: true,
  components: ['verbal', 'somatic', 'Holy Symbol focus'], components_available: true, slot_levels: [1], source_id: 'spell',
}] };
const currentHero = { ...character(), id: actor, level: 1, hp: 10, max_hp: 10, rules_version: 'srd-5.2.1' };
const sectionName = 'Shield of Faith recipient ruling';

for (const width of [390, 1440]) {
  test(`authorizes a known Faith recipient then independently confirms at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let revision = revisionAt('a'), slots = 2;
    let disclosed = true, factsReads = 0;
    let writes = 0, casts = 0;
    const recoveryReads = new Set<string>();
    let ruling: string | undefined;
    let saved: { action_id: string } | undefined;
    let concentration: { id: string; spell: string; started_at: number; expires_at: number } | undefined;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...currentHero, sheet: {
      ...fixture.sheet, scope: 'cleric-1-cure-wounds-self-fixture', spellcasting, concentration,
      resources: [{ id: 'spell-slot-1', label: 'Level 1 spell slots', current: slots, maximum: 2, source_id: 'spell' }], capabilities: [],
    } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(routePath + '?*', r => {
      expect(r.request().method()).toBe('GET');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      factsReads++;
      return r.fulfill({ json: { location_id: location, recipients: disclosed ? [{ name: 'Known guard', id: guard, revision }] : [] } });
    });
    await page.route(routePath, r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      const body = r.request().postDataJSON();
      expect(body).toEqual({ actor_id: actor, npc_id: guard, location_id: location,
        revision: body.revision, distance_feet: 60, line_of_sight: true, cover: 'half' });
      writes++;
      if (width === 390 && writes === 1) {
        expect(body.revision).toBe(revisionAt('a'));
        revision = revisionAt('b');
      }
      if (body.revision !== revision) return r.fulfill({ status: 409, json: { error: secret } });
      ruling = body.npc_id;
      return r.fulfill({ json: { token: rulingToken } });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const p = new URL(r.request().url()).searchParams;
      if (p.get('entry_id') !== intent.entry_id) return r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } });
      expect(p.get('actor_id')).toBe(actor);
      expect(p.get('slot_level')).toBe('1');
      return r.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: ruling ? ruledPreview : 'self-only-preview',
        available: true, targets: [{ id: actor, label: 'Mira (self)' }, ...(ruling ? [{
          id: ruling, label: 'Known guard (Shield of Faith; known creature)', distance_feet: 60, reach_feet: 60,
        }] : [])],
        options: ['Shield of Faith; +2 AC; concentration up to 600 seconds.'], costs: [
          { resource_id: 'spell-slot-1', amount: 1 }, { resource_id: 'bonus-action', amount: 1 },
        ], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route(root + '/action?*', r => {
      const actionId = new URL(r.request().url()).searchParams.get('action_id');
      if (actionId) recoveryReads.add(actionId);
      if (saved && saved.action_id === actionId) return r.fulfill({ json: { result: saved } });
      return r.fulfill({ json: null });
    });
    await page.route(root + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      expect(ruling).toBe(guard);
      expect(req).toEqual({ action_id: req.action_id, expected_revision: ruledPreview, intent, target_id: guard });
      casts++;
      slots--;
      concentration = { id: req.action_id, spell: 'shield-of-faith', started_at: 28800, expires_at: 29400 };
      const reason = castReason;
      saved = { action_id: req.action_id, ...{ turn_number: 4, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_effect', label: 'Caster effects and recovery', outcome: reason, details: { receipt: {
          rules_version: 'srd-5.2.1', kind: 'spell-cast', reason, after: concentration, time_before: 28800, time_after: 28800,
          slots_before: 2, slots_after: 1, hp_before: 10, hp_after: 10, hit_dice_before: 1, hit_dice_after: 1, source_ids: [],
        } } }] } };
      return r.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    const preview = async () => {
      await menu.selectOption('');
      await menu.selectOption('spell-cast:shield-of-faith');
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    };
    const targets = page.getByLabel('Spell target');
    await preview();
    await expect(targets.locator('option[value="' + actor + '"]')).toHaveText('Mira (self)');
    await expect(targets.locator('option[value="' + guard + '"]')).toHaveCount(0);

    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: sectionName });
    const recipient = panel.getByLabel('Faith recipient');
    await expect(recipient.locator('option')).toHaveCount(2);
    await expect(recipient.locator('option[value="' + hidden + '"]')).toHaveCount(0);
    await expect(recipient.locator('option[value="' + foreign + '"]')).toHaveCount(0);
    await expect(panel.getByLabel('Verified cover').locator('option[value="total"]')).toHaveCount(0);
    const review = async (distance = '60', sight = true) => {
      await recipient.selectOption(guard);
      await panel.getByLabel('Verified distance to the creature (feet)').fill(distance);
      await panel.getByLabel('I verified the Cleric has line of sight to this creature').setChecked(sight);
      await panel.getByLabel('Verified cover').selectOption('half');
      await panel.getByRole('button', { name: 'Review Faith recipient ruling' }).click();
    };
    const author = panel.getByRole('button', { name: 'Confirm Faith recipient ruling' });
    await review('61');
    await expect(author).toHaveCount(0);
    await review('60', false);
    await expect(author).toHaveCount(0);
    await review();
    await expect(panel.getByText('Record Known guard at 60 feet, in sight, with half cover.')).toBeVisible();
    await panel.getByRole('button', { name: 'Cancel Faith recipient ruling' }).click();
    expect(writes).toBe(0);
    await review();
    const refresh = async () => {
      const before = factsReads;
      await panel.getByRole('button', { name: 'Refresh Faith recipient choices' }).click();
      await expect.poll(() => factsReads).toBeGreaterThan(before);
    };
    disclosed = false;
    await refresh();
    await expect(panel.getByRole('alert')).toContainText('Review the current choices again');
    await expect(panel).not.toContainText('Known guard');
    await expect(panel).not.toContainText('at 60 feet, in sight, with half cover');
    await expect(author).toHaveCount(0);
    disclosed = true;
    await refresh();
    await expect(recipient.locator('option')).toHaveCount(2);
    await expect(author).toHaveCount(0);
    expect(writes).toBe(0);
    await review();
    await author.click();
    if (width === 390) {
      await expect(panel.getByRole('alert')).toContainText('The scene or recipient changed');
      await expect(targets.locator('option[value="' + guard + '"]')).toHaveCount(0);
      await review();
      await author.click();
    }
    await expect(panel.getByRole('status')).toContainText('Ruling recorded.');
    await expect(panel).not.toContainText(secret);
    await expect(panel).not.toContainText(rulingToken);
    expect(writes).toBe(width === 390 ? 2 : 1);
    expect(casts).toBe(0);
    await expect(page.getByText('Level 1 spell slots: 2 / 2')).toBeVisible();

    await preview();
    await expect(targets.locator('option[value="' + guard + '"]')).toContainText('Known guard');
    await expect(targets.locator('option[value="' + actor + '"]')).toHaveCount(1);
    await targets.selectOption(guard);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText(castReason);
    await expect(page.getByText('Level 1 spell slots: 1 / 2')).toBeVisible();
    await expect(page.getByLabel('Concentration and recovery', { exact: true })).toContainText('expires Day 1, 08:10:00');
    expect(casts).toBe(1);
    expect([...recoveryReads]).toEqual([saved?.action_id]);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const access of ['wrong-owner', 'denied-actor', 'empty-current-scene', 'non-public-scope'] as const) {
  test(`does not authorize unsupported Faith recipients: ${access}`, async ({ page, game }) => {
    expect(game.actions).toEqual([]);
    let reads = 0;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1',
      ...(access === 'wrong-owner' ? { created_by: 'not-the-signed-owner' } : {}) } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...currentHero, sheet: {
      ...fixture.sheet, spellcasting, scope: access === 'non-public-scope' ? 'cleric-spell-cohort-isolated-fixture' : 'cleric-1-cure-wounds-self-fixture',
    } } }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: location, exits: [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } }));
    await page.route(routePath + '?*', r => {
      reads++;
      if (access === 'denied-actor') return r.fulfill({ status: 404, json: { error: secret } });
      return r.fulfill({ json: { location_id: location, recipients: [] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const gm = page.getByRole('button', { name: 'GM rulings', exact: true });
    const panel = page.getByRole('region', { name: sectionName });
    if (access === 'wrong-owner') {
      await expect(gm).toHaveCount(0);
      expect(reads).toBe(0);
      return;
    }
    await gm.click();
    if (access === 'non-public-scope') {
      await expect(panel).toHaveCount(0);
      expect(reads).toBe(0);
      return;
    }
    if (access === 'denied-actor') await expect(panel.getByRole('alert')).toContainText('unavailable');
    else await expect(panel.getByRole('status')).toContainText('No disclosed creatures');
    await expect(panel.getByRole('button', { name: 'Review Faith recipient ruling' })).toHaveCount(0);
    await expect(panel).not.toContainText(secret);
    expect(reads).toBe(1);
  });
}
