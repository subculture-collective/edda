import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import type { SceneForm } from '../src/api/types';
import { LiveAreasControl } from '../src/components/character/LiveAreasControl';
import { SceneFormControl } from '../src/components/character/SceneFormControl';

const show = (node: ReactNode) => render(<QueryClientProvider client={new QueryClient()}>{node}</QueryClientProvider>);
const here = [{ id: 'bones', label: 'Bones', detail: '20 feet from you' }, { id: 'rattle', label: 'Rattle' }];
const fireball: SceneForm = {
  actor_id: 'a', location_id: 'hall', spell: 'fireball', slot_level: 3, revision: 'r1', needed: true,
  title: 'Who is in the area of Fireball', help: 'Edda keeps no map, so say who stands in it.',
  fields: [
    { id: 'inside', label: 'Creatures in the area', kind: 'many', options: here },
    { id: 'half_cover', within: 'inside', label: 'Behind Half Cover', kind: 'many', options: here },
  ],
};
const guardian: SceneForm = {
  actor_id: 'a', location_id: 'hall', spell: 'guardian-of-faith', choice: 'live', revision: 'r2', needed: false,
  title: 'Who is near your Guardian of Faith now', help: 'Say who is near it.',
  fields: [
    { id: 'near', label: 'Creatures near the guardian', kind: 'many', options: here, value: ['bones'] },
    { id: 'note', label: 'Note', kind: 'text', max: 80, optional: true },
  ],
};

afterEach(() => vi.unstubAllGlobals());

function server(...answers: Response[]) {
  const sent: unknown[] = [];
  vi.stubGlobal('fetch', vi.fn(async (_url: string, init?: RequestInit) => {
    if (init?.method !== 'POST') return Response.json({ actor_id: 'a', live_areas: [guardian] });
    sent.push(JSON.parse(String(init.body)));
    return answers.shift() ?? new Response(null, { status: 204 });
  }));
  return sent;
}

it('asks about cover only for creatures in the area, and sends what the owner confirms', async () => {
  const sent = server();
  const saved = vi.fn();
  show(<SceneFormControl campaignId="c" form={fireball} onSaved={saved} />);
  expect(screen.getByRole('region', { name: 'Who is in the area of Fireball' })).toBeInTheDocument();
  expect(screen.queryByRole('group', { name: 'Behind Half Cover' })).not.toBeInTheDocument();
  await userEvent.click(within(screen.getByRole('group', { name: 'Creatures in the area' })).getByLabelText('Bones (20 feet from you)'));
  const cover = within(screen.getByRole('group', { name: 'Behind Half Cover' }));
  expect(cover.queryByLabelText('Rattle')).not.toBeInTheDocument();
  await userEvent.click(cover.getByLabelText('Bones (20 feet from you)'));
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  expect(within(screen.getByRole('list', { name: 'Your answers' })).getAllByRole('listitem').map(i => i.textContent)).toEqual(['Creatures in the area: Bones', 'Behind Half Cover: Bones']);
  expect(sent).toEqual([]);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  await vi.waitFor(() => expect(saved).toHaveBeenCalledOnce());
  expect(sent).toEqual([{ actor_id: 'a', location_id: 'hall', spell: 'fireball', slot_level: 3, revision: 'r1', values: { inside: ['bones'], half_cover: ['bones'] } }]);
});

it('sends the item that sets the size of the area back with the answers', async () => {
  const sent = server();
  show(<SceneFormControl campaignId="c" form={{ ...fireball, spell: 'fear', item_id: 'wand' }} />);
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  await vi.waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toMatchObject({ spell: 'fear', slot_level: 3, item_id: 'wand' });
});

it('drops the cover of a creature that is no longer in the area, and shows why the server refused', async () => {
  const sent = server(Response.json({ error: 'The scene changed. Preview it again.' }, { status: 409 }));
  const saved = vi.fn();
  show(<SceneFormControl campaignId="c" form={fireball} onSaved={saved} />);
  const inside = within(screen.getByRole('group', { name: 'Creatures in the area' }));
  await userEvent.click(inside.getByLabelText(/^Bones/));
  await userEvent.click(within(screen.getByRole('group', { name: 'Behind Half Cover' })).getByLabelText(/^Bones/));
  await userEvent.click(inside.getByLabelText(/^Bones/));
  await userEvent.click(inside.getByLabelText('Rattle'));
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('The scene changed. Preview it again.');
  expect(saved).not.toHaveBeenCalled();
  expect(sent).toMatchObject([{ values: { inside: ['rattle'], half_cover: [] } }]);
});

it("lists the caster's own lasting effects and answers with their choice", async () => {
  const sent = server();
  show(<LiveAreasControl campaignId="c" actorId="a" />);
  await userEvent.click(await screen.findByText('Who is near your Guardian of Faith now'));
  await userEvent.click(screen.getByLabelText('Rattle'));
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  expect(screen.getByRole('list', { name: 'Your answers' })).toHaveTextContent('Note: left blank');
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  await vi.waitFor(() => expect(sent).toEqual([{ actor_id: 'a', location_id: 'hall', spell: 'guardian-of-faith', choice: 'live', revision: 'r2', values: { near: ['bones', 'rattle'], note: [] } }]));
});

it('asks what a creature is only once it is chosen, and suggests the stat blocks', async () => {
  const sent = server();
  const block = (id: string, label: string) => ({ id: `block:${id}`, label: `What ${label} is`, kind: 'text' as const, max: 60, stat_block: true, when: { field: 'here', option: id } });
  show(<SceneFormControl campaignId="c" form={{
    actor_id: 'a', location_id: 'hall', spell: 'company', revision: 'r3', needed: true, title: 'Who is with you', help: 'Say who is here.',
    fields: [{ id: 'here', label: 'Creatures you can see', kind: 'many', options: here }, block('bones', 'Bones'), block('rattle', 'Rattle')],
    stat_blocks: ['Commoner', 'Skeleton'],
  }} />);
  expect(screen.queryByLabelText(/^What/)).not.toBeInTheDocument();
  await userEvent.click(screen.getByLabelText('Rattle'));
  await userEvent.type(screen.getByLabelText('What Rattle is'), 'Skeleton');
  await userEvent.click(screen.getByLabelText('Rattle'));
  await userEvent.click(screen.getByLabelText(/^Bones/));
  const asked = screen.getByLabelText('What Bones is');
  expect(asked).toBeRequired();
  expect([...document.getElementById(asked.getAttribute('list') ?? '')?.querySelectorAll('option') ?? []].map(o => o.value)).toEqual(['Commoner', 'Skeleton']);
  await userEvent.type(asked, 'Commoner');
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  expect(within(screen.getByRole('list', { name: 'Your answers' })).getAllByRole('listitem')).toHaveLength(2);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  await vi.waitFor(() => expect(sent).toMatchObject([{ values: { here: ['bones'], 'block:bones': ['Commoner'] } }]));
});

it('has the storyteller answer, with what the player is trying to do', async () => {
  const sent = server(Response.json({ error: 'The storyteller gave no usable answer.' }, { status: 502 }));
  const saved = vi.fn();
  show(<SceneFormControl campaignId="c" form={fireball} onSaved={saved} />);
  await userEvent.type(screen.getByLabelText('Tell the storyteller your aim (optional)'), 'Both of them');
  await userEvent.click(screen.getByRole('button', { name: 'Ask the storyteller' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('The storyteller gave no usable answer.');
  expect(saved).not.toHaveBeenCalled();
  await userEvent.click(screen.getByRole('button', { name: 'Ask the storyteller' }));
  await vi.waitFor(() => expect(saved).toHaveBeenCalledOnce());
  expect(vi.mocked(fetch).mock.calls.map(c => String(c[0]))).toEqual(Array(2).fill(expect.stringMatching(/\/campaigns\/c\/rulings\/spell-scene\/ask$/)));
  expect(sent[1]).toEqual({ actor_id: 'a', location_id: 'hall', spell: 'fireball', slot_level: 3, revision: 'r1', values: {}, note: 'Both of them' });
});

it("sends the storyteller the player's own part, and needs the question a power is asked", async () => {
  const sent = server();
  show(<SceneFormControl campaignId="c" form={{ ...guardian, needed: true, title: 'What the dead answer', asks: 'Your question', fields: [
    { id: 'corpse', label: 'The corpse', kind: 'one', player: true, options: here },
    { id: 'answer', label: 'Answer', kind: 'text', max: 80 },
  ] }} />);
  await userEvent.selectOptions(screen.getByLabelText('The corpse'), 'bones');
  await userEvent.click(screen.getByRole('button', { name: 'Ask the storyteller' }));
  expect(screen.getByLabelText('Your question')).toBeInvalid();
  expect(sent).toEqual([]);
  await userEvent.type(screen.getByLabelText('Your question'), 'Who did this?{Enter}');
  await vi.waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toMatchObject({ values: { corpse: ['bones'] }, note: 'Who did this?' });
});

it('leaves the storyteller out of a form that asks only the player', async () => {
  const sent = server();
  show(<SceneFormControl campaignId="c" form={{ ...guardian, needed: true, title: 'Who comes along with Word of Recall', fields: [
    { id: 'who', label: 'Who goes with you, at most 5', kind: 'many', player: true, options: here },
  ] }} />);
  expect(screen.queryByRole('button', { name: 'Ask the storyteller' })).toBeNull();
  await userEvent.click(screen.getByLabelText(/Rattle/));
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  await vi.waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toMatchObject({ values: { who: ['rattle'] } });
});

it('asks nothing that hangs on a question it no longer asks', async () => {
  const sent = server();
  const yes = [{ id: 'yes', label: 'Yes' }, { id: 'no', label: 'No' }];
  show(<SceneFormControl campaignId="c" form={{ ...guardian, needed: true, title: 'What you do with Shapechange', fields: [
    { id: 'known', label: 'The creature you become', kind: 'one', player: true, options: [{ id: 'wyvern', label: 'Wyvern' }, { id: 'other', label: 'Another creature' }], value: ['other'] },
    { id: 'what', label: 'The other creature', kind: 'text', max: 60, player: true, when: { field: 'known', option: 'other' } },
    { id: 'possible', label: 'Has the character seen it?', kind: 'one', options: yes, when: { field: 'known', option: 'other' } },
    { id: 'why', label: 'What stands in the way', kind: 'text', max: 80, when: { field: 'possible', option: 'no' } },
  ] }} />);
  await userEvent.selectOptions(screen.getByLabelText('Has the character seen it?'), 'no');
  expect(screen.getByLabelText('What stands in the way')).toBeRequired();
  await userEvent.selectOptions(screen.getByLabelText('The creature you become'), 'wyvern');
  expect(screen.queryByLabelText('What stands in the way')).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Review answers' }));
  await userEvent.click(screen.getByRole('button', { name: 'Confirm answers' }));
  await vi.waitFor(() => expect(sent).toHaveLength(1));
  expect(sent[0]).toHaveProperty('values', { known: ['wyvern'] });
});
