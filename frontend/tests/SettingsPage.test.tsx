import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router';
import { beforeEach, expect, it, vi } from 'vitest';

import { SettingsPage } from '../src/pages/SettingsPage';
import { ProviderNotice } from '../src/components/settings/ProviderNotice';
import type { LLMProviderStatus } from '../src/api/llmProvider';

vi.mock('../src/context/auth', () => ({ useAuth: () => ({ user: null, logout: vi.fn() }) }));

// Fake key only.
const fakeKey = 'sk-ant-fake-key-9876';
const providers = ['claude', 'openrouter', 'openai'];
const empty: LLMProviderStatus = { owner: false, ready: false, can_save: true, providers, saved: null };
const saved: LLMProviderStatus = { ...empty, ready: true, saved: { provider: 'claude', model: 'claude-sonnet-5-5', key_hint: '9876', updated_at: '2026-01-01T12:00:00Z' } };

const request = vi.fn<typeof fetch>();
beforeEach(() => {
  request.mockReset();
  vi.stubGlobal('fetch', request);
});

function reply(status: number, body?: unknown) {
  return new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

function mount(ui: React.ReactNode) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={client}><MemoryRouter>{ui}</MemoryRouter></QueryClientProvider>);
}

it('saves a key, shows only its last four characters and clears the field', async () => {
  request.mockResolvedValueOnce(reply(200, empty)).mockResolvedValueOnce(reply(200, saved));
  mount(<SettingsPage />);
  await userEvent.selectOptions(await screen.findByRole('combobox', { name: 'Provider' }), 'claude');
  const key = screen.getByLabelText('API key');
  expect(key).toHaveAttribute('type', 'password');
  await userEvent.type(key, fakeKey);
  await userEvent.click(screen.getByRole('button', { name: 'Save key' }));

  await screen.findByText('Ends in 9876');
  const [url, init] = request.mock.calls[1];
  expect(String(url)).toContain('/me/llm-provider');
  expect(init?.method).toBe('PUT');
  expect(JSON.parse(String(init?.body))).toEqual({ provider: 'claude', api_key: fakeKey });
  expect(screen.getByLabelText('API key')).toHaveValue('');
  expect(document.body.textContent).not.toContain(fakeKey);
});

it('removes a saved key after confirmation', async () => {
  request.mockResolvedValueOnce(reply(200, saved)).mockResolvedValueOnce(reply(204)).mockResolvedValueOnce(reply(200, empty));
  mount(<SettingsPage />);
  await userEvent.click(await screen.findByRole('button', { name: 'Remove' }));
  await userEvent.click(screen.getByRole('button', { name: 'Remove key' }));
  await screen.findByText(/No provider yet/);
  expect(request.mock.calls[1][1]?.method).toBe('DELETE');
});

it('shows a server error from saving', async () => {
  request.mockResolvedValueOnce(reply(200, empty)).mockResolvedValueOnce(reply(400, { error: 'api_key must be 8 to 1024 printable ASCII characters without spaces' }));
  mount(<SettingsPage />);
  await userEvent.type(await screen.findByLabelText('API key'), 'shortkey');
  await userEvent.click(screen.getByRole('button', { name: 'Save key' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('printable ASCII');
});

it('tells owners they use the server providers and offers no key form', async () => {
  request.mockResolvedValueOnce(reply(200, { ...empty, owner: true, ready: true }));
  mount(<SettingsPage />);
  await screen.findByText(/uses the model providers configured for this server/);
  expect(screen.queryByLabelText('API key')).toBeNull();
});

it('explains when the server cannot store keys', async () => {
  request.mockResolvedValueOnce(reply(200, { ...empty, can_save: false }));
  mount(<SettingsPage />);
  await screen.findByText(/cannot store provider keys yet/);
  expect(screen.queryByLabelText('API key')).toBeNull();
});

it('prompts for a provider only when the account cannot make model calls', async () => {
  request.mockResolvedValueOnce(reply(200, empty));
  const view = mount(<ProviderNotice />);
  expect(await screen.findByRole('link', { name: 'Connect a provider' })).toHaveAttribute('href', '/settings');
  view.unmount();

  request.mockResolvedValueOnce(reply(200, saved));
  mount(<ProviderNotice />);
  await waitFor(() => expect(request).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole('status', { name: 'Model provider required' })).toBeNull();
});

it('stays silent when the status cannot be read', async () => {
  request.mockResolvedValueOnce(reply(500, { error: 'private diagnostic' }));
  mount(<ProviderNotice />);
  await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
  expect(screen.queryByText(/private diagnostic|Connect/)).toBeNull();
});
