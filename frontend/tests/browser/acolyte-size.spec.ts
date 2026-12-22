import { test, expect, signIn } from './fixtures';
import { reachInterviewedCleric } from './creation';

for (const width of [390, 1440]) {
  test(`Acolyte size is optional and explicit at ${width}`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 1000 });
    const requests: Record<string, unknown>[] = [];
    await page.route('**/campaigns/start/world', route => {
      requests.push(route.request().postDataJSON());
      return route.fulfill({ status: 500, json: { error: 'Fixture generation failed' } });
    });
    await signIn(page);
    await reachInterviewedCleric(page);

    const size = page.getByLabel('Human size (optional)');
    await expect(size).toHaveValue('');
    const begin = page.getByRole('button', { name: 'Begin adventure' });
    for (const selection of ['', 'small', 'medium', '']) {
      await size.selectOption(selection);
      await begin.click();
      await expect(page.getByText(/Fixture generation failed/)).toBeVisible();
      await expect(size).toHaveValue(selection);
    }
    expect(requests.map(r => r.human_size)).toEqual([undefined, 'small', 'medium', undefined]);
    expect(game.actions).toEqual([]);
    expect(requests.every(r => !('human_size' in (r.character_profile as object)))).toBe(true);
  });
}
