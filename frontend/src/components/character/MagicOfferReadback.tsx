import { useState } from 'react';
import { APIError, apiFetch } from '../../api/client';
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
  | { kind: 'active'; id: string };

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
  const busy = view.kind === 'checking';
  const path = (...segments: string[]) => buildCampaignPath(campaignId, ...segments);

  async function check() {
    if (busy) return;
    setView({ kind: 'checking' });
    try {
      // Resolve the selected actor's actual current scene. The exact offer
      // endpoint independently revalidates this pair; it can refuse a move
      // between the two reads instead of checking a different scene.
      const scene = await apiFetch<{ actor_id: string; location_id: string | null }>(
        path('rulings', 'scene') + '?' + new URLSearchParams({ actor_id: actorId }), { cache: 'no-store' });
      if (scene.actor_id !== actorId || !isID(scene.location_id)) {
        setView({ kind: 'stale' });
        return;
      }
      const current = await apiFetch<{ active: boolean; offer_id?: string }>(
        path('economy', 'magic-item-offer') + '?' + new URLSearchParams({
          actor_id: actorId, location_id: scene.location_id, direction, identity: item.id,
        }), { cache: 'no-store' });
      if (current.active === true && isID(current.offer_id)) {
        setView({ kind: 'active', id: current.offer_id });
      } else if (current.active === false && current.offer_id === undefined) {
        setView({ kind: 'inactive' });
      } else {
        setView({ kind: 'unavailable' });
      }
    } catch (error) {
      setView({ kind: error instanceof APIError && error.status === 404 ? 'stale' : 'unavailable' });
    }
  }

  return <section aria-label="Basic magic-item offer status" className="my-3 space-y-2">
    <p>Check the saved offer for {item.label} in this character’s current scene. Checking does not change the offer or tell you who created it.</p>
    <label>Offer direction
      <select className="block w-full min-h-11 rounded border border-pewter bg-midnight px-2" disabled={busy} value={direction}
        onChange={event => { setDirection(event.currentTarget.value === 'buys' ? 'buys' : 'sells'); setView({ kind: 'unchecked' }); }}>
        <option value="sells">Vendor sells to the character</option>
        <option value="buys">Vendor buys from the character</option>
      </select>
    </label>
    <button className={button} type="button" disabled={busy} onClick={() => void check()}>Check offer status</button>
    {view.kind === 'checking' && <p role="status">Checking the current scene and offer.</p>}
    {view.kind === 'active' && <p role="status">An open offer was found for this selection. Offer ID: <code className="break-all">{view.id}</code></p>}
    {view.kind === 'inactive' && <p role="status">No open offer was found for this selection.</p>}
    {view.kind === 'stale' && <p role="alert">The current scene or owner selection is unavailable. Check again to refresh.</p>}
    {view.kind === 'unavailable' && <p role="alert">Offer status could not be checked. No change was made.</p>}
  </section>;
}
