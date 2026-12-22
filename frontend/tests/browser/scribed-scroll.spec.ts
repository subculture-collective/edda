import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const path = '**/api/v1/campaigns/alpha';
const scribe = (spell: string) => ({ spell, class: 'cleric', character_level: 5, save_dc: 14, attack_bonus: 6 });
const scroll = (id: string, name: string, spell: string, level: number, quantity: number) => ({
  id, name: `Spell Scroll (${name})`, item_type: 'consumable', rarity: 'common', description: '', campaign_id: 'alpha', player_character_id: 'hero', quantity, equipped: false,
  properties: { srd521_id: 'spell-scroll', srd521_scroll: { spell, level }, srd521_scroll_scribe: scribe(spell) },
});

for (const width of [1440, 390]) {
  test(`reads a scribed Sacred Flame scroll and shows a scribed Sanctuary scroll's values at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const requests: Record<string, unknown>[] = [];
    let saved: unknown = null;
    await page.route(path + '/character/inventory', route => route.fulfill({ json: [
      scroll('flame', 'Sacred Flame', 'sacred-flame', 0, requests.length ? 0 : 1), scroll('ward', 'Sanctuary', 'sanctuary', 1, 1),
    ] }));
    await page.route(path + '/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, resources: [], capabilities: [] } } }));
    await page.route(path + '/character/action-preview?*', route => {
      const query = Object.fromEntries(new URL(route.request().url()).searchParams);
      expect(query).toEqual({ actor_id: 'hero', kind: 'item-use', entry_id: expect.stringMatching(/^(flame|ward)$/) });
      const flame = query.entry_id === 'flame';
      return route.fulfill({ json: {
        intent: query, rules_version: 'srd-5.2.1', cost_status: 'fixture-only', costs: [],
        ...(flame ? { available: true, expected_revision: 'flame-scroll-v1:x', targets: [{ id: 'ghoul', label: 'Ghoul' }],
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

    await action.selectOption({ label: 'Read Spell Scroll (Sacred Flame) (select creature)' });
    await preview();
    await expect(page.getByText('a failure deals 2d8 Radiant damage')).toBeVisible();
    await expect(confirm).toBeDisabled();
    await page.getByRole('button', { name: 'Cancel preview', exact: true }).click();
    expect(requests).toEqual([]);
    await preview();
    await page.getByLabel('Spell target').selectOption('ghoul');
    await confirm.click();
    // The reply was lost: a reload finds the saved result and sends nothing again.
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await openSheet();
    await expect(action).toBeVisible();
    await expect(action.locator('option', { hasText: 'Sacred Flame' })).toHaveCount(0);
    expect(requests).toEqual([{ action_id: expect.stringMatching(/^[0-9a-f-]{36}$/), expected_revision: 'flame-scroll-v1:x', intent: { actor_id: 'hero', kind: 'item-use', entry_id: 'flame' }, target_id: 'ghoul' }]);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
