import { test, expect, signIn } from './fixtures';

for (const width of [390, 1440]) {
  test(`Acolyte size is optional and explicit at ${width}`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 1000 });
    const requests: Record<string, unknown>[] = [];
    await page.route('**/campaigns/start/world', route => {
      requests.push(route.request().postDataJSON());
      return route.fulfill({ status: 500, json: { error: 'Fixture generation failed' } });
    });
 await signIn(page);await page.goto('/new');
 await page.getByRole('button',{name:/Campaign interview/}).click();
 await page.getByRole('button',{name:'Continue',exact:true}).click();
 await page.getByLabel('Your campaign notes').fill('A hopeful frontier');
 await page.getByRole('button',{name:'Send reply'}).click();
 await page.getByRole('button',{name:/Supported SRD slice/}).click();
 await page.getByRole('button',{name:'Continue',exact:true}).click();
 await expect(page.getByRole('button',{name:/Character interview/})).toBeVisible();
 await page.getByRole('button',{name:/Guided character build/}).click();
 await page.getByRole('button',{name:'Continue',exact:true}).click();
 await page.getByLabel('Character name').fill('Mira');
 await page.getByLabel('Race',{exact:true}).selectOption('Human');
 await page.getByLabel('Class',{exact:true}).selectOption('Cleric');
 await page.getByLabel('Background',{exact:true}).selectOption('Acolyte');
 await page.getByLabel('Alignment',{exact:true}).selectOption('Lawful Good');
 await page.getByRole('button',{name:'Continue to confirmation'}).click();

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
