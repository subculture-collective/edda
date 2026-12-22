import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { RulesSheet } from '../src/components/character/RulesSheet';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { CharacterSheet } from '../src/components/character/CharacterSheet';
import { getCampaignCharacter } from '../src/api/characters';
import { character } from './fixtures/data';
import type { CharacterSheetProjection } from '../src/api/types';
import fixture from './fixtures/srd-check-sheet.json';
it('displays server-derived values and inspectable terms without a client XP formula', async () => {
 const value = { value: 5, derivation: [{ label: 'Strength', value: 3, source_id: 'srd-5.2.1:content/character/ability-modifiers' }, { label: 'Proficiency', value: 2, source_id: 'srd-5.2.1:content/character/proficiency' }] };
 const sheet: CharacterSheetProjection = { coverage: { rules_version: '5.2.1', status: 'partial', full_support: false, qualified_register_entries: 0, register_entries: 62, planned_character_scopes: 344, planned_world_scopes: 335, planned_spell_item_scopes: 753, supported_scope: 'Fixture-only supported scope.' }, rules_version: 'srd-5.2.1', scope: 'fixture', abilities: {}, proficiency: value, saves: {}, skills: { athletics: value }, passive_perception: value, hp: { ...value, value: 9 }, max_hp: { ...value, value: 12 }, defenses: {}, resources: [{ id: 'second-wind', label: 'Second Wind', current: 1, maximum: 2, source_id: 'srd-5.2.1:content/fighter/second-wind' }], capabilities: [{ id: 'attack', label: 'Attack', playable: false, source_id: 'srd-5.2.1:content/actions/attack' }], progression: { current_xp: 125, level_xp: 0, next_level_xp: 300, source_id: 'srd-5.2.1:content/character/level-advancement' } };
 render(<RulesSheet sheet={sheet} />);
 expect(screen.getByText('HP 9 / 12 · XP 125 / 300')).toBeVisible();
 expect(screen.getByText('Second Wind: 1 / 2')).toBeVisible();
 expect(screen.getByText('Attack (read only)')).toBeVisible();
 expect(screen.getByText(/344 character\/advancement scopes, 335 world scopes and 753 spell\/item source families/)).toBeVisible();
 expect(screen.getByText(/Edda does not claim Full Rules support/)).toBeVisible();
 await userEvent.click(screen.getAllByText('+5')[0]);
 expect(screen.getAllByText('Strength: 3')[0]).toBeVisible();
 expect(screen.getAllByText('srd-5.2.1:content/character/proficiency')[0]).toBeVisible();
});

vi.mock('../src/api/characters', () => ({ getCampaignCharacter: vi.fn() }));
it.each(['legacy', 'srd-5.2.1'])('keeps the %s character adapter readable', async (version) => {
 vi.mocked(getCampaignCharacter).mockResolvedValue({ ...character(), rules_version: version, sheet_unavailable: version === 'srd-5.2.1' ? 'Unsupported fixture build' : undefined });
 render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><CharacterSheet campaignId="alpha" /></QueryClientProvider>);
 if (version === 'legacy') { expect(await screen.findByText('Experience')).toBeVisible(); expect(screen.queryByText('Unsupported fixture build')).not.toBeInTheDocument(); }
 else { expect(await screen.findByText('Unsupported fixture build')).toBeVisible(); expect(screen.getByText(/A scout · HP 10 \/ 10/)).toBeVisible(); expect(screen.queryByText('Experience')).not.toBeInTheDocument(); }
});

it('describes supported Action Surge separately from bounded Tactical Mind', () => {
 const sheet = structuredClone(fixture.sheet) as CharacterSheetProjection;
 sheet.capabilities.push(
  { id: 'action-surge', label: 'Action Surge', playable: true, source_id: 'srd-5.2.1:content/fighter/action-surge' },
  { id: 'tactical-mind', label: 'Tactical Mind', playable: false, source_id: 'srd-5.2.1:content/fighter/tactical-mind' },
 );
 render(<RulesSheet sheet={sheet} />);
 expect(screen.getByText('Action Surge (supported)')).toBeVisible();
 expect(screen.getByText('Tactical Mind (saved failed-check window only)')).toBeVisible();
 expect(screen.getByText(/Action Surge supports one extra Action except Magic on your owned active ordinary encounter turn/)).toBeVisible();
});

it('shows a Wizard its spellbook and says casting is not playable', () => {
 const sheet = structuredClone(fixture.sheet) as CharacterSheetProjection;
 sheet.spellbook = { size: 'Tiny', weight_lb: 3, pages: 100, appearance: 'ash-grey cover', material: 'oiled leather', cantrips: ['acid-splash'], book: ['magic-missile', 'shield'], prepared: ['shield'], prepared_max: 4, source_ids: ['srd-5.2.1:content/wizard/spellcasting'] };
 render(<RulesSheet sheet={sheet} />);
 expect(screen.getByText(/Tiny spellbook, 3 lb, 100 pages; ash-grey cover; oiled leather\. Only you or a creature that casts Identify on it can read it/)).toBeVisible();
 expect(screen.getByText('Book: magic-missile, shield')).toBeVisible();
 expect(screen.getByText('Prepared (1 of 4): shield')).toBeVisible();
 expect(screen.getByText('Casting these spells is not playable yet.')).toBeVisible();
});

it('shows no spellbook to a character without one', () => {
 render(<RulesSheet sheet={structuredClone(fixture.sheet) as CharacterSheetProjection} />);
 expect(screen.queryByLabelText('Spellbook')).not.toBeInTheDocument();
});

it('lists a feat grant’s saved choice and the entry its linked choices take', () => {
 const sheet = structuredClone(fixture.sheet) as CharacterSheetProjection;
 sheet.scope = 'cleric-1-feat-selection-isolated-fixture';
 sheet.feat_grants = [
  { grant: 'background', label: 'Background origin feat (Acolyte)', feat: 'skilled', name: 'Skilled', category: 'origin', detail: 'proficiency in Stealth, Perception, Thieves Tools', source_id: 'srd-5.2.1:character/origin/acolyte' },
  { grant: 'versatile', label: 'Human Versatile origin feat', compose: ['versatile/magic-initiate/list=cleric|druid|wizard+ability=intelligence|wisdom|charisma+cantrips=ID,ID+spell=ID'], source_id: 'srd-5.2.1:character/species/human/versatile' },
 ];
 render(<RulesSheet sheet={sheet} />);
 const feats = screen.getByRole('region', { name: 'Feats' });
 expect(feats).toHaveTextContent('Background origin feat (Acolyte): Skilled (proficiency in Stealth, Perception, Thieves Tools)');
 expect(feats).toHaveTextContent('Human Versatile origin feat: open. Its linked choices aren’t offered in the web app yet; the terminal takes /choose versatile/magic-initiate/list=cleric|druid|wizard+ability=intelligence|wisdom|charisma+cantrips=ID,ID+spell=ID');
});

it('lists a class character’s background feat without test wording', () => {
 const sheet = structuredClone(fixture.sheet) as CharacterSheetProjection;
 sheet.scope = 'fighter-1-features-isolated-fixture';
 sheet.feat_grants = [{ grant: 'background', label: 'Background origin feat (Criminal)', feat: 'alert', name: 'Alert', category: 'origin', source_id: 'srd-5.2.1:character/origin/criminal' }];
 render(<RulesSheet sheet={sheet} />);
 const feats = screen.getByRole('region', { name: 'Feats' });
 expect(feats).toHaveTextContent('Background origin feat (Criminal): Alert');
 expect(feats).not.toHaveTextContent(/isolated|fixture/i);
});

it('shows the saved starting assignment only when supplied by the server', () => {
  const sheet = fixture.sheet as unknown as CharacterSheetProjection;
  const summary = 'Starting scores (Standard Array, Soldier): STR 15 + 1, DEX 14 + 1, CON 13 + 1, INT 8, WIS 10, CHA 12';
  const { rerender } = render(<RulesSheet sheet={{ ...sheet, starting_scores: summary }} />);
  expect(screen.getByText(summary)).toBeVisible();
  rerender(<RulesSheet sheet={sheet} />);
  expect(screen.queryByText(summary)).toBeNull();
});
