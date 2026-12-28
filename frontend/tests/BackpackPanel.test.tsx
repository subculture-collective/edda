import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';
import { getCampaignCharacterInventory } from '../src/api/characters';
import { BackpackPanel } from '../src/components/character/BackpackPanel';

vi.mock('../src/api/characters', () => ({ previewCharacterAction: vi.fn(), getCampaignCharacterInventory: vi.fn() }));

beforeEach(() => sessionStorage.clear());

const owns = (properties: Record<string, unknown>) => {
  vi.mocked(getCampaignCharacterInventory).mockResolvedValue([{ id: 'bag', campaign_id: 'c', player_character_id: 'hero', name: 'Something', description: '', rarity: 'uncommon', item_type: 'misc', properties, equipped: false, quantity: 1 }]);
  return render(<QueryClientProvider client={new QueryClient()}><BackpackPanel campaignId="c" actorId="hero" /></QueryClientProvider>);
};

it.each(['bag-of-holding', 'handy-haversack', 'efficient-quiver', 'portable-hole'])('opens a %s, bought or found', async id => {
  const bought = owns({ srd521_item: `srd-5.2.1:content/items/${id}/variant/standard` });
  expect(await screen.findByRole('button', { name: 'Container contents' })).toBeInTheDocument();
  bought.unmount();
  owns({ srd521_id: id, srd521_item: `srd-5.2.1:content/items/${id}/variant/standard` });
  expect(await screen.findByRole('button', { name: 'Container contents' })).toBeInTheDocument();
});

it('shows nothing for a character without a container', async () => {
  owns({ srd521_id: 'cloak-of-protection' });
  await vi.waitFor(() => expect(getCampaignCharacterInventory).toHaveBeenCalled());
  expect(screen.queryByRole('button', { name: 'Container contents' })).not.toBeInTheDocument();
});
