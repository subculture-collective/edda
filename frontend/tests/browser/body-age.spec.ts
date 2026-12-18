import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`records an immutable body age and reconnects at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let commits = 0;
    let elapsed = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [{ id: 'archdruid', label: 'Archdruid', source_id: 'druid', playable: true }] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/body-age**', route => {
      const request = route.request();
      if (request.method() === 'GET') {
        return route.fulfill({ json: { expected_revision: 'clock', campaign_second: 24601 + elapsed * 360 * 86400, ...(commits ? { projection: { actual_years: 72 + elapsed, body_years: 68 + elapsed / 10, elapsed_years: elapsed, days_per_year: 360 } } : {}) } });
      }
      const body = request.postDataJSON();
      expect(body).toMatchObject({ expected_revision: 'clock', actual_years: 72, body_years: 68, days_per_year: 360 });
      expect(body.at).toBeUndefined();
      commits++;
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Actual age in years').fill('72');
    await page.getByLabel('Bodily age in years').fill('68');
    await page.getByLabel('Days per campaign year').fill('360');
    await page.getByRole('button', { name: 'Preview body age baseline' }).click();
    await page.getByRole('button', { name: 'Cancel body age baseline' }).click();
    expect(commits).toBe(0);
    await page.getByRole('button', { name: 'Preview body age baseline' }).click();
    await page.getByRole('button', { name: 'Confirm body age baseline' }).click();
    await expect(page.getByLabel('Saved body age')).toContainText('Actual age: 72 years. Bodily age: 68 years.');
    expect(game.actions).toEqual([]);
    elapsed = 10;
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved body age')).toContainText('Actual age: 82 years. Bodily age: 69 years.');
    expect(commits).toBe(1);
  });
}
