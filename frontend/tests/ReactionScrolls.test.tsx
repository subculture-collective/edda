import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter } from '../src/api/types';
import { TrueStrike } from '../src/components/character/TrueStrike';
import { ReactionChoice } from '../src/components/combat/ReactionChoice';
import fixture from './fixtures/srd-check-sheet.json' with { type: 'json' };

const spell = (id: string, label: string, slot_levels: number[]) => ({ id, label, known: true, prepared: true, playable: true, components: [], components_available: true, slot_levels, source_id: id });
const scroll = (id: string, label: string, level: number) => ({ id: `scroll-${id}`, name: `Spell Scroll of ${label}`, item_type: 'misc', quantity: 1, equipped: false, properties: {}, spells: [spell(id, label, level ? [level] : [])] });
const staff = { id: 'staff', name: 'Quarterstaff', item_type: 'weapon', quantity: 1, equipped: true, properties: { srd521_id: 'quarterstaff' } };
const attack = { weapon: 'Claw', outcome: 'hit', total: 15, damage: 9, damage_type: 'slashing', target: 'Mira' };
const fight = (pending: object) => ({ id: 'e', status: 'active', round: 1, turn: 0, actors: [{ id: 'bones', name: 'Bones' }], reaction: { available: true, pending: { target_id: 'bones', ...pending } } }) as unknown as Encounter;
const sheet = { ...fixture.sheet, resources: [] } as unknown as CharacterSheetProjection;
const show = (node: ReactNode) => render(<QueryClientProvider client={new QueryClient()}>{node}</QueryClientProvider>);

/** Serves the inventory and records what each preview asks for. */
function serve(items: object[]) {
  const asked: Record<string, string>[] = [];
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const { pathname, searchParams } = new URL(url, 'http://edda.test');
    if (pathname.endsWith('/character/inventory')) return Response.json(items);
    if (!pathname.endsWith('/character/action-preview')) return Response.json(null);
    const intent = Object.fromEntries(searchParams);
    asked.push(intent);
    return Response.json({ intent, rules_version: 'srd-5.2.1', expected_revision: 'r', available: false, reason: 'Asked.', targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] });
  }));
  return asked;
}

afterEach(() => vi.unstubAllGlobals());

it.each([
  ['Shield', scroll('shield', 'Shield', 1), { shield: { attack, armor_class: 12 } }, 'combat-shield', 'spending your reaction and a spell slot or a Spell Scroll'],
  ['Counterspell', scroll('counterspell', 'Counterspell', 3), { foe_spell: { spell: 'hold-person' } }, 'combat-counterspell', 'spending your reaction and a level 3 or higher spell slot or a Spell Scroll'],
  ['Hellish Rebuke', scroll('hellish-rebuke', 'Hellish Rebuke', 1), { damaged: { attack, index: 0, taken: 9, hellish_rebuke: true } }, 'combat-hellish-rebuke', 'You may answer with Hellish Rebuke'],
])('answers with a %s scroll when no spell slot is left', async (label, item, pending, kind, text) => {
  const asked = serve([item]);
  show(<ReactionChoice campaignId="c" actorId="a" sheet={sheet} encounter={fight(pending)} />);
  await userEvent.click(await screen.findByRole('button', { name: `Preview ${label} from Spell Scroll of ${label}` }));
  expect(screen.getByText(new RegExp(text))).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: `Preview ${label}` })).not.toBeInTheDocument();
  await userEvent.click(await screen.findByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Asked.')).toBeInTheDocument();
  expect(asked).toEqual([{ actor_id: 'a', kind, item_id: item.id }]);
});

it('says that a hit which met the player’s own step comes before the step', async () => {
  serve([]);
  const { unmount } = show(<ReactionChoice campaignId="c" actorId="a" sheet={sheet} encounter={fight({ leaving: true, shield: { attack, armor_class: 12 } })} />);
  expect(await screen.findByText(/haven’t moved yet/)).toBeInTheDocument();
  unmount();
  show(<ReactionChoice campaignId="c" actorId="a" sheet={sheet} encounter={fight({ shield: { attack, armor_class: 12 } })} />);
  expect(await screen.findByText(/which is waiting/)).not.toHaveTextContent('moved yet');
});

it('answers Magic Missile with Shield, and with Counterspell when that can be cast', async () => {
  serve([]);
  const slots = { ...sheet, resources: [{ id: 'spell-slot-1', current: 1 }, { id: 'spell-slot-3', current: 1 }] } as unknown as CharacterSheetProjection;
  const { unmount } = show(<ReactionChoice campaignId="c" actorId="a" sheet={slots} encounter={fight({ foe_spell: { spell: 'magic-missile', shield: true } })} />);
  expect(await screen.findByText(/casting Magic Missile at you.*Shield.*no damage.*Counterspell/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Preview Shield' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Preview Counterspell' })).toBeInTheDocument();
  unmount();
  show(<ReactionChoice campaignId="c" actorId="a" sheet={slots} encounter={fight({ foe_spell: { spell: 'magic-missile', shield: true, uncountered: true } })} />);
  expect(await screen.findByText(/casting Magic Missile at you/)).not.toHaveTextContent('Counterspell');
  expect(screen.getByRole('button', { name: 'Preview Shield' })).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Preview Counterspell' })).not.toBeInTheDocument();
});

it('casts True Strike from a scroll, or with the cantrip when both are there', async () => {
  const strike = scroll('true-strike', 'True Strike', 0);
  const asked = serve([staff, strike]);
  const { unmount } = show(<TrueStrike campaignId="c" actorId="a" known={false} />);
  const preview = async () => {
    await userEvent.selectOptions(await screen.findByLabelText('True Strike weapon'), 'staff');
    await userEvent.click(screen.getByRole('button', { name: 'Preview True Strike' }));
    expect(await screen.findByText('Asked.')).toBeInTheDocument();
  };
  await preview();
  unmount();
  show(<TrueStrike campaignId="c" actorId="a" known />);
  await preview();
  await userEvent.selectOptions(screen.getByLabelText('Cast True Strike from'), strike.id);
  await preview();
  const cantrip = { actor_id: 'a', kind: 'martial-attack', entry_id: 'staff+true-strike-normal' };
  expect(asked).toEqual([{ ...cantrip, item_id: strike.id }, cantrip, { ...cantrip, item_id: strike.id }]);
});

it('hides True Strike from a character with no way to cast it', async () => {
  serve([staff]);
  show(<TrueStrike campaignId="c" actorId="a" known={false} />);
  await vi.waitFor(() => expect(fetch).toHaveBeenCalled());
  expect(screen.queryByRole('region', { name: 'True Strike' })).not.toBeInTheDocument();
});

it('answers a hit with Shield beside the features that lower its damage', async () => {
  const asked = serve([{ ...scroll('shield', 'Shield', 1), id: 'cube', name: 'Cube of Force', properties: { srd521_id: 'cube-of-force' }, magic_item: { id: 'cube-of-force', gives: '' } }]);
  const slots = { ...sheet, capabilities: [{ id: 'uncanny-dodge', label: 'Uncanny Dodge', playable: true, source_id: 'x' }], resources: [{ id: 'spell-slot-1', current: 1 }] } as unknown as CharacterSheetProjection;
  show(<ReactionChoice campaignId="c" actorId="a" sheet={slots} encounter={fight({ deflect: { attack, index: 0, feature: 'uncanny-dodge' }, shield: { attack, armor_class: 12 } })} />);
  expect(await screen.findByText(/Uncanny Dodge to halve it, spending your reaction, cast Shield for \+5 Armor Class.*a spell slot or a magic item, or decline/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Preview Uncanny Dodge' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Preview Shield' })).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview Shield from Cube of Force' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Asked.')).toBeInTheDocument();
  expect(asked).toEqual([{ actor_id: 'a', kind: 'combat-shield', item_id: 'cube' }]);
});

it('offers the Ioun Stone that cancels a spell, also when nothing can counter it', async () => {
  const asked = serve([]);
  show(<ReactionChoice campaignId="c" actorId="a" sheet={sheet} encounter={fight({ foe_spell: { spell: 'hold-person', stone: 'Ioun Stone of Absorption', uncountered: true } })} />);
  expect(await screen.findByText(/casting Hold Person/)).toHaveTextContent('Ioun Stone of Absorption');
  expect(screen.queryByRole('button', { name: 'Preview Counterspell' })).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview Ioun Stone of Absorption' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Asked.')).toBeInTheDocument();
  expect(asked).toEqual([{ actor_id: 'a', kind: 'combat-absorb-spell' }]);
});
