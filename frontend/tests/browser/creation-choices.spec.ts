import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import { startingEquipmentPreview, startingEquipmentResult } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const fitsWidth = (page: import('@playwright/test').Page) => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);

for (const width of [1440, 390]) {
  test(`creates a Cleric with the chosen starting equipment package at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 1000 });
    const builds: { character_profile: { rules_choices?: object } }[] = [];
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', expected_revision: 'creation-fixture', available: false, reason: 'No supported encounter is active.', targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] } }));
    await page.route('**/api/v1/campaigns/start/world', route => {
      builds.push(route.request().postDataJSON());
      return route.fulfill({ json: { campaign: { ...campaign(), rules_version: 'srd-5.2.1', rules_mode: 'crunch' }, opening_scene: { narrative: 'A lantern lights the road.', choices: [] } } });
    });
    await signIn(page); await page.goto('/new');
    await page.getByRole('button', { name: /Campaign interview/ }).click();
    await page.getByRole('button', { name: 'Continue', exact: true }).click();
    await page.getByLabel('Your campaign notes').fill('A hopeful frontier');
    await page.getByRole('button', { name: 'Send reply' }).click();
    await page.getByRole('button', { name: /Supported SRD slice/ }).click();
    await page.getByRole('button', { name: 'Continue', exact: true }).click();
    await page.getByRole('button', { name: /Guided character build/ }).click();
    await page.getByRole('button', { name: 'Continue', exact: true }).click();
    await page.getByLabel('Character name').fill('Mira');
    await page.getByLabel('Race', { exact: true }).selectOption('Human');
    await page.getByLabel('Class', { exact: true }).selectOption('Cleric');
    await page.getByLabel('Background', { exact: true }).selectOption('Acolyte');
    await page.getByLabel('Alignment', { exact: true }).selectOption('Lawful Good');
    await page.getByRole('button', { name: 'Continue to confirmation' }).click();

    const equipment = page.getByRole('group', { name: 'Cleric starting equipment' });
    await expect(equipment.getByRole('radio', { name: /Package B: 110 GP/ })).toBeChecked();
    await expect(page.getByText(/AC 11 · 10 HP/)).toBeVisible();
    // The keyboard reaches the other package, and the summary follows it.
    await equipment.getByRole('radio', { name: /Package B/ }).press('ArrowUp');
    await expect(equipment.getByRole('radio', { name: /Package A: Chain Shirt/ })).toBeChecked();
    await expect(page.getByText(/AC 16 · 10 HP.*15 GP/)).toBeVisible();
    expect(await fitsWidth(page)).toBe(true);
    // Choosing writes nothing until the adventure begins.
    expect(builds).toEqual([]);
    await page.getByRole('button', { name: 'Begin adventure' }).click();
    await expect(page).toHaveURL(/play\/alpha$/);
    expect(builds).toHaveLength(1);
    expect(builds[0].character_profile.rules_choices).toEqual({ origin: 'Human', class: 'Cleric', background: 'Acolyte', equipment: 'a' });
    expect(game.actions).toEqual([]);
  });
  for (const caster of ['Bard', 'Sorcerer', 'Wizard']) test(`shows the complete ${caster} admission before confirmation at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const klass = caster.toLowerCase();
    const sorcerer = caster === 'Sorcerer';
    const wizard = caster === 'Wizard';
    const features = wizard ? 'Ritual Adept, Arcane Recovery' : sorcerer ? 'Innate Sorcery' : 'Bardic Inspiration';
    const gold = wizard ? 5 : sorcerer ? 28 : 19;
    const choices = wizard ? [
      { kind: 'starting-equipment', entry_id: 'a', label: "Package A: Daggers (2), Arcane Focus (Quarterstaff), Robe, Spellbook, Scholar's Pack, 5 GP. Wizard class skills: arcana, history; 3 cantrips; a six-spell initial book with 4 prepared spells" },
      { kind: 'starting-equipment', entry_id: 'b', label: 'Package B: 55 GP. Wizard class skills: arcana, history; 3 cantrips; a six-spell initial book with 4 prepared spells' },
    ] : sorcerer ? [
      { kind: 'starting-equipment', entry_id: 'a', label: "Package A: Spear, Daggers (2), Arcane Focus (crystal), Dungeoneer's Pack, 28 GP. Sorcerer class skills: arcana, persuasion; spells: fire-bolt, ray-of-frost, shocking-grasp, acid-splash, charm-person, shield" },
      { kind: 'starting-equipment', entry_id: 'b', label: 'Package B: 50 GP. Sorcerer class skills: arcana, persuasion; spells: fire-bolt, ray-of-frost, shocking-grasp, acid-splash, charm-person, shield' },
    ] : [
      { kind: 'starting-equipment', entry_id: 'a', label: "Package A: Leather Armor, Daggers (2), Flute, Entertainer's Pack, 19 GP. Bard class skills: deception, performance, persuasion; musical instruments: lute, lyre, viol; spells: mending, prestidigitation, charm-person, cure-wounds, detect-magic, heroism" },
      { kind: 'starting-equipment', entry_id: 'b', label: 'Package B: 90 GP. Bard class skills: deception, performance, persuasion; musical instruments: lute, lyre, viol; spells: mending, prestidigitation, charm-person, cure-wounds, detect-magic, heroism' },
    ];
    const previews: Record<string, string>[] = [];
    let taken = false;
    const source_ids = [`srd-5.2.1:character/choice/${klass}/starting-equipment`];
    const reason = `${caster} level 1 admission confirmed with a d${sorcerer || wizard ? 6 : 8} Hit Die, ${features} and Spellcasting.`;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `${klass}-1-${taken ? 'features' : 'creation-choices'}-isolated-fixture`, class_label: caster, capabilities: [], ...(taken ? {} : { creation_choices: choices }) } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      return route.fulfill({ json: { ...startingEquipmentPreview(), source_ids, options: [`Confirm ${caster} level 1 with ${features} and Spellcasting.`, choices[0].label] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      taken = true;
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'starting-equipment', entry_id: 'a' });
      confirmations++;
      saved = {
        action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_creation_choice', label: 'Creation choice', outcome: `${caster} starting equipment package A`,
          details: { receipt: {
            rules_version: 'srd-5.2.1', kind: 'starting-equipment', class: klass, class_level: 1, choice: 'a',
            name: `${caster} starting equipment package A`, reason, source_ids, gold_pieces: gold,
            items: wizard ? [
              { id: 'dagger', name: 'Dagger', item_type: 'weapon', quantity: 2 },
              { id: 'arcane-focus-quarterstaff', name: 'Arcane Focus (Quarterstaff)', item_type: 'weapon', quantity: 1 },
              { id: 'robe', name: 'Robe', item_type: 'misc', quantity: 1 },
              { id: 'spellbook', name: 'Spellbook', item_type: 'misc', quantity: 1 },
              { id: 'scholars-pack', name: "Scholar's Pack", item_type: 'misc', quantity: 1 },
            ] : sorcerer ? [
              { id: 'spear', name: 'Spear', item_type: 'weapon', quantity: 1 },
              { id: 'dagger', name: 'Dagger', item_type: 'weapon', quantity: 2 },
              { id: 'arcane-focus-crystal', name: 'Arcane Focus (crystal)', item_type: 'misc', quantity: 1 },
              { id: 'dungeoneers-pack', name: "Dungeoneer's Pack", item_type: 'misc', quantity: 1 },
            ] : [
              { id: 'leather-armor', name: 'Leather Armor', item_type: 'armor', quantity: 1 },
              { id: 'dagger', name: 'Dagger', item_type: 'weapon', quantity: 2 },
              { id: 'flute', name: 'Flute', item_type: 'tool', quantity: 1 },
              { id: 'entertainers-pack', name: "Entertainer's Pack", item_type: 'misc', quantity: 1 },
            ],
          } },
        }],
      };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const actions = page.getByLabel('Character action');
    await actions.selectOption('starting-equipment:a');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect.poll(() => previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'starting-equipment', entry_id: 'a' });
    await expect(page.getByRole('status')).toContainText(`${caster} level 1 with ${features} and Spellcasting`);
    await expect(page.getByRole('status')).toContainText(wizard ? '4 prepared spells' : sorcerer ? 'charm-person, shield' : 'lute, lyre, viol');
    await actions.selectOption('');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    await actions.selectOption('starting-equipment:a');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = page.getByRole('region', { name: 'Saved creation choice receipt' });
    await expect(receipt).toContainText(reason);
    await expect(receipt).toContainText('Dagger × 2');
    await expect(receipt).toContainText(`${gold} GP`);
    await expect(page.getByLabel('Character action').locator('option[value="starting-equipment:a"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(await fitsWidth(page)).toBe(true);
    expect(game.actions).toEqual([]);
  });

  for (const admit of [false, true]) test(`${admit ? 'admits an isolated Barbarian with equipment' : 'takes a starting equipment package'} once, surviving a lost response and reload, at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let taken = false;
    let lose = true;
    let saved: unknown = null;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: object }[] = [];
    const choices = [
      { kind: 'starting-equipment', entry_id: 'a', label: 'Package A: Greataxe, Handaxe (4), Explorer\'s Pack, 15 GP' },
      { kind: 'starting-equipment', entry_id: 'b', label: 'Package B: 75 GP' },
    ];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 14, max_hp: 14, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, ...(taken && admit ? {
      scope: 'barbarian-1-features-isolated-fixture',
      capabilities: [{ id: 'rage', label: 'Rage', playable: true }, { id: 'weapon-mastery', label: 'Weapon Mastery (Greataxe, Handaxe)', playable: true }],
    } : { scope: 'barbarian-1-creation-choices-isolated-fixture', capabilities: [], ...(taken ? {} : { creation_choices: choices }) }) } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      const preview = startingEquipmentPreview();
      if (admit) preview.options = [...(preview.options ?? []), 'Confirm Barbarian level 1 with a d12 Hit Die, Rage, Unarmored Defense and Weapon Mastery.'];
      return route.fulfill({ json: preview });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      taken = true;
      saved = startingEquipmentResult(request.action_id);
      if (lose) { lose = false; return route.abort('failed'); }
      return route.fulfill({ json: saved });
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    await expect(panel).toContainText('Level 1 Barbarian fixture');
    await expect(panel).toContainText('Preview and confirm the open choice');
    const actions = page.getByLabel('Character action');
    await actions.selectOption('starting-equipment:a');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'starting-equipment', entry_id: 'a' });
    await expect(page.getByRole('status').getByText(/Greataxe, Handaxe \(4\)/)).toBeVisible();
    if (admit) await expect(panel).toContainText('Confirm Barbarian level 1');
    // Choosing another action cancels the preview without a confirmation.
    await actions.selectOption('');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    expect(requests).toEqual([]);
    await actions.selectOption('starting-equipment:a');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    // The reload recovers the saved receipt without granting again.
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = panel.getByRole('region', { name: 'Saved creation choice receipt' });
    await expect(receipt).toContainText('Handaxe × 4');
    await expect(receipt).toContainText('15 GP');
    if (admit) {
      await expect(panel).toContainText('Weapon Mastery (Greataxe, Handaxe)');
      await expect(actions.locator('option[value="combat-rage"]')).toHaveCount(1);
    } else await expect(panel).toContainText('Its choice is saved');
    await expect(actions.locator('option[value^="starting-equipment:"]')).toHaveCount(0);
    expect(requests).toHaveLength(1);
    expect(await fitsWidth(page)).toBe(true);
    expect(game.actions).toEqual([]);
  });
  test(`confirms Fighter admission and recovers the starting gold at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let saved: unknown = null;
    let confirmations = 0;
    const choices = [
      { kind: 'starting-equipment', entry_id: 'a', label: "Package A: Chain Mail, Greatsword, Flail, Javelin (8), Dungeoneer's Pack, 4 GP" },
      { kind: 'starting-equipment', entry_id: 'b', label: "Package B: Studded Leather Armor, Scimitar, Shortsword, Longbow, Arrows (20), Quiver, Dungeoneer's Pack, 11 GP" },
      { kind: 'starting-equipment', entry_id: 'c', label: 'Package C: 155 GP' },
    ];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 11, max_hp: 11, rules_version: 'srd-5.2.1', sheet: {
      ...fixture.sheet, scope: saved ? 'fighter-1-features-isolated-fixture' : 'fighter-1-creation-choices-isolated-fixture',
      capabilities: saved ? [{ id: 'weapon-mastery', label: 'Weapon Mastery (Greataxe, Handaxe, Longsword)', playable: true }] : [],
      creation_choices: saved ? [] : choices,
    } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const entry = new URL(route.request().url()).searchParams.get('entry_id');
      const pack = choices.find(c => c.entry_id === entry);
      expect(pack).toBeDefined();
      return route.fulfill({ json: {
        ...startingEquipmentPreview(), intent: { actor_id: 'hero', kind: 'starting-equipment', entry_id: entry },
        options: [`${pack?.label}. Confirm Fighter level 1 with a d10 Hit Die, Defense, Second Wind and Weapon Mastery for Greataxe, Handaxe and Longsword.`],
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'starting-equipment', entry_id: 'c' });
      confirmations++;
      const receipt = {
        rules_version: 'srd-5.2.1', kind: 'starting-equipment', class: 'fighter', class_level: 1, choice: 'c',
        name: 'Fighter starting equipment package C', gold_pieces: 155, source_ids: ['srd-5.2.1:character/level/fighter/1'],
        reason: 'Fighter level 1 admission confirmed.',
      };
      saved = { ...startingEquipmentResult(request.action_id), narrative: receipt.reason, resolution_events: [
        { type: 'srd_creation_choice', label: 'Creation choice', outcome: receipt.name, details: { receipt } },
      ] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    const actions = page.getByLabel('Character action');
    await expect(panel).toContainText('Level 1 Fighter fixture');
    await actions.selectOption('starting-equipment:b');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('status')).toContainText('Confirm Fighter level 1');
    await expect(page.getByRole('status')).toContainText('Weapon Mastery for Greataxe, Handaxe and Longsword');
    await actions.selectOption('starting-equipment:c');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('status')).toContainText('155 GP');
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByRole('region', { name: 'Saved creation choice receipt' })).toContainText('155 GP');
    await expect(panel).toContainText('Weapon Mastery (Greataxe, Handaxe, Longsword)');
    await expect(actions.locator('option[value^="starting-equipment:"]')).toHaveCount(0);
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await fitsWidth(page)).toBe(true);
  });

  for (const subclass of [
    { id: 'champion', name: 'Champion', klass: 'Fighter', grant: 'improved-critical', reason: 'Champion selected' },
    { id: 'draconic-sorcery', name: 'Draconic Sorcery', klass: 'Sorcerer', grant: 'draconic-resilience', reason: 'Draconic Resilience adds 3 maximum HP without healing.' },
  ]) test(`selects ${subclass.name} once, surviving a lost response and reload, at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let taken = false;
    let lose = true;
    let saved: unknown = null;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: object }[] = [];
    const choices = [
      { kind: 'choose-subclass', entry_id: subclass.id, label: subclass.name },
    ];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 14, max_hp: subclass.klass === 'Fighter' ? 28 : taken ? 23 : 20, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `${subclass.klass.toLowerCase()}-3-creation-choices-isolated-fixture`, capabilities: [], ...(taken ? {} : { creation_choices: choices }) } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent: { actor_id: 'hero', kind: 'choose-subclass', entry_id: subclass.id }, options: [subclass.reason] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      taken = true;
      saved = { ...startingEquipmentResult(request.action_id), resolution_events: [{ type: 'srd_creation_choice', label: subclass.name, outcome: subclass.reason, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'choose-subclass', class: subclass.klass.toLowerCase(), class_level: 3, choice: subclass.id, name: subclass.name, grant_ids: [`srd-5.2.1:character/feature/${subclass.klass.toLowerCase()}/${subclass.id}/${subclass.grant}`], source_ids: [], reason: subclass.reason } } }] };
      if (lose) { lose = false; return route.abort('failed'); }
      return route.fulfill({ json: saved });
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    await expect(panel).toContainText(`Level 3 ${subclass.klass} fixture`);
    await expect(panel).toContainText('Preview and confirm the open choice');
    const actions = page.getByLabel('Character action');
    await actions.selectOption(`choose-subclass:${subclass.id}`);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'choose-subclass', entry_id: subclass.id });
    await expect(page.getByRole('status').getByText(subclass.reason)).toBeVisible();
    // Choosing another action cancels the preview without a confirmation.
    await actions.selectOption('');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    expect(requests).toEqual([]);
    await actions.selectOption(`choose-subclass:${subclass.id}`);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    // The reload recovers the saved receipt without granting again.
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const receipt = panel.getByRole('region', { name: 'Saved creation choice receipt' });
    await expect(receipt).toContainText(subclass.reason);
    await expect(panel).toContainText('Its choice is saved');
    await expect(actions.locator('option[value^="choose-subclass:"]')).toHaveCount(0);
    expect(requests).toHaveLength(1);
    expect(await fitsWidth(page)).toBe(true);
    expect(game.actions).toEqual([]);
  });
  test(`selects Warrior of the Open Hand once after Monk level 3, surviving a lost response and reload, at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let taken = false;
    let saved: unknown = null;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: object }[] = [];
    const choices = [{ kind: 'choose-subclass', entry_id: 'warrior-of-the-open-hand', label: 'Warrior of the Open Hand' }];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), level: 3, hp: 24, max_hp: 24, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'monk-3-features-isolated-fixture', capabilities: taken ? [{ id: 'open-hand-technique', label: 'Open Hand Technique', playable: true }] : [], ...(taken ? {} : { creation_choices: choices }) } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(Object.fromEntries(new URL(route.request().url()).searchParams));
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent: { actor_id: 'hero', kind: 'choose-subclass', entry_id: 'warrior-of-the-open-hand' }, options: ['Choose Warrior of the Open Hand.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request); taken = true;
      saved = { ...startingEquipmentResult(request.action_id), resolution_events: [{ type: 'srd_creation_choice', label: 'Warrior of the Open Hand', outcome: 'Warrior of the Open Hand selected', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'choose-subclass', class: 'monk', class_level: 3, choice: 'warrior-of-the-open-hand', name: 'Warrior of the Open Hand', grant_ids: ['srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/open-hand-technique'], source_ids: [], reason: 'Warrior of the Open Hand selected' } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    const actions = page.getByLabel('Character action');
    await actions.selectOption('choose-subclass:warrior-of-the-open-hand');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'choose-subclass', entry_id: 'warrior-of-the-open-hand' });
    await expect(page.getByRole('status').getByText(/Warrior of the Open Hand/)).toBeVisible();
    await actions.selectOption('');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    expect(requests).toEqual([]);
    await actions.selectOption('choose-subclass:warrior-of-the-open-hand');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByRole('region', { name: 'Saved creation choice receipt' })).toContainText('Warrior of the Open Hand');
    await expect(panel.getByText('Open Hand Technique (supported)', { exact: true })).toBeVisible();
    await expect(actions.locator('option[value^="choose-subclass:"]')).toHaveCount(0);
    expect(requests).toHaveLength(1);
    expect(await fitsWidth(page)).toBe(true);
    expect(game.actions).toEqual([]);
  });
}

for (const width of [1440, 390]) {
  for (const scenario of ['score assignment', 'origin roll', 'ability roll', 'background', 'human', 'resourceful', 'campaign background']) {
    const human = scenario === 'human';
    const share = scenario === 'resourceful';
    const authored = scenario === 'campaign background';
    const background = scenario === 'background' || authored;
    const scores = scenario === 'score assignment';
    const roll = scenario === 'ability roll';
    test(`${scenario} survives lost delivery without a second confirmation at ${width}px`, async ({ page, game }) => {
      await page.setViewportSize({ width, height: 844 });
      const intent = { actor_id: 'hero', kind: share ? 'rest-long' : 'choose-origin', entry_id: authored ? 'background/gm/b90cdb50-ec1f-4001-86cc-53483fb94dcb/a/210' : share ? 'resourceful-share' : human ? 'human/small/insight' : background ? 'background/soldier/a/dragonchess' : roll ? 'roll-abilities' : scores ? 'increase-strength-2-constitution-1' : 'roll-language' };
      const choice = { ...intent, label: authored ? 'Deckhand A: Navigator’s Tools, 25 GP. strength +2, dexterity +1. Skills: athletics, perception. Tool: Navigator’s Tools. Feat: Skilled.' : share ? 'Long Rest and offer the extra Heroic Inspiration to your declared party member' : human ? 'Small Human (Humanoid), Speed 30 feet. Skillful: Insight. Choose one Origin feat with Versatile.' : background ? 'Soldier A: Spear, Shortbow, Arrows (20), Gaming Set (Dragonchess), Healer\'s Kit, Quiver, Traveler\'s Clothes, 14 GP. Proficiencies: Athletics, Intimidation, Gaming Set (Dragonchess). Feat: Savage Attacker.' : roll ? 'Roll six sets of 4d6' : scores ? 'Soldier adjustment: strength +2, constitution +1' : 'Roll a standard language' };
      let confirmations = 0;
      let saved: unknown = null;
      await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
        ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet,
          scope: human || share || background ? 'fighter-1-feat-selection-isolated-fixture' : scores || roll ? 'fighter-1-chain-mail-defense-read-only' : 'barbarian-1-creation-choices-isolated-fixture',
          capabilities: [], creation_choices: (human || share || background || scores || roll) && saved ? [] : [choice],
          starting_scores: scores && saved ? 'Starting scores (Standard Array, Soldier): STR 15 + 2' : undefined,
          origin_results: human || share ? [share ? 'Small Human (Humanoid), Speed 30 feet.' : saved ? choice.label : 'Choose a Human size and one Skillful proficiency.'] : background ? [saved ? choice.label : 'Choose one background and its starting equipment.'] : roll && saved ? ['4d6: [6 5 4 1] → 15'] : !scores && saved ? ['d12: 10 — Halfling', 'd12: 11 — Halfling (repeat, no new language)', 'Languages (communicate, read and write): Common, Halfling', 'Alignment: Neutral Good'] : [],
        },
      } }));
      await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route =>
        route.fulfill({ json: { ...startingEquipmentPreview(), intent, options: [choice.label], source_ids: [] } }));
      await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
      await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
        const request = route.request().postDataJSON();
        expect(request.intent).toEqual(intent);
        confirmations++;
        saved = { action_id: request.action_id, turn_number: 4, narrative: 'Origin choice recorded.', combat_active: false, state_changes: [], resolution_events: [] };
        return route.abort('failed');
      });
      await signIn(page);
      await page.goto('/play/alpha');
      const tab = page.getByRole('tab', { name: 'Character', exact: true });
      await tab.click();
      const menu = page.getByLabel('Character action');
      await menu.selectOption(`${intent.kind}:${intent.entry_id}`);
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
      if (authored) {
        await page.getByRole('button', { name: 'Cancel background choice' }).press('Enter');
        await expect(menu).toBeFocused();
        await expect(menu).toHaveValue('');
        expect(confirmations).toBe(0);
        await menu.selectOption(`choose-origin:${intent.entry_id}`);
        await page.getByRole('button', { name: 'Preview action', exact: true }).click();
      }
      await expect(page.getByText(/Halfling|6 5 4 1/)).toHaveCount(0);
      await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
      await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
      await page.reload();
      await tab.click();
      if (human || share) {
        await expect(page.getByRole('region', { name: 'Your origin records' })).toContainText('Small Human (Humanoid), Speed 30 feet.');
        await expect(menu.locator('option[value^="choose-origin:human/"]')).toHaveCount(0);
      } else if (background) {
        await expect(page.getByRole('region', { name: 'Your origin records' })).toContainText(choice.label);
        await expect(menu.locator('option[value^="choose-origin:background/"]')).toHaveCount(0);
      } else if (roll) {
        await expect(page.getByRole('region', { name: 'Your origin records' })).toContainText('[6 5 4 1] → 15');
        await expect(menu.locator('option[value="choose-origin:roll-abilities"]')).toHaveCount(0);
      } else if (scores) {
        await expect(page.getByText(/Starting scores .*STR 15/)).toBeVisible();
        await expect(menu.locator('option[value^="choose-origin:"]')).toHaveCount(0);
      } else {
        const records = page.getByRole('region', { name: 'Your origin records' });
        await expect(records).toContainText('11 — Halfling (repeat, no new language)');
        await expect(records).toContainText('Common, Halfling');
        await expect(records).toContainText('Alignment: Neutral Good');
      }
      expect(confirmations).toBe(1);
      expect(game.actions).toEqual([]);
      expect(await fitsWidth(page)).toBe(true);
    });
  }
}
