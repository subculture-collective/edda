import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter } from '../src/api/types';
import { SpaceRulingControl } from '../src/components/character/SpaceRulingControl';
import { ReactionChoice } from '../src/components/combat/ReactionChoice';

vi.mock('../src/components/character/ActionPreviewPanel', () => ({
  ActionPreviewPanel: ({ initialSelection }: { readonly initialSelection?: string }) => <p>Preview of {initialSelection}</p>,
}));

const attack = { weapon: 'Shortbow', outcome: 'hit', total: 20, damage: 9, damage_type: 'piercing', target: 'Mira' };
const fight = (pending: object) => ({ id: 'e', status: 'active', round: 1, turn: 0, actors: [{ id: 'bones', name: 'Bones' }], reaction: { available: true, pending: { target_id: 'bones', ...pending } } }) as unknown as Encounter;
const goliath = { capabilities: [{ id: 'stones-endurance', playable: true }], resources: [{ id: 'stones-endurance', current: 1, max: 2 }] } as unknown as CharacterSheetProjection;
const show = (node: ReactNode) => render(<QueryClientProvider client={new QueryClient()}>{node}</QueryClientProvider>);

afterEach(() => vi.unstubAllGlobals());

it("offers Stone's Endurance alone when nothing else can answer the hit", async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json([])));
  show(<ReactionChoice campaignId="c" actorId="a" sheet={goliath} encounter={fight({ deflect: { attack, index: 0, feature: 'stones-endurance' } })} />);
  expect(screen.getByRole('status')).toHaveTextContent("You may use Stone's Endurance to lower it by 1d12 plus your Constitution modifier, spending your reaction, or decline and take it.");
  expect(screen.queryByRole('button', { name: 'Preview Deflect Attacks' })).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: "Preview Stone's Endurance" }));
  expect(screen.getByText('Preview of combat-stones-endurance')).toBeInTheDocument();
});

it("offers Storm's Thunder after the damage", async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json([])));
  show(<ReactionChoice campaignId="c" actorId="a" sheet={goliath} encounter={fight({ damaged: { attack, index: 0, taken: 9, storms_thunder: true } })} />);
  expect(screen.getByRole('status')).toHaveTextContent("You may answer with Storm's Thunder");
  await userEvent.click(screen.getByRole('button', { name: "Preview Storm's Thunder" }));
  expect(screen.getByText('Preview of combat-storms-thunder')).toBeInTheDocument();
});

it('records a space ruling only after the GM confirms it', async () => {
  const sent: unknown[] = [];
  vi.stubGlobal('fetch', vi.fn(async (_url: string, init?: RequestInit) => {
    if (init?.method !== 'PUT') return Response.json({ actor_id: 'a', location_id: 'hall' });
    sent.push(JSON.parse(String(init.body)));
    return new Response(null, { status: 204 });
  }));
  show(<SpaceRulingControl campaignId="c" actorId="a" teleport large />);
  await userEvent.type(await screen.findByLabelText(/^Distance to a free space/), '30');
  await userEvent.type(screen.getByLabelText(/^That space’s distance from the foe/), '35');
  await userEvent.click(screen.getByRole('button', { name: 'Review teleport space' }));
  expect(screen.getByText('A free space the character can see, 30 feet away and 35 feet from the foe.')).toBeInTheDocument();
  expect(sent).toEqual([]);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm space ruling' }));
  expect(await screen.findByRole('status')).toHaveTextContent('Ruling recorded.');
  await userEvent.click(screen.getByRole('button', { name: 'There isn’t room' }));
  await userEvent.click(screen.getByRole('button', { name: 'Confirm space ruling' }));
  await screen.findByRole('status');
  expect(sent).toEqual([
    { actor_id: 'a', location_id: 'hall', teleport: { distance_feet: 30, foe_distance_feet: 35 } },
    { actor_id: 'a', location_id: 'hall', large_room: false },
  ]);
});
