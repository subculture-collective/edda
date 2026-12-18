import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`recovers a private Beast conversation at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let writes = 0;
    let receipt: Record<string, unknown> | null = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [{ id: 'speak-with-animals', label: 'Speak with Animals', source_id: 'spell', playable: true }] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/beast-speech**', route => {
      if (route.request().method() === 'GET') {
        const url = new URL(route.request().url());
        return route.fulfill({ json: url.searchParams.has('action_id') ? receipt : [{ target_id: 'wolf', name: 'Known wolf', expected_revision: 'speech', influence: { 'animal-handling': 'Coax it to share what it saw' } }] });
      }
      const body = route.request().postDataJSON();
      expect(body).toMatchObject({ expected_revision: 'speech', target_id: 'wolf', skill: 'animal-handling' });
      writes++;
      receipt = { action_id: body.action_id, response: 'hesitant-success', perceptions: ['Deer crossed the creek.'], check: { total: 18 } };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('combobox', { name: 'Beast', exact: true }).selectOption('wolf');
    await page.getByRole('combobox', { name: 'Beast conversation', exact: true }).selectOption('animal-handling');
    await page.getByRole('button', { name: 'Preview Beast conversation' }).click();
    await expect(page.getByText('Deer crossed the creek.')).toHaveCount(0);
    await page.getByRole('button', { name: 'Cancel Beast conversation' }).click();
    expect(writes).toBe(0);
    await page.getByRole('button', { name: 'Preview Beast conversation' }).click();
    await page.getByRole('button', { name: 'Confirm Beast conversation' }).click();
    await expect(page.getByLabel('Saved Beast conversation')).toContainText('Deer crossed the creek.');
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved Beast conversation')).toContainText('Influence check: 18');
    expect(writes).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
