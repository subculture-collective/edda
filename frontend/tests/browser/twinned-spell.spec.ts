import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Twinned Spell selects two creatures and recovers its cast at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'hold-person+twinned-spell', slot_level: 2 };
    let saved: unknown;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [
        { id: 'metamagic-options', label: 'Metamagic options: twinned-spell', playable: false, source_id: 'sorcerer' },
      ], spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [
        { playable: true, id: 'hold-person', label: 'Hold Person', known: true, prepared: true, components: ['verbal', 'somatic'], components_available: true, slot_levels: [2, 3], source_id: 'spell' },
      ] } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      const entry_id = query.get('entry_id');
      expect(query.get('slot_level')).toBe('2');
      expect(entry_id).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, available: true, max_targets: 2,
        targets: [{ id: 'first', label: 'First creature' }, { id: 'second', label: 'Second creature' }, { id: 'third', label: 'Third creature' }],
        options: ['Twinned Spell: effective level 3; spend only the level 2 slot.'],
        costs: [{ resource_id: 'sorcery-points', amount: 1 }, { resource_id: 'spell-slot-2', amount: 1 }] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toEqual(['first', 'second']);
      expect(request.target_id).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Twinned cast saved.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const ctl = page.getByRole('region', { name: 'Metamagic casting', exact: true });
    await ctl.getByRole('combobox', { name: 'Metamagic spell', exact: true }).selectOption('hold-person');
    await ctl.getByRole('combobox', { name: 'Metamagic option', exact: true }).selectOption('twinned-spell');
    const stage = async () => {
      await ctl.getByRole('button', { name: 'Preview Metamagic cast' }).click();
      await expect(ctl.getByText('Twinned Spell: effective level 3; spend only the level 2 slot.')).toBeVisible();
    };
    await stage();
    await ctl.getByRole('button', { name: 'Cancel Metamagic cast' }).click();
    expect(confirmations).toBe(0);
    await stage();
    await ctl.getByRole('checkbox', { name: 'First creature' }).check();
    await ctl.getByRole('checkbox', { name: 'Second creature' }).check();
    await expect(ctl.getByRole('checkbox', { name: 'Third creature' })).toBeDisabled();
    await ctl.getByRole('button', { name: 'Confirm Metamagic cast' }).click();
    await expect(ctl.getByRole('button', { name: 'Retry Metamagic cast' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(ctl.getByRole('region', { name: 'Saved Metamagic cast' })).toContainText('Twinned cast saved.');
    expect(confirmations).toBe(1);
  });
}
