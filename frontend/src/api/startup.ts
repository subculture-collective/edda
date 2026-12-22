import { apiFetch } from './client';
import type {
  BuildWorldRequest,
  BuildWorldResponse,
  CampaignInterviewResponse,
  CampaignProfile,
  CharacterInterviewResponse,
  CreationCatalogue,
  CreationTrinketOffer,
  CreationTrinketRoll,
  GenerateCampaignNameResponse,
  GenerateCampaignProposalsRequest,
  GenerateCampaignProposalsResponse,
} from './types';

const STARTUP_BASE_PATH = '/campaigns/start';

function buildStartupPath(...segments: string[]): string {
  return segments.length > 0 ? `${STARTUP_BASE_PATH}/${segments.join('/')}` : STARTUP_BASE_PATH;
}

export function startCampaignInterview(): Promise<CampaignInterviewResponse> {
  return apiFetch<CampaignInterviewResponse>(buildStartupPath('campaign-interview'), {
    method: 'POST',
  });
}

export function stepCampaignInterview(sessionId: string, input: string): Promise<CampaignInterviewResponse> {
  return apiFetch<CampaignInterviewResponse>(buildStartupPath('campaign-interview', encodeURIComponent(sessionId)), {
    method: 'POST',
    body: { input },
  });
}

export function generateCampaignProposals(
  request: GenerateCampaignProposalsRequest,
): Promise<GenerateCampaignProposalsResponse> {
  return apiFetch<GenerateCampaignProposalsResponse>(buildStartupPath('proposals'), {
    method: 'POST',
    body: request,
  });
}

export function generateCampaignName(profile: CampaignProfile): Promise<GenerateCampaignNameResponse> {
  return apiFetch<GenerateCampaignNameResponse>(buildStartupPath('name'), {
    method: 'POST',
    body: { profile },
  });
}

export function startCharacterInterview(campaignProfile: CampaignProfile, rulesVersion?: string): Promise<CharacterInterviewResponse> {
  return apiFetch<CharacterInterviewResponse>(buildStartupPath('character-interview'), {
    method: 'POST',
    body: { campaign_profile: campaignProfile, rules_version: rulesVersion },
  });
}

export function stepCharacterInterview(sessionId: string, input: string): Promise<CharacterInterviewResponse> {
  return apiFetch<CharacterInterviewResponse>(buildStartupPath('character-interview', encodeURIComponent(sessionId)), {
    method: 'POST',
    body: { input },
  });
}

export function buildCampaignWorld(request: BuildWorldRequest & { human_size?: 'small' | 'medium' }): Promise<BuildWorldResponse> {
  return apiFetch<BuildWorldResponse>(buildStartupPath('world'), {
    method: 'POST',
    body: request,
  });
}

export function readCreationOptions(): Promise<CreationCatalogue> {
  return apiFetch<CreationCatalogue>(buildStartupPath('creation-options'));
}

// Reading the offer rolls nothing.
export function readCreationTrinket(): Promise<CreationTrinketOffer> {
  return apiFetch<CreationTrinketOffer>(buildStartupPath('trinket'));
}

// The server rolls and saves the die; a retry with the same ID returns it.
export function rollCreationTrinket(requestId: string, expectedRevision: string): Promise<CreationTrinketRoll> {
  return apiFetch<CreationTrinketRoll>(buildStartupPath('trinket'), {
    method: 'POST',
    body: { request_id: requestId, expected_revision: expectedRevision },
  });
}
