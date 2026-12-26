import { apiFetch, apiFetchVoid } from './client';
import { buildCampaignPath } from './routes';
import { coinParameter } from '../lib/coins';
import type { ActionIntent, ActionPreview, CharacterAbility, CharacterRenameRequest, CharacterResponse, FeatResponse, ItemResponse, SkillResponse, WishSpells } from './types';

function buildCharacterPath(campaignId: string, suffix?: 'inventory' | 'abilities' | 'feats' | 'skills'): string {
  return suffix ? buildCampaignPath(campaignId, 'character', suffix) : buildCampaignPath(campaignId, 'character');
}

export function getCampaignCharacter(campaignId: string): Promise<CharacterResponse> {
  return apiFetch<CharacterResponse>(buildCharacterPath(campaignId));
}

export function renameCampaignCharacter(campaignId: string, rename: CharacterRenameRequest): Promise<void> {
  return apiFetchVoid(buildCampaignPath(campaignId, 'character', 'name'), { method: 'PUT', body: rename });
}

export function getCampaignCharacterInventory(campaignId: string): Promise<ItemResponse[]> {
  return apiFetch<ItemResponse[]>(buildCharacterPath(campaignId, 'inventory'));
}

/** The spells that the character's own Wish can duplicate, or the one of this scroll or ring. */
export function getWishSpells(campaignId: string, actorId: string, item?: string): Promise<WishSpells> {
  const params = new URLSearchParams({ actor_id: actorId, ...(item ? { item_id: item } : {}) });
  return apiFetch<WishSpells>(`${buildCampaignPath(campaignId, 'character', 'wish-spells')}?${params}`);
}

export function getCampaignCharacterAbilities(campaignId: string): Promise<CharacterAbility[]> {
  return apiFetch<CharacterAbility[]>(buildCharacterPath(campaignId, 'abilities'));
}

export function getCampaignCharacterFeats(campaignId: string): Promise<FeatResponse[]> {
  return apiFetch<FeatResponse[]>(buildCharacterPath(campaignId, 'feats'));
}

export function getCampaignCharacterSkills(campaignId: string): Promise<SkillResponse[]> {
  return apiFetch<SkillResponse[]>(buildCharacterPath(campaignId, 'skills'));
}

export function previewCharacterAction(campaignId: string, intent: ActionIntent): Promise<ActionPreview> {
  const params = new URLSearchParams();
  const { coins, load, craft, ...fields } = intent;
  Object.entries(fields).forEach(([key, value]) => { if (value) params.set(key, String(value)); });
  // Coins travel as "2pp,5gp" per part. A tender that names none still marks itself present.
  if (coins) for (const part of ['paid', 'change', 'received'] as const) {
    const value = coinParameter(coins[part]);
    if (value) params.set(part, value);
  }
  // A load always sends both lists: an empty one unloads or unhitches.
  if (load) {
    params.set('items', load.items.join(','));
    params.set('animals', load.animals.join(','));
  }
  if (craft?.assistants?.length) params.set('assistants', craft.assistants.join(','));
  if (craft?.day) params.set('day', String(craft.day));
  if (craft?.hours) params.set('hours', String(craft.hours));
  return apiFetch<ActionPreview>(`${buildCampaignPath(campaignId, 'character', 'action-preview')}?${params}`);
}

export function previewCharacterTextAction(campaignId: string, actorId: string, input: string): Promise<ActionPreview> {
  return apiFetch<ActionPreview>(buildCampaignPath(campaignId, 'character', 'action-preview'), {
    method: 'POST', body: { actor_id: actorId, input },
  });
}
