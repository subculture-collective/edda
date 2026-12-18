import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse, CheckReceipt } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

interface TravelSave {
  day: number; hour: number; dc: number; check: CheckReceipt;
  exhaustion?: { before: number; after: number };
}
interface TravelLog {
  day: number; seconds: number; altitude_seconds?: number; saves?: TravelSave[];
  previous?: { day: number; seconds: number; altitude_seconds?: number; saves?: TravelSave[] }[];
}
interface PrivateScene { actor_id: string; travel_record?: TravelLog }

export function ScaledTravel({ campaignId, actorId, mode = 'scaled' }: { campaignId: string; actorId: string; mode?: 'scaled' | 'extended' | 'special' | 'mounted' }) {
  const extended = mode === 'extended';
  const special = mode === 'special';
  const mounted=mode==='mounted';
  const label = mounted?'Enrolled mounted hour':extended ? 'Extended Travel' : special ? 'Special movement travel' : 'Enrolled scaled travel';
  const actionLabel = mounted?'mounted travel':extended ? 'extended travel' : special ? 'special movement travel' : 'scaled travel';
  const client = useQueryClient();
  const key = `edda:${mode}-travel:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const sending = useRef(false);
  const [open, setOpen] = useState(!!pending);
  const [saved, setSaved] = useState<TurnResponse>();
  const [pace, setPace] = useState('');
  const [target, setTarget] = useState('');
  const menu = useRef<HTMLSelectElement>(null);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, { actor_id: actorId, kind: 'travel-hour', entry_id: `${mode}:${pace}` }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains. */ }
  }, [key, setPending]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    setOpen(true);
    setPace(''); setTarget('');
    publishConfirmedAction(campaignId, result, `Confirm ${actionLabel}`);
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client, actionLabel]);
  useEffect(() => {
    if (!pending || restored.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && restored.current === pending.action_id && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the same request for retry. */ });
    return () => { active = false; };
  }, [campaignId, pending, finish]);
  const confirm = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) clear();
    },
    onSettled: () => { sending.current = false; },
  });
  const p = preview.data;
  const privateScene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-travel-log', actorId],
    queryFn: () => apiFetch<PrivateScene>(buildCampaignPath(campaignId, 'rulings', 'scene') + '?actor_id=' + encodeURIComponent(actorId)),
    enabled: extended && open, retry: false, gcTime: 0,
  });
  const record = privateScene.data?.actor_id === actorId ? privateScene.data.travel_record : undefined;
  return <section className="mt-3 space-y-2" aria-label={label}>
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>{label}</button>
    {open && <>
      <p>{mounted?'Ride one exact whole hour at double the printed pace distance. Every enrolled rider needs its own actual bound living horse and unused completed mount rest. A second increased hour requires real mount rest.':extended ? 'Explicitly continue on ordinary enrolled walking routes of at most one hour. Every completed travel hour after eight may require an individual Constitution save: a failure gives one Exhaustion level. Other travellers’ rolls remain private.' : special ? 'Use an explicitly declared whole-hour leg and a sustained qualifying walking form on every enrolled member. Speed, expiry and the full-interval terrain exception are resolved on the server.' : 'Use a GM-declared exact minute, hour, or eight-hour travel day for the enrolled walking party. Distances come from the matched route and pace.'}</p>
      {extended && record && <details><summary className="min-h-11 cursor-pointer">Your private travel record</summary>
        {[...(record.previous ?? []), record].map(day => <section key={day.day} className="my-2">
          <p>Day {day.day}: {Math.floor(day.seconds / 60)} minutes travelled.{!!day.altitude_seconds && ` ${Math.floor((day.seconds+day.altitude_seconds)/60)} minutes charged for daily travel limit.`}</p>
          {day.saves?.map(save => <p key={save.hour}>Hour {save.hour} · Constitution save {save.check.total} against DC {save.dc}: {save.check.outcome}.{save.exhaustion && ` Exhaustion ${save.exhaustion.before} → ${save.exhaustion.after}.`}</p>)}
        </section>)}
      </details>}
      {saved && <p role="status">{saved.narrative}</p>}
      {!pending && <>
        <label className="block">{mounted?'Mounted travel pace':extended ? 'Extended travel pace' : special ? 'Special movement pace' : 'Scaled travel pace'}
          <select ref={menu} className="block min-h-11 w-full bg-midnight" value={pace} disabled={preview.isPending} onChange={e => {
            setPace(e.target.value); setTarget(''); preview.reset(); confirm.reset(); setSaved(undefined);
          }}>
            <option value="">Choose pace</option>
            <option value="slow">Slow</option><option value="normal">Normal</option><option value="fast">Fast</option>
          </select>
        </label>
        <button type="button" className={button} disabled={!pace || preview.isPending} onClick={() => { setTarget(''); confirm.reset(); preview.mutate(); }}>Preview {actionLabel}</button>
        {preview.isError && <p role="alert">Could not preview {actionLabel}.</p>}
        {p && <>
          <p>{p.available ? p.options.join(' ') : p.reason}</p>
          <ul aria-label={`Declared ${actionLabel} destinations`}>
            {p.targets.map(t => <li key={t.id}>{t.label}{t.unavailable_reason && ` — Unavailable: ${t.unavailable_reason}`}</li>)}
          </ul>
          {p.available && <label className="block">{mounted?'Mounted destination':extended ? 'Extended destination' : special ? 'Special movement destination' : 'Scaled destination'}
            <select className="block min-h-11 w-full bg-midnight" value={target} onChange={e => setTarget(e.target.value)}>
              <option value="">Choose destination</option>
              {p.targets.map(t => <option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}</option>)}
            </select>
          </label>}
          <button type="button" className={button} onClick={() => { setTarget(''); preview.reset(); menu.current?.focus(); }}>Cancel {actionLabel}</button>
        </>}
      </>}
      {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same travel action.' : 'Action changed. Preview again.'}</p>}
      {(pending || p?.available) && <button type="button" className={button} disabled={confirm.isPending || (!pending && !target)} onClick={() => {
        if (sending.current) return;
        if (pending) { sending.current = true; restored.current = undefined; confirm.mutate(pending); return; }
        if (!p || !p.targets.some(t => t.id === target && !t.unavailable_reason)) return;
        sending.current = true;
        const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_id: target };
        setPending(request);
        try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains. */ }
        preview.reset();
        confirm.mutate(request);
      }}>{pending ? `Retry ${actionLabel}` : `Confirm ${actionLabel}`}</button>}
    </>}
  </section>;
}
