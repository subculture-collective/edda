import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Apotheosis waives one explicit option and recovers its cast at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'burning-hands+careful-spell=ally+free-heightened-spell=other', slot_level: 1 };
    let saved: unknown;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [
        ...['metamagic-options','sorcery-incarnate','innate-sorcery-active','arcane-apotheosis'].map(id => ({ id, label: id, playable: true, source_id: 'sorcerer' })),
      ], spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [
        { playable: true, id: 'burning-hands', label: 'Burning Hands', known: true, prepared: true, components: ['verbal', 'somatic'], components_available: true, slot_levels: [1], source_id: 'spell' },
      ] } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      const entry_id = query.get('entry_id');
      expect(query.get('slot_level')).toBe('1');
      expect(['burning-hands+careful-spell+free-heightened-spell', intent.entry_id]).toContain(entry_id);
      const available = entry_id === intent.entry_id;
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent: { ...intent, entry_id },
        available, reason: available ? '' : 'Choose visible creatures.',
        ...(!available && { careful_recipients: { limit: 1, targets: [{ id: 'ally', label: 'Visible ally' }, { id: 'other', label: 'Visible foe' }] } }),
        targets: [{ id: 'hero', label: 'Ruled area' }], options: ['Careful (1) plus Heightened (0): 1 Sorcery Point.'],
        costs: [{ resource_id: 'sorcery-points', amount: 1 }] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_id).toBe('hero');
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Apotheosis cast saved.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const ctl = page.getByRole('region', { name: 'Metamagic casting', exact: true });
    await ctl.getByRole('combobox', { name: 'Metamagic spell', exact: true }).selectOption('burning-hands');
    await ctl.getByRole('combobox', { name: 'Metamagic option', exact: true }).selectOption('careful-heightened');
    await ctl.getByRole('combobox', { name: 'Arcane Apotheosis waiver' }).selectOption('heightened-spell');
    const stage = async () => {
      await ctl.getByRole('button', { name: 'Preview Metamagic cast' }).click();
      await expect(ctl.getByRole('button', { name: 'Confirm Metamagic cast' })).toHaveCount(0);
      await ctl.getByRole('checkbox', { name: 'Visible ally' }).check();
      await expect(ctl.getByRole('checkbox', { name: 'Visible foe' })).toBeDisabled();
      await ctl.getByRole('combobox', { name: 'Heightened creature' }).selectOption('other');
      await ctl.getByRole('button', { name: 'Preview protected cast' }).click();
      await expect(ctl.getByText(/1 Sorcery Point/)).toBeVisible();
    };
    await stage();
    await ctl.getByRole('button', { name: 'Cancel Metamagic cast' }).click();
    expect(confirmations).toBe(0);
    await stage();
    await ctl.getByRole('radio', { name: 'Ruled area', exact: true }).check();
    await ctl.getByRole('button', { name: 'Confirm Metamagic cast' }).click();
    await expect(ctl.getByRole('button', { name: 'Retry Metamagic cast' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(ctl.getByRole('region', { name: 'Saved Metamagic cast' })).toContainText('Apotheosis cast saved.');
    expect(confirmations).toBe(1);
  });
}
