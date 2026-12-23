import { useQuery } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { SceneForm } from '../../api/types';
import { SceneFormControl } from './SceneFormControl';

// The scene around each of the caster's own lasting effects, such as who stands in
// a Web now: creatures walk in and out after the cast.
export function LiveAreasControl({ campaignId, actorId }: { readonly campaignId: string; readonly actorId: string }) {
  const scene = useQuery({
    queryKey: ['campaign', campaignId, 'gm-scene', actorId],
    queryFn: () => apiFetch<{ actor_id: string; live_areas?: SceneForm[] }>(buildCampaignPath(campaignId, 'rulings', 'scene') + '?' + new URLSearchParams({ actor_id: actorId }), { cache: 'no-store' }),
    retry: false, gcTime: 0,
  });
  if (scene.data?.actor_id !== actorId) return null;
  return scene.data.live_areas?.map(form => <SceneFormControl key={form.revision} campaignId={campaignId} form={form} />);
}
