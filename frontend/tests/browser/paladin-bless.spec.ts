import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Paladin Bless confirms four recipients and restores its receipt at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'paladin-bless', slot_level: 2 };
    const targets = ['hero','one','two','three','four'].map((id,i) => ({ id, label: 'Visible recipient ' + (i + 1) }));
    let saved: unknown, confirms = 0;
    let concentration: { id: string; spell: string; started_at: number; expires_at: number } | undefined;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'paladin-5-features-isolated-fixture', concentration,
        spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [{ id: 'paladin-bless', label: 'Bless',
          known: true, playable: true, prepared: true, components_available: true, components: ['verbal','somatic'], slot_levels: [1,2], source_id: 'bless' }] },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('entry_id')).toBe(intent.entry_id);
      expect(query.get('slot_level')).toBe('2');
      return route.fulfill({ json: {
        intent, rules_version: 'srd-5.2.1', expected_revision: 'bless-fixture', available: true, targets, max_targets: 4,
        costs: [{ resource_id: 'spell-slot-2', amount: 1 }], options: ['Choose up to four known creatures'], source_ids: [], cost_status: 'fixture-only',
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toEqual(targets.slice(0,4).map(target => target.id));
      confirms++;
      concentration = { id: request.action_id, spell: 'bless', started_at: 28800, expires_at: 28860 };
      const reason = 'Paladin Bless saved for four recipients.';
      saved = { action_id: request.action_id, turn_number: 4, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_effect', label: 'Bless', outcome: reason, details: { receipt: { rules_version: 'srd-5.2.1',
          kind: 'spell-cast', reason, after: concentration, time_before: 28800, time_after: 28800, slots_before: 2, slots_after: 1,
          hp_before: 10, hp_after: 10, hit_dice_before: 1, hit_dice_after: 1, source_ids: [],
        } } }],
      };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByLabel('Character action').selectOption('spell-cast:paladin-bless');
    await page.getByRole('combobox', {name: 'Spell slot level'}).selectOption('2');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toBeDisabled();
    for (let i=1; i<=4; i++) await page.getByRole('checkbox', { name: 'Visible recipient ' + i }).check();
    await expect(page.getByRole('checkbox', { name: 'Visible recipient 5' })).toBeDisabled();
    expect(confirms).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved caster effect receipt')).toContainText('Paladin Bless saved for four recipients.');
    expect(confirms).toBe(1);
  });
}
