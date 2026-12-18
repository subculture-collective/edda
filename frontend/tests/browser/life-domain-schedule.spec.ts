import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Life Domain preparation distinguishes an unavailable effect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const sheet = {
      ...fixture.sheet,
      spellcasting: {
        ability: 'wisdom', modifier: { value: 3, derivation: [] },
        spells: [
          { id: 'aid', label: 'Aid', known: true, prepared: true, playable: true,
            components: ['verbal'], components_available: true, slot_levels: [2], source_id: 'srd-5.2.1:content/spells/aid' },
          { id: 'bless', label: 'Bless', known: true, prepared: true, playable: false,
            components: ['verbal'], components_available: false, slot_levels: [], source_id: 'srd-5.2.1:content/spells/bless' },
        ],
      },
    };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({
      json: { ...character(), rules_version: 'srd-5.2.1', sheet },
    }));
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText(/Bless · Known · Prepared.*Effect unavailable/)).toBeVisible();
    await expect(page.locator('option[value="spell-cast:aid"]')).toHaveCount(1);
    await expect(page.locator('option[value="spell-cast:bless"]')).toHaveCount(0);
  });
}
