import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, it, vi } from 'vitest';
import type { CharacterSheetProjection } from '../src/api/types';
import { ActionPreviewPanel } from '../src/components/character/ActionPreviewPanel';
import fixture from './fixtures/srd-check-sheet.json' with { type: 'json' };

const spell = (id: string, label: string, slot_levels: number[], choices?: { id: string; label: string }[], choice_required = false) => ({ id, label, known: true, prepared: true, components: [], components_available: true, slot_levels, source_id: id, choices, choice_required });
const wish = spell('wish', 'Wish', [9], [{ id: 'object', label: 'An object' }, { id: 'health', label: 'Instant Health' }], true);
const duplicates = [spell('fireball', 'Fireball', [3]), spell('light', 'Light', [], [{ id: 'white', label: 'White' }, { id: 'blue', label: 'Blue' }], true)];
const own = 'own-wish';
const scroll = { id: 'scroll', name: 'Spell Scroll of Wish', item_type: 'misc', quantity: 1, equipped: false, properties: {}, spells: [wish] };

/** Serves a character with a Wish and a scroll of it, and records what each request asks for. */
function show() {
  const previews: Record<string, string>[] = [], lists: Record<string, string>[] = [];
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const { pathname, searchParams } = new URL(url, 'http://edda.test');
    const asked = Object.fromEntries(searchParams);
    if (pathname.endsWith('/character/inventory')) return Response.json([scroll]);
    if (pathname.endsWith('/character/wish-spells')) {
      lists.push(asked);
      return Response.json({ item_id: asked.item_id ?? own, spells: duplicates });
    }
    if (!pathname.endsWith('/character/action-preview')) return Response.json(null);
    previews.push(asked);
    return Response.json({ intent: asked, rules_version: 'srd-5.2.1', expected_revision: 'r', available: false, reason: 'Asked.', targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] });
  }));
  const sheet = { ...fixture.sheet, resources: [], spellcasting: { spells: [wish] } } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="a" sheet={sheet} /></QueryClientProvider>);
  return { previews, lists };
}

afterEach(() => vi.unstubAllGlobals());

const choose = (label: string, value: string) => screen.findByLabelText(label).then(select => userEvent.selectOptions(select, value));
const ask = () => userEvent.click(screen.getByRole('button', { name: 'Preview action' }));

it('duplicates a spell with the character’s own Wish, or wishes for something else', async () => {
  const { previews, lists } = show();
  await choose('Character action', 'spell-cast:wish');
  expect(screen.getByLabelText('Spell slot level')).toHaveValue('9');
  await choose('Spell to duplicate', `fireball@${own}`);
  expect(screen.queryByLabelText('Spell option')).not.toBeInTheDocument();
  expect(screen.queryByLabelText('Spell slot level')).not.toBeInTheDocument();
  await ask();
  await vi.waitFor(() => expect(previews).toEqual([{ actor_id: 'a', kind: 'spell-cast', entry_id: 'fireball', item_id: own }]));
  await choose('Spell to duplicate', `light@${own}`);
  await choose('Spell option', 'blue');
  await ask();
  await vi.waitFor(() => expect(previews[1]).toEqual({ actor_id: 'a', kind: 'spell-cast', entry_id: 'light:blue', item_id: own }));
  await choose('Spell to duplicate', '');
  await choose('Spell option', 'health');
  await ask();
  await vi.waitFor(() => expect(previews[2]).toEqual({ actor_id: 'a', kind: 'spell-cast', entry_id: 'wish:health', slot_level: '9' }));
  expect(lists).toEqual([{ actor_id: 'a' }]);
});

it('duplicates a spell from a Spell Scroll of Wish', async () => {
  const { previews, lists } = show();
  await screen.findByRole('option', { name: /Wish from Spell Scroll of Wish/ });
  await choose('Character action', 'spell-cast:wish@scroll');
  await choose('Spell to duplicate', 'fireball@scroll');
  await ask();
  await vi.waitFor(() => expect(previews).toEqual([{ actor_id: 'a', kind: 'spell-cast', entry_id: 'fireball', item_id: 'scroll' }]));
  expect(lists).toEqual([{ actor_id: 'a', item_id: 'scroll' }]);
  await choose('Character action', 'spell-cast:wish');
  expect(await screen.findByLabelText('Spell to duplicate')).toHaveValue('');
});
