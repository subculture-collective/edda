import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const root = '**/api/v1/campaigns/alpha';
const actor = '11111111-1111-4111-8111-111111111111';
const shore = '22222222-2222-4222-8222-222222222222';
const moved = '33333333-3333-4333-8333-333333333333';
const vessel = '44444444-4444-4444-8444-444444444444';
const party = '55555555-5555-4555-8555-555555555555';
const atSea = '66666666-6666-4666-8666-666666666666';
const other = { id: "88888888-8888-4888-8888-888888888888", name: "Other platform" };
const deck = { id: '77777777-7777-4777-8777-777777777777', name: 'Salt platform' };

for (const width of [390, 1440]) {
  test(`reviews an independently visited physical deck at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    expect(game.requests).toEqual([]);
    let location = shore;
    let revision = 7;
    let mode: 'neutral' | 'foreign' | 'mismatch' | 'eligible' = 'neutral';
    let visited = [deck];
    let saved: typeof deck | null = null;
    let savedRevision = 0;
    const operations: string[] = [];
    const row = { row: 'Rowboat', hit_points: 50, hit_points_maximum: 50, berth: 'berthed' };
    await page.route(root, route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', route => route.fulfill({ json: {
      ...character(), id: actor, current_location_id: location, rules_version: 'srd-5.2.1',
      sheet: { ...fixture.sheet, transports: { animals: [], vehicles: [], gear: [], vessels: [
        { ...row, id: vessel, name: 'Lark' },
        { ...row, id: party, name: 'Party boat', party: true },
        { ...row, id: atSea, name: 'At sea', berth: 'at-sea' },
      ] } },
    } }));
    await page.route(root + '/character/action-preview?*', route => route.fulfill({ json: { available: false } }));
    await page.route(root + "/rulings/scene?*", route => route.fulfill({ json: { actor_id: actor, location_id: location, name: "Mira", exits: [] } }));
    await page.route(root + '/transport/vessels/**/deck-identity*', route => {
      const req = route.request();
      const url = new URL(req.url());
      expect(url.pathname.endsWith('/' + vessel + '/deck-identity')).toBe(true);
      expect(req.headers().authorization).toBe('Bearer fixture-token');
      operations.push(req.method());
      const payload = () => ({ scope: { vessel_id: vessel, actor_id: mode === 'mismatch' ? party : actor,
        location_id: location, vessel_revision: revision }, visited_scenes: visited, deck: savedRevision === revision ? saved : null,
        prior_deck: saved && savedRevision !== revision ? saved : undefined });
      if (req.method() === 'GET') {
        expect(url.searchParams.toString()).toBe('actor_id=' + actor);
        if (mode === 'neutral') return route.fulfill({ json: { scope: null, visited_scenes: [], deck: null } });
        if (mode === 'foreign') return route.fulfill({ status: 404, json: { error: 'Undisclosed private fact' } });
        return route.fulfill({ json: payload() });
      }
      expect(req.method()).toBe('PUT');
      expect(url.search).toBe('');
      expect(req.postDataJSON()).toEqual({ actor_id: actor, shore_id: shore, deck_id: deck.id,
        vessel_revision: revision, physical_deck: true });
      saved = deck;
      savedRevision = revision;
      return width === 390 ? route.abort('failed') : route.fulfill({ json: payload() });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Physical vessel deck identity' });
    const vesselPicker = panel.getByLabel('Individually owned berthed vessel');
    const scenePicker = panel.getByLabel('Previously visited scene');
    const check = panel.getByRole('button', { name: 'Check deck identity' });
    const review = panel.getByRole('button', { name: 'Review deck designation' });
    const agree = panel.getByRole('button', { name: 'Confirm physical deck designation' });
    await expect(check).toBeDisabled();
    await expect(vesselPicker.locator('option')).toHaveCount(2);
    await vesselPicker.selectOption(vessel);
    expect(operations).toEqual([]);
    for (const failure of ['neutral', 'foreign', 'mismatch'] as const) {
      mode = failure;
      await check.click();
      await expect(panel.getByRole('status')).toContainText('Nothing was sent');
      await expect(scenePicker).toHaveCount(0);
      await expect(panel).not.toContainText('Undisclosed private fact');
    }
    mode = 'eligible';
    visited = [];
    await check.click();
    await expect(panel).toContainText('No eligible previously visited scenes');
    await expect(scenePicker).toHaveCount(0);
    visited = [deck];
    await check.click();
    await expect(scenePicker.locator('option')).toHaveCount(2);
    await scenePicker.selectOption(deck.id);
    await review.click();
    const draft = panel.getByRole('group', { name: 'Review irrevocable physical deck designation' });
    await expect(draft).toContainText('cannot be replaced once saved');
    await expect(draft).toContainText(shore);
    await expect(draft).toContainText(deck.name);
    await expect(draft).toContainText(actor);
    await expect(draft).toContainText('vessel revision 7');
    await panel.getByRole('button', { name: 'Cancel deck designation' }).click();
    await expect(agree).toHaveCount(0);
    expect(operations.filter(x => x === 'PUT')).toHaveLength(0);

    await review.click();
    location = moved;
    revision = 8;
    await agree.click();
    await expect(panel.getByRole('status')).toContainText('Nothing was sent');
    expect(operations.filter(x => x === 'PUT')).toHaveLength(0);

    location = shore;
    await check.click();
    await scenePicker.selectOption(deck.id);
    await review.click();
    await agree.click();
    await expect(panel).toContainText('Current designated physical deck: Salt platform.');
    await expect(panel.getByRole('status')).toContainText(width === 390
      ? 'Delivery was not confirmed. Current status does not say who saved a designation. No retry was sent.'
      : 'The server acknowledged the reviewed physical deck designation.');
    expect(operations.slice(-3)).toEqual(['GET', 'PUT', 'GET']);
    await expect(agree).toHaveCount(0);
    await check.click();
    await expect(panel).toContainText('Current designated physical deck: Salt platform.');
    expect(operations.filter(x => x === 'PUT')).toHaveLength(1);

    revision++;
    visited = [deck, other];
    await check.click();
    await expect(panel).toContainText('Previously designated physical deck: Salt platform.');
    await expect(panel).not.toContainText('Current designated physical deck: Salt platform.');
    await expect(scenePicker.locator('option')).toHaveCount(2);
    await expect(scenePicker).not.toContainText(other.name);
    await scenePicker.selectOption(deck.id);
    await panel.getByRole('button', { name: 'Review same-deck re-attestation' }).click();
    await expect(draft).toContainText('This does not replace it.');
    await agree.click();
    await expect(panel).toContainText('Current designated physical deck: Salt platform.');
    expect(operations.filter(x => x === 'PUT')).toHaveLength(2);
  });
}
