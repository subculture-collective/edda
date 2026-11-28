import { apiFetch, apiFetchVoid } from './backend';

// The account's own model provider. No response ever contains a saved key:
// key_hint holds its last four characters at most.
export interface SavedLLMProvider {
  readonly provider: string;
  readonly model: string;
  readonly key_hint: string;
  readonly updated_at: string;
}

export interface LLMProviderStatus {
  // Owner accounts use the server's providers and cannot save their own.
  readonly owner: boolean;
  // True when the account can make model calls now.
  readonly ready: boolean;
  // False when the server has no key to encrypt saved keys with.
  readonly can_save: boolean;
  readonly providers: readonly string[];
  readonly saved: SavedLLMProvider | null;
}

export interface SaveLLMProviderRequest {
  readonly provider: string;
  readonly model?: string;
  readonly api_key: string;
}

export const llmProviderQueryKey = ['llm-provider'] as const;

// The API answers 428 with this code when an action needs a model provider.
export const providerRequiredCode = 'llm_provider_required';

export function getLLMProvider(): Promise<LLMProviderStatus> {
  return apiFetch<LLMProviderStatus>('/me/llm-provider');
}

export function saveLLMProvider(request: SaveLLMProviderRequest): Promise<LLMProviderStatus> {
  return apiFetch<LLMProviderStatus>('/me/llm-provider', { method: 'PUT', body: request });
}

export function deleteLLMProvider(): Promise<void> {
  return apiFetchVoid('/me/llm-provider', { method: 'DELETE' });
}

export const providerLabels: Record<string, string> = {
  claude: 'Anthropic (Claude API key)',
  openrouter: 'OpenRouter',
  openai: 'OpenAI API key',
};

export const providerKeyPlaceholders: Record<string, string> = {
  claude: 'sk-ant-…',
  openrouter: 'sk-or-…',
  openai: 'sk-…',
};
