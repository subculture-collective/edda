import { useEffect, useRef, useState } from 'react';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { SheetVessel } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const picker = 'block min-h-11 w-full rounded border border-pewter bg-midnight px-2';
const isID = (id: unknown): id is string => typeof id === 'string' &&
  /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(id) && id !== '00000000-0000-0000-0000-000000000000';

type Scope = { vessel_id: string; actor_id: string; location_id: string; vessel_revision: number };
type Scene = { id: string; name: string };
type View = { scope: Scope; visited_scenes: Scene[]; deck: Scene | null; prior_deck?: Scene; prior_identity_unavailable?: boolean };
type Draft = { scope: Scope; scene: Scene; historical: boolean };

function sameScope(a: Scope, b: Scope) {
  return a.vessel_id === b.vessel_id && a.actor_id === b.actor_id &&
    a.location_id === b.location_id && a.vessel_revision === b.vessel_revision;
}
function sameScene(a: Scene, b: Scene) { return a.id === b.id && a.name === b.name; }
function isScene(value: unknown): value is Scene {
  if (!value || typeof value !== 'object') return false;
  const scene = value as Partial<Scene>;
  return isID(scene.id) && typeof scene.name === 'string' && !!scene.name.trim();
}
function decode(value: unknown, actorId: string, vesselId: string): View | undefined {
  if (!value || typeof value !== 'object') return undefined;
  const v = value as Partial<View>;
  const s = v.scope;
  if (!s || s.vessel_id !== vesselId || s.actor_id !== actorId || !isID(s.location_id) ||
    !Number.isSafeInteger(s.vessel_revision) || s.vessel_revision < 1 || !Array.isArray(v.visited_scenes)) return undefined;
  const scenes: Scene[] = [];
  const ids = new Set<string>();
  for (const scene of v.visited_scenes) {
    if (!isScene(scene) || scene.id === s.location_id || ids.has(scene.id)) return undefined;
    scenes.push(scene);
    ids.add(scene.id);
  }
  const deck = v.deck;
  if (deck !== null && (!isScene(deck) || !scenes.some(scene => sameScene(scene, deck)))) return undefined;
  const prior = v.prior_deck;
  const unavailable = v.prior_identity_unavailable;
  if (prior !== undefined && (!isScene(prior) || !scenes.some(scene => sameScene(scene, prior)))) return undefined;
  if (unavailable !== undefined && unavailable !== true) return undefined;
  if ((deck && (prior || unavailable)) || (prior && unavailable)) return undefined;
  return { scope: s, visited_scenes: scenes, deck, prior_deck: prior, prior_identity_unavailable: unavailable };
}

export function VesselDeckIdentityControl({ campaignId, actorId, vessels }: {
  campaignId: string; actorId: string; vessels: readonly SheetVessel[];
}) {
  const eligible = vessels.filter(v => !v.party && isID(v.id) && !!v.name.trim() &&
    (v.berth === 'berthed' || v.berth === 'berthed-abundant'));
  if (!eligible.length || !isID(actorId)) return null;
  return <DeckForm key={campaignId + ':' + actorId + ':' + JSON.stringify(eligible.map(v => [v.id, v.name]))}
    campaignId={campaignId} actorId={actorId} vessels={eligible} />;
}

function DeckForm({ campaignId, actorId, vessels }: {
  campaignId: string; actorId: string; vessels: SheetVessel[];
}) {
  const [vesselId, setVesselId] = useState('');
  const [sceneId, setSceneId] = useState('');
  const [view, setView] = useState<View>();
  const [draft, setDraft] = useState<Draft>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const pending = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => pending.current?.abort(), []);

  const vessel = vessels.find(v => v.id === vesselId);
  const choices = view?.prior_deck ? [view.prior_deck] : view?.visited_scenes ?? [];
  const scene = choices.find(s => s.id === sceneId);
  const path = (id: string) => buildCampaignPath(campaignId, 'transport', 'vessels', id, 'deck-identity');
  const query = '?' + new URLSearchParams({ actor_id: actorId });
  async function read(id: string, signal: AbortSignal) {
    return decode(await apiFetch<unknown>(path(id) + query, { cache: 'no-store', signal }), actorId, id);
  }

  async function run(id: string, reviewed?: Draft) {
    if (pending.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    pending.current = controller;
    setBusy(true);
    setView(undefined);
    setDraft(undefined);
    setSceneId('');
    setMessage('');
    try {
      const fresh = await read(id, signal);
      if (signal.aborted) return;
      if (!fresh) {
        setMessage('No current owned vessel and shore binding were confirmed. Nothing was sent.');
        return;
      }
      setView(fresh);
      if (!reviewed) return;
      if (!sameScope(fresh.scope, reviewed.scope) || fresh.deck || fresh.prior_identity_unavailable ||
        reviewed.historical !== !!fresh.prior_deck || (fresh.prior_deck && !sameScene(fresh.prior_deck, reviewed.scene)) ||
        !fresh.visited_scenes.some(choice => sameScene(choice, reviewed.scene))) {
        setMessage('The vessel, shore, revision, or visited scene changed. Nothing was sent. Check and review again.');
        return;
      }
      let acknowledged = false;
      let refused = false;
      try {
        const response = decode(await apiFetch<unknown>(path(id), {
          method: 'PUT', cache: 'no-store', signal,
          body: { actor_id: reviewed.scope.actor_id, shore_id: reviewed.scope.location_id,
            deck_id: reviewed.scene.id, vessel_revision: reviewed.scope.vessel_revision, physical_deck: true },
        }), actorId, id);
        acknowledged = !!response?.deck && sameScope(response.scope, reviewed.scope) && sameScene(response.deck, reviewed.scene);
      } catch (error) {
        refused = error instanceof APIError && [400, 401, 403, 404, 409, 422].includes(error.status);
      }
      const current = await read(id, signal).catch(() => undefined);
      if (signal.aborted) return;
      setView(current && sameScope(current.scope, reviewed.scope) ? current : undefined);
      setMessage(acknowledged ? 'The server acknowledged the reviewed physical deck designation.'
        : refused ? 'The reviewed deck designation was refused. No retry was sent.'
          : 'Delivery was not confirmed. Current status does not say who saved a designation. No retry was sent.');
    } catch {
      if (!signal.aborted) setMessage('Deck identity could not be checked. Nothing was sent.');
    } finally {
      if (!signal.aborted) setBusy(false);
      pending.current = undefined;
    }
  }

  return <section aria-label="Physical vessel deck identity" className="my-3 space-y-2">
    <h4>Physical vessel deck identity</h4>
    <p>Designate a previously visited scene as the physical deck of an owned vessel. This does not establish access, board anyone, or make the vessel ready to sail.</p>
    <label>Individually owned berthed vessel
      <select className={picker} value={vesselId} disabled={busy} onChange={event => {
        setVesselId(event.target.value); setSceneId(''); setView(undefined); setDraft(undefined); setMessage('');
      }}>
        <option value="" disabled>Choose a vessel</option>
        {vessels.map(v => <option key={v.id} value={v.id}>{v.name} ({v.row}, {v.id.slice(-8)})</option>)}
      </select>
    </label>
    <button className={button} type="button" disabled={!vessel || busy}
      onClick={() => vessel && void run(vessel.id)}>Check deck identity</button>
    {busy && <p role="status">Checking exact vessel and shore scope…</p>}
    {message && <p role="status">{message}</p>}
    {view?.deck && <p>Current designated physical deck: {view.deck.name}.</p>}
    {view && !view.deck && <p>No current physical deck designation was confirmed at this berth revision.</p>}
    {view?.prior_deck && <p>Previously designated physical deck: {view.prior_deck.name}. This is not current for this berth revision. Only the same deck can be re-attested.</p>}
    {view?.prior_identity_unavailable && <p>A prior deck identity exists but is not independently confirmed for this actor. No replacement is available.</p>}
    {view && !view.deck && !view.prior_identity_unavailable && !choices.length && <p>No eligible previously visited scenes were confirmed.</p>}
    {view && !view.deck && !view.prior_identity_unavailable && !!choices.length && <label>Previously visited scene
      <select className={picker} value={sceneId} disabled={busy || !!draft} onChange={event => setSceneId(event.target.value)}>
        <option value="" disabled>Choose a visited scene</option>
        {choices.map(choice => <option key={choice.id} value={choice.id}>{choice.name} ({choice.id.slice(-8)})</option>)}
      </select>
    </label>}
    {view && scene && !view.deck && !view.prior_identity_unavailable && !draft && <button className={button} type="button" disabled={busy}
      onClick={() => setDraft({ scope: view.scope, scene, historical: !!view.prior_deck })}>{view.prior_deck ? "Review same-deck re-attestation" : "Review deck designation"}</button>}
    {draft && vessel && <div role="group" aria-label="Review irrevocable physical deck designation" className="space-y-2">
      {draft.historical && <p>Re-attest the same physical deck at the current berth revision. This does not replace it.</p>}
      <p>Confirm that {draft.scene.name} ({draft.scene.id}) is the actual physical deck of {vessel.name} ({draft.scope.vessel_id}). The deck identity cannot be replaced once saved.</p>
      <p>Actor {draft.scope.actor_id}, current shore scene {draft.scope.location_id}, vessel revision {draft.scope.vessel_revision}.</p>
      <button className={button} type="button" disabled={busy}
        onClick={() => void run(vessel.id, draft)}>Confirm physical deck designation</button>
      <button className={button} type="button" onClick={() => setDraft(undefined)}>Cancel deck designation</button>
    </div>}
  </section>;
}
