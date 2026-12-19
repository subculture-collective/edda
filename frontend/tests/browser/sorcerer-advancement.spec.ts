import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Sorcerer learns Metamagic, replaces a spell and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'roll+learn-sorcerer-cantrip/true-strike+learn-sorcerer-spell/shield+learn-metamagic/careful-spell/extended-spell+swap-sorcerer-cantrip/fire-bolt/ray-of-frost' };
    const summary = 'New cantrip — true strike. New prepared spell — shield. New Metamagic option — careful spell, extended spell. Replace a cantrip — fire bolt, ray of frost. Draconic Resilience adds 1 extra maximum HP.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 10 : 9, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `sorcerer-${saved ? 10 : 9}-features-isolated-fixture`,
        sorcerer_level_choices: saved ? [] : [
          { verb: 'learn-sorcerer-cantrip', label: 'New cantrip', count: 1, options: ['true-strike'] },
          { verb: 'learn-sorcerer-spell', label: 'New prepared spell', count: 1, options: ['shield', 'magic-missile'] },
          { verb: 'learn-metamagic', label: 'New Metamagic option', count: 2, options: ['careful-spell', 'extended-spell'] },
          { verb: 'swap-sorcerer-cantrip', label: 'Replace a cantrip', count: 1, replace: ['fire-bolt'], options: ['ray-of-frost'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 64000, next_level_xp: saved ? 85000 : 64000 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'sorcerer-9', available: true, targets: [], options: [summary, 'Roll d6 HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'sorcerer', sorcerer_choices: summary, level: 10, choice: 'roll', die: 4, hp_gain: 6, level_before: 9, level_after: 10, max_hp_before: 48, max_hp_after: 55, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Sorcerer level 10 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Sorcerer level 10', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await page.getByLabel('Character action').selectOption('advance-level:roll');
    await expect(preview).toBeDisabled();
    await page.getByLabel('New cantrip').selectOption('true-strike');
    await page.getByLabel('New prepared spell').selectOption('shield');
    await page.getByLabel('New Metamagic option 1').selectOption('careful-spell');
    await expect(preview).toBeDisabled();
    await page.getByLabel('New Metamagic option 2').selectOption('extended-spell');
    await expect(preview).toBeEnabled();
    await page.getByLabel('Replace a cantrip').selectOption('fire-bolt');
    await expect(preview).toBeDisabled();
    await page.getByLabel('Replacement for fire bolt').selectOption('ray-of-frost');
    await preview.click();
    await expect(page.getByText(summary)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Cancel advancement' }).click();
    await page.getByLabel('Character action').selectOption('advance-level:roll');
    await page.getByLabel('New cantrip').selectOption('true-strike');
    await page.getByLabel('New prepared spell').selectOption('shield');
    await page.getByLabel('New Metamagic option 1').selectOption('careful-spell');
    await page.getByLabel('New Metamagic option 2').selectOption('extended-spell');
    await page.getByLabel('Replace a cantrip').selectOption('fire-bolt');
    await page.getByLabel('Replacement for fire bolt').selectOption('ray-of-frost');
    await preview.click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    await expect.poll(() => confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });

  test(`Sorcerer chooses Draconic Sorcery and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed+subclass/draconic-sorcery+learn-sorcerer-spell/blur+learn-sorcerer-spell/fog-cloud' };
    const summary = 'Draconic Resilience adds 3 maximum HP. Alter Self becomes always prepared.';
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 3 : 2, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `sorcerer-${saved ? 3 : 2}-features-isolated-fixture`,
        sorcerer_level_choices: saved ? [] : [
          { verb: 'subclass', label: 'Sorcerer subclass', count: 1, options: ['draconic-sorcery'] },
          { verb: 'learn-sorcerer-spell', label: 'New prepared spell', count: 2, options: ['blur', 'fog-cloud'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 900, next_level_xp: saved ? 2700 : 900 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'sorcerer-2', available: true, targets: [], options: [summary, 'Fixed HP.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'sorcerer', sorcerer_choices: summary, level: 3, choice: 'fixed', die: 4, hp_gain: 6, level_before: 2, level_after: 3, max_hp_before: 14, max_hp_after: 23, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Sorcerer level 3 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Sorcerer level 3', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    for (const cancel of [true, false]) {
      await page.getByLabel('Character action').selectOption('advance-level:fixed');
      await page.getByLabel('New prepared spell 1').selectOption('blur');
      await page.getByLabel('New prepared spell 2').selectOption('fog-cloud');
      await expect(preview).toBeDisabled();
      await page.getByLabel('Sorcerer subclass').selectOption('draconic-sorcery');
      await preview.click();
      await expect(page.getByText(summary)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (cancel) {
        await page.getByRole('button', { name: 'Cancel advancement' }).click();
        expect(confirmations).toBe(0);
      }
    }
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    await expect.poll(() => confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });

  test(`Sorcerer gains Dragon Companion at level 18 and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed+learn-sorcerer-spell/misty-step' };
    const summary = 'Sorcerer level 18 requires 265000 XP. 18 Sorcery Points, 6 cantrips, 20 prepared spells. New prepared spell — misty-step. Draconic Resilience adds 1 extra maximum HP. Dragon Companion. Level 5 spell slots 2 → 3.';
    const source_ids = ['srd-5.2.1:character/level/sorcerer/18', 'srd-5.2.1:character/feature/sorcerer/draconic-sorcery/dragon-companion'];
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 18 : 17, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `sorcerer-${saved ? 18 : 17}-features-isolated-fixture`,
        sorcerer_level_choices: saved ? [] : [{ verb: 'learn-sorcerer-spell', label: 'New prepared spell', count: 1, options: ['misty-step', 'haste'] }],
        progression: { ...fixture.sheet.progression, current_xp: 265000, next_level_xp: saved ? 305000 : 265000 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'sorcerer-17', available: true, targets: [], options: [summary, 'Fixed HP: 4 + Constitution (minimum 1) added to maximum HP.'], costs: [], cost_status: 'fixture-only', source_ids } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.expected_revision).toBe('sorcerer-17');
      confirmations++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'sorcerer', sorcerer_choices: summary, level: 18, choice: 'fixed', die: 4, hp_gain: 7, level_before: 17, level_after: 18, max_hp_before: 121, max_hp_after: 128, source_ids };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Sorcerer level 18 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Sorcerer level 18', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    for (const cancel of [true, false]) {
      await page.getByLabel('Character action').selectOption('advance-level:fixed');
      await expect(preview).toBeDisabled();
      await page.getByLabel('New prepared spell').selectOption('misty-step');
      await preview.click();
      await expect(page.getByText(summary)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (cancel) {
        await page.getByRole('button', { name: 'Cancel advancement' }).click();
        expect(confirmations).toBe(0);
      }
    }
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt');
    await expect(receipt).toContainText('Sorcerer level 17 → 18');
    await expect(receipt).toContainText('Dragon Companion');
    await expect.poll(() => confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
