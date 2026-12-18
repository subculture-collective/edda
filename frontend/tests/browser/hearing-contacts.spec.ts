import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import { startingEquipmentPreview } from '../fixtures/actions';

const privateNPC = '615c8f21-18e8-46f0-b495-7fbb8f4e8245';
const contactToken = '9bdb1b4b-4ed0-4ce3-ad68-86c7ce6f9582';
for (const width of [1440, 390]) {
  test(`private owner hearing contacts cancel and recover at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const root = '**/api/v1/campaigns/alpha';
    const current = { ...campaign(), rules_version: 'srd-5.2.1' };
    let saved = false; let writes = 0; let revokes = 0;
    await page.route(root, r => r.fulfill({ json: current }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: current.rules_version, sheet: { ...fixture.sheet, prone: false } } }));
    await page.route(root + '/character/action-preview?actor_id=hero&kind=combat-end-turn', r => r.fulfill({ json: { ...startingEquipmentPreview(), intent: { actor_id: 'hero', kind: 'combat-end-turn' }, available: false, reason: 'Outside an encounter.' } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [] } }));
    await page.route(root + '/character/hearing-contacts?listener_id=hero', r => {
      expect(r.request().method()).toBe('GET');
      return r.fulfill({ json: saved ? [{ token: contactToken, label: 'Audible contact (15 ft)', distance_feet: 15 }] : [] });
    });
    await page.route(root + '/rulings/hearing', r => {
      writes++;
      expect(r.request().postDataJSON()).toEqual({ listener_id: 'hero', location_id: 'gate', npc_id: privateNPC, distance_feet: 15, clear_sound_path: true });
      saved = true;
      return r.abort('failed');
    });
    await page.route(root + '/rulings/hearing/' + contactToken + '?listener_id=hero', r => {
      expect(r.request().method()).toBe('DELETE'); revokes++; saved = false;
      return r.fulfill({ status: 204 });
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    const region = page.getByRole('region', { name: 'Private hearing contacts' });
    await region.getByRole('button', { name: 'Private hearing contacts', exact: true }).click();
    const fill = async () => {
      await region.getByLabel('GM creature identifier').fill(privateNPC);
      await region.getByLabel('Audible distance in feet').fill('15');
      await region.getByRole('checkbox').check();
      await region.getByRole('button', { name: 'Review private hearing ruling' }).click();
      await expect(region).toContainText('Record an audible contact at 15 feet');
      await expect(region).not.toContainText(privateNPC);
    };
    await fill();
    await region.getByRole('button', { name: 'Cancel private hearing ruling' }).click();
    expect(writes).toBe(0);
    await fill();
    await region.getByRole('button', { name: 'Confirm private hearing ruling' }).click();
    await expect(region).toContainText('Delivery unconfirmed');
    await expect(region).toContainText(contactToken);
    expect(writes).toBe(1);
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByRole('button', { name: 'GM rulings', exact: true }).click();
    await region.getByRole('button', { name: 'Private hearing contacts', exact: true }).click();
    await expect(region).toContainText(contactToken); await expect(region).not.toContainText(privateNPC);
    await region.getByRole('button', { name: 'Revoke contact' }).click();
    await region.getByRole('button', { name: 'Cancel private hearing ruling' }).click();
    expect(revokes).toBe(0);
    await region.getByRole('button', { name: 'Revoke contact' }).click();
    await region.getByRole('button', { name: 'Confirm private hearing ruling' }).click();
    await expect(region).toContainText('No current private hearing contacts');
    expect(revokes).toBe(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    current.created_by = 'other';
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(region).toHaveCount(0);
    expect(game.actions).toEqual([]);
  });
}
