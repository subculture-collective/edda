import { useState, useRef, useEffect, type FormEvent } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
const revision = /^bandit-admission-v1:[0-9a-f]{64}$/;
const covers = ['none', 'half', 'three-quarters'] as const;
const lights = ['bright', 'dim'] as const;
const maxFoes = 6;
const maxAllies = 3;
type Candidate = { id: string; name: string; revision: string; admitted: boolean; needs_fresh_attestation: boolean; stat_block?: string; ally?: boolean };
type StatBlock = { slug: string; name: string; challenge_rating: string; xp: number; not_played?: string[] };
type Scene = { actor_id: string; location_id: string; candidates: Candidate[]; stat_blocks: StatBlock[]; level: number;
  budget: { low: number; moderate: number; high: number }; admitted_xp: number };
type Facts = { distance_feet: number; cover: typeof covers[number]; light: typeof lights[number] };
type Draft = { location: string; target: Candidate } & ({ admit: true; statBlock: StatBlock; ally: boolean; facts: Facts } | { admit: false });

function same(a: Candidate, b: Candidate) {
  return a.id === b.id && a.name === b.name && a.revision === b.revision &&
    a.admitted === b.admitted && a.needs_fresh_attestation === b.needs_fresh_attestation && a.stat_block === b.stat_block && !a.ally === !b.ally;
}

export function BanditAdmissionControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <section aria-label="Foes for the next fight" className="space-y-2">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>Foes for the next fight</button>
    {open && <div key={campaignId + ':' + actorId} className="space-y-4">
      <BanditDisclosure campaignId={campaignId} actorId={actorId} />
      <AdmissionForm campaignId={campaignId} actorId={actorId} />
    </div>}
  </section>;
}

function AdmissionForm({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const path = buildCampaignPath(campaignId, 'rulings', 'bandit-admission');
  const [statBlock, setStatBlock] = useState('bandit');
  const read = async (signal?: AbortSignal) => {
    const query = new URLSearchParams({ actor_id: actorId, stat_block: statBlock });
    const data = await apiFetch<Scene>(path + '?' + query, { cache: 'no-store', signal });
    if (!data || data.actor_id !== actorId || !uuid.test(data.location_id) || !Array.isArray(data.candidates) ||
      data.candidates.some(row => !row || !uuid.test(row.id) || typeof row.name !== 'string' || !row.name.trim() ||
        typeof row.revision !== 'string' || !revision.test(row.revision) || typeof row.admitted !== 'boolean' ||
        typeof row.needs_fresh_attestation !== 'boolean') ||
      new Set(data.candidates.map(row => row.id)).size !== data.candidates.length ||
      !Array.isArray(data.stat_blocks) || data.stat_blocks.some(row => !row || typeof row.slug !== 'string' ||
        typeof row.name !== 'string' || typeof row.challenge_rating !== 'string' || typeof row.xp !== 'number') ||
      typeof data.level !== 'number' || typeof data.admitted_xp !== 'number' || typeof data.budget?.low !== 'number' ||
      typeof data.budget.moderate !== 'number' || typeof data.budget.high !== 'number') throw new Error('Unavailable');
    return data;
  };
  const latest = useQuery({
    queryKey: ['campaign', campaignId, 'bandit-admission', actorId, statBlock],
    queryFn: () => read(),
    retry: false, gcTime: 0, placeholderData: keepPreviousData,
  });
  const [choiceId, setChoiceId] = useState('');
  const [draft, setDraft] = useState<Draft>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const operation = useRef<AbortController | null>(null);
  useEffect(() => () => operation.current?.abort(), []);
  const scene = latest.isSuccess && !latest.isFetching ? latest.data : undefined;
  const blocks = latest.data?.stat_blocks ?? [];
  const notPlayed = blocks.find(row => row.slug === statBlock)?.not_played;
  const blockName = (slug?: string) => blocks.find(row => row.slug === slug)?.name ?? slug ?? 'Bandit';
  const [ally, setAlly] = useState(false);
  const foes = scene?.candidates.filter(row => row.admitted && !row.ally).length ?? 0;
  const allies = scene?.candidates.filter(row => row.admitted && row.ally).length ?? 0;
  const full = ally ? allies >= maxAllies : foes >= maxFoes;
  const chosen = scene?.candidates.find(row => row.id === choiceId);
  const matches = !!draft && !!scene && scene.location_id === draft.location && scene.candidates.some(row => same(row, draft.target));
  if (draft && scene && !matches && !busy) {
    setDraft(undefined);
    setChoiceId('');
    setNotice('The scene or exact foe review changed. Select and review it again.');
  }

  function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!scene || !chosen || busy || operation.current) return;
    const form = new FormData(event.currentTarget);
    if (chosen.admitted) {
      if (form.get('withdraw') !== 'on') return;
      setDraft({ location: scene.location_id, target: chosen, admit: false });
    } else {
      const n = form.get('distance');
      const cover = covers.find(value => value === form.get('cover'));
      const light = lights.find(value => value === form.get('light'));
      const block = scene.stat_blocks.find(row => row.slug === statBlock);
      if (!block || typeof n !== 'string' || !/^\d{1,2}$/.test(n) || Number(n) > 80 || !cover || !light ||
        form.get('visible') !== 'on' || form.get('clear') !== 'on' ||
        (chosen.needs_fresh_attestation && form.get('fresh') !== 'on')) return;
      setDraft({ location: scene.location_id, target: chosen, admit: true, statBlock: block, ally, facts: { distance_feet: Number(n), cover, light } });
    }
    setNotice('');
  }

  async function confirm(reviewed: Draft) {
    if (!matches || operation.current || busy) return;
    const controller = new AbortController();
    const { signal } = controller;
    operation.current = controller;
    setBusy(true);
    setNotice('');
    let submitted = false;
    try {
      const current = await read(signal);
      signal.throwIfAborted();
      if (current.location_id !== reviewed.location || !current.candidates.some(row => same(row, reviewed.target))) {
        setNotice('The scene or exact foe review changed. Nothing was submitted.');
        return;
      }
      submitted = true;
      await apiFetchVoid(path, { method: 'PUT', signal, body: {
        actor_id: actorId, location_id: reviewed.location, npc_id: reviewed.target.id, revision: reviewed.target.revision, admit: reviewed.admit,
        ...(reviewed.admit ? { stat_block: reviewed.statBlock.slug, ...(reviewed.ally ? { ally: true } : {}), ...reviewed.facts, visible: true, obscurement: 'none', clear_ground_path: true,
          ...(reviewed.target.needs_fresh_attestation ? { fresh_uninjured: true } : {}) } : {}),
      } });
      if (!signal.aborted) setNotice(reviewed.admit
        ? (reviewed.ally ? 'Ally' : 'Foe') + ' added. Add any others, then preview Start ordinary encounter under Character action.'
        : (reviewed.target.ally ? 'Ally' : 'Foe') + ' removed. No encounter was started.');
    } catch {
      if (!signal.aborted) setNotice(submitted
        ? 'Delivery was not confirmed. Check the list below for the current foes. Nothing was sent again.'
        : 'The exact foe could not be verified. Nothing was submitted.');
    } finally {
      if (!signal.aborted) {
        setDraft(undefined);
        setChoiceId('');
        await latest.refetch();
        if (!signal.aborted) setBusy(false);
      }
      operation.current = null;
    }
  }

  return <div className="space-y-2">
    <p>Add creatures the players know about in this character’s scene to the next fight, one at a time: up to {maxFoes} foes, and up to {maxAllies} allies who fight beside the character. Choose a stat block for each. This does not start the fight.</p>
    <button type="button" className={button} disabled={busy || latest.isFetching} onClick={() => void latest.refetch()}>Refresh the list</button>
    {notice && <p role="status">{notice}</p>}
    {latest.isFetching && <p role="status">Checking current creatures…</p>}
    {latest.isError && <p role="alert">Foes can’t be added for this character right now.</p>}
    {scene && <p>Added: {foes} of {maxFoes} foes, {scene.admitted_xp} XP{allies > 0 ? `, and ${allies} of ${maxAllies} allies` : ''}. Budget for one level {scene.level} character: low {scene.budget.low}, moderate {scene.budget.moderate}, high {scene.budget.high} XP.</p>}
    {blocks.length > 0 && !draft && !busy && <label className="block">Stat block<select className={field} value={statBlock} onChange={event => { setStatBlock(event.target.value); setChoiceId(''); setNotice(''); }}>
      {blocks.map(block => <option key={block.slug} value={block.slug}>{block.name} (CR {block.challenge_rating}, {block.xp} XP)</option>)}
    </select></label>}
    {notPlayed && !draft && !busy && <p>Edda does not play: {notPlayed.join(', ')}.</p>}
    {scene && scene.candidates.length === 0 && <p>No eligible disclosed creatures in this scene.</p>}
    {scene && scene.candidates.length > 0 && !draft && !busy && <>
      <label className="block">Disclosed creature<select className={field} value={choiceId} onChange={event => setChoiceId(event.target.value)}>
        <option value="">Choose a creature</option>
        {scene.candidates.map(candidate => <option key={candidate.id} value={candidate.id}>{candidate.name} ({candidate.admitted ? (candidate.ally ? 'ally, added as ' : 'added as ') + blockName(candidate.stat_block) : 'not added'})</option>)}
      </select></label>
      {chosen && !chosen.admitted && <label className="block">Side<select className={field} value={ally ? 'ally' : 'foe'} onChange={event => setAlly(event.target.value === 'ally')}>
        <option value="foe">Fights against the character</option>
        <option value="ally">Fights beside the character</option>
      </select></label>}
      {chosen && !chosen.admitted && full && <p>{ally ? `${maxAllies} allies` : `${maxFoes} foes`} are already added. Remove one first.</p>}
      {chosen && (chosen.admitted || !full) && <form className="space-y-2" key={chosen.id + ':' + chosen.revision} onSubmit={review}>
        {chosen.admitted ? <label className="block"><input type="checkbox" name="withdraw" required /> Remove this {chosen.ally ? 'ally' : 'foe'}</label> : <>
          <label className="block">Verified distance (feet)<input className={field} name="distance" type="number" min={0} max={80} step={1} required /></label>
          <label className="block">Verified cover<select className={field} name="cover" defaultValue="" required><option value="">Choose cover</option>
            {covers.map(value => <option key={value} value={value}>{value}</option>)}
          </select></label>
          <label className="block">Verified light<select className={field} name="light" defaultValue="" required><option value="">Choose light</option>
            {lights.map(value => <option key={value} value={value}>{value}</option>)}
          </select></label>
          <label className="block"><input type="checkbox" name="visible" required /> Visible and unobscured</label>
          <label className="block"><input type="checkbox" name="clear" required /> Clear ground path</label>
          {chosen.needs_fresh_attestation && <label className="block"><input type="checkbox" name="fresh" required /> This creature is fresh and uninjured</label>}
        </>}
        <button type="submit" className={button}>Review foe {chosen.admitted ? 'removal' : 'details'}</button>
      </form>}
    </>}
    {draft && !busy && <>
      {matches && <p>{draft.admit
        ? `Add ${draft.target.name} as ${draft.statBlock.name} at ${draft.facts.distance_feet} feet with ${draft.facts.cover} cover and ${draft.facts.light} light. Visible, unobscured, clear ground path.${draft.ally ? ' Fights beside the character.' : ''}${draft.target.needs_fresh_attestation ? ' Confirmed fresh and uninjured.' : ''}`
        : `Remove only ${draft.target.name} from the next fight.`}</p>}
      <button type="button" className={button} disabled={!matches} onClick={() => void confirm(draft)}>Confirm foe review</button>
      <button type="button" className={button} onClick={() => setDraft(undefined)}>Cancel foe review</button>
    </>}
  </div>;
}

type Disclosure = { actor_id: string; location_id: string; name: string; revision: string; disclosed: boolean };

function BanditDisclosure({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const path = buildCampaignPath(campaignId, 'rulings', 'bandit-disclosure');
  const [reviewed, setReviewed] = useState<Disclosure>();
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const operation = useRef<AbortController | null>(null);
  useEffect(() => () => operation.current?.abort(), []);
  async function read(name: string, signal: AbortSignal) {
    const query = new URLSearchParams({ actor_id: actorId, name });
    const response = await apiFetch<Disclosure>(path + '?' + query, { cache: 'no-store', signal });
    if (!response || response.actor_id !== actorId || !uuid.test(response.location_id) ||
      response.name !== name || typeof response.revision !== 'string' || !revision.test(response.revision) ||
      typeof response.disclosed !== 'boolean') throw new Error('Unavailable');
    return response;
  }
  async function perform(work: (signal: AbortSignal) => Promise<void>) {
    if (operation.current) return;
    const controller = new AbortController();
    operation.current = controller;
    setBusy(true);
    setNotice('');
    try {
      await work(controller.signal);
    } finally {
      if (!controller.signal.aborted) setBusy(false);
      operation.current = null;
    }
  }
  async function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const name = new FormData(event.currentTarget).get('exact-name');
    if (typeof name !== 'string' || !name || name.trim() !== name || /[\r\n]/.test(name)) return;
    await perform(async signal => {
      try {
        const current = await read(name, signal);
        signal.throwIfAborted();
        if (current.disclosed) setNotice('This exact name is already disclosed here. Refresh the list to see current choices.');
        else setReviewed(current);
      } catch {
        if (!signal.aborted) setNotice('No exact eligible name could be reviewed here. Nothing was submitted.');
      }
    });
  }
  async function confirm(draft: Disclosure) {
    await perform(async signal => {
      setReviewed(undefined);
      let submitted = false;
      try {
        const current = await read(draft.name, signal);
        signal.throwIfAborted();
        if (current.location_id !== draft.location_id || current.revision !== draft.revision || current.disclosed) {
          setNotice('The exact name review changed. Nothing was submitted.');
          return;
        }
        submitted = true;
        await apiFetchVoid(path, { method: 'PUT', signal, body: {
          actor_id: actorId, location_id: draft.location_id, revision: draft.revision, name: draft.name,
        } });
        if (!signal.aborted) setNotice('Name disclosed to the player log. Refresh the list to add the creature to a fight.');
      } catch {
        if (signal.aborted) return;
        if (!submitted) {
          setNotice('The exact name review could not be verified. Nothing was submitted.');
          return;
        }
        try {
          const current = await read(draft.name, signal);
          signal.throwIfAborted();
          const status = current.location_id !== draft.location_id ? 'That scene is no longer current.'
            : current.disclosed ? 'This exact name is currently disclosed here.'
            : 'This exact name is not currently disclosed here.';
          setNotice(`Delivery was not confirmed. ${status} This does not show whether your request was saved. Nothing was sent again.`);
        } catch {
          if (!signal.aborted) setNotice('Delivery and current disclosure could not be checked. Nothing was sent again.');
        }
      }
    });
  }
  return <div className="space-y-2" role="group" aria-label="Disclose one exact creature name">
    <p>Enter the exact name of one existing creature in this scene. There is no hidden-name lookup list.</p>
    {!reviewed && <form className="space-y-2" onSubmit={event => void review(event)}>
      <label className="block">Exact existing creature name<input className={field} name="exact-name" required autoComplete="off" disabled={busy} /></label>
      <button type="submit" className={button} disabled={busy}>Review name disclosure</button>
    </form>}
    {reviewed && !busy && <>
      <p>Share only the name “{reviewed.name}” in the player log. No geometry or HP is revealed. This does not add the creature to a fight or start an encounter.</p>
      <button type="button" className={button} onClick={() => void confirm(reviewed)}>Confirm player-log name disclosure</button>
      <button type="button" className={button} onClick={() => setReviewed(undefined)}>Cancel name disclosure</button>
    </>}
    {notice && <p role="status">{notice}</p>}
  </div>;
}
