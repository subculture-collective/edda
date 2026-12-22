import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import { fighterPicks, makePicks, reachCharacterMethod } from './creation';

const builds: { species: string; class: string; background: string; summary: RegExp; picks: Record<string, string | readonly string[]>; choices: object }[] = [
  {
    species: 'Human', class: 'Fighter', background: 'Soldier', summary: /Human Soldier Fighter, level 1 · 12 HP · STR 16.*Fighting Style: Defense.*Greatsword, Flail, Javelin/,
    picks: fighterPicks,
    choices: { species: 'human', alignment: 'Lawful Good', size: 'medium', class_skills: ['acrobatics', 'perception'], style: 'defense', masteries: ['Greatsword', 'Flail', 'Javelin'] },
  },
  {
    species: 'Human', class: 'Cleric', background: 'Acolyte', summary: /Human Acolyte Cleric, level 1 · 10 HP.*Divine Order: Thaumaturge/,
    picks: { Size: 'small', 'Class skills': ['History', 'Medicine'], 'Divine Order': 'thaumaturge', Cantrips: ['Guidance', 'Sacred Flame', 'Mending', 'Resistance'], 'Prepared level 1 spells': ['Bane', 'Command', 'Cure Wounds', 'Healing Word'] },
    choices: { species: 'human', alignment: 'Lawful Good', size: 'small', class_skills: ['history', 'medicine'], order: 'thaumaturge', cantrips: ['guidance', 'sacred-flame', 'mending', 'resistance'], prepared: ['bane', 'command', 'cure-wounds', 'healing-word'] },
  },
  {
    species: 'Human', class: 'Warlock', background: 'Soldier', summary: /Human Soldier Warlock, level 1 · 10 HP.*Eldritch Invocation: Armor of Shadows/,
    picks: { Size: 'medium', 'Class skills': ['Arcana', 'Deception'], 'Eldritch Invocation': 'armor-of-shadows', Cantrips: ['Eldritch Blast', 'Minor Illusion'], 'Prepared level 1 spells': ['Expeditious Retreat', 'Charm Person'] },
    choices: { species: 'human', alignment: 'Lawful Good', size: 'medium', class_skills: ['arcana', 'deception'], invocation: 'armor-of-shadows', cantrips: ['eldritch-blast', 'minor-illusion'], prepared: ['expeditious-retreat', 'charm-person'] },
  },
  {
    species: 'Human', class: 'Rogue', background: 'Criminal', summary: /Human Criminal Rogue, level 1 · 10 HP.*skills for Expertise: Stealth, Acrobatics/,
    picks: { Size: 'medium', 'Class skills': ['Acrobatics', 'Athletics', 'Deception', 'Insight'], 'Skills for Expertise': ['Stealth', 'Acrobatics'], 'Weapons to master': ['Dagger', 'Club'], 'Language besides Thieves\' Cant': 'Goblin' },
    choices: { species: 'human', alignment: 'Lawful Good', size: 'medium', class_skills: ['acrobatics', 'athletics', 'deception', 'insight'], expertise: ['stealth', 'acrobatics'], masteries: ['Dagger', 'Club'], language: 'Goblin' },
  },
  {
    species: 'Human', class: 'Wizard', background: 'Sage', summary: /Human Sage Wizard, level 1 · 8 HP/,
    picks: { Size: 'medium', 'Class skills': ['Insight', 'Medicine'], Cantrips: ['Fire Bolt', 'Mage Hand', 'Mending'], 'Level 1 spells for your spellbook': ['Alarm', 'Burning Hands', 'Charm Person', 'Color Spray', 'Detect Magic', 'Disguise Self'], 'Prepared level 1 spells': ['Alarm', 'Burning Hands', 'Charm Person', 'Color Spray'] },
    choices: { species: 'human', alignment: 'Lawful Good', size: 'medium', class_skills: ['insight', 'medicine'], cantrips: ['fire-bolt', 'mage-hand', 'mending'], book: ['alarm', 'burning-hands', 'charm-person', 'color-spray', 'detect-magic', 'disguise-self'], prepared: ['alarm', 'burning-hands', 'charm-person', 'color-spray'] },
  },
  {
    species: 'Tiefling', class: 'Rogue', background: 'Criminal', summary: /Tiefling Criminal Rogue, level 1 · 10 HP.*Fiendish Legacy: Infernal.*size: Small.*other skills: Sleight of Hand, Stealth ·/,
    picks: { 'Fiendish Legacy': 'infernal', "Ability for your species' spells": 'charisma', Size: 'small', 'Class skills': ['Acrobatics', 'Athletics', 'Deception', 'Insight'], 'Skills for Expertise': ['Stealth', 'Acrobatics'], 'Weapons to master': ['Dagger', 'Club'], 'Language besides Thieves\' Cant': 'Goblin' },
    choices: { species: 'tiefling', lineage: 'infernal', spell_ability: 'charisma', alignment: 'Lawful Good', size: 'small', class_skills: ['acrobatics', 'athletics', 'deception', 'insight'], expertise: ['stealth', 'acrobatics'], masteries: ['Dagger', 'Club'], language: 'Goblin' },
  },
];

const fitsWidth = (page: import('@playwright/test').Page) => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);

for (const width of [390, 1440]) {
  for (const build of builds) {
    test(`guided ${build.species} ${build.class} creation at ${width} sends the choices and keeps them after failed generation`, async ({ page, game }) => {
      await page.setViewportSize({ width, height: 1000 });
      let attempts = 0;
      const requests: unknown[] = [];
      // The play screen probes the durable encounter as soon as creation hands off.
      await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', expected_revision: 'creation-fixture', available: false, reason: 'No supported encounter is active.', targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] } }));
      await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `${build.class.toLowerCase()}-1-creation-choices-isolated-fixture`, capabilities: [], creation_choices: [{ kind: 'starting-equipment', entry_id: 'a', label: 'Package A: a pack' }, { kind: 'starting-equipment', entry_id: 'b', label: 'Package B: 50 GP' }] } } }));
      await page.route('**/campaigns/start/world', route => {
        attempts++; requests.push(route.request().postDataJSON());
        if (attempts === 1) return route.fulfill({ status: 500, json: { error: 'Fixture generation failed' } });
        return route.fulfill({ json: { campaign: { ...campaign(), rules_version: 'srd-5.2.1', rules_mode: 'crunch' }, opening_scene: { narrative: 'A lantern lights the road.', choices: [] } } });
      });
      await signIn(page);
      await reachCharacterMethod(page);
      await page.getByRole('button', { name: /Guided character build/ }).click();
      await page.getByRole('button', { name: 'Continue', exact: true }).click();
      await page.getByLabel('Character name').fill('Mira');
      await page.getByLabel('Class', { exact: true }).selectOption(build.class);
      // Choosing a class fills in Human and its suggested background.
      await expect(page.getByLabel('Species', { exact: true })).toHaveValue('Human');
      await page.getByLabel('Species', { exact: true }).selectOption(build.species);
      await page.getByLabel('Background', { exact: true }).selectOption(build.background);
      await page.getByLabel('Alignment', { exact: true }).selectOption('Lawful Good');
      // Nothing goes on until every class choice is made.
      await page.getByRole('button', { name: 'Continue to confirmation' }).click();
      await expect(page.getByText(`Finish your ${build.species} ${build.class} choices:`, { exact: false })).toBeVisible();
      await makePicks(page, build.picks);
      expect(await fitsWidth(page)).toBe(true);
      await page.getByRole('button', { name: 'Continue to confirmation' }).click();
      await expect(page.getByText(build.summary)).toBeVisible();
      expect(requests).toEqual([]);
      await page.getByRole('button', { name: 'Begin adventure' }).click();
      await expect(page.getByText(/Fixture generation failed/)).toBeVisible();
      // Back returns to the controlled form without losing any guided choices.
      await page.getByRole('button', { name: 'Back', exact: true }).click();
      await expect(page.getByLabel('Character name')).toHaveValue('Mira');
      await expect(page.getByLabel('Class', { exact: true })).toHaveValue(build.class);
      await expect(page.getByLabel('Background', { exact: true })).toHaveValue(build.background);
      for (const [label, value] of Object.entries(build.picks)) if (typeof value === 'string') await expect(page.getByLabel(label, { exact: true })).toHaveValue(value);
      await page.getByRole('button', { name: 'Continue to confirmation' }).click();
      await page.getByRole('button', { name: 'Begin adventure' }).click();
      await expect(page).toHaveURL(/play\/alpha$/);
      expect(requests).toHaveLength(2);
      expect(requests[1]).toEqual(requests[0]);
      expect(requests[0]).toMatchObject({ rules_version: 'srd-5.2.1', character_profile: { name: 'Mira', concept: `${build.species} ${build.class}`.toLowerCase(), background: build.background } });
      expect((requests[0] as { character_profile: { rules_choices: unknown } }).character_profile.rules_choices).toEqual({ origin: build.species, class: build.class, background: build.background, choices: build.choices });

      // The play screen leads to the one choice left, on the sheet.
      await expect(page.getByText('Choose your starting equipment to finish your character.')).toBeVisible();
      await page.getByRole('button', { name: 'Open character sheet' }).click();
      const sheet = page.getByRole('region', { name: 'SRD character sheet' });
      await expect(sheet).toContainText(`Level 1 ${build.class}`);
      await expect(sheet).toContainText('Choose your starting equipment to finish this character.');
      await expect(sheet.locator('optgroup[label="Creation choices (taken once)"] option')).toHaveCount(2);
      await expect(sheet).not.toContainText(/isolated|fixture|test character/i);
      expect(await fitsWidth(page)).toBe(true);
      expect(game.actions).toEqual([]);
    });
  }
}

test('creation options that fail to load can be asked for again', async ({ page, game }) => {
  let away = true;
  await page.route('**/campaigns/start/creation-options', route => away ? route.fulfill({ status: 503, json: { error: 'Options are away' } }) : route.fallback());
  await signIn(page);
  await reachCharacterMethod(page);
  await page.getByRole('button', { name: /Guided character build/ }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  const again = page.getByRole('button', { name: 'Try again' });
  // The page first retries by itself for a few seconds.
  await expect(again).toBeVisible({ timeout: 15_000 });
  away = false;
  await again.click();
  await expect(page.getByLabel('Class', { exact: true })).toBeVisible();
  expect(game.actions).toEqual([]);
});
