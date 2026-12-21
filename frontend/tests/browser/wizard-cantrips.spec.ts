import { expect, signIn, test } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const spells: {
  id: string;
  label: string;
  level?: number;
  optional?: boolean;
  target?: { id: string; label: string };
  choices: { id: string; label: string; result: string; slotless?: boolean }[];
}[] = [
  { id: 'dancing-lights', label: 'Dancing Lights', choices: [
    { id: 'lights', label: 'Cast up to four dim lights', result: 'Four lights shed Dim Light for 10 feet each.' },
    { id: 'form', label: 'Combine four lights', result: 'Four lights formed one humanlike shape.' },
    { id: 'move-lights', slotless: true, label: 'Move the lights', result: 'The lights moved 45 feet.' },
  ] },
  { id: 'mage-hand', label: 'Mage Hand', choices: [
    { id: 'manifest', label: 'Create a spectral hand', result: 'A spectral hand appeared.' },
    { id: 'use', label: 'Create and manipulate', result: 'The new hand opened the container.' },
    { id: 'control-hand', slotless: true, label: 'Control the existing hand', result: 'The hand moved 20 feet and opened the door.' },
  ] },
  { id: 'alter-self', label: 'Alter Self', level: 2, choices: [
    { id: 'appearance', label: 'Change appearance', result: 'Appearance changed.' },
    { id: 'change-aquatic', label: 'Switch to Aquatic Adaptation', slotless: true, result: 'You can breathe underwater.' },
    { id: 'claws', label: 'Claws', result: 'Claws deal Slashing damage.' },
  ] },
  { id: 'arcane-eye', label: 'Arcane Eye', level: 4, optional: true, choices: [
    { id: '', label: 'Cast normally', result: 'The eye appeared.' },
    { id: 'move-eye', label: 'Move the eye', slotless: true, result: 'The eye moved 30 feet.' },
    { id: 'perceive', label: 'Look through the eye', slotless: true, result: 'A door is visible.' },
  ] },
  { id: 'summon-dragon', label: 'Summon Dragon', level: 6, target: { id: 'space', label: 'Authorized Large space' }, choices: [
    { id: 'brief-cold-fire', label: 'One minute without Concentration', result: 'The spirit appeared for one minute.' },
    { id: 'free-cold-fire', slotless: true, label: 'Free cast with Concentration', result: 'A level 5 spirit appeared for up to one hour.' },
    { id: 'free-brief-cold-fire', slotless: true, label: 'Free cast without Concentration', result: 'You keep concentrating on the prior spell.' },
  ] },
  { id: 'knock', label: 'Knock', level: 2, optional: true, target: { id: 'chest', label: 'Locked chest (object)' }, choices: [
    { id: '', label: 'Open one ruled barrier', result: 'One lock opens. A loud knock at the chest is audible up to 300 feet.' },
  ] },
  { id: 'prismatic-spray', label: 'Prismatic Spray', level: 7, optional: true, target: { id: 'hero', label: 'Ruled 60-foot Cone' }, choices: [
    { id: '', label: 'Each creature makes one Dexterity save.', result: 'Indigo restrains the foe and Violet blinds it.' },
  ] },
  { id: 'eyebite', label: 'Eyebite', level: 6, target: { id: 'rival', label: 'Rival' }, choices: [
    { id: 'asleep', label: 'Asleep', result: 'The creature fell unconscious.' },
    { id: 'panicked', label: 'Panicked', result: 'The creature is frightened.' },
    { id: 'sickened', label: 'Sickened', result: 'The creature is poisoned.' },
    { id: 'retarget-sickened', label: 'Target another creature with Sickened', slotless: true, result: 'The creature saved against Eyebite.' },
    { id: 'shake', label: 'Shake a sleeper awake', slotless: true, result: 'You shook the creature awake.' },
  ] },
  { id: 'dragons-breath', label: "Dragon's Breath", level: 2, choices: [
    { id: 'repeat', label: 'Exhale (Magic action; no slot)', slotless: true, result: 'Fire filled the Cone.' },
  ] },
];

for (const width of [1440, 390]) for (const spell of spells) for (const choice of spell.choices) {
  test(`${spell.label} ${choice.id} cancels and recovers one receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const entry = choice.id ? `${spell.id}:${choice.id}` : spell.id;
    const slot = choice.slotless ? 0 : spell.level ?? 0;
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: entry, ...(slot ? { slot_level: slot } : {}) };
    const target = spell.target ?? { id: 'hero', label: 'Self' };
    const companion = spell.id === 'summon-dragon' && choice.slotless;
    const granted = spell.id === 'dragons-breath';
    const projection = {
      id: spell.id, label: spell.label, granted_action: granted, known: !granted, prepared: !granted, playable: true, choice_required: !spell.optional,
      components: granted ? [] : spell.id === 'knock' ? ['verbal'] : spell.target || spell.id === 'mage-hand' || spell.id === 'alter-self' ? ['verbal', 'somatic'] : ['verbal', 'somatic', 'material'],
      components_available: true, source_id: 'spell', slot_levels: !granted && spell.level ? [spell.level] : [],
      choices: spell.choices.filter(c => c.id).map(({ id, label, slotless }) => ({ id, label, slotless })),
    };
    const sheet = { ...fixture.sheet, spellcasting: { ability: granted ? '' : spell.target ? 'charisma' : 'intelligence', modifier: { value: granted ? 0 : 3, derivation: [] }, spells: [projection] }, resources: [], capabilities: [] };
    let saved: unknown = null;
    let posts = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('entry_id')).toBe(entry);
      expect(Number(query.get('slot_level') ?? 0)).toBe(slot);
      const cost = choice.id === 'shake' ? 'action' : choice.id === 'move-lights' || choice.id === 'move-eye' ? 'bonus-action' : 'magic-action';
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'scene-1', available: true,
        targets: [target], options: [choice.label], costs: choice.id === 'perceive' ? [] : [{ resource_id: cost, amount: 1 },
          ...(companion || slot ? [{ resource_id: companion ? 'dragon-companion' : 'spell-slot-' + slot, amount: 1 }] : [])], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req = route.request().postDataJSON();
      expect(req.intent).toMatchObject(intent);
      expect(req.target_id).toBe(target.id);
      expect(req.intent.slot_level ?? 0).toBe(slot);
      posts++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: spell.id, label: spell.label, choice: choice.id,
        slot_level: companion ? 5 : slot, slots_before: 2, slots_after: slot ? 1 : 2, time_before: 0, time_after: 0, results: [], source_ids: [], reason: choice.result };
      saved = { action_id: req.action_id, turn_number: 4, narrative: choice.result, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: spell.label, outcome: choice.result, details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    if (granted) await expect(page.getByText("Dragon's Breath · Granted action · Exhale (Magic action; no slot)")).toBeVisible();
    const menu = page.getByLabel('Character action');
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    for (const cancel of [true, false]) {
      await menu.selectOption('spell-cast:' + spell.id);
      if (projection.choices.length) await page.getByLabel('Spell option').selectOption(choice.id);
      else await expect(page.getByLabel('Spell option')).toHaveCount(0);
      await expect(page.getByLabel('Spell slot level')).toHaveCount(slot ? 1 : 0);
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
      await page.getByLabel('Spell target').selectOption(target.id);
      await expect(confirm).toBeEnabled();
      if (cancel) {
        await menu.selectOption('');
        await expect(confirm).toHaveCount(0);
        expect(posts).toBe(0);
      }
    }
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText(choice.result);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
