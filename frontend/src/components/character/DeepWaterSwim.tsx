import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { ActionPreview, TurnResponse } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

interface PrivateScene { actor_id: string; swim_history?: { ruling_id: string; reason: string }[] }

export function DeepWaterSwim({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:swim-hour:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const sending = useRef(false);
  const recheck = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => recheck.current?.abort(), []);
  const [checking, setChecking] = useState(false);
  const [stale, setStale] = useState(false);
  const [open, setOpen] = useState(!!pending);
  const [saved, setSaved] = useState<TurnResponse>();
  const readPreview = () => previewCharacterAction(campaignId, { actor_id: actorId, kind: 'deep-water-swim-hour' });
  const preview = useMutation({ mutationFn: readPreview });
  const exact = (p?: ActionPreview) => p?.intent?.actor_id === actorId && p.intent.kind === 'deep-water-swim-hour';
  const confirmable = (p?: ActionPreview) => exact(p) && p?.available === true &&
    !!p.expected_revision && Array.isArray(p.targets) && p.targets.length === 0;
  const clear = useCallback(() => {
    setPending(null); restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains. */ }
  }, [key]);
  const finish = useCallback((result: TurnResponse) => {
    clear(); setSaved(result); setOpen(true);
    publishConfirmedAction(campaignId, result, 'Confirm swimming hour');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client]);
  useEffect(() => {
    if (!pending || restored.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && restored.current === pending.action_id && receipt?.result?.action_id === pending.action_id) finish(receipt.result);
    }).catch(() => { /* Keep the same action ID for retry. */ });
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
  const scene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-swim-log', actorId],
    queryFn: () => apiFetch<PrivateScene>(buildCampaignPath(campaignId, 'rulings', 'scene') + '?actor_id=' + encodeURIComponent(actorId)),
    enabled: open, retry: false, gcTime: 0,
  });
  const history = scene.data?.actor_id === actorId ? scene.data.swim_history : undefined;
  const p = exact(preview.data) ? preview.data : undefined;
  async function submit() {
    if (sending.current) return;
    if (pending) {
      sending.current = true;
      restored.current = undefined;
      confirm.mutate(pending);
      return;
    }
    if (!p || !confirmable(p)) return;
    const request = new AbortController();
    recheck.current = request;
    sending.current = true;
    setChecking(true);
    setStale(false);
    let submitted = false;
    try {
      // The read-only native revision includes the exact ruling, actor,
      // current hour, and qualifying speed/effect source.
      const latest = await readPreview().catch(() => undefined);
      if (request.signal.aborted) return;
      if (!confirmable(latest) || latest?.expected_revision !== p.expected_revision) {
        preview.reset();
        setStale(true);
        return;
      }
      const prepared = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
      setPending(prepared);
      try { sessionStorage.setItem(key, JSON.stringify(prepared)); } catch { /* In-memory retry remains. */ }
      preview.reset();
      submitted = true;
      confirm.mutate(prepared);
    } finally {
      recheck.current = undefined;
      setChecking(false);
      if (!submitted) sending.current = false;
    }
  }
  return <section className="mt-3 space-y-2" aria-label="Swimming hour">
    <button type="button" className={button} aria-expanded={open} onClick={() => {
      if (open) { recheck.current?.abort(); preview.reset(); setStale(false); }
      setOpen(!open);
    }}>Swimming hour</button>
    {open && <>
      <p>Confirm an adjudicated continuous hour of swimming with breathing throughout. At a depth over 100 feet, a character without a qualifying Swim Speed makes a DC 10 Constitution saving throw or gains one Exhaustion level.</p>
      {history && history.length > 0 && <details><summary className="min-h-11 cursor-pointer">Your private swimming history</summary>{history.map(r => <p key={r.ruling_id}>{r.reason}</p>)}</details>}
      {saved && <p role="status">{saved.narrative}</p>}
      {!pending && <>
        <button type="button" className={button} disabled={preview.isPending || checking} onClick={() => { setSaved(undefined); setStale(false); confirm.reset(); preview.mutate(); }}>Preview swimming hour</button>
        {(preview.isError || preview.data && !p) && <p role="alert">Could not preview swimming hour.</p>}
        {p && <>
          <p>{p.available ? p.options.join(' ') : p.reason}</p>
          <button type="button" className={button} disabled={checking} onClick={() => preview.reset()}>Cancel swimming hour</button>
        </>}
      </>}
      {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same swimming hour.' : 'Action changed. Preview again.'}</p>}
      {stale && <p role="alert">The reviewed swimming hour could not be confirmed as current. Nothing was sent. Preview again.</p>}
      {(pending || confirmable(p)) && <button type="button" className={button} disabled={checking || confirm.isPending}
        onClick={() => void submit()}>{pending ? 'Retry swimming hour' : 'Confirm swimming hour'}</button>}
    </>}
  </section>;
}
