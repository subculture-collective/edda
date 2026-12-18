import { test, expect, signIn } from './fixtures';
import { character, timestamp } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Fighter advancement requires an explicit HP choice and confirmation at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 1, confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `fighter-${level}-chain-mail-defense-fixture`, max_hp: { value: level === 1 ? 12 : 20, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 300, next_level_xp: level === 1 ? 300 : 900 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('advance-level');
      expect(params.get('entry_id')).toBe('fixed');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' }, rules_version: 'srd-5.2.1', expected_revision: 'advancement', available: level === 1, reason: 'Only level 1 Fighter advancement is supported.', targets: [], options: ['Fixed HP: 6 + Constitution; retain Defense and mastery. Action Surge supports its owned active ordinary encounter turn; Tactical Mind remains read only.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' });
      confirmations++; level = 2;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 3, narrative: 'Fighter level 2 saved. Maximum HP 12 to 20; current HP unchanged.', combat_active: false, state_changes: [], resolution_events: [{ type: "srd_advancement", label: "Fighter level 2", outcome: "advanced", details: { receipt: { rules_version: "srd-5.2.1", kind: "advance-level", choice: "fixed", die: 6, hp_gain: 8, level_before: 1, level_after: 2, max_hp_before: 12, max_hp_after: 20, source_ids: ["srd-5.2.1:content/character/level-advancement"] } } }] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('advance-level:fixed');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(/Fixed HP: 6/)).toBeVisible();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('SRD character sheet')).toContainText('Level 2 Fighter');
    expect(confirmations).toBe(1);
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText('d10 value 6');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('SRD character sheet')).toContainText('Level 2 Fighter');
    await expect(page.getByLabel('Character action').locator('option[value="advance-level:fixed"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`isolated Barbarian advancement confirms a rolled d12 at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 4, confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `barbarian-${level}-fast-movement-isolated-fixture`, max_hp: { value: level === 4 ? 41 : 48, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 6500, next_level_xp: level === 4 ? 6500 : 14000 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('advance-level');
      expect(params.get('entry_id')).toBe('roll');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'roll' }, rules_version: 'srd-5.2.1', expected_revision: 'advancement', available: level === 4, reason: 'Advance only the isolated level 4 Barbarian fixture.', targets: [], options: ['Barbarian 4 to 5 (isolated fixture).', 'Rolled HP: d12 + Constitution (minimum 1); roll only on confirmation and save the result.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: 'roll' });
      confirmations++; level = 5;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 3, narrative: 'Barbarian level 5 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Barbarian level 5', outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'barbarian', level: 5, choice: 'roll', die: 5, hp_gain: 7, level_before: 4, level_after: 5, max_hp_before: 41, max_hp_after: 48, source_ids: ['srd-5.2.1:content/character/level-advancement'] } } }] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Character action').locator('option[value="advance-level:fixed"]')).toHaveCount(1);
    await page.getByLabel('Character action').selectOption('advance-level:roll');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(/Rolled HP: d12/)).toBeVisible();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText('Barbarian level 4 → 5');
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText('d12 value 5');
    expect(confirmations).toBe(1);
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Character action').locator('option[value="advance-level:roll"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) for (const label of ['Cleric', 'Rogue']) {
  test(`isolated ${label} fixture advancement confirms fixed HP at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const klass = label.toLowerCase();
    let level = 4, confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `${klass}-${level}-features-isolated-fixture`, max_hp: { value: level === 4 ? 31 : 38, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 6500, next_level_xp: level === 4 ? 6500 : 14000 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('advance-level');
      expect(params.get('entry_id')).toBe('fixed');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' }, rules_version: 'srd-5.2.1', expected_revision: 'advancement', available: level === 4, reason: 'Advance once.', targets: [], options: [`${label} 4 to 5 (isolated fixture).`, 'Fixed HP: 5 + Constitution (minimum 1) added to maximum HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' });
      confirmations++; level = 5;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 3, narrative: `${label} level 5 saved.`, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: `${label} level 5`, outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: klass, level: 5, choice: 'fixed', die: 5, hp_gain: 7, level_before: 4, level_after: 5, max_hp_before: 31, max_hp_after: 38, source_ids: ['srd-5.2.1:content/character/level-advancement'] } } }] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Character action').locator('option[value="advance-level:roll"]')).toHaveText(`${label} level 5 · roll d8 HP`);
    await page.getByLabel('Character action').selectOption('advance-level:fixed');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(/Fixed HP: 5/)).toBeVisible();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt');
    await expect(receipt).toContainText(`${label} level 4 → 5`);
    await expect(receipt).toContainText('d8 value 5');
    expect(confirmations).toBe(1);
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Character action').locator('option[value="advance-level:fixed"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const { label, fixed, die } of [
  { label: 'Monk', fixed: 5, die: 8 },
  { label: 'Bard', fixed: 5, die: 8 },
  { label: 'Fighter', fixed: 6, die: 10 },
  { label: 'Barbarian', fixed: 7, die: 12 },
]) for (const width of [1440, 390]) {
  test(`isolated ${label} levels 1 through 19 offer fixed and rolled advancement at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 1;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `${label.toLowerCase()}-${level}-features-isolated-fixture`,
        capabilities: label === 'Fighter' ? [{ id: 'feat-defense', label: 'Defense', playable: false, source_id: 'srd-5.2.1:character/feat/defense' }] : [],
        fighter_mastery_options: label === 'Fighter' && [3, 9, 15].includes(level) ? ['Light Crossbow', 'Warhammer'] : [],
        progression: { ...fixture.sheet.progression, current_xp: 999999, next_level_xp: 1 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const entry = level === 2 ? 'fixed+keep+champion' : 'fixed+keep+Light_Crossbow';
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(entry);
      return route.fulfill({ json: {
        intent: { actor_id: 'hero', kind: 'advance-level', entry_id: entry }, rules_version: 'srd-5.2.1',
        expected_revision: `fighter-${level}`, available: true, targets: [], options: [`Confirm Fighter level ${level + 1} choices.`],
        costs: [], cost_status: 'fixture-only', source_ids: [],
      } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect.poll(() => game.sockets.length).toBe(1);
    const menu = page.getByLabel('Character action');
    for (; level < 20; level++) {
      // A completed turn refreshes the sheet without reloading the entire app.
      if (level > 1) {
        game.sockets[0].send(JSON.stringify({
          type: 'result', timestamp: new Date(Date.parse(timestamp) + level * 1000).toISOString(),
          payload: { narrative: `Reached ${label} level ${level}.`, state_changes: [], choices: [] },
        }));
      }
      await expect(menu.locator('option[value="advance-level:fixed"]')).toHaveText(`${label} level ${level + 1} · fixed HP (${fixed} + Constitution)`);
      await expect(menu.locator('option[value="advance-level:roll"]')).toHaveText(`${label} level ${level + 1} · roll d${die} HP`);
      if (label === 'Fighter' && [2, 3, 9, 15].includes(level)) {
        await menu.selectOption('advance-level:fixed');
        const preview = page.getByRole('button', { name: 'Preview action', exact: true });
        await expect(preview).toBeDisabled();
        if (level === 2) await page.getByLabel('Fighter subclass').selectOption('champion');
        else await page.getByLabel('New Weapon Mastery').selectOption('Light_Crossbow');
        await preview.click();
        await expect(page.getByText(`Confirm Fighter level ${level + 1} choices.`)).toBeVisible();
        await page.getByRole('button', { name: 'Cancel advancement' }).click();
      }
    }
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [1440, 390]) {
  test(`Champion chooses distinct styles and recovers the level 7 decision at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'roll+archery+two-weapon-fighting' };
    const summary = 'Replace Defense with Archery. Additional Fighting Style: Two-Weapon Fighting.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 7 : 6, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `fighter-${saved ? 7 : 6}-features-isolated-fixture`,
        capabilities: (saved ? ['archery', 'two-weapon-fighting'] : ['defense']).map(style => ({
          id: `feat-${style}`, label: style, playable: false, source_id: `srd-5.2.1:character/feat/${style}`,
        })),
        progression: { ...fixture.sheet.progression, current_xp: 23000, next_level_xp: saved ? 34000 : 23000 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'fighter-6', available: true, targets: [], options: [summary, 'Roll d10 HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'fighter', fighter_choices: summary, level: 7, choice: 'roll', die: 5, hp_gain: 7, level_before: 6, level_after: 7, max_hp_before: 52, max_hp_after: 59, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Fighter level 7 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Fighter level 7', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    for (const cancel of [true, false]) {
      await page.getByLabel('Character action').selectOption('advance-level:roll');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Base Fighting Style').selectOption('archery');
      const extra = page.getByLabel('Additional Fighting Style');
      await expect(extra.locator('option[value="archery"],option[value="defense"]')).toHaveCount(0);
      await extra.selectOption('two-weapon-fighting');
      await preview.click();
      await expect(page.getByText(/Replace Defense with Archery/)).toBeVisible();
      expect(confirmations).toBe(0);
      if (cancel) await page.getByRole('button', { name: 'Cancel advancement' }).click();
    }
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
