import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const circle = root + '/character/teleportation-circle';
const actor = '11111111-1111-4111-8111-111111111111';
const scene = '22222222-2222-4222-8222-222222222222';
const surveyed = '33333333-3333-4333-8333-333333333333';
const observed = '44444444-4444-4444-8444-444444444444';
const worldAddress = '55555555-5555-4555-8555-555555555555';
const legacyAddress = '66666666-6666-4666-8666-666666666666';
const secret = 'PRIVATE-SEQUENCE-NOT-FOR-THE-PICKER';
const spell = { id: 'teleportation-circle', label: 'Teleportation Circle', known: true, prepared: true,
  playable: true, components_available: true, components: ['verbal', 'material'], source_id: 'spell', slot_levels: [5],
  choices: [{ id: 'study-sigils', label: 'Study a currently observed sigil for one minute (no slot)', slotless: true }] };
const hero = { ...character(), id: actor, rules_version: 'srd-5.2.1', level: 9,
  sheet: { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [spell] },
    resources: [], capabilities: [worldAddress, legacyAddress].map((id, i) => ({
      id: 'known-circle:' + id, source_id: 'spell', playable: false,
      label: 'Known permanent sigil: Circle ' + (i + 1) + ' — ' + secret,
    })) } };
const known = { id: observed, plane: 'material', center_feet: [77, 35, 0], permanent: true };
const registered = { id: surveyed, plane: 'material', center_feet: [48, -5, 0], permanent: false };
const revisionAt = (n: number) => '2026-12-20T22:00:0' + n + 'Z';

for (const width of [390, 1440]) {
  test(`owner surveys and uses an exact Circle floor at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let n = 1, surveys = 0, placements = 0, studies = 0, posts = 0;
    let surveySaved = false, placementSaved = false;
    let saved: unknown = null;
    const intent = { actor_id: actor, kind: 'spell-cast', entry_id: 'teleportation-circle', slot_level: 5 };
    const reason = 'Recorded one paid day at this exact Circle floor.';
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: hero }));
    await page.route(root + '/rulings/scene?*', r => {
      expect(new URL(r.request().url()).searchParams.get('actor_id')).toBe(actor);
      return r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: scene, exits: [] } });
    });
    await page.route(circle + '/floors?*', r => {
      expect(r.request().method()).toBe('GET');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      return r.fulfill({ json: { actor_id: actor, scene_id: scene, actor_revision: revisionAt(n),
        campaign_calendar_known: true, floors: surveySaved ? [registered, known] : [known] } });
    });
    await page.route(circle + '/floors', r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().postDataJSON()).toEqual({ actor_id: actor, actor_revision: revisionAt(n), floor: {
        scene_id: scene, plane: 'material', center_feet: [48, -5, 0], solid_ground: true, radius_feet: 5,
      } });
      surveys++;
      surveySaved = true;
      n++;
      return r.fulfill({ status: 201, json: { ...registered, scene_id: scene, recorded_at: 3600, sigil: secret, provenance: 'private' } });
    });
    await page.route(circle, r => {
      expect(r.request().method()).toBe('PUT');
      const payload = r.request().postDataJSON();
      if (payload.ruling?.observed) {
        expect(payload).toEqual({ actor_id: actor, ruling: { observed: { world_circle_id: observed } } });
        studies++;
      } else {
        expect(payload).toEqual({ actor_id: actor, ruling: { placement: { origin_floor_id: surveyed,
          actor_revision: revisionAt(n), scene_id: scene, plane: 'material', distance_feet: 10, radius_feet: 5,
          ground: true, destination_id: worldAddress } } });
        placements++;
        n++;
        if (width === 390 && placements === 1) return r.fulfill({ status: 409, json: { error: secret } });
        placementSaved = true;
      }
      return r.fulfill({ status: 204, body: '' });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const p = new URL(r.request().url()).searchParams;
      if (p.get('entry_id') !== intent.entry_id) return r.fulfill({ json: { available: false, reason: 'Other preview unavailable in this fixture' } });
      expect(placementSaved).toBe(true);
      expect(p.get('entry_id')).toBe(intent.entry_id);
      expect(p.get('slot_level')).toBe('5');
      expect(p.get('actor_id')).toBe(actor);
      return r.fulfill({ json: { intent, available: true, rules_version: 'srd-5.2.1', expected_revision: 'circle-paid-cast-v1:exact',
        targets: [{ id: actor, label: 'Self' }], costs: [{ resource_id: 'spell-slot-5', amount: 1 }],
        options: ['The current ruled floor is ready.'], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route(root + '/action?*', r => r.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(root + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      expect(req).toEqual({ action_id: req.action_id, expected_revision: 'circle-paid-cast-v1:exact', intent, target_id: actor });
      posts++;
      saved = { action_id: req.action_id, turn_number: 4, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: 'Teleportation Circle', outcome: reason, details: { receipt: {
          rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'teleportation-circle', label: 'Teleportation Circle',
          slot_level: 5, slots_before: 2, slots_after: 1, time_before: 0, time_after: 60,
          results: [{ target: 'Teleportation Circle', outcome: reason }], source_ids: [], reason,
        } } }] };
      return r.abort('failed');
    });

    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Teleportation Circle floor rulings', exact: true });
    const reviewSurvey = async () => {
      await panel.getByLabel('Floor plane').fill('material');
      await panel.getByLabel('East coordinate (feet)').fill('48');
      await panel.getByLabel('North coordinate (feet)').fill('-5');
      await panel.getByLabel('Up coordinate (feet)').fill('0');
      await panel.getByLabel('I verified a solid-ground circle with a 5-foot radius').check();
      await panel.getByRole('button', { name: 'Review Circle floor survey' }).click();
    };
    const confirm = () => panel.getByRole('button', { name: 'Confirm Circle ruling', exact: true }).click();
    await reviewSurvey();
    await panel.getByRole('button', { name: 'Cancel Circle ruling' }).click();
    expect(surveys).toBe(0);
    await reviewSurvey();
    await confirm();
    await expect(panel.getByRole('status')).toContainText('No spell or Study was confirmed');
    expect(surveys).toBe(1);
    await expect(panel).not.toContainText(secret);

    const place = async () => {
      await panel.getByLabel('Surveyed origin floor').selectOption(surveyed);
      await panel.getByLabel('Known Circle destination').selectOption(worldAddress);
      await panel.getByLabel('Verified distance from this actor (feet)').fill('10');
      await panel.getByLabel('I verified the actor’s distance and current placement on solid ground').check();
      await panel.getByRole('button', { name: 'Review Circle placement' }).click();
      await confirm();
    };
    await place();
    if (width === 390) {
      await expect(panel.getByRole('alert')).toContainText('Refresh and review');
      await expect(panel).not.toContainText(secret);
      await place();
    }
    await expect(panel.getByRole('status')).toContainText('Circle ruling recorded');
    await panel.getByLabel('Permanent floor to study').selectOption(observed);
    await panel.getByRole('button', { name: 'Review Circle Study ruling' }).click();
    await confirm();
    await expect(panel.getByRole('status')).toContainText('Circle ruling recorded');
    expect(studies).toBe(1);
    expect(placements).toBe(width === 390 ? 2 : 1);
    expect(posts).toBe(0);

    await page.getByLabel('Character action').selectOption('spell-cast:teleportation-circle');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByLabel('Spell target').selectOption(actor);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText(reason);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const access of ['wrong-owner', 'server-denied', 'unknown-day'] as const) {
  test(`does not offer unsupported Circle authoring: ${access}`, async ({ page, game }) => {
    expect(game.actions).toEqual([]);
    let reads = 0;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1',
      ...(access === 'wrong-owner' ? { created_by: 'not-the-signed-in-owner' } : {}) } }));
    await page.route(root + '/character', r => r.fulfill({ json: hero }));
    await page.route(root + '/rulings/scene?*', r => r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: scene, exits: [] } }));
    await page.route(root + '/character/action-preview?*', r => r.fulfill({ json: {
      available: false, reason: 'Other preview unavailable in this fixture',
    } }));
    await page.route(circle + '/floors?*', r => {
      reads++;
      if (access === 'server-denied') return r.fulfill({ status: 404, json: { error: secret } });
      return r.fulfill({ json: { actor_id: actor, scene_id: scene, actor_revision: revisionAt(1),
        campaign_calendar_known: false, floors: [known] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const gm = page.getByRole('button', { name: 'GM rulings', exact: true });
    if (access === 'wrong-owner') {
      await expect(gm).toHaveCount(0);
      expect(reads).toBe(0);
      return;
    }
    await gm.click();
    const panel = page.getByRole('region', { name: 'Teleportation Circle floor rulings' });
    if (access === 'server-denied') await expect(panel.getByRole('alert')).toContainText('unavailable for this character');
    else await expect(panel.getByRole('status')).toContainText('A known campaign day');
    await expect(panel.getByRole('button', { name: 'Review Circle floor survey' })).toHaveCount(0);
    await expect(panel.getByRole('button', { name: 'Review Circle placement' })).toHaveCount(0);
    await expect(panel.getByRole('button', { name: 'Review Circle Study ruling' })).toHaveCount(0);
    await expect(panel).not.toContainText(secret);
    expect(reads).toBe(1);
  });
}
