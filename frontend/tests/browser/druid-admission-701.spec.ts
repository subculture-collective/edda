import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const fitsWidth = (page: import('@playwright/test').Page) => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
for (const width of [1440, 390]) {
  test(`confirms isolated Druid equipment and Primal Order at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const caster = 'Druid';
    const klass = 'druid';
    const features = 'Druidic, Magician';
    const gold = width === 390 ? 9 : 50;
    const choice = width === 390 ? 'a' : 'b';
    const choices = [
      { kind: 'starting-equipment', entry_id: 'a', label: "Package A: Leather Armor, Shield, Sickle, Druidic Focus (Quarterstaff), Explorer's Pack, Herbalism Kit, 9 GP. Primal Order: magician" },
      { kind: 'starting-equipment', entry_id: 'b', label: "Package B: 50 GP. Primal Order: magician" },
    ];
    const previews: Record<string, string>[] = [];
    let taken = false;
    const source_ids = [`srd-5.2.1:character/choice/${klass}/starting-equipment`];
    const reason = `${caster} level 1 admission confirmed with a d8 Hit Die, ${features} and Spellcasting.`;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `${klass}-1-${taken ? 'features' : 'creation-choices'}-isolated-fixture`, class_label: caster, capabilities: [], ...(taken ? {} : { creation_choices: choices }) } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent: { actor_id: 'hero', kind: 'starting-equipment', entry_id: choice }, source_ids, options: [`Confirm ${caster} level 1 with ${features} and Spellcasting.`, choices[choice === 'a' ? 0 : 1].label] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      taken = true;
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'starting-equipment', entry_id: choice });
      confirmations++;
      saved = {
        action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_creation_choice', label: 'Creation choice', outcome: `${caster} starting equipment package ${choice.toUpperCase()}`,
          details: { receipt: {
            rules_version: 'srd-5.2.1', kind: 'starting-equipment', class: klass, class_level: 1, choice,
            name: `${caster} starting equipment package ${choice.toUpperCase()}`, reason, source_ids, gold_pieces: gold,
            items: choice === 'a' ? [{id:'druidic-focus-quarterstaff', name:'Druidic Focus (Quarterstaff)', item_type:'weapon', quantity:1}] : [],
          } },
        }],
      };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const actions = page.getByLabel('Character action');
    await actions.selectOption('starting-equipment:' + choice);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect.poll(() => previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'starting-equipment', entry_id: choice });
    await expect(page.getByRole('status')).toContainText(`${caster} level 1 with ${features} and Spellcasting`);
    await expect(page.getByRole('status')).toContainText('Primal Order: magician');
    await actions.selectOption('');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    await actions.selectOption('starting-equipment:' + choice);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = page.getByRole('region', { name: 'Saved creation choice receipt' });
    await expect(receipt).toContainText(reason);
    if (choice === 'a') await expect(receipt).toContainText('Druidic Focus (Quarterstaff)');
    await expect(receipt).toContainText(`${gold} GP`);
    await expect(page.getByLabel('Character action').locator('option[value="starting-equipment:a"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(await fitsWidth(page)).toBe(true);
    expect(game.actions).toEqual([]);
  });

}
