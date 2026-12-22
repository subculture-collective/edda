import { expect, type Page } from '@playwright/test';
import { heroProfile } from '../fixtures/data';

// Walks a new Crunch campaign to the choice between the character interview and
// the guided form.
export async function reachCharacterMethod(page: Page, rules = /Supported SRD slice/) {
  await page.goto('/new');
  await page.getByRole('button', { name: /Campaign interview/ }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.getByLabel('Your campaign notes').fill('A hopeful frontier');
  await page.getByRole('button', { name: 'Send reply' }).click();
  await page.getByRole('button', { name: rules }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await expect(page.getByRole('button', { name: /Character interview/ })).toBeVisible();
}

// The interview still makes the fixed Human Acolyte Cleric.
export async function reachInterviewedCleric(page: Page) {
  const profile = { ...heroProfile, name: 'Mira', concept: 'Human Cleric', background: 'Acolyte', rules_choices: { origin: 'Human', class: 'Cleric', background: 'Acolyte' } };
  await page.route('**/campaigns/start/character-interview', route => route.fulfill({ json: { session_id: 'cleric', message: 'Who are you?', done: false } }));
  await page.route('**/campaigns/start/character-interview/cleric', route => route.fulfill({ json: { session_id: 'cleric', message: 'Ready to begin.', done: true, profile } }));
  await reachCharacterMethod(page);
  await page.getByRole('button', { name: /Character interview/ }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.getByLabel('Your character notes').fill('A Human Acolyte Cleric');
  await page.getByRole('button', { name: 'Send reply' }).click();
}

// Makes the guided form's class picks: one option ID per select, and the option
// names to tick per list.
export async function makePicks(page: Page, picks: Record<string, string | readonly string[]>) {
  for (const [label, value] of Object.entries(picks)) {
    if (typeof value === 'string') await page.getByLabel(label, { exact: true }).selectOption(value);
    else for (const name of value) await page.getByRole('group', { name: new RegExp(`^${label}: \\d+ of \\d+ chosen$`) }).getByRole('checkbox', { name, exact: true }).check();
  }
}

export const fighterPicks = { Size: 'medium', 'Class skills': ['Acrobatics', 'Perception'], 'Fighting Style': 'defense', 'Weapons to master': ['Greatsword', 'Flail', 'Javelin'] };
