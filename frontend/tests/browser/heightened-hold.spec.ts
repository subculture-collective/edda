import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Heightened Hold selects one foe to weaken and recovers its cast at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'hold-person+heightened-spell=second', slot_level: 2 };
    let saved: unknown;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [
        { id: 'metamagic-options', label: 'Metamagic options: heightened-spell', playable: false, source_id: 'sorcerer' },
      ], spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [
        { playable: true, id: 'hold-person', label: 'Hold Person', known: true, prepared: true, components: ['verbal', 'somatic'], components_available: true, slot_levels: [2, 3], source_id: 'spell' },
      ] } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      const entry_id = query.get('entry_id');
      expect(query.get('slot_level')).toBe('2');
      expect([intent.entry_id, 'hold-person+heightened-spell']).toContain(entry_id);
      if (entry_id !== intent.entry_id) return route.fulfill({ json: {
        ...startingEquipmentPreview(), intent, available: false, reason: 'Heightened Spell names one offered Hold creature.',
        targets: [{ id: 'first', label: 'First creature' }, { id: 'second', label: 'Second creature' }],
      } });
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, available: true, max_targets: 2,
        targets: [{ id: 'first', label: 'First creature' }, { id: 'second', label: 'Second creature' }, { id: 'third', label: 'Third creature' }],
        options: ['Heightened Spell costs 2 Sorcery Points.'],
        costs: [{ resource_id: 'sorcery-points', amount: 2 }, { resource_id: 'spell-slot-2', amount: 1 }] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toEqual(['second', 'first']);
      expect(request.target_id).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Heightened cast saved.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const ctl = page.getByRole('region', { name: 'Metamagic casting', exact: true });
    await ctl.getByRole('combobox', { name: 'Metamagic spell', exact: true }).selectOption('hold-person');
    await ctl.getByRole('combobox', { name: 'Metamagic option', exact: true }).selectOption('heightened-spell');
    const stage = async () => {
      await ctl.getByRole('button', { name: 'Preview Metamagic cast' }).click();
      await ctl.getByRole('radio', { name: 'Second creature' }).check();
      await ctl.getByRole('button', { name: 'Preview heightened cast' }).click();
      await expect(ctl.getByText('Heightened Spell costs 2 Sorcery Points.')).toBeVisible();
    };
    await stage();
    await ctl.getByRole('button', { name: 'Cancel Metamagic cast' }).click();
    expect(confirmations).toBe(0);
    await stage();
    await ctl.getByRole('checkbox', { name: 'First creature' }).check();
    await expect(ctl.getByRole('checkbox', { name: 'Second creature' })).toBeChecked();
    await expect(ctl.getByRole('checkbox', { name: 'Third creature' })).toBeDisabled();
    await ctl.getByRole('button', { name: 'Confirm Metamagic cast' }).click();
    await expect(ctl.getByRole('button', { name: 'Retry Metamagic cast' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(ctl.getByRole('region', { name: 'Saved Metamagic cast' })).toContainText('Heightened cast saved.');
    expect(confirmations).toBe(1);
  });
}
