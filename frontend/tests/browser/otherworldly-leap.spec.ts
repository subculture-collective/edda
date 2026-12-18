import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Otherworldly Leap offers only the caster and recovers confirmation at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'jump:otherworldly-leap' };
    const spells = [{ id: 'jump', label: 'Jump', known: true, prepared: false, playable: true, components: ['verbal', 'somatic', 'material'],
      choice_required: true, choices: [{ id: 'otherworldly-leap', label: 'Otherworldly Leap: self, no slot', slotless: true }],
      components_available: true, slot_levels: [], source_id: 'srd-5.2.1:content/spells/jump' }];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({
      json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet,
        spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells },
      } },
    }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe(intent.entry_id);
      expect(params.get('slot_level')).toBeNull();
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'leap-1', available: true,
        targets: [{ id: 'hero', label: 'Mira (self)' }], options: ['Otherworldly Leap: cast Jump on yourself without a slot.'],
        costs: [{ resource_id: 'bonus-action', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_id).toBe('hero');
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      const reason = 'Jump (Otherworldly Leap; no spell slot).';
      saved = { action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: 'Jump', outcome: reason, details: { receipt: {
          rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'jump', label: 'Jump', choice: 'otherworldly-leap',
          slot_level: 1, slots_before: 0, slots_after: 0, time_before: 28800, time_after: 28800, results: [], reason, source_ids: [],
        } } }],
      };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByLabel('Character action').selectOption('spell-cast:jump');
    await expect(page.getByLabel('Spell option')).toHaveValue('otherworldly-leap');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await preview.click();
    await expect(page.getByText('Otherworldly Leap: cast Jump on yourself without a slot.')).toBeVisible();
    // Leaving the selected action dismisses its unconfirmed preview.
    await page.getByLabel('Character action').selectOption('combat-end-turn');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    expect(confirmations).toBe(0);
    await page.getByLabel('Character action').selectOption('spell-cast:jump');
    await preview.click();
    await page.getByLabel("Spell target").selectOption("hero");
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('no spell slot');
    expect(confirmations).toBe(1);
  });
}
