import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Extended Spell previews duration, cancels and recovers its cast at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'fog-cloud+extended-spell', slot_level: 1 };
    let entitled = false;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: entitled ? [
        { id: 'metamagic-options', label: 'Metamagic options: extended-spell', playable: false, source_id: 'sorcerer' },
      ] : [], spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [
        { playable: true, id: 'fog-cloud', label: 'Fog Cloud', known: true, prepared: true, components: ['verbal', 'somatic', 'material'], components_available: false, slot_levels: [1], source_id: 'spell' },
      ] } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const q = new URL(route.request().url()).searchParams;
      expect(q.get('kind')).toBe(intent.kind);
      expect(q.get('entry_id')).toBe(intent.entry_id);
      expect(q.get('slot_level')).toBe("1");
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, max_targets: 1, options: ['Extended Spell: concentrate for up to 2 hours with Advantage on maintenance saves.'], targets: [
        { id: 'foe', label: 'Fog cloud at the ruled spot' }, { id: 'blocked', label: 'Blocked fog cloud spot', unavailable_reason: 'Out of range' },
      ], costs: [{ resource_id: 'sorcery-points', amount: 1 }] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      expect(request.target_id).toBe('foe');
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Extended Fog Cloud cast.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await expect(page.getByRole('region', { name: 'Metamagic casting', exact: true })).toHaveCount(0);
    entitled = true;
    await page.reload();
    await tab.click();
    const ctl = page.getByRole('region', { name: 'Metamagic casting', exact: true });
    await ctl.getByRole('combobox', { name: 'Metamagic spell', exact: true }).selectOption('fog-cloud');
    await ctl.getByRole('combobox', { name: 'Metamagic option', exact: true }).selectOption('extended-spell');
    const prepare = ctl.getByRole('button', { name: 'Preview Metamagic cast' });
    await prepare.click();
    await expect(ctl.getByText('Extended Spell: concentrate for up to 2 hours with Advantage on maintenance saves.')).toBeVisible();
    await expect(ctl.getByRole('radio', { name: /Blocked fog cloud/ })).toBeDisabled();
    const confirm = ctl.getByRole('button', { name: 'Confirm Metamagic cast' });
    await expect(confirm).toBeDisabled();
    await ctl.getByRole('button', { name: 'Cancel Metamagic cast' }).click();
    expect(confirmations).toBe(0);
    await prepare.click();
    await ctl.getByRole('radio', { name: 'Fog cloud at the ruled spot', exact: true }).check();
    await confirm.click();
    await expect(ctl.getByRole('button', { name: 'Retry Metamagic cast' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(ctl.getByRole('region', { name: 'Saved Metamagic cast' })).toContainText('Extended Fog Cloud cast.');
    expect(confirmations).toBe(1);
  });
}
