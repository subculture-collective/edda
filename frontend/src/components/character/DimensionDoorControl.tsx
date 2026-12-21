import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const btn = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field = 'block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Place = { id: string; name: string };
type Invite = { offer_id: string; caster_id: string; label: string; arrival: string; offset: number[]; willing: boolean };
type Scene = {
  actor_id: string;
  location_id: string | null;
  dimension_door?: { revision?: string; destinations?: Place[]; companions?: Place[]; incoming?: Invite[] };
};
type Draft = { endpoint: 'dimension-door'; body: Record<string, unknown>; summary: string } |
  { endpoint: 'dimension-door-consent'; summary: string; invite: Invite;
    body: { actor_id: string; caster_id: string; offer_id: string; willing: boolean } };
type ConsentResult = { outcome: 'changed' | 'acknowledged' | 'unconfirmed'; current?: boolean };
function sameInvite(a: Invite, b: Invite) {
  return a.offer_id === b.offer_id && a.caster_id === b.caster_id && a.label === b.label && a.arrival === b.arrival &&
    a.offset.length === b.offset.length && a.offset.every((distance, i) => distance === b.offset[i]);
}
const describeOffset = (v: number[]) => `${v[0]} east, ${v[1]} north, ${v[2]} up (feet)`;
function OffsetFields({ prefix, label, limit }: { prefix: string; label: string; limit: number }) {
  return <fieldset className="grid grid-cols-3 gap-2"><legend>{label}</legend>
    {['East', 'North', 'Up'].map(axis => <label key={axis}>{axis} (ft)
      <input name={prefix + axis} type="number" min={-limit} max={limit} step={1} defaultValue={0} required className={field} />
    </label>)}
  </fieldset>;
}

function PrivateFill({ prefix, traveler }: { prefix: string; traveler: string }) {
  return <fieldset className="space-y-1"><legend>Private object survey for the {traveler}</legend>
    <p>Record only verified physical objects at this exact point. No names or obstruction details are shown in the spell preview.</p>
    <label>Surveyed object IDs for the {traveler} (leave blank if none)
      <input className={field} name={prefix + '-objects'} autoComplete="off" />
    </label>
    <label><input type="checkbox" name={prefix + '-full'} /> These objects completely fill the {traveler}’s arrival space</label>
    <label><input type="checkbox" name={prefix + '-survey'} required /> I independently verified the objects and fill of the {traveler}’s exact point</label>
  </fieldset>;
}

export function DimensionDoorControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const [draft, setDraft] = useState<Draft>();
  const [companion, setCompanion] = useState('');
  const [resolve, setResolve] = useState(false);
  const [responder, setResponder] = useState('');
  const [mustReselect, setMustReselect] = useState(false);
  const sending = useRef(false);
  const consentRequest = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => consentRequest.current?.abort(), []);
  const [consentResult, setConsentResult] = useState<ConsentResult>();
  const [unchecked, setUnchecked] = useState<Record<string, string>>({});
  function markUnreadable(d: Extract<Draft, { endpoint: 'dimension-door-consent' }>, readable: boolean) {
    const { actor_id, caster_id, offer_id } = d.body;
    const exact = caster_id + ':' + offer_id;
    setUnchecked(prior => {
      if (!readable) return { ...prior, [actor_id]: exact };
      return prior[actor_id] === exact ? { ...prior, [actor_id]: '' } : prior;
    });
  }
  const path = (name: string) => buildCampaignPath(campaignId, 'rulings', name);
  const scene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-scene', actorId],
    queryFn: () => apiFetch<Scene>(path('scene') + '?actor_id=' + encodeURIComponent(actorId), { cache: 'no-store' }),
    retry: false, gcTime: 0,
  });
  const facts = scene.data?.actor_id === actorId ? scene.data.dimension_door : undefined;
  const companions = facts?.companions ?? [];
  const listedResponder = responder ? companions.find(p => p.id === responder) : undefined;
  if (responder && !mustReselect && scene.isSuccess && !scene.isFetching && scene.data.actor_id === actorId && !listedResponder) {
    setMustReselect(true);
    if (draft?.endpoint === 'dimension-door-consent' && draft.body.actor_id === responder) setDraft(undefined);
  }
  const responseActor = mustReselect ? undefined : listedResponder;
  const activeResponder = responder ? responseActor?.id : actorId;
  const responderScene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-scene', responder],
    queryFn: () => apiFetch<Scene>(path('scene') + '?actor_id=' + encodeURIComponent(responder), { cache: 'no-store' }),
    enabled: Boolean(responseActor && responseActor.id !== actorId), retry: false, gcTime: 0,
  });
  async function readInvitation(d: Extract<Draft, { endpoint: 'dimension-door-consent' }>, signal: AbortSignal) {
    const reply = await apiFetch<Scene>(path('scene') + '?' + new URLSearchParams({ actor_id: d.body.actor_id }), { cache: 'no-store', signal });
    if (reply.actor_id !== d.body.actor_id || !reply.location_id) throw new Error('Offer scope not confirmed');
    const match = reply.dimension_door?.incoming?.find(invite => sameInvite(invite, d.invite));
    return { reply, match: match && typeof match.willing === 'boolean' ? match : undefined };
  }
  const record = useMutation({
    mutationFn: async (d: Draft) => {
      if (d.endpoint === 'dimension-door') {
        await apiFetch<null>(path(d.endpoint), { method: 'POST', body: d.body });
        return;
      }
      const request = new AbortController();
      const { signal } = request;
      consentRequest.current = request;
      const savedKey = ['campaign', campaignId, 'gm-scene', d.body.actor_id];
      if (d.body.actor_id !== actorId) {
        // Revalidate the explicit companion choice, never fall back to the
        // current character's invitations after a companion disappears.
        const author = await apiFetch<Scene>(path('scene') + '?' + new URLSearchParams({ actor_id: actorId }),
          { cache: 'no-store', signal }).catch(() => undefined);
        if (signal.aborted) return;
        if (author?.actor_id === actorId) client.setQueryData(['campaign', campaignId, 'gm-scene', actorId], author);
        if (author?.actor_id !== actorId || !author.dimension_door?.companions?.some(choice => choice.id === d.body.actor_id)) {
          if (author?.actor_id === actorId) setMustReselect(true);
          markUnreadable(d, false);
          setConsentResult({ outcome: 'changed' });
          return;
        }
      }
      const fresh = await readInvitation(d, signal).catch(() => undefined);
      if (signal.aborted) return;
      if (!fresh?.match || fresh.match.willing !== d.invite.willing) {
        if (fresh) client.setQueryData(savedKey, fresh.reply);
        markUnreadable(d, !!fresh);
        setConsentResult({ outcome: 'changed', current: fresh?.match?.willing });
        return;
      }
      let outcome: ConsentResult['outcome'] = 'acknowledged';
      try { await apiFetch<null>(path(d.endpoint), { method: 'POST', body: d.body, signal }); }
      catch { outcome = 'unconfirmed'; }
      const current = await readInvitation(d, signal).catch(() => undefined);
      if (signal.aborted) return;
      if (current) client.setQueryData(savedKey, current.reply);
      markUnreadable(d, !!current);
      setConsentResult({ outcome, current: current?.match?.willing });
    },
    retry: false,
    onSuccess: (_, d) => {
      setDraft(undefined);
      if (d.endpoint === 'dimension-door') void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
    },
    onSettled: () => { sending.current = false; consentRequest.current = undefined; },
  });
  if (!facts) return null;
  const destinations = facts.destinations ?? [];
  const needsDestination = Boolean(facts.revision && !destinations.length);
  const incoming = !responder ? facts.incoming : responseActor && responderScene.data?.actor_id === responseActor.id
    ? responderScene.data.dimension_door?.incoming : undefined;
  const blockedOffer = activeResponder && unchecked[activeResponder];
  const displayedDraft = draft?.endpoint !== 'dimension-door-consent' || activeResponder === draft.body.actor_id ? draft : undefined;
  function review(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const read = (key: string) => String(values.get(key) ?? '');
    const fill = (key: string) => ({ completely_filled: values.has(key + '-full'), object_ids: read(key + '-objects').trim().split(/[,\s]+/).filter(Boolean) });
    const vector = (prefix: string) => ['East', 'North', 'Up'].map(axis => Number(read(prefix + axis)));
    const arrival = destinations.find(p => p.id === read('arrival'));
    const passenger = companions.find(p => p.id === companion);
    const near = destinations.find(p => p.id === read('companion-arrival') && p.id !== arrival?.id);
    const offset = vector('door');
    if (!arrival || !scene.data?.location_id || !facts?.revision || !offset.every(Number.isSafeInteger) ||
      (companion && (!passenger || !near))) return;
    if (resolve && (!values.has('door-survey') || passenger && !values.has('end-survey'))) return;
    record.reset();
    setConsentResult(undefined);
    setDraft({
      endpoint: 'dimension-door',
      summary: `Map ${arrival.name}: ${describeOffset(offset)}.${passenger && near ? ` Ask ${passenger.name} separately to arrive at ${near.name}.` : ' No companion.'} No spell is cast by recording this offer.${resolve ? ' Arrival is resolved only at commitment.' : ''}`,
      body: {
        actor_id: actorId, origin_id: scene.data.location_id, arrival_id: arrival.id, pose_revision: facts.revision,
        destination_mode: read('mode'), offset,
        ...(resolve ? { object_fill: fill('door') } : { unoccupied_arrival: values.has('free') }),
        ...(passenger && near && { companion: {
          actor_id: passenger.id, arrival_id: near.id, origin_offset: vector('start'), arrival_offset: vector('end'),
          ...(resolve ? { object_fill: fill('end') } : { unoccupied_arrival: values.has('companion-free') }),
        } }),
      },
    });
  }
  function respond(invite: Invite, willing: boolean) {
    if (!activeResponder || blockedOffer || !incoming?.some(current => sameInvite(current, invite))) return;
    record.reset();
    setConsentResult(undefined);
    setDraft({
      endpoint: 'dimension-door-consent', invite,
      summary: willing ? `${responseActor ? 'As ' + responseActor.name + ': ' : ''}Accept ${invite.label}’s offer to arrive at ${invite.arrival} (${describeOffset(invite.offset)} from the caster’s origin).` : `Decline ${invite.label}’s exact Dimension Door offer.`,
      body: { actor_id: activeResponder, caster_id: invite.caster_id, offer_id: invite.offer_id, willing },
    });
  }
  return <section aria-label="Dimension Door mapped travel" className="my-3 space-y-2">
    <h4>Dimension Door mapped travel</h4>
    <p>Use existing mapped points with surveyed offsets. A described location need not be visible. Only outside encounters.</p>
    {needsDestination && <p role="status">No known destination points are available.</p>}
    {facts.revision && destinations.length > 0 && <form className="space-y-2" onSubmit={review}>
      <label>Arrival point<select name="arrival" className={field} required defaultValue=""><option value="" disabled>Select a mapped point</option>{destinations.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
      <label>How the caster specifies the point<select name="mode" className={field} defaultValue="mapped">
        <option value="mapped">Mapped distance and direction</option><option value="seen">Seen now</option><option value="visualized">Visualized</option>
      </select></label>
      <OffsetFields label="Exact displacement from the caster" prefix="door" limit={500}/>
      <label>Arrival ruling<select className={field} value={resolve ? 'resolve' : 'vacant'} onChange={e => { setResolve(e.target.value === 'resolve'); setDraft(undefined); }}>
        <option value="vacant">Verified vacant points</option><option value="resolve">Resolve arrival at spell confirmation</option>
      </select></label>
      {resolve ? <PrivateFill prefix="door" traveler="caster" /> : <label><input type="checkbox" name="free" required /> I verified the caster’s point is unoccupied and has room to arrive</label>}
      <label>Propose one companion<select value={companion} className={field} onChange={e => setCompanion(e.target.value)}>
        <option value="">None</option>{companions.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
      </select></label>
      {companion && <div className="space-y-2">
        <OffsetFields label="Companion’s current displacement from the caster" prefix="start" limit={5}/>
        <label>Companion arrival point<select className={field} name="companion-arrival" defaultValue="" required><option value="" disabled>Select its own mapped point</option>{destinations.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
        <OffsetFields label="Companion’s displacement from your arrival point" prefix="end" limit={5}/>
        {resolve ? <PrivateFill prefix="end" traveler="companion" /> : <label><input type="checkbox" name="companion-free" required /> I verified the companion’s point is unoccupied and has room to arrive</label>}
      </div>}
      <button className={btn} type="submit" disabled={record.isPending}>Review mapped offer</button>
    </form>}
    {(companions.length > 0 || responder) && <label>Respond as a separate controlled character<select className={field} value={mustReselect ? 'reselect' : responder} disabled={record.isPending || scene.isFetching} onChange={e => { setMustReselect(false); setResponder(e.target.value); setDraft(undefined); setConsentResult(undefined); record.reset(); }}>
      <option value="">Current character</option>
      {mustReselect && <option value="reselect" disabled>Choose the responding character again</option>}{companions.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
    </select></label>}
    {responder && <button type="button" className={btn} disabled={record.isPending || scene.isFetching}
      onClick={() => void scene.refetch()}>Refresh companion choices</button>}
    {mustReselect && <p role="alert">The selected companion is no longer available for this review. Explicitly choose a character again.</p>}
    {responseActor && responderScene.isPending && <p role="status">Loading that character’s own offers…</p>}
    {responseActor && responderScene.isError && <p role="alert">This character’s offers are unavailable.</p>}
    {responseActor && responderScene.isSuccess && !incoming?.length && <p role="status">No current offers for {responseActor.name}.</p>}
    {activeResponder && blockedOffer && <button className={btn} type="button" disabled={record.isPending}
      onClick={async () => {
        const query = responseActor ? responderScene : scene;
        const result = await query.refetch();
        if (result.isSuccess && result.data.actor_id === activeResponder) {
          setUnchecked(prior => prior[activeResponder] === blockedOffer ? { ...prior, [activeResponder]: '' } : prior);
        }
      }}>Check this character’s current offers</button>}
    {(blockedOffer ? [] : incoming ?? []).map(x => <div key={x.offer_id}>
      <p>{x.label} offered passage to {x.arrival}. {x.willing ? 'Accepted.' : 'Not accepted.'}</p>
      {!x.willing && <button className={btn} disabled={record.isPending} onClick={() => respond(x, true)}>Review accepting this offer</button>}
      <button className={btn} disabled={record.isPending} onClick={() => respond(x, false)}>Review declining this offer</button>
    </div>)}
    {displayedDraft && <div><p>{displayedDraft.summary}</p>
      <button className={btn} onClick={() => {
        if (sending.current) return;
        sending.current = true;
        record.mutate(displayedDraft);
      }} disabled={record.isPending}>Confirm Dimension Door ruling</button>
      <button className={btn} onClick={() => setDraft(undefined)} disabled={record.isPending}>Cancel Dimension Door ruling</button>
    </div>}
    {consentResult && <p role="status">{consentResult.outcome === 'acknowledged'
      ? 'The server acknowledged the reviewed response. No spell was cast.'
      : consentResult.outcome === 'changed' ? 'The exact offer or response changed or could not be checked. Nothing was sent.'
        : 'Delivery was not confirmed. No retry was sent.'}{' '}
      {consentResult.current === true ? 'The current offer shows accepted.'
        : consentResult.current === false ? 'The current offer does not show accepted.'
          : 'No current status was confirmed for that exact offer.'}</p>}
    {record.isSuccess && !consentResult && <p role="status">Recorded. The caster must still preview and confirm the spell separately.</p>}
    {record.isError && <p role="alert">The point or offer is no longer available. Refresh and review the exact facts.</p>}
  </section>;
}
