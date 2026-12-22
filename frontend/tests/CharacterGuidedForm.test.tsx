import { useState } from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { ConfirmationPanel } from '../src/components/start/ConfirmationPanel';
import { CharacterGuidedForm, type CharacterGuidedFormData } from '../src/components/start/CharacterGuidedForm';

import creationOptions from './fixtures/creation-options.json';
import type { CreationCatalogue } from '../src/api/types';
import { creationSummary, prunePicks, requiredCount, startingChoices } from '../src/lib/creationChoices';

const catalogue = creationOptions as unknown as CreationCatalogue;
const blank: CharacterGuidedFormData = { name: '', race: '', class: '', background: '', alignment: '' };

function Harness({ submit }: { submit: (value: CharacterGuidedFormData) => void }) {
  const [value, setValue] = useState(blank);
  return <CharacterGuidedForm value={value} onChange={setValue} onSubmit={submit} catalogue={catalogue} />;
}

async function pickFighter(user: ReturnType<typeof userEvent.setup>) {
  await user.selectOptions(screen.getByLabelText('Class'), 'Fighter');
  await user.selectOptions(screen.getByLabelText('Background'), 'Soldier');
  await user.selectOptions(screen.getByLabelText('Alignment'), 'Lawful Good');
  await user.selectOptions(screen.getByLabelText('Size'), 'medium');
  await user.selectOptions(screen.getByLabelText('Fighting Style'), 'defense');
  for (const name of ['Acrobatics', 'Perception', 'Greatsword', 'Flail', 'Javelin']) await user.click(screen.getByRole('checkbox', { name }));
}

it('blocks an unfinished Crunch character and submits the finished choices', async () => {
  const submit = vi.fn();
  render(<Harness submit={submit} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText('Character name'), 'Mira');
  await pickFighter(user);
  await user.click(screen.getByRole('checkbox', { name: 'Javelin' }));
  await user.click(screen.getByRole('button', { name: 'Continue to confirmation' }));
  expect(submit).not.toHaveBeenCalled();
  expect(screen.getByText('Finish your Human Fighter choices: weapons to master.')).toBeVisible();
  await user.click(screen.getByRole('checkbox', { name: 'Javelin' }));
  // A full list takes no more.
  expect(screen.getByRole('checkbox', { name: 'Glaive' })).toBeDisabled();
  await user.click(screen.getByRole('button', { name: 'Continue to confirmation' }));
  expect(submit).toHaveBeenCalledWith({ name: 'Mira', race: 'Human', class: 'Fighter', background: 'Soldier', alignment: 'Lawful Good', picks: { size: ['medium'], class_skills: ['acrobatics', 'perception'], style: ['defense'], masteries: ['Greatsword', 'Flail', 'Javelin'] } });
});

it('offers each species its own choices and keeps them when the class changes', async () => {
  const submit = vi.fn();
  render(<Harness submit={submit} />);
  const user = userEvent.setup();
  await user.type(screen.getByLabelText('Character name'), 'Mira');
  await user.selectOptions(screen.getByLabelText('Species'), 'Elf');
  await user.selectOptions(screen.getByLabelText('Elven Lineage'), 'high-elf');
  expect(screen.getByText(/^Prestidigitation, which you can change/)).toBeVisible();
  await user.selectOptions(screen.getByLabelText('Skill from your species'), 'perception');
  await user.selectOptions(screen.getByLabelText("Ability for your species' spells"), 'charisma');
  await user.selectOptions(screen.getByLabelText('Class'), 'Fighter');
  expect(screen.getByLabelText('Species')).toHaveValue('Elf');
  expect(screen.getByLabelText('Elven Lineage')).toHaveValue('high-elf');
  // An Elf is always Medium, and its Perception is no longer a class choice.
  expect(screen.queryByLabelText('Size')).not.toBeInTheDocument();
  expect(screen.queryByRole('checkbox', { name: 'Perception' })).not.toBeInTheDocument();
  await user.selectOptions(screen.getByLabelText('Class'), 'Wizard');
  // The lineage already gives Prestidigitation.
  expect(screen.queryByRole('checkbox', { name: 'Prestidigitation' })).not.toBeInTheDocument();
  await user.selectOptions(screen.getByLabelText('Elven Lineage'), 'drow');
  expect(screen.getByRole('checkbox', { name: 'Prestidigitation' })).toBeInTheDocument();
  await user.selectOptions(screen.getByLabelText('Species'), 'Dwarf');
  expect(screen.queryByLabelText('Elven Lineage')).not.toBeInTheDocument();
});

it('sends the species and sums up its Hit Points', () => {
  const origin = { race: 'Dwarf', class: 'Barbarian', background: 'Soldier' };
  const choices = startingChoices(catalogue, origin, 'Neutral Good', { class_skills: ['nature', 'survival'], masteries: ['Club', 'Dagger'] });
  expect(choices).toEqual({ species: 'dwarf', alignment: 'Neutral Good', class_skills: ['nature', 'survival'], masteries: ['Club', 'Dagger'] });
  expect(creationSummary(catalogue, origin, choices)).toMatch(/^SRD 5\.2\.1 Dwarf Soldier Barbarian, level 1 · 15 HP .* other skills: Athletics, Intimidation ·/);
});

it('drops the picks a later change closes', () => {
  // The Soldier gives Athletics, so it leaves the class skills.
  expect(prunePicks(catalogue, { race: 'Human', class: 'Fighter', background: 'Soldier' }, { class_skills: ['athletics', 'history'] }).class_skills).toEqual(['history']);
  // A spell that leaves the spellbook is no longer prepared.
  expect(prunePicks(catalogue, { race: 'Human', class: 'Wizard', background: 'Sage' }, { book: ['alarm'], prepared: ['alarm', 'shield'] }).prepared).toEqual(['alarm']);
  const cantrips = catalogue.classes.find(entry => entry.name === 'Cleric')!.picks.find(pick => pick.field === 'cantrips')!;
  expect([requiredCount(cantrips, { order: ['protector'] }), requiredCount(cantrips, { order: ['thaumaturge'] })]).toEqual([3, 4]);
});

it('limits a character name to 64 characters, counted as the server counts them', async () => {
  const submit = vi.fn();
  render(<Harness submit={submit} />);
  const user = userEvent.setup();
  await pickFighter(user);
  // Each of these is two UTF-16 units and one code point.
  const longest = '🜂'.repeat(64);
  await user.click(screen.getByLabelText('Character name'));
  await user.paste(`${longest}a`);
  await user.click(screen.getByRole('button', { name: 'Continue to confirmation' }));
  expect(submit).not.toHaveBeenCalled();
  expect(screen.getByText('Use 64 characters or fewer')).toBeVisible();
  await user.clear(screen.getByLabelText('Character name'));
  await user.paste(`  ${longest}  `);
  await user.click(screen.getByRole('button', { name: 'Continue to confirmation' }));
  expect(submit).toHaveBeenCalledWith(expect.objectContaining({ name: longest }));
});

it('leaves Back usable and disables Begin when confirmation still requires choices',()=>{
 render(<ConfirmationPanel campaignName="Test" campaignProfile={{genre:'fantasy',tone:'hopeful',themes:[]}} characterProfile={{name:'Mira'}} onBegin={vi.fn()} onBack={vi.fn()} canBegin={false} incompleteMessage="Choose a supported origin." />);
 expect(screen.getByRole('button',{name:'Begin adventure'})).toBeDisabled();
 expect(screen.getByRole('button',{name:'Back'})).toBeEnabled();
 expect(screen.getByText('Choose a supported origin.')).toBeVisible();
});
