import { useState, useRef, useEffect, type FormEvent } from 'react';
import { useQuery } from '@tanstack/react-query';
import { apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
const revision = /^bandit-admission-v1:[0-9a-f]{64}$/;
const covers = ['none', 'half', 'three-quarters'] as const;
const lights = ['bright', 'dim'] as const;
type Candidate = { id: string; name: string; revision: string; admitted: boolean; needs_fresh_attestation: boolean };
type Scene = { actor_id: string; location_id: string; candidates: Candidate[] };
type Facts = { distance_feet: number; cover: typeof covers[number]; light: typeof lights[number] };
type Draft = { location: string; target: Candidate } & ({ admit: true; facts: Facts } | { admit: false });

function same(a: Candidate, b: Candidate) {
  return a.id === b.id && a.name === b.name && a.revision === b.revision &&
    a.admitted === b.admitted && a.needs_fresh_attestation === b.needs_fresh_attestation;
}

export function BanditAdmissionControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <section aria-label="Bandit initiative admission" className="space-y-2">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>Bandit initiative admission</button>
    {open && <div key={campaignId + ':' + actorId} className="space-y-4">
      <BanditDisclosure campaignId={campaignId} actorId={actorId} />
      <AdmissionForm campaignId={campaignId} actorId={actorId} />
    </div>}
  </section>;
}

function AdmissionForm({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const path = buildCampaignPath(campaignId, 'rulings', 'bandit-admission');
  const read = async (signal?: AbortSignal) => {
    const data = await apiFetch<Scene>(path + '?actor_id=' + encodeURIComponent(actorId), { cache: 'no-store', signal });
    if (!data || data.actor_id !== actorId || !uuid.test(data.location_id) || !Array.isArray(data.candidates) ||
      data.candidates.some(row => !row || !uuid.test(row.id) || typeof row.name !== 'string' || !row.name.trim() ||
        typeof row.revision !== 'string' || !revision.test(row.revision) || typeof row.admitted !== 'boolean' ||
        typeof row.needs_fresh_attestation !== 'boolean') ||
      new Set(data.candidates.map(row => row.id)).size !== data.candidates.length) throw new Error('Unavailable');
    return data;
  };
  const latest = useQuery({
    queryKey: ['campaign', campaignId, 'bandit-admission', actorId],
    queryFn: () => read(),
    retry: false, gcTime: 0,
  });
  const [choiceId, setChoiceId] = useState('');
  const [draft, setDraft] = useState<Draft>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const operation = useRef<AbortController | null>(null);
  useEffect(() => () => operation.current?.abort(), []);
  const scene = latest.isSuccess && !latest.isFetching ? latest.data : undefined;
  const chosen = scene?.candidates.find(row => row.id === choiceId);
  const matches = !!draft && !!scene && scene.location_id === draft.location && scene.candidates.some(row => same(row, draft.target));
  if (draft && scene && !matches && !busy) {
    setDraft(undefined);
    setChoiceId('');
    setNotice('The scene or exact Bandit review changed. Select and review it again.');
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
      if (typeof n !== 'string' || !/^\d{1,2}$/.test(n) || Number(n) > 80 || !cover || !light ||
        form.get('visible') !== 'on' || form.get('clear') !== 'on' ||
        (chosen.needs_fresh_attestation && form.get('fresh') !== 'on')) return;
      setDraft({ location: scene.location_id, target: chosen, admit: true, facts: { distance_feet: Number(n), cover, light } });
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
        setNotice('The scene or exact Bandit review changed. Nothing was submitted.');
        return;
      }
      submitted = true;
      await apiFetchVoid(path, { method: 'PUT', signal, body: {
        actor_id: actorId, location_id: reviewed.location, npc_id: reviewed.target.id, revision: reviewed.target.revision, admit: reviewed.admit,
        ...(reviewed.admit ? { ...reviewed.facts, visible: true, obscurement: 'none', clear_ground_path: true,
          ...(reviewed.target.needs_fresh_attestation ? { fresh_uninjured: true } : {}) } : {}),
      } });
      if (!signal.aborted) setNotice(reviewed.admit
        ? 'Admission recorded. Use Start ordinary encounter (Cleric) to preview and select the Bandit separately.'
        : 'Admission withdrawn. No encounter was started.');
    } catch {
      if (!signal.aborted) setNotice(submitted
        ? 'Delivery was not confirmed. Check current admission below. It does not establish whether this request took effect. No write was retried.'
        : 'The exact Bandit could not be verified. Nothing was submitted.');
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
    <p>Review one disclosed Bandit for this character’s current scene. Admission does not start an encounter.</p>
    <button type="button" className={button} disabled={busy || latest.isFetching} onClick={() => void latest.refetch()}>Refresh Bandit admissions</button>
    {notice && <p role="status">{notice}</p>}
    {latest.isFetching && <p role="status">Checking current Bandits…</p>}
    {latest.isError && <p role="alert">Bandit admission is unavailable for this actor right now.</p>}
    {scene && scene.candidates.length === 0 && <p>No eligible disclosed Bandits in this scene.</p>}
    {scene && scene.candidates.length > 0 && !draft && !busy && <>
      <label className="block">Disclosed Bandit<select className={field} value={choiceId} onChange={event => setChoiceId(event.target.value)}>
        <option value="">Choose a Bandit</option>
        {scene.candidates.map(candidate => <option key={candidate.id} value={candidate.id}>{candidate.name} ({candidate.admitted ? 'admitted' : 'not admitted'})</option>)}
      </select></label>
      {chosen && <form className="space-y-2" key={chosen.id + ':' + chosen.revision} onSubmit={review}>
        {chosen.admitted ? <label className="block"><input type="checkbox" name="withdraw" required /> Withdraw this exact admission</label> : <>
          <label className="block">Verified distance (feet)<input className={field} name="distance" type="number" min={0} max={80} step={1} required /></label>
          <label className="block">Verified cover<select className={field} name="cover" defaultValue="" required><option value="">Choose cover</option>
            {covers.map(value => <option key={value} value={value}>{value}</option>)}
          </select></label>
          <label className="block">Verified light<select className={field} name="light" defaultValue="" required><option value="">Choose light</option>
            {lights.map(value => <option key={value} value={value}>{value}</option>)}
          </select></label>
          <label className="block"><input type="checkbox" name="visible" required /> Visible and unobscured</label>
          <label className="block"><input type="checkbox" name="clear" required /> Clear ground path</label>
          {chosen.needs_fresh_attestation && <label className="block"><input type="checkbox" name="fresh" required /> This Bandit is fresh and uninjured</label>}
        </>}
        <button type="submit" className={button}>Review Bandit {chosen.admitted ? 'withdrawal' : 'admission'}</button>
      </form>}
    </>}
    {draft && !busy && <>
      {matches && <p>{draft.admit
        ? `Admit ${draft.target.name} at ${draft.facts.distance_feet} feet with ${draft.facts.cover} cover and ${draft.facts.light} light. Visible, unobscured, clear ground path.${draft.target.needs_fresh_attestation ? ' Confirmed fresh and uninjured.' : ''}`
        : `Withdraw only ${draft.target.name}’s current admission.`}</p>}
      <button type="button" className={button} disabled={!matches} onClick={() => void confirm(draft)}>Confirm Bandit review</button>
      <button type="button" className={button} onClick={() => setDraft(undefined)}>Cancel Bandit review</button>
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
        if (current.disclosed) setNotice('This exact name is already disclosed here. Refresh Bandit admissions to see current choices.');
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
        if (!signal.aborted) setNotice('Name disclosed to the player log. Refresh Bandit admissions to review admission separately.');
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
          setNotice(`Delivery was not confirmed. ${status} This does not establish whether the request wrote to the log. No write was retried.`);
        } catch {
          if (!signal.aborted) setNotice('Delivery and current disclosure could not be checked. No write was retried.');
        }
      }
    });
  }
  return <div className="space-y-2" role="group" aria-label="Disclose one exact Bandit name">
    <p>Enter the exact name of one existing Bandit in this scene. There is no hidden-name lookup list.</p>
    {!reviewed && <form className="space-y-2" onSubmit={event => void review(event)}>
      <label className="block">Exact existing Bandit name<input className={field} name="exact-name" required autoComplete="off" disabled={busy} /></label>
      <button type="submit" className={button} disabled={busy}>Review name disclosure</button>
    </form>}
    {reviewed && !busy && <>
      <p>Share only the name “{reviewed.name}” in the player log. No geometry or HP is revealed. This does not admit the Bandit or start an encounter.</p>
      <button type="button" className={button} onClick={() => void confirm(reviewed)}>Confirm player-log name disclosure</button>
      <button type="button" className={button} onClick={() => setReviewed(undefined)}>Cancel name disclosure</button>
    </>}
    {notice && <p role="status">{notice}</p>}
  </div>;
}
