import { useQuery } from '@tanstack/react-query';

import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

type Scope = { campaign: string; actor: string; location?: string; owner?: string };
const standard = ['slow', 'normal', 'fast'] as const;

export function useLocalRoutePaces({ campaign, actor, location, owner }: Scope) {
  const availability = useQuery({
    queryKey: ['campaign', campaign, 'local-route-availability', owner, actor, location],
    enabled: Boolean(campaign && actor && owner && location),
    queryFn: ({ signal }) => apiFetch<{ actor_id: string; location_id: string; paces: unknown }>(
      buildCampaignPath(campaign, 'rulings', 'local-route', 'availability') + '?actor_id=' + encodeURIComponent(actor),
      { cache: 'no-store', signal },
    ),
    retry: false, gcTime: 0,
  });
  const view = availability.data;
  if (!owner || !location || availability.isFetching || !availability.isSuccess ||
      view?.actor_id !== actor || view.location_id !== location || !Array.isArray(view.paces)) return;
  if (view.paces.length !== standard.length || !standard.every(pace => view.paces instanceof Array && view.paces.includes(pace))) return;
  return [...standard];
}
