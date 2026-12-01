import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const halving = { rules_version: 'srd-5.2.1', before: 5, after: 2, reason: 'Resistance to Fire damage (Ember ward) halves 5 to 2, rounded down.', source_ids: ['resistance'], applied: [{ damage_type: 'fire', before: 5, after: 2, resistance_id: 'a', source: 'Ember ward', origin: 'test:origin/a' }] };
const receipt = { rules_version: 'srd-5.2.1', ability: 'dexterity', dc: 14, outcome: 'failure', damage_type: 'fire', die_sides: 6, dice: [6, 5], rolled: 11, evasion: true, save_damage: 5, resistance: halving, damage: 2, hp_before: 52, hp_after: 50, source_ids: ['monk/evasion'], check: { rules_version: 'srd-5.2.1', kind: 'saving-throw', ability: 'dexterity', mode: 'ordinary', dice: [{ sides: 20, value: 7, kept: true }], modifier: { value: 6, derivation: [] }, total: 13, dc: 14, outcome: 'failure', source_ids: ['save'] } };
const roll = { mode: 'advantage', dice: [{ sides: 20, value: 3, kept: false }, { sides: 20, value: 18, kept: true }], advantage: ['Feral Instinct'], source_ids: ['barbarian/feral-instinct'] };
const encounter = {
  id: 'fight', status: 'active', round: 1, turn: 0,
  actors: [{ id: 'hero', name: 'Brann', player: true, initiative: 20, initiative_die: 18, initiative_roll: roll }, { id: 'foe', name: 'Training construct', player: false, initiative: 2, initiative_die: 2 }],
  budget: { action: true, bonus_action: true, movement: 30 },
  space: { distance_feet: 5, line_of_sight: true, cover: 'none', revision: 'r' },
};
const sheetFor = (scope: string, capability: string, label: string) => ({ ...fixture.sheet, scope, capabilities: [{ id: capability, label, source_id: capability, playable: true }] });
const base = { rules_version: 'srd-5.2.1', available: true, targets: [], costs: [], cost_status: 'requires-adjudication', source_ids: [] };

for (const width of [1440, 390]) {
  test(`makes a declared Dexterity save with Evasion and Resistance at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0;
    let saved: unknown = null;
    let pending: Record<string, unknown> | undefined = { id: 's1', ability: 'dexterity', dc: 14, damage_type: 'fire', dice_count: 2, die_sides: 6 };
    const previews: Record<string, string>[] = [];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 52, max_hp: 52, level: 7, rules_version: 'srd-5.2.1', sheet: { ...sheetFor('monk-7-features-isolated-fixture', 'evasion', 'Evasion'), save_damage: pending, resistances: [{ id: 'a', damage_type: 'fire', name: 'Ember ward', origin: 'test:origin/a', ends: 'after the test' }] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const { actor_id, ...intent } = params;
      return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'save-damage-v1:fixture', options: ['Dexterity saving throw against DC 14 for half of 2d6 Fire damage. Current HP 52.', 'Evasion: a success takes no damage and a failure half, rounded down.', 'Your Resistance to Fire damage (Ember ward) halves what you take, once, after the save.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      // The client sends no die, damage, DC or halved amount.
      expect(Object.keys(request).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'save-damage-resolve', entry_id: 's1' });
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Saved the declared saving throw.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_save_damage', label: 'Saving throw against damage', outcome: '2 fire damage', details: { receipt } }] };
      pending = undefined;
      return route.abort('failed');
    });
    const openSheet = () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    const fitsWidth = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    const status = page.getByRole('region', { name: 'Declared saving throw' });
    const actions = page.getByLabel('Character action');
    const preview = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirmButton = page.getByRole('button', { name: 'Confirm action', exact: true });

    await signIn(page); await page.goto('/play/alpha'); await openSheet();
    await expect(page.getByText('Level 7 Monk fixture', { exact: false })).toBeVisible();
    await expect(page.getByText('Fighter advancement supports', { exact: false })).toHaveCount(0);
    await expect(status).toContainText('Dexterity save against DC 14 for half of 2d6 Fire damage is waiting.');
    await expect(page.getByRole('region', { name: 'Damage Resistances' })).toContainText('Fire: Ember ward (ends: after the test)');
    await expect(page.getByText('Evasion (supported)')).toBeVisible();
    await expect(actions.locator('optgroup[label="Advancement"]')).toHaveCount(0);
    await actions.selectOption('save-damage-resolve');
    await preview();
    await expect(page.getByText('Declared saving throw: Dexterity saving throw against DC 14', { exact: false })).toBeVisible();
    await expect(page.getByText('No direct resource cost.', { exact: false })).toBeVisible();
    // Choosing another action cancels the preview without writing.
    await actions.selectOption('');
    await expect(confirmButton).toHaveCount(0);
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await actions.selectOption('save-damage-resolve');
    await preview();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'save-damage-resolve', entry_id: 's1' });
    expect(await fitsWidth()).toBe(true);
    await confirmButton.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    // The reload recovers the saved receipt without confirming again.
    await page.reload(); await openSheet();
    await expect(status).toHaveCount(0);
    await expect(actions.locator('optgroup[label="Declared saving throw"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    await page.getByRole('tab', { name: 'Play', exact: true }).click();
    const feed = page.getByRole('tabpanel', { name: 'Play', exact: true });
    await feed.getByText('Turn details', { exact: true }).last().click();
    const saveReceipt = feed.getByRole('region', { name: 'Saved saving throw damage receipt' }).filter({ visible: true });
    await expect(saveReceipt).toContainText('2d6 fire: 6, 5 = 11. Evasion: a failure takes half, 5.');
    await expect(saveReceipt.getByRole('region', { name: 'Applied damage Resistance' })).toContainText('(Ember ward) halves 5 to 2, rounded down. Damage 5 → 2.');
    await expect(saveReceipt).toContainText('2 fire damage. HP 52 → 50.');
    expect(await fitsWidth()).toBe(true);
  });

  test(`starts an encounter with Danger Sense and Feral Instinct shown at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 68, max_hp: 68, level: 7, rules_version: 'srd-5.2.1', sheet: sheetFor('barbarian-7-features-isolated-fixture', 'feral-instinct', 'Feral Instinct') } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      const { actor_id, ...intent } = params;
      if (params.kind === 'saving-throw') {
        return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'save-fixture', targets: [{ id: 'hero', label: 'Brann' }], options: ['Advantage from Danger Sense (two d20s, keep the higher)'] } });
      }
      // No weapon entry: the isolated fixture has no supported attack.
      expect(params).toEqual({ actor_id: 'hero', kind: 'combat-start' });
      return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'start-fixture', cost_status: 'encounter', targets: [{ id: 'foe', label: 'Training construct' }], options: ['Initiative: Advantage from Feral Instinct. You roll two d20s once and keep the higher.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      expect(request.target_id).toBe('foe');
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 3, narrative: 'Brann rolls with Advantage (Feral Instinct): d20 3 and 18, kept 18.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Level 7 Barbarian fixture', { exact: false })).toBeVisible();
    const actions = page.getByLabel('Character action');
    // The Fast Movement Barbarian shares the scope prefix, not the note or the menu.
    await expect(page.getByText('Isolated Fast Movement test fixture', { exact: false })).toHaveCount(0);
    await expect(actions.locator('option[value="combat-start"]')).toHaveCount(1);
    await expect(actions.locator('optgroup[label="Barbarian"]')).toHaveCount(0);
    const preview = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await actions.selectOption('saving-throw:dexterity');
    await preview();
    await expect(page.getByText('Advantage from Danger Sense (two d20s, keep the higher)', { exact: false })).toBeVisible();
    await actions.selectOption('combat-start');
    await preview();
    await expect(page.getByText('Initiative: Advantage from Feral Instinct.', { exact: false })).toBeVisible();
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await page.getByLabel('Attack target').selectOption('foe');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('kept 18');
    expect(confirmations).toBe(1);

    // A later preview shows the saved roll with the initiative order.
    await page.unroute('**/api/v1/campaigns/alpha/character/action-preview?*');
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { ...base, intent: { actor_id: 'hero', kind: 'combat-end-turn' }, expected_revision: 'turn-fixture', cost_status: 'encounter', options: ['End turn.'], encounter } }));
    await actions.selectOption('combat-end-turn');
    await preview();
    await expect(page.getByRole('region', { name: 'Encounter turns' }).last()).toContainText('Brann rolled Initiative with Advantage (Feral Instinct): d20 3 and 18, kept 18.');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });

  test(`enters a Rage and takes a Short Rest at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const confirmed: Record<string, unknown>[] = [];
    const rage = { ...encounter, rage_ended: undefined, budget: { ...encounter.budget, bonus_action: false }, actors: [{ ...encounter.actors[0], rage: { id: 'r1', start_round: 1, round: 1 } }, encounter.actors[1]] };
    const sheet = { ...sheetFor('barbarian-2-features-isolated-fixture', 'rage', 'Rage'), resources: [{ id: 'hit-dice', label: 'Hit Dice (d12)', current: 2, maximum: 2, source_id: 'hit-dice' }, { id: 'rage', label: 'Rage', current: 2, maximum: 2, source_id: 'rage' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 13, max_hp: 23, level: 2, rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      const { actor_id, ...intent } = params;
      if (params.kind === 'combat-rage') {
        expect(params).toEqual({ actor_id: 'hero', kind: 'combat-rage' });
        return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'rage-fixture', cost_status: 'fixture-only', costs: [{ resource_id: 'bonus-action', amount: 1 }, { resource_id: 'rage', amount: 1 }], options: ['Enter a Rage with a Bonus Action and spend 1 of 2 Rage uses. It lasts until the end of your next turn (round 2).'], encounter } });
      }
      expect(params).toEqual({ actor_id: 'hero', kind: 'rest-short', entry_id: 'hit-dice-2' });
      return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'rest-fixture', cost_status: 'fixture-only', costs: [{ resource_id: 'hit-dice', amount: 2 }], options: ['Spend up to 2 d12 Hit Dice one at a time.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmed.push(request.intent);
      // The client sends no die, use count or round.
      expect(Object.keys(request).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
      const narrative = request.intent.kind === 'combat-rage' ? 'Rage entered with a Bonus Action: 1 of 2 Rage uses remain.' : 'Completed one-hour Short Rest; spent 2 of 2 chosen d12 Hit Dice.';
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 4, narrative, combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('A Barbarian’s Rage can be entered and extended', { exact: false })).toBeVisible();
    const actions = page.getByLabel('Character action');
    await expect(actions.locator('optgroup[label="Class features"] option')).toHaveText(['Rage: enter or extend (Bonus Action)', 'Short Rest (one hour; no Hit Dice)', 'Short Rest (one hour; spend up to 1 Hit Die)', 'Short Rest (one hour; spend up to 2 Hit Dice)', 'Long Rest (eight hours; includes sleep)', 'Long Rest resumed after one interruption (nine hours)', ...[1, 2, 3, 4, 5, 6, 7].map(hours => `Long Rest stopped after ${hours} ${hours === 1 ? 'hour' : 'hours'} (Short Rest benefits)`)]);
    const preview = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirmButton = page.getByRole('button', { name: 'Confirm action', exact: true });
    await actions.selectOption('combat-rage');
    await preview();
    await expect(page.getByText('spend 1 of 2 Rage uses', { exact: false })).toBeVisible();
    // Cancelling the preview writes nothing.
    await actions.selectOption('');
    await expect(confirmButton).toHaveCount(0);
    expect(confirmed).toEqual([]); expect(game.actions).toEqual([]);
    await actions.selectOption('combat-rage');
    await preview();
    await confirmButton.click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('1 of 2 Rage uses remain');

    // A later preview shows the active Rage in the encounter summary.
    await page.unroute('**/api/v1/campaigns/alpha/character/action-preview?*');
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { ...base, intent: { actor_id: 'hero', kind: 'combat-end-turn' }, expected_revision: 'turn-fixture', cost_status: 'encounter', options: ['End turn.'], encounter: rage } }));
    await actions.selectOption('combat-end-turn');
    await preview();
    await expect(page.getByRole('region', { name: 'Encounter turns' }).last()).toContainText('Brann is raging until the end of their turn in round 2.');
    await page.unroute('**/api/v1/campaigns/alpha/character/action-preview?*');
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { ...base, intent: { actor_id: 'hero', kind: 'rest-short', entry_id: 'hit-dice-2' }, expected_revision: 'rest-fixture', cost_status: 'fixture-only', costs: [{ resource_id: 'hit-dice', amount: 2 }], options: ['Spend up to 2 d12 Hit Dice one at a time.'] } }));
    await actions.selectOption('rest-short:hit-dice-2');
    await preview();
    await confirmButton.click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('spent 2 of 2 chosen d12 Hit Dice');
    expect(confirmed).toEqual([{ actor_id: 'hero', kind: 'combat-rage' }, { actor_id: 'hero', kind: 'rest-short', entry_id: 'hit-dice-2' }]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`takes a Long Rest and offers Reckless Attack and Instinctive Pounce at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const confirmed: Record<string, unknown>[] = [];
    const sheet = { ...fixture.sheet, scope: 'barbarian-7-features-isolated-fixture', capabilities: ['rage', 'reckless-attack', 'instinctive-pounce'].map(id => ({ id, label: id, source_id: id, playable: true })), resources: [{ id: 'hit-dice', label: 'Hit Dice (d12)', current: 0, maximum: 7, source_id: 'hit-dice' }, { id: 'rage', label: 'Rage', current: 1, maximum: 4, source_id: 'rage' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 40, max_hp: 68, level: 7, rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const { actor_id, ...intent } = Object.fromEntries(new URL(route.request().url()).searchParams);
      expect(intent).toEqual({ kind: 'rest-long', entry_id: 'resumed-1' });
      return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'long-rest', cost_status: 'fixture-only', options: ['Interrupted 1 times and resumed each time: each interruption adds 1 hour, so the rest takes 9 hours.', 'Rage: regain all spent uses (1 of 4 remain).'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmed.push(request.intent);
      expect(Object.keys(request).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 4, narrative: 'Completed a Long Rest resumed after 1 interruptions, one extra hour each; all HP and Hit Dice recovered. Rage uses 1 to 4.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const actions = page.getByLabel('Character action');
    await expect(actions.locator('option[value="combat-unarmed-strike:damage-reckless"]')).toHaveText('Unarmed Strike: damage with Reckless Attack');
    await expect(actions.locator('option[value^="combat-rage:pounce-"]')).toHaveText([5, 10, 15].map(feet => `Rage with Instinctive Pounce: move ${feet} feet toward the foe`));
    await actions.selectOption('rest-long:resumed-1');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('Rage: regain all spent uses', { exact: false })).toBeVisible();
    expect(game.actions).toEqual([]);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('Rage uses 1 to 4');
    expect(confirmed).toEqual([{ actor_id: 'hero', kind: 'rest-long', entry_id: 'resumed-1' }]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`shows Monk's Focus and confirms Wholeness of Body at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const confirmed: Record<string, unknown>[] = [];
    const sheet = { ...fixture.sheet, scope: 'monk-6-features-isolated-fixture', monk_level: 6, focus_save_dc: { value: 14, derivation: [{ label: "Monk's Focus base", value: 8, source_id: 'focus' }, { label: 'wisdom', value: 3, source_id: 'wisdom' }, { label: 'Proficiency Bonus', value: 3, source_id: 'pb' }] }, capabilities: ['martial-arts', 'monks-focus', 'wholeness-of-body'].map(id => ({ id, label: id, source_id: id, playable: true })), resources: [{ id: 'monks-focus', label: 'Focus Points', current: 2, maximum: 6, source_id: 'focus' }, { id: 'wholeness-of-body', label: 'Wholeness of Body', current: 3, maximum: 3, source_id: 'wholeness' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 30, max_hp: 45, level: 6, rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const { actor_id, ...intent } = Object.fromEntries(new URL(route.request().url()).searchParams);
      expect(intent).toEqual({ kind: 'combat-wholeness-of-body' });
      return route.fulfill({ json: { ...base, intent: { actor_id, ...intent }, expected_revision: 'wholeness', cost_status: 'fixture-only', costs: [{ resource_id: 'bonus-action', amount: 1 }, { resource_id: 'wholeness-of-body', amount: 1 }], options: ['Wholeness of Body: with a Bonus Action, roll your Martial Arts die (1d8) and regain that many Hit Points +3 (Wisdom), at least 1, up to your maximum. It heals only you.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmed.push(request.intent);
      // The client names no die, healing or target.
      expect(Object.keys(request).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 5, narrative: 'Wholeness of Body with a Bonus Action: d8 rolled 2 +3 (Wisdom), regaining 5 HP (30 to 35). 2 uses remain until a Long Rest.', combat_active: true, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Focus Points: 2 / 6')).toBeVisible();
    await expect(page.getByText('Focus save DC', { exact: false })).toBeVisible();
    const actions = page.getByLabel('Character action');
    await expect(actions.locator('option[value="combat-unarmed-strike:martial-arts+dex+bonus"]')).toHaveText('Unarmed Strike: Martial Arts damage, using Dexterity (Bonus Action)');
    await actions.selectOption('combat-wholeness-of-body');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('It heals only you.', { exact: false })).toBeVisible();
    expect(game.actions).toEqual([]);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('regaining 5 HP');
    expect(confirmed).toEqual([{ actor_id: 'hero', kind: 'combat-wholeness-of-body' }]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
