import { useRef, useState } from 'react';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const item = {
  id: 'srd-5.2.1:content/items/potion-of-healing/variant/basic',
  label: 'Potion of Healing (basic)',
};
const idPattern = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
const isID = (value: unknown): value is string => typeof value === 'string' &&
  idPattern.test(value) && value !== '00000000-0000-0000-0000-000000000000';
const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

type Direction = 'sells' | 'buys';
type View =
  | { kind: 'unchecked' | 'checking' | 'inactive' | 'stale' | 'unavailable' }
  | { kind: 'active'; id: string; location: string };

type Draft = { id: string; location: string; direction: Direction };

export function MagicOfferReadback({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [open, setOpen] = useState(false);
  return <>
    <button type="button" aria-expanded={open} className={button} onClick={() => setOpen(value => !value)}>
      Check basic magic-item offer
    </button>
    {open && <OfferStatus campaignId={campaignId} actorId={actorId} />}
  </>;
}

function OfferStatus({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [direction, setDirection] = useState<Direction>('sells');
  const [view, setView] = useState<View>({ kind: 'unchecked' });
  const [draft, setDraft] = useState<Draft>();
  const [withdrawal, setWithdrawal] = useState<'acknowledged' | 'unconfirmed'>();
  const running = useRef(false);
  const busy = view.kind === 'checking';
  const path = (...segments: string[]) => buildCampaignPath(campaignId, ...segments);

  const selection = (location: string, direction: Direction) => new URLSearchParams({
    actor_id: actorId, location_id: location, direction, identity: item.id,
  });

  async function read(selectedDirection: Direction, expectedLocation?: string): Promise<View> {
    try {
      // The guarded endpoint independently checks the actor and scene.
      const scene = await apiFetch<{ actor_id: string; location_id: string | null }>(
        path('rulings', 'scene') + '?' + new URLSearchParams({ actor_id: actorId }), { cache: 'no-store' });
      if (scene.actor_id !== actorId || !isID(scene.location_id) || (expectedLocation && scene.location_id !== expectedLocation)) {
        return { kind: 'stale' };
      }
      const current = await apiFetch<{ active: boolean; offer_id?: string }>(
        path('economy', 'magic-item-offer') + '?' + selection(scene.location_id, selectedDirection), { cache: 'no-store' });
      if (current.active === true && isID(current.offer_id)) return { kind: 'active', id: current.offer_id, location: scene.location_id };
      if (current.active === false && current.offer_id === undefined) return { kind: 'inactive' };
      return { kind: 'unavailable' };
    } catch (error) {
      return { kind: error instanceof APIError && error.status === 404 ? 'stale' : 'unavailable' };
    }
  }

  async function check() {
    if (running.current) return;
    running.current = true;
    setWithdrawal(undefined);
    setDraft(undefined);
    setView({ kind: 'checking' });
    try { setView(await read(direction)); }
    finally { running.current = false; }
  }

  async function withdraw() {
    if (running.current || !draft) return;
    running.current = true;
    const selected = draft;
    setDraft(undefined);
    setView({ kind: 'checking' });
    setWithdrawal(undefined);
    try {
      try {
        await apiFetchVoid(path('economy', 'magic-item-offer', selected.id) + '?' + selection(selected.location, selected.direction),
          { method: 'DELETE', cache: 'no-store' });
        setWithdrawal('acknowledged');
      } catch {
        setWithdrawal('unconfirmed');
      }
      // Never submit a second DELETE, infer success from absence, or adopt a
      // replacement. If the actor moved, require a new explicit scene check.
      setView(await read(selected.direction, selected.location));
    } finally { running.current = false; }
  }

  return <section aria-label="Basic magic-item offer status" className="my-3 space-y-2">
    <p>Check the saved offer for {item.label} in this character’s current scene. Checking does not change the offer or tell you who created it.</p>
    <label>Offer direction
      <select className="block w-full min-h-11 rounded border border-pewter bg-midnight px-2" disabled={busy} value={direction}
        onChange={event => { setDirection(event.currentTarget.value === 'buys' ? 'buys' : 'sells'); setView({ kind: 'unchecked' }); setDraft(undefined); setWithdrawal(undefined); }}>
        <option value="sells">Vendor sells to the character</option>
        <option value="buys">Vendor buys from the character</option>
      </select>
    </label>
    <button className={button} type="button" disabled={busy} onClick={() => void check()}>Check offer status</button>
    {withdrawal === 'acknowledged' && <p>Withdrawal confirmed for the reviewed offer.</p>}
    {withdrawal === 'unconfirmed' && <p role="alert">Withdrawal was not confirmed. A later status does not show what happened to that request.</p>}
    {view.kind === 'checking' && <p role="status">Checking the current scene and offer.</p>}
    {view.kind === 'active' && <>
      <p role="status">An open offer was found for this selection. Offer ID: <code className="break-all">{view.id}</code></p>
      {!draft && <button className={button} type="button" onClick={() => {
        setWithdrawal(undefined);
        setDraft({ id: view.id, location: view.location, direction });
      }}>Review withdrawal</button>}
    </>}
    {draft && <div role="group" aria-label="Review exact offer withdrawal" className="space-y-2">
      <p>Withdraw this {item.label} offer where the vendor {draft.direction === 'sells' ? 'sells to' : 'buys from'} this character?</p>
      <p>Offer ID: <code className="break-all">{draft.id}</code></p>
      <button className={button} type="button" onClick={() => void withdraw()}>Confirm withdrawal</button>
      <button className={button} type="button" onClick={() => setDraft(undefined)}>Cancel withdrawal</button>
    </div>}
    {view.kind === 'inactive' && <p role="status">No open offer was found for this selection.</p>}
    {view.kind === 'stale' && <p role="alert">The current scene or owner selection is unavailable. Check again to refresh.</p>}
    {view.kind === 'unavailable' && <p role="alert">Offer status could not be checked.</p>}
  </section>;
}
