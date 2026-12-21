import { useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch, apiFetchVoid } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;
type Policy = { active: false; policy_id?: never } | { active: true; policy_id: string };

function validPolicy(value: Policy | undefined): value is Policy {
  return !!value && (value.active === false ? value.policy_id === undefined : value.active === true && uuid.test(value.policy_id));
}

export function MagicTradePolicyControl({ campaignId }: { campaignId: string }) {
  const [open, setOpen] = useState(false);
  return <div className="my-3">
    <button className={button} type="button" aria-expanded={open} onClick={() => setOpen(value => !value)}>
      Magic-item trade policy
    </button>
    {open && <MagicTradePolicyForm campaignId={campaignId} />}
  </div>;
}

function MagicTradePolicyForm({ campaignId }: { campaignId: string }) {
  const client = useQueryClient();
  const policyPath = buildCampaignPath(campaignId, 'economy', 'magic-item-policy');
  const [draft, setDraft] = useState<Policy>();
  const sending = useRef(false);
  const getPolicy = () => apiFetch<Policy>(policyPath);
  const policy = useQuery({ queryKey: ['campaign', campaignId, 'market-policy'], queryFn: getPolicy, retry: false, gcTime: 0 });
  const current = policy.isSuccess && validPolicy(policy.data) ? policy.data : undefined;
  const save = useMutation({
    mutationFn: async (reviewed: Policy) => {
      const latest = await getPolicy();
      if (!validPolicy(latest) || latest.active !== reviewed.active || latest.policy_id !== reviewed.policy_id) return 'changed';
      if (reviewed.active) {
        await apiFetchVoid(buildCampaignPath(campaignId, 'economy', 'records', reviewed.policy_id), { method: 'DELETE' });
      } else {
        await apiFetchVoid(policyPath, { method: 'POST', body: {} });
      }
      return 'saved';
    },
    retry: false,
    onSettled: async () => {
      setDraft(undefined);
      await client.invalidateQueries({ queryKey: ['campaign', campaignId] });
      sending.current = false;
    },
  });
  const busy = save.isPending || policy.isFetching;
  const failure = save.error instanceof APIError && [400, 401, 403, 404, 409, 422].includes(save.error.status)
    ? 'The change was not accepted. Review the current policy.'
    : 'Delivery was not confirmed. Check the current policy before trying again.';

  return <section aria-label="GM magic-item trade policy" className="my-3 space-y-2">
    <h4>GM magic-item trade policy</h4>
    <p>This controls magic-item buying and selling for the whole campaign. It does not create sale offers, spend coins or grant items.</p>
    {policy.isPending && <p role="status">Reading the campaign’s magic-item trade policy…</p>}
    {(policy.isError || (policy.isSuccess && !current)) && <p role="alert">The current magic-item trade policy could not be read. No changes are available.</p>}
    {current && <p role="status">Whole-campaign magic-item trade: {current.active ? 'on' : 'off'}.</p>}
    {current && !draft && <button type="button" className={button} disabled={busy} onClick={() => {
      save.reset();
      setDraft(current);
    }}>{current.active ? 'Review turning off magic-item trade' : 'Review turning on magic-item trade'}</button>}
    {draft && <>
      <p>Turn {draft.active ? 'off' : 'on'} buying and selling magic items for the whole campaign.</p>
      <button type="button" className={button} disabled={busy || !current} onClick={() => {
        if (!sending.current) { sending.current = true; save.mutate(draft); }
      }}>Confirm magic-item trade policy</button>
      <button type="button" className={button} disabled={save.isPending} onClick={() => setDraft(undefined)}>Cancel policy change</button>
    </>}
    {save.data === 'changed' && <p role="alert">The policy changed. Review the latest state before trying again.</p>}
    {save.isError && <p role="alert">{failure}</p>}
    {(policy.isError || save.isError) && <button type="button" className={button} disabled={busy}
      onClick={() => { save.reset(); void policy.refetch(); }}>Refresh magic-item trade policy</button>}
  </section>;
}
