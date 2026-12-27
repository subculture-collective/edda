import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const path = '**/api/v1/campaigns/alpha';
const scribe = (spell: string) => ({ spell, class: 'cleric', character_level: 5, save_dc: 14, attack_bonus: 6 });
const scroll = (id: string, name: string, spell: string, level: number, quantity: number) => ({
  id, name: `Spell Scroll (${name})`, item_type: 'consumable', rarity: 'common', description: '', campaign_id: 'alpha', player_character_id: 'hero', quantity, equipped: false,
  properties: { srd521_id: 'spell-scroll', srd521_scroll: { spell, level }, srd521_scroll_scribe: scribe(spell) },
});

const flameSpell = { id: 'sacred-flame', label: 'Sacred Flame', known: false, prepared: false, playable: true, components: [], components_available: true, slot_levels: [], source_id: 'srd-5.2.1:content/spells/sacred-flame' };

for (const width of [1440, 390]) {
  test(`reads a scribed Sacred Flame scroll and shows a scribed Sanctuary scroll's values at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const requests: Record<string, unknown>[] = [];
    let saved: unknown = null;
    await page.route(path + '/character/inventory', route => route.fulfill({ json: [
      { ...scroll('flame', 'Sacred Flame', 'sacred-flame', 0, requests.length ? 0 : 1), spells: [flameSpell] }, scroll('ward', 'Sanctuary', 'sanctuary', 1, 1),
    ] }));
    await page.route(path + '/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [] } } }));
    await page.route(path + '/character/action-preview?*', route => {
      const query = Object.fromEntries(new URL(route.request().url()).searchParams);
      const flame = query.kind === 'spell-cast';
      expect(query).toEqual(flame ? { actor_id: 'hero', kind: 'spell-cast', entry_id: 'sacred-flame', item_id: 'flame' } : { actor_id: 'hero', kind: 'item-use', entry_id: 'ward' });
      return route.fulfill({ json: {
        intent: query, rules_version: 'srd-5.2.1', cost_status: 'fixture-only', costs: [],
        ...(flame ? { available: true, expected_revision: 'sacred-flame:x', targets: [{ id: 'ghoul', label: 'Ghoul' }],
          options: ['Sacred Flame at caster level 5: a Dexterity saving throw against DC 14; a failure deals 2d8 Radiant damage.'] }
          : { available: false, reason: "Edda does not play that spell's effect yet.", targets: [],
            options: ['Spell Scroll of Sanctuary (level 1): save DC 14, attack bonus +6, saved from its level 5 scribe.'] }),
        source_ids: ['srd-5.2.1:content/items/spell-scroll', `srd-5.2.1:content/spells/${flame ? 'sacred-flame' : 'sanctuary'}`],
      } });
    });
    await page.route(path + '/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(path + '/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      saved = { action_id: request.action_id, turn_number: 2, narrative: 'Mira reads the Spell Scroll and casts Sacred Flame (save DC 14).', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const openSheet = () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    const preview = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await openSheet();

    // A spell Edda doesn't play: the reason, the scribe's values and no way to confirm.
    await action.selectOption({ label: 'Use Spell Scroll (Sanctuary)' });
    await preview();
    await expect(page.getByText("Edda does not play that spell's effect yet.")).toBeVisible();
    await expect(page.getByText('save DC 14, attack bonus +6, saved from its level 5 scribe')).toBeVisible();
    await expect(confirm).toHaveCount(0);

    await action.selectOption({ label: 'Sacred Flame from Spell Scroll (Sacred Flame) (cantrip)' });
    await preview();
    await expect(page.getByText('a failure deals 2d8 Radiant damage')).toBeVisible();
    await expect(confirm).toBeDisabled();
    expect(requests).toEqual([]);
    await page.getByLabel('Spell target').selectOption('ghoul');
    await confirm.click();
    // The reply was lost: a reload finds the saved result and sends nothing again.
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await openSheet();
    await expect(action).toBeVisible();
    await expect(action.locator('option', { hasText: 'Sacred Flame' })).toHaveCount(0);
    expect(requests).toEqual([{ action_id: expect.stringMatching(/^[0-9a-f-]{36}$/), expected_revision: 'sacred-flame:x', intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'sacred-flame', item_id: 'flame' }, target_id: 'ghoul' }]);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`casts the spell a scroll holds from the list of spells at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const requests: Record<string, unknown>[] = [];
    const fireball = { playable: true, id: 'fireball', label: 'Fireball', known: false, prepared: false, components: [], components_available: true, slot_levels: [3], source_id: 'srd-5.2.1:content/spells/fireball' };
    await page.route(path + '/character/inventory', route => route.fulfill({ json: [{ ...scroll('fire', 'Fireball', 'fireball', 3, requests.length ? 0 : 1), name: 'Spell Scroll of Fireball', spells: [fireball] }] }));
    await page.route(path + '/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [] } } }));
    await page.route(path + '/character/action-preview?*', route => {
      const query = Object.fromEntries(new URL(route.request().url()).searchParams);
      expect(query).toEqual({ actor_id: 'hero', kind: 'spell-cast', entry_id: 'fireball', item_id: 'fire' });
      return route.fulfill({ json: {
        intent: { ...query, slot_level: 3 }, rules_version: 'srd-5.2.1', available: true, expected_revision: 'space-v1:x', targets: [{ id: 'ghoul', label: 'Ghoul' }],
        options: ['Read the Spell Scroll of Fireball (level 3): no slot or Material component; save DC 15, attack bonus +7.'],
        costs: [{ resource_id: 'magic-action', amount: 1 }, { resource_id: 'item:fire', amount: 1 }], cost_status: 'fixture-only', source_ids: ['srd-5.2.1:content/items/spell-scroll'],
      } });
    });
    await page.route(path + '/action?*', route => route.fulfill({ json: null }));
    await page.route(path + '/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 2, narrative: 'Fireball: 28 fire damage; cast from a Spell Scroll, no spell slot or Material component.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    await expect(action.locator('option', { hasText: 'Use Spell Scroll' })).toHaveCount(0);
    await action.selectOption({ label: 'Fireball from Spell Scroll of Fireball (level 3, no spell slot)' });
    await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('save DC 15, attack bonus +7')).toBeVisible();
    await expect(page.getByText('Spell Scroll of Fireball: 1')).toBeVisible();
    await page.getByLabel('Spell target').selectOption('ghoul');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(action.locator('option', { hasText: 'Fireball' })).toHaveCount(0);
    expect(requests).toEqual([{ action_id: expect.stringMatching(/^[0-9a-f-]{36}$/), expected_revision: 'space-v1:x', intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'fireball', item_id: 'fire', slot_level: 3 }, target_id: 'ghoul' }]);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

test("chooses a Bless scroll's creatures in one list", async ({ page, game }) => {
  const requests: Record<string, unknown>[] = [];
  const bless = { playable: true, id: 'bless', label: 'Bless', known: false, prepared: false, components: [], components_available: true, slot_levels: [1], source_id: 'srd-5.2.1:content/spells/bless' };
  await page.route(path + '/character/inventory', route => route.fulfill({ json: [{ ...scroll('bless-scroll', 'Bless', 'bless', 1, 1), name: 'Spell Scroll of Bless', spells: [bless] }] }));
  await page.route(path + '/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [] } } }));
  await page.route(path + '/character/action-preview?*', route => route.fulfill({ json: {
    intent: { ...Object.fromEntries(new URL(route.request().url()).searchParams), slot_level: 1 }, rules_version: 'srd-5.2.1', available: true, expected_revision: 'bless-v1:x', max_targets: 3,
    targets: [{ id: 'hero', label: 'Mira (self)' }, { id: 'bram', label: 'Bram (known creature)' }], options: ['Read the Spell Scroll of Bless (level 1).'],
    costs: [{ resource_id: 'item:bless-scroll', amount: 1 }], cost_status: 'fixture-only', source_ids: ['srd-5.2.1:content/spells/bless'],
  } }));
  await page.route(path + '/action?*', route => route.fulfill({ json: null }));
  await page.route(path + '/action/confirm', route => {
    const request = route.request().postDataJSON();
    requests.push(request);
    return route.fulfill({ json: { action_id: request.action_id, turn_number: 2, narrative: 'Bless saved for two creatures.', combat_active: false, state_changes: [], resolution_events: [] } });
  });
  await signIn(page);
  await page.goto('/play/alpha');
  await page.getByRole('tab', { name: 'Character', exact: true }).click();
  await page.getByLabel('Character action').selectOption({ label: 'Bless from Spell Scroll of Bless (level 1, no spell slot)' });
  await page.getByRole('button', { name: 'Preview action', exact: true }).click();
  await expect(page.getByRole('checkbox')).toHaveCount(2);
  const recipients = page.getByRole('group', { name: 'Spell targets (one to 3)' });
  await recipients.getByRole('checkbox', { name: 'Mira (self)' }).check();
  await recipients.getByRole('checkbox', { name: /Bram/ }).check();
  await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
  await expect.poll(() => requests).toEqual([{ action_id: expect.any(String), expected_revision: 'bless-v1:x', intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'bless', item_id: 'bless-scroll', slot_level: 1 }, target_ids: ['hero', 'bram'] }]);
  expect(game.actions).toEqual([]);
});

for (const width of [1440, 390]) {
  test(`copies a scroll's spell into the spellbook at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const requests: Record<string, unknown>[] = [];
    const previews: Record<string, string>[] = [];
    const coins = (counts: object) => ({ pp: 0, gp: 0, ep: 0, sp: 0, cp: 0, ...counts });
    const copy = { spell: 'fireball', name: 'Fireball', level: 3, dc: 13, hours: 6, price_cp: 15000 };
    const narrative = 'Mira copied Fireball into a spellbook.';
    let saved: unknown = null;
    await page.route(path + '/character/inventory', route => route.fulfill({ json: [
      { ...scroll('fire', 'Fireball', 'fireball', 3, saved ? 0 : 1), name: 'Spell Scroll of Fireball', spellbook_copy: copy },
      { ...scroll('ward', 'Sanctuary', 'sanctuary', 1, 1), name: 'Spell Scroll of Sanctuary' },
    ] }));
    await page.route(path + '/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [], economy: {
      purse: { coins: coins({ gp: saved ? 50 : 200 }), value_cp: saved ? 5000 : 20000, count: saved ? 50 : 200, weight_pounds_numerator: saved ? 1 : 4, weight_pounds_denominator: 1 },
    } } } }));
    await page.route(path + '/character/action-preview?*', route => {
      const query = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(query);
      return route.fulfill({ json: {
        intent: { ...query, coins: { paid: coins({ gp: 150 }), change: coins({}), received: coins({}) } }, rules_version: 'srd-5.2.1', available: true, expected_revision: 'economy-v1:x', targets: [], costs: [], cost_status: 'coins',
        options: ['Copy Fireball (level 3) from the scroll into your spellbook: 6 hours and 150 GP.', 'Intelligence (Arcana) check +8 against DC 13.', 'Hand over 150 GP; change returned: no coins. You will then hold 50 GP.'],
        source_ids: ['srd-5.2.1:content/items/spell-scroll'],
      } });
    });
    await page.route(path + '/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(path + '/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      saved = { action_id: request.action_id, turn_number: 2, narrative, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_coins', label: 'Coins', outcome: 'A spell was copied.', details: { receipt: {
        rules_version: 'srd-5.2.1', kind: 'spellbook-copy', reason: 'Fireball is in the spellbook; the scroll is used up.', source_ids: ['srd-5.2.1:content/items/spell-scroll'],
        copy: { ...copy, copied: true, time_before: 0, time_after: 21600, expired: 'Detect Magic', check: { rules_version: 'srd-5.2.1', kind: 'ability-check', ability: 'intelligence', skill: 'arcana', mode: 'ordinary', dice: [{ sides: 20, value: 12, kept: true }], modifier: { value: 8, derivation: [] }, total: 20, dc: 13, outcome: 'success', source_ids: [] } },
      } } }] };
      return route.fulfill({ json: saved });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    const copies = action.locator('optgroup[label="Copy into your spellbook"] option');
    await expect(copies).toHaveText(['Fireball from Spell Scroll of Fireball · 6 hours, 150 GP']);
    await action.selectOption('spellbook-copy:fire');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('6 hours and 150 GP.')).toBeVisible();
    await expect(page.getByText('You will then hold 50 GP.', { exact: false })).toBeVisible();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'spellbook-copy', entry_id: 'fire' });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(copies).toHaveCount(0);
    expect(requests).toEqual([{ action_id: expect.stringMatching(/^[0-9a-f-]{36}$/), expected_revision: 'economy-v1:x', intent: { actor_id: 'hero', kind: 'spellbook-copy', entry_id: 'fire', coins: { paid: coins({ gp: 150 }), change: coins({}), received: coins({}) } } }]);

    // The receipt shows the check and what ran out meanwhile.
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved coin receipt');
    await expect(receipt).toContainText('Fireball is in the spellbook; the scroll is used up.');
    await expect(receipt).toContainText('Detect Magic expired.');
    await expect(receipt).toContainText('arcana check: 20 · success');
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`writes a new spellbook and takes the old one back at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const requests: Record<string, unknown>[] = [];
    const previews: Record<string, string>[] = [];
    const book = (id: string, name: string, wizard_book: object) => ({ id, name, item_type: 'misc', rarity: 'common', description: '', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: {}, wizard_book });
    const spells = [{ id: 'shield', name: 'Shield', level: 1, hours: 1, price_cp: 1000 }, { id: 'web', name: 'Web', level: 2, hours: 2, price_cp: 2000 }, { id: 'fireball', name: 'Fireball', level: 3, hours: 3, price_cp: 3000 }];
    let saved: unknown = null;
    await page.route(path + '/character/inventory', route => route.fulfill({ json: [
      ...(saved ? [] : [book('blank', 'Book', { work: 'new', spells })]),
      book('old', 'Spellbook', { use: true, holds: ['Shield'], reason: 'Make it your spellbook before you write in it.' }),
      book('sealed', "Another Wizard's Spellbook", { reason: "Only its owner can read a Wizard's spellbook, or someone who casts Identify on it." }),
    ] }));
    await page.route(path + '/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [] } } }));
    await page.route(path + '/character/action-preview?*', route => {
      const query = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(query);
      return route.fulfill({ json: { intent: query, rules_version: 'srd-5.2.1', available: true, expected_revision: 'economy-v1:x', targets: [], costs: [], cost_status: 'server-owned',
        options: ['Write Shield and Fireball in a blank Book: 4 hours and 40 GP. It becomes your spellbook.'], source_ids: ['s'] } });
    });
    await page.route(path + '/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(path + '/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      const reason = 'Mira writes a new spellbook with Shield and Fireball. 4 hours and 40 GP are spent.';
      saved = { action_id: request.action_id, turn_number: 2, narrative: reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_coins', label: 'Coins', outcome: reason, details: { receipt: {
        rules_version: 'srd-5.2.1', kind: 'spellbook-copy', reason, source_ids: ['s'], book: { work: 'new', spells: [spells[0], spells[2]], hours: 4, price_cp: 4000, time_before: 0, time_after: 14400, expired: 'Detect Magic' },
      } } }] };
      return route.fulfill({ json: saved });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    await expect(action.locator('optgroup[label="Spellbooks"] option')).toHaveText(['Write a new spellbook in: Book', 'Make this your spellbook: Spellbook']);
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });

    await action.selectOption({ label: 'Write a new spellbook in: Book' });
    const picker = page.getByRole('group', { name: 'Spells to write' });
    await expect(picker).toContainText('0 of 3 chosen');
    await expect(preview).toBeDisabled();
    await picker.getByRole('button', { name: 'Choose all' }).click();
    await expect(picker).toContainText('3 of 3 chosen: 6 hours, 60 GP');
    await picker.getByRole('checkbox', { name: 'Web, level 2: 2 hours, 20 GP' }).uncheck();
    await expect(picker).toContainText('2 of 3 chosen: 4 hours, 40 GP');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await preview.click();
    await expect(page.getByText('It becomes your spellbook.')).toBeVisible();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'spellbook-copy', entry_id: 'blank=shield,fireball' });
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved coin receipt');
    await expect(receipt).toContainText('4 hours and 40 GP are spent.');
    await expect(receipt).toContainText('Detect Magic expired.');
    expect(requests).toHaveLength(1);

    await action.selectOption({ label: 'Make this your spellbook: Spellbook' });
    await expect(picker).toHaveCount(0);
    await preview.click();
    await expect.poll(() => previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'spellbook-copy', entry_id: 'old=use' });
    expect(game.actions).toEqual([]);
  });
}
