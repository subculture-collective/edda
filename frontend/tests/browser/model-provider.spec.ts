import { test, expect, signIn } from './fixtures';

// Fake key only.
const fakeKey = 'sk-or-fake-browser-key-5150';
const providers = ['claude', 'openrouter', 'openai'];
const missing = { owner: false, ready: false, can_save: true, providers, saved: null };

async function noHorizontalScroll(page: import('@playwright/test').Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
}

for (const width of [1440, 390]) {
  test(`an account without a provider is sent to settings, saves a key and sees only its hint at ${width}`, async ({ page, game }, testInfo) => {
    await page.setViewportSize({ width, height: width === 1440 ? 1000 : 844 });
    let status: unknown = missing;
    const saves: unknown[] = [];
    await page.route('**/api/v1/me/llm-provider', async route => {
      if (route.request().method() === 'PUT') {
        const body = route.request().postDataJSON();
        saves.push(body);
        status = { ...missing, ready: true, saved: { provider: body.provider, model: 'openai/gpt-4o-mini', key_hint: body.api_key.slice(-4), updated_at: '2026-01-01T12:00:00Z' } };
      }
      await route.fulfill({ json: status });
    });
    await signIn(page);

    const notice = page.getByRole('status', { name: 'Model provider required' });
    await expect(notice).toContainText('Connect a model provider');
    await noHorizontalScroll(page);
    await notice.getByRole('link', { name: 'Connect a provider' }).click();

    await expect(page.getByRole('heading', { name: 'Model provider', exact: true })).toBeVisible();
    await page.getByRole('combobox', { name: 'Provider' }).selectOption('openrouter');
    await page.getByLabel('API key', { exact: true }).fill(fakeKey);
    await expect(page.getByLabel('API key', { exact: true })).toHaveAttribute('type', 'password');
    await page.getByRole('button', { name: 'Save key' }).click();

    await expect(page.getByText('Ends in 5150')).toBeVisible();
    await expect(page.getByLabel('API key', { exact: true })).toHaveValue('');
    expect(saves).toEqual([{ provider: 'openrouter', api_key: fakeKey }]);
    expect(await page.content()).not.toContain(fakeKey);
    await noHorizontalScroll(page);
    await page.screenshot({ path: testInfo.outputPath('settings-saved.png'), fullPage: true });

    await page.getByRole('link', { name: 'Campaigns' }).click();
    await expect(page.getByRole('heading', { name: 'Campaigns', exact: true })).toBeVisible();
    await expect(notice).toHaveCount(0);
    expect(game.requests.filter(r => r.includes('/campaigns/start'))).toEqual([]);
  });

  test(`play shows the provider prompt without breaking the layout at ${width}`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: width === 1440 ? 1000 : 844 });
    await page.route('**/api/v1/me/llm-provider', route => route.fulfill({ json: missing }));
    await signIn(page);
    await page.goto('/play/alpha');
    await expect(page.getByRole('status', { name: 'Model provider required' })).toBeVisible();
    await expect(page.getByLabel('Your move')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Send action' })).toBeInViewport();
    await noHorizontalScroll(page);
    expect(game.actions).toEqual([]);
  });
}

test('the user menu links to the model provider settings', async ({ page, game }) => {
  await signIn(page);
  await expect.poll(() => game.requests).toContain('GET /me/llm-provider');
  await page.getByRole('button', { name: /Fixture Player|^F$/ }).click();
  await page.getByRole('link', { name: 'Model provider' }).click();
  await expect(page.getByText('Ends in 4242')).toBeVisible();
});
