import { cleanup, render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { ItemResponse } from '../src/api/types';
import { ItemCard } from '../src/components/inventory/ItemCard';

const wand = (magic: Partial<ItemResponse['magic_item']>): ItemResponse => ({
  id: 'wand', campaign_id: 'c', name: 'Wand of Web', description: '', item_type: 'misc', rarity: 'uncommon', properties: {}, equipped: true, quantity: 1,
  magic_item: { id: 'wand-of-web', gives: 'casts Web from its charges', held: true, needs_attunement: true, ...magic },
});

it('shows a wand’s charges only when its owner knows them', () => {
  render(<ItemCard item={wand({ attuned: true, charges: 0, max_charges: 7 })} />);
  expect(screen.getByText('Magic: casts Web from its charges. You are attuned to it. 0 of 7 charges left.')).toBeVisible();
  cleanup();
  render(<ItemCard item={wand({ attuned: false })} />);
  expect(screen.getByText('Magic: casts Web from its charges. You aren’t attuned to it yet.')).toBeVisible();
});
