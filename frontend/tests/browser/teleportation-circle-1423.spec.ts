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
    let n = 1, surveys = 0, placements = 0, studies = 0, posts = 0, stale = 0;
    let surveySaved = false;
    let names: 'same' | 'reordered' | 'missing' | 'foreign' = 'same';
    const north = { id: worldAddress, label: 'Old North' };
    const south = { id: legacyAddress, label: 'Old South' };
    let ruling: 'placement' | 'study' | null = null;
    let slots = 2, seconds = 0, learned = false;
    const receipts = new Map<string, unknown>();
    const intents = {
      placement: { actor_id: actor, kind: 'spell-cast', entry_id: 'teleportation-circle', slot_level: 5 },
      study: { actor_id: actor, kind: 'spell-cast', entry_id: 'teleportation-circle:study-sigils', slot_level: 0 },
    };
    const reasons = {
      placement: 'This floor has 1 consecutive paid casting days for you.',
      study: "Studied and memorized the permanent circle's sequence: PRIVATE observed sequence.",
    };
    const refusal = {
      placement: 'Teleportation Circle requires current GM-authorized real circle and placement facts.',
      study: 'No currently observed new permanent sigil to study.',
    };
    const token = () => 'circle-preview:' + n;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: learned ? { ...hero, sheet: { ...hero.sheet, capabilities: [...hero.sheet.capabilities, {
      id: 'known-circle:' + observed, source_id: 'spell', playable: false, label: 'Known permanent sigil: Observed Circle',
    }] } } : hero }));
    await page.route(root + '/rulings/scene?*', r => {
      expect(new URL(r.request().url()).searchParams.get('actor_id')).toBe(actor);
      return r.fulfill({ json: { actor_id: actor, name: 'Mira', location_id: scene, exits: [] } });
    });
    await page.route(circle + '/floors?*', r => {
      expect(r.request().method()).toBe('GET');
      expect(new URL(r.request().url()).searchParams.toString()).toBe('actor_id=' + actor);
      expect(r.request().headers().authorization).toBe('Bearer fixture-token');
      return r.fulfill({ json: { actor_id: names === 'foreign' ? observed : actor, scene_id: scene, actor_revision: revisionAt(n),
        campaign_calendar_known: true, floors: surveySaved ? [registered, known] : [known],
        destinations: names === 'reordered' ? [south, north] : names === 'missing' ? [south] : [north, south] } });
    });
    await page.route(circle + '/floors', r => {
      expect(r.request().method()).toBe('POST');
      expect(r.request().postDataJSON()).toEqual({ actor_id: actor, actor_revision: revisionAt(n), floor: {
        scene_id: scene, plane: 'material', center_feet: [48, -5, 0], solid_ground: true, radius_feet: 5,
      } });
      surveys++;
      surveySaved = true;
      return r.fulfill({ status: 201, json: { ...registered, scene_id: scene, recorded_at: seconds } });
    });
    await page.route(circle, r => {
      expect(r.request().method()).toBe('PUT');
      const payload = r.request().postDataJSON();
      if (payload.ruling?.observed) {
        expect(payload).toEqual({ actor_id: actor, ruling: { observed: { world_circle_id: observed } } });
        studies++;
        ruling = 'study';
        n++;
      } else {
        expect(payload).toEqual({ actor_id: actor, ruling: { placement: { origin_floor_id: surveyed,
          actor_revision: revisionAt(n), scene_id: scene, plane: 'material', distance_feet: 10, radius_feet: 5,
          ground: true, destination_id: worldAddress } } });
        placements++;
        n++;
        if (width === 390 && placements === 1) return r.fulfill({ status: 409, json: { error: secret } });
        ruling = 'placement';
      }
      return r.fulfill({ status: 204, body: '' });
    });
    await page.route(root + '/character/action-preview?*', r => {
      const p = new URL(r.request().url()).searchParams;
      const type = p.get('entry_id') === intents.placement.entry_id ? 'placement'
        : p.get('entry_id') === intents.study.entry_id ? 'study' : null;
      if (!type) return r.fulfill({ json: { available: false, reason: 'Other preview unavailable in this fixture' } });
      const intent = intents[type];
      expect(Number(p.get('slot_level') ?? '0')).toBe(intent.slot_level);
      expect(p.get('actor_id')).toBe(actor);
      const available = ruling === type;
      return r.fulfill({ json: { intent, available, rules_version: 'srd-5.2.1', expected_revision: token(),
        targets: available ? [{ id: actor, label: 'Self' }] : [],
        costs: available ? [{ resource_id: 'campaign-minute', amount: 1 },
          ...(type === 'placement' ? [{ resource_id: 'spell-slot-5', amount: 1 }] : [])] : [],
        options: [], cost_status: available ? 'fixture-only' : 'unavailable', source_ids: [],
        ...(!available && { reason: ruling ? refusal[type] : refusal.placement }) } });
    });
    await page.route(root + '/action?*', r => {
      const id = new URL(r.request().url()).searchParams.get('action_id');
      const saved = id && receipts.get(id);
      return r.fulfill({ json: saved ? { result: saved } : null });
    });
    await page.route(root + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      const prior = receipts.get(req.action_id);
      if (prior) return r.fulfill({ json: prior });
      const type = req.intent.entry_id === intents.study.entry_id ? 'study' : 'placement';
      const intent = intents[type];
      if (ruling !== type || req.expected_revision !== token()) {
        stale++;
        return r.fulfill({ status: 409, json: { error: 'Action changed; refresh its preview before confirming.' } });
      }
      expect(req).toEqual({ action_id: req.action_id, expected_revision: token(), intent, target_id: actor });
      posts++;
      ruling = null;
      n++;
      const reason = reasons[type];
      const before = slots;
      if (type === 'placement') slots--;
      else learned = true;
      const saved = { action_id: req.action_id, turn_number: 4, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: 'Teleportation Circle', outcome: reason, details: { receipt: {
          rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'teleportation-circle', label: 'Teleportation Circle',
          ...(type === 'study' && { choice: 'study-sigils' }),
          slot_level: intent.slot_level, slots_before: before, slots_after: slots, time_before: seconds, time_after: seconds + 60,
          results: [{ target: type === 'study' ? 'Your sigil knowledge' : 'Teleportation Circle', outcome: reason }],
          source_ids: [], reason,
        } } }] };
      seconds += 60;
      receipts.set(req.action_id, saved);
      return type === 'placement' ? r.abort('failed') : r.fulfill({ json: saved });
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

    const reviewPlacement = async () => {
      await panel.getByLabel('Surveyed origin floor').selectOption(surveyed);
      const chooser = panel.getByLabel('Known Circle destination');
      await expect(chooser).toContainText(north.label);
      await expect(chooser).not.toContainText(worldAddress);
      await expect(chooser).not.toContainText(secret);
      await chooser.selectOption({ label: north.label });
      await panel.getByLabel('Verified distance from this actor (feet)').fill('10');
      await panel.getByLabel('I verified the actor’s distance and current placement on solid ground').check();
      await panel.getByRole('button', { name: 'Review Circle placement' }).click();
      await expect(panel.getByText('Record the measured placement to Old North.', { exact: false })).toBeVisible();
    };
    const place = async () => { await reviewPlacement(); await confirm(); };
    for (const invalid of ['missing', 'foreign'] as const) {
      await reviewPlacement();
      names = invalid;
      await confirm();
      await expect(panel.getByText('No placement was sent.', { exact: false })).toBeVisible();
      expect(placements).toBe(0);
      names = 'same';
      // Ruling responses are re-read, not assumed from the separate sheet.
      await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
      await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    }
    await reviewPlacement();
    names = 'reordered';
    await confirm();
    if (width === 390) {
      await expect(panel.getByRole('alert')).toContainText('Refresh and review');
      await expect(panel).not.toContainText(secret);
      await place();
    }
    await expect(panel.getByRole('status')).toContainText('Casting placement recorded');
    expect(studies).toBe(0);
    expect(placements).toBe(width === 390 ? 2 : 1);

    const menu = page.getByLabel('Character action');
    const preview = async (type: 'placement' | 'study') => {
      await menu.selectOption('');
      await menu.selectOption('spell-cast:teleportation-circle');
      if (type === 'study') {
        await page.getByLabel('Spell option').selectOption('study-sigils');
        await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
      }
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    };
    const confirmAction = async () => {
      await page.getByLabel('Spell target').selectOption(actor);
      await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    };
    const refuse = async (type: 'placement' | 'study', reason = refusal[type]) => {
      await preview(type);
      await expect(page.getByText(reason, { exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    };
    await refuse('study'); // Current placement does not also authorize Study.
    expect(posts).toBe(0);
    await preview('placement');
    await confirmAction();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText(reasons.placement);
    expect(posts).toBe(1);
    expect(slots).toBe(1);
    await refuse('placement'); // The paid confirmation consumed the old placement.

    // Prove observation replaces a still-live placement, not just an empty state.
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await place();
    await expect(panel.getByRole('status')).toContainText('Casting placement recorded');
    await preview('placement');
    await expect(page.getByText('Preview ready. No action has been performed.', { exact: true })).toBeVisible();
    await panel.getByLabel('Permanent floor to study').selectOption(observed);
    await panel.getByRole('button', { name: 'Review Circle Study ruling' }).click();
    await expect(panel).toContainText('replaces any current casting placement');
    await confirm();
    await expect(panel.getByRole('status')).toContainText('Study observation recorded');
    expect(studies).toBe(1);
    await confirmAction();
    await expect(page.getByRole('alert')).toContainText('refresh its preview');
    expect(stale).toBe(1);
    await refuse('placement');
    expect(posts).toBe(1);
    await preview('study');
    await confirmAction();
    await expect(page.getByRole('region', { name: 'Saved action result' }).getByLabel('Saved spell receipt')).toContainText(reasons.study);
    expect(posts).toBe(2);
    expect(slots).toBe(1);
    expect(seconds).toBe(120);
    await refuse('study', refusal.placement); // Advancing the clock leaves no current ruling.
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
