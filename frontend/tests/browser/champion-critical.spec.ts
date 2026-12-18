import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import sheet from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const [width, level, unarmed] of [[390,15,true],[1440,3,false]] as const) {
  test(`Champion physical critical reconnects at ${width}px`, async ({page, game}) => {
    const kind = unarmed ? 'combat-unarmed-strike' : 'martial-attack';
    const entry = unarmed ? 'damage' : 'dagger';
    const threshold = level === 15 ? 18 : 19;
    const source = level === 15 ? 'Superior Critical' : 'Improved Critical';
    const outcome = `${source}: natural ${threshold}, critical hit with ${unarmed ? 'an Unarmed Strike' : 'a Dagger'}.`;
    await page.setViewportSize({ width, height: 844 });
    let posts = 0;
    let saved: unknown;
    let recovered = 0;
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [{ id: 'dagger', campaign_id: 'alpha', description: 'Fixture weapon', rarity: 'common', name: 'Dagger', item_type: 'weapon', quantity: 1, equipped: true, properties: { srd521_id: 'dagger' } }] }));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), level, rules_version: 'srd-5.2.1', sheet: { ...sheet.sheet, scope: `fighter-${level}-creation-choices-isolated-fixture`, capabilities: [{ id: level === 15 ? 'superior-critical' : 'improved-critical', label: source, playable: true }] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const available = params.get('kind') === kind;
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: params.get('kind'), entry_id: params.get('entry_id') }, rules_version: 'srd-5.2.1', expected_revision: 'champion-attack', available, targets: available ? [{ id: 'foe', label: 'Known foe' }] : [], options: available ? [`${source}: natural ${threshold}–20.`] : [], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => { if (saved) recovered++; return route.fulfill({ json: saved ? { result: saved } : null }); });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req=route.request().postDataJSON();
      expect(req.intent).toMatchObject({ kind, entry_id: entry });
      expect(req.target_id).toBe('foe');
      posts++;
      saved={ action_id:req.action_id, narrative:outcome, turn_number:4, combat_active:true, resolution_events:[], state_changes:[] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    const actions = page.getByLabel('Character action');
    const preview = page.getByRole('button',{name:'Preview action',exact:true});
    await actions.selectOption(`${kind}:${entry}`);
    await preview.click();
    await expect(page.getByRole('status').filter({hasText:`natural ${threshold}–20`})).toBeVisible();
    await actions.selectOption('');
    expect(posts).toBe(0);
    await actions.selectOption(`${kind}:${entry}`);
    await preview.click();
    await page.getByRole('combobox',{name:'Attack target',exact:true}).selectOption('foe');
    await page.getByRole('button',{name:'Confirm action',exact:true}).press('Enter');
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect.poll(()=>recovered).toBeGreaterThan(0);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
