import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const path = '**/api/v1/campaigns/alpha';
const recipe = 'srd-5.2.1:content/items/spell-scroll/variant/cantrip';
const project = 'c597d701-a96d-43be-a6bc-cc3df72aa075';
const item = 'ad0722a3-a056-4943-b668-ad56ac595ae3';
const title = 'Spell Scroll (Eldritch Blast)';
const coins = (gp: number) => ({ pp: 0, gp, ep: 0, sp: 0, cp: 0 });
const start = { actor_id: 'hero', kind: 'craft-start', entry_id: recipe, coins: { paid: coins(15), change: coins(0), received: coins(0) } };
const work = { actor_id: 'hero', kind: 'craft-workday', entry_id: project, craft: { day: 5, hours: 8 } };

for (const width of [390, 1440]) {
  test(`a named Eldritch Blast scroll can be scribed, not activated, at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let eligible = false;
    let stage = 0;
    const actionIDs: string[] = [];
    let saved: unknown;
    await page.route(path + '/character', route => route.fulfill({ json: {
      ...character(), hp: 10, max_hp: 10, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, scope: 'warlock-1-features-isolated-fixture', capabilities: [],
        economy: { purse: { coins: coins(stage ? 85 : 100), value_cp: stage ? 8500 : 10000, count: stage ? 85 : 100, weight_pounds_numerator: 2, weight_pounds_denominator: 1 } },
        ...(eligible ? { crafting: { day: 5, assistants: [], options: [{ product: recipe, name: title, cost_cp: 1500, days: 1 }],
          projects: stage ? [{ id: project, name: title, procedure: 'eldritch-blast-scribing', required_days: 1,
            participants: ['Mira'], started_day: 5, workdays: stage === 2 ? [5] : [], completed: stage === 2 }] : [],
        } } : {}),
      },
    } }));
    await page.route(path + '/character/inventory', route => route.fulfill({ json: stage < 2 ? [] : [{
      id: item, campaign_id: 'alpha', player_character_id: 'hero', name: title, description: '', rarity: 'common',
      item_type: 'consumable', equipped: false, quantity: 1,
      properties: { srd521_item: recipe, srd521_scribed_cantrip: { spell: 'eldritch-blast', class: 'warlock', character_level: 1, save_dc: 13, attack_bonus: 5 } },
    }] }));
    await page.route(path + '/character/action-preview?*', route => {
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      expect(params).toEqual(stage === 0
        ? { actor_id: 'hero', kind: 'craft-start', entry_id: recipe, paid: '15gp' }
        : { actor_id: 'hero', kind: 'craft-workday', entry_id: project, day: '5', hours: '8' });
      return route.fulfill({ json: { intent: stage === 0 ? start : work, available: true, expected_revision: 'craft-fixture:' + stage,
        rules_version: 'srd-5.2.1', targets: [], costs: [], source_ids: [recipe], cost_status: stage === 0 ? 'coins' : 'none',
        options: [stage === 0 ? title + ': pay 15 GP once, now. Nothing is refunded, and no item exists until the last workday.'
          : 'Record 8 hours on campaign day 5 for Mira. The campaign clock does not advance.'],
      } });
    });
    await page.route(path + '/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(path + '/action/confirm', route => {
      expect(route.request().headers().authorization).toBe('Bearer fixture-token');
      const request = route.request().postDataJSON();
      expect(request).toEqual({ action_id: expect.stringMatching(/^[0-9a-f-]{36}$/), expected_revision: 'craft-fixture:' + stage, intent: stage === 0 ? start : work });
      actionIDs.push(request.action_id);
      stage++;
      saved = { action_id: request.action_id, narrative: stage === 1 ? 'Mira began ' + title : 'Mira completed ' + title,
        turn_number: stage + 2, combat_active: false, state_changes: [], resolution_events: [] };
      return route.fulfill({ json: saved });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const openCharacter = () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    const actions = page.getByLabel('Character action');
    const crafting = page.getByRole('region', { name: 'Crafting', exact: true });
    const option = actions.locator('option').filter({ hasText: title });
    const preview = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await openCharacter();
    await expect(actions).toBeVisible();
    await expect(option).toHaveCount(0);
    eligible = true;
    await page.reload();
    await openCharacter();
    await expect(crafting).toContainText('Make ' + title + ' · 15 GP · 1 workday');
    await actions.selectOption('craft-start:' + recipe);
    await expect(page.getByRole('group', { name: 'Assistants (optional)' })).toHaveCount(0);
    await page.getByRole('textbox', { name: 'Coins you hand over: GP', exact: true }).fill('15');
    await preview();
    await expect(page.getByRole('status')).toContainText('pay 15 GP once, now');
    expect(actionIDs).toHaveLength(0);
    await confirm.click();
    await expect(crafting).toContainText(title + ': 0 of 1 workdays recorded');
    await actions.selectOption('craft-workday:' + project);
    await expect(page.getByRole('textbox', { name: 'Campaign day worked (8 hours)', exact: true })).toHaveValue('5');
    await preview();
    await expect(page.getByRole('status')).toContainText('Record 8 hours on campaign day 5');
    await confirm.click();
    await expect(crafting).toContainText(title + ': complete.');
    expect(new Set(actionIDs).size).toBe(2);
    expect(game.actions).toEqual([]);
    // The only scroll-named choice is the recipe; no read/use entry was added.
    await expect(option).toHaveCount(1);
    await expect(option).toHaveAttribute('value', 'craft-start:' + recipe);
    const inventory = page.getByRole('region', { name: 'Inventory', exact: true });
    await expect(inventory.getByRole('heading', { name: title, exact: true })).toBeVisible();
    await expect(inventory.getByRole('button', { name: /read|activate|use/i })).toHaveCount(0);
  });
}
