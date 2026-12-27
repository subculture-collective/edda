import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import type { CharacterSheetProjection, Encounter } from '../src/api/types';
import { ActionPreviewPanel } from '../src/components/character/ActionPreviewPanel';
import { EncounterSummary } from '../src/components/combat/EncounterSummary';
import { ReactionChoice } from '../src/components/combat/ReactionChoice';
import fixture from './fixtures/srd-check-sheet.json' with { type: 'json' };

const can = (id: string, label: string) => ({ id, label, source_id: 's', playable: true });
const sheet = { ...fixture.sheet, resources: [], capabilities: [can('form-attack:multiattack', 'Lion: Multiattack'), can('form-attack:rend', 'Lion: Rend'), can('form-attack:nimble-escape', 'Lion: Nimble Escape')] } as unknown as CharacterSheetProjection;
const fight = { id: 'e', status: 'active', round: 1, turn: 0, budget: {}, actors: [{ id: 'bones', name: 'Bones', shape: { form: 'dire-wolf' } }], reaction: { available: true, pending: { target_id: 'bones', weapon_id: '00000000-0000-0000-0000-000000000000', form: 'form-attack:rend' } } } as unknown as Encounter;
const show = (node: ReactNode) => render(<QueryClientProvider client={new QueryClient()}>{node}</QueryClientProvider>);

/** Records what each preview asks for. */
function serve() {
  const asked: Record<string, string>[] = [];
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const { pathname, searchParams } = new URL(url, 'http://edda.test');
    if (pathname.endsWith('/character/inventory')) return Response.json([]);
    if (!pathname.endsWith('/character/action-preview')) return Response.json(null);
    const intent = Object.fromEntries(searchParams);
    asked.push(intent);
    return Response.json({ intent, rules_version: 'srd-5.2.1', expected_revision: 'r', available: false, reason: 'Asked.', targets: [], options: [], costs: [], cost_status: 'encounter', source_ids: [] });
  }));
  return asked;
}

afterEach(() => vi.unstubAllGlobals());

it('offers the actions of the Beast that the character is', async () => {
  const asked = serve();
  show(<ActionPreviewPanel campaignId="c" actorId="a" sheet={sheet} />);
  const action = screen.getByLabelText('Character action');
  await userEvent.selectOptions(action, 'Lion: Multiattack (action)');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Asked.')).toBeInTheDocument();
  await userEvent.click(screen.getByRole('checkbox', { name: /Knock the creature out/ }));
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await userEvent.selectOptions(action, 'Nimble Escape: Hide (Bonus Action)');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await screen.findByText('Asked.');
  expect(asked).toEqual([
    { actor_id: 'a', kind: 'combat-wild-shape', entry_id: 'form-attack:multiattack' },
    { actor_id: 'a', kind: 'combat-wild-shape', entry_id: 'form-attack:multiattack+knock-out' },
    { actor_id: 'a', kind: 'combat-hide', entry_id: 'cunning-action' },
  ]);
});

it('adds Primal Strike to the attack of a form, and to nothing that makes no attack', async () => {
  const asked = serve();
  const druid = { ...sheet, capabilities: [...sheet.capabilities, can('primal-strike', 'Primal Strike')] } as CharacterSheetProjection;
  show(<ActionPreviewPanel campaignId="c" actorId="a" sheet={druid} />);
  const action = screen.getByLabelText('Character action');
  await userEvent.selectOptions(action, 'Lion: Rend (action)');
  await userEvent.selectOptions(screen.getByLabelText('Class feature on this attack'), 'Primal Strike (Fire, first hit of your turn)');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Asked.')).toBeInTheDocument();
  await userEvent.selectOptions(action, 'Nimble Escape: Hide (Bonus Action)');
  expect(screen.queryByLabelText('Class feature on this attack')).toBeNull();
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await screen.findByText('Asked.');
  expect(asked).toEqual([
    { actor_id: 'a', kind: 'combat-wild-shape', entry_id: 'form-attack:rend+primal-fire' },
    { actor_id: 'a', kind: 'combat-hide', entry_id: 'cunning-action' },
  ]);
});

it('strikes at a departing foe with the attack of the shape', async () => {
  const asked = serve();
  show(<><EncounterSummary encounter={fight} /><ReactionChoice campaignId="c" actorId="a" sheet={sheet} encounter={fight} /></>);
  expect(screen.getByText('Bones: in the shape of a Beast (dire wolf)')).toBeInTheDocument();
  expect(screen.getByText(/one Opportunity Attack with your Rend before/)).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview opportunity attack' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Asked.')).toBeInTheDocument();
  expect(asked).toEqual([{ actor_id: 'a', kind: 'combat-react', entry_id: 'form-attack:rend' }]);
});
