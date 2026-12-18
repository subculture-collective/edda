import { useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';

type Projection = {
  actual_years: number; body_years: number; days_per_year: number;
  elapsed_years: number; baseline_second: number; campaign_second: number;
};
type Preview = { expected_revision: string; campaign_second: number; projection?: Projection };
type Request = {
  actor_id: string; action_id: string; expected_revision: string;
  actual_years: number; body_years: number; days_per_year: number;
};

export function BodyAge({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const path = '/campaigns/' + campaignId + '/character/body-age';
  const load = () => apiFetch<Preview>(path + '?actor_id=' + actorId);
  const query = useQuery({ queryKey: ['campaign', campaignId, 'body-age', actorId], queryFn: load, retry: false, gcTime: 0 });
  const [actual, setActual] = useState('');
  const [bodily, setBodily] = useState('');
  const [days, setDays] = useState('');
  const [draft, setDraft] = useState<(Request & { at: number })>();
  const confirm = useMutation({
    mutationFn: (body: Request) => apiFetch<Projection>(path, { method: 'POST', body }),
    onSuccess: () => { setDraft(undefined); void query.refetch(); },
    onError: async () => {
      const result = await query.refetch();
      if (result.data?.projection) setDraft(undefined);
    },
  });
  const valid = [actual, bodily, days].every(v => /^\d+$/.test(v) && Number.isSafeInteger(Number(v))) && Number(days) > 0;
  const p = query.data?.projection ?? confirm.data;
  return <section aria-label="Archdruid body age" className="my-3 space-y-2">
    <h3 className="font-semibold">Archdruid body age</h3>
    {query.isError && <p>Body age needs a saved campaign clock and the isolated level 20 Druid.</p>}
    {p ? <p aria-label="Saved body age">Actual age: {p.actual_years} years. Bodily age: {p.body_years} years. {p.elapsed_years} campaign years elapsed since the baseline ({p.days_per_year} days per campaign year).</p> : <>
      {query.data && !draft && <div>
        <p>Record a GM-confirmed baseline once. Use the campaign’s fixed calendar year length.</p>
        <label className="block">Actual age in years<input inputMode="numeric" value={actual} onChange={e => setActual(e.target.value)} /></label>
        <label className="block">Bodily age in years<input inputMode="numeric" value={bodily} onChange={e => setBodily(e.target.value)} /></label>
        <label className="block">Days per campaign year<input inputMode="numeric" value={days} onChange={e => setDays(e.target.value)} /></label>
        <button type="button" disabled={!valid} onClick={() => {
          if (query.data) {
            confirm.reset();
            setDraft({ actor_id: actorId, action_id: crypto.randomUUID(), expected_revision: query.data.expected_revision, actual_years: Number(actual), body_years: Number(bodily), days_per_year: Number(days), at: query.data.campaign_second });
          }
        }}>Preview body age baseline</button>
      </div>}
      {draft && <div>
        <p>Record {draft.actual_years} actual years and {draft.body_years} bodily years at campaign second {draft.at}; {draft.days_per_year} days per year. This cannot be replaced.</p>
        <button type="button" disabled={confirm.isPending} onClick={() => confirm.mutate({ actor_id: draft.actor_id, action_id: draft.action_id, expected_revision: draft.expected_revision, actual_years: draft.actual_years, body_years: draft.body_years, days_per_year: draft.days_per_year })}>Confirm body age baseline</button>
        <button type="button" disabled={confirm.isPending} onClick={() => { setDraft(undefined); confirm.reset(); void query.refetch(); }}>Cancel body age baseline</button>
        {confirm.isError && <p role="alert">Delivery is unconfirmed. Confirm again to retry, or cancel to refresh.</p>}
      </div>}
    </>}
  </section>;
}
