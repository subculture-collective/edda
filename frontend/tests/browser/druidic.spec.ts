import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`keeps Druidic discovery private and recovers the receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let commits = 0;
    let receipt: Record<string, unknown> | null = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), status: 'active', rules_version: 'srd-5.2.1', sheet: fixture.sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/druidic**', route => {
      const request = route.request();
      if (request.method() === 'GET') {
        const url = new URL(request.url());
        return route.fulfill({ json: url.searchParams.get('action_id') ? receipt : { revision: 'scene', knows_druidic: false } });
      }
      const body = request.postDataJSON();
      expect(body.kind).toBe('search');
      expect(body.expected_revision).toBe('scene');
      expect(body.text).toBeUndefined();
      commits++;
      receipt = { action_id: body.action_id, presence: true, written: false, check: { total: 15 } };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'Preview an Investigation search' }).click();
    await page.getByRole('button', { name: 'Cancel Druidic action' }).click();
    expect(commits).toBe(0);
    await expect(page.getByLabel('Druidic message')).toHaveCount(0);
    await page.getByRole('button', { name: 'Preview an Investigation search' }).click();
    await page.getByRole('button', { name: 'Confirm Druidic action' }).click();
    await expect(page.getByLabel('Saved Druidic receipt')).toContainText('You spot Druidic writing.');
    expect(game.actions).toEqual([]);
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved Druidic receipt')).toContainText('Intelligence (Investigation): 15');
    expect(commits).toBe(1);
  });
}
