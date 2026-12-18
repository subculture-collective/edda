import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`isolated Barbarian 19 to 20 cancels and recovers Primal Champion at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let level = 19, confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level, sheet: { ...fixture.sheet, scope: `barbarian-${level}-features-isolated-fixture`, max_hp: { value: level === 19 ? 162 : 211, derivation: [] }, progression: { ...fixture.sheet.progression, current_xp: 355000, next_level_xp: level === 19 ? 355000 : 0 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' }, rules_version: 'srd-5.2.1', expected_revision: 'barbarian-19', available: level === 19, reason: 'Advance once.', targets: [], options: ['Barbarian 19 to 20 (isolated fixture).', 'Primal Champion raises Strength and Constitution by 4, to a maximum of 25.', 'Fixed HP: 7 + Constitution (minimum 1) added to maximum HP.'], costs: [], cost_status: 'fixture-only', source_ids: ['srd-5.2.1:character/feature/barbarian/primal-champion'] } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' });
      confirmations++; level = 20;
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Barbarian level 20 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Barbarian level 20', outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'barbarian', class_level: 20, level: 20, choice: 'fixed', die: 12, hp_gain: 49, level_before: 19, level_after: 20, max_hp_before: 162, max_hp_after: 211, source_ids: ['srd-5.2.1:character/feature/barbarian/primal-champion'] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    await menu.selectOption('advance-level:fixed');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(/Primal Champion raises Strength/)).toBeVisible();
    await page.getByRole('button', { name: 'Cancel advancement' }).click();
    expect(confirmations).toBe(0);
    await menu.selectOption('advance-level:fixed');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText('Barbarian level 19 → 20');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}

for (const width of [1440, 390]) for (const label of ['Fighter', 'Barbarian', 'Bard', 'Sorcerer']) {
  test(`mixed entry into ${label} retries and reloads at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const klass = label.toLowerCase();
    const fighter = klass === 'fighter';
    const bard = klass === 'bard';
    const sorcerer = klass === 'sorcerer';
    const fixed = fighter ? 6 : sorcerer ? 4 : 5;
    const details = sorcerer ? 'Sorcerer cantrips: Fire Bolt, Chill Touch, Acid Splash, Ray of Frost. Prepared spells: Burning Hands, Magic Missile. Sorcerer features are listed without enabling casting.' : fighter ? 'Fighting Style: Archery. Second Wind: 2 uses. Master Greatsword, Flail, Javelin.' : bard ? 'Bard cantrips: True Strike, Vicious Mockery. Prepared level-one spells: Charm Person, Comprehend Languages, Cure Wounds, Healing Word. Bard features: Bardic Inspiration and Spellcasting. Later-class proficiencies: light-armor, perception skill, lute.' : '';
    const source = `srd-5.2.1:content/${klass}/core-traits`;
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', level: 4, sheet: { ...fixture.sheet, scope: 'multiclass-4-isolated-fixture', progression: { ...fixture.sheet.progression, current_xp: 6500, next_level_xp: 6500 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' }, rules_version: 'srd-5.2.1', expected_revision: `${klass}-entry`, available: confirmations === 0, reason: 'Advance once.', targets: [], options: [`Enter ${label} at class level 1 (mixed fixture). ${details}`, `Fixed HP: ${fixed} + Constitution (minimum 1) added to maximum HP.`], costs: [], cost_status: 'fixture-only', source_ids: [source] } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: `${label} level 1 (character level 5) saved. ${details}`, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: `${label} level 1`, outcome: 'advanced', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'advance-level', class: klass, entered: klass, fighter_choices: fighter ? details : '', bard_choices: bard ? details : '', sorcerer_choices: sorcerer ? details : '', class_level: 1, level_before: 4, level_after: 5, choice: 'fixed', die: fixed, hp_gain: fixed + 2, source_ids: [source] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview fixed HP', exact: true });
    await preview.click();
    await expect(page.getByText(`Enter ${label} at class level 1`)).toBeVisible();
    await page.getByRole('button', { name: 'Cancel advancement', exact: true }).click();
    await preview.click();
    await page.getByRole('button', { name: 'Confirm advancement', exact: true }).click();
    await expect(page.getByText('Could not confirm delivery. Retry the same advancement.')).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(`${label} level 1`);
    if (details) await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(details);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
