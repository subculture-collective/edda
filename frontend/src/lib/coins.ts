import type { CoinDenomination, CoinPurse, Coins, CoinTender, SheetOffer } from '../api/types';

/** The five coins, most valuable first, as the server writes them. */
export const coinDenominations: readonly CoinDenomination[] = ['pp', 'gp', 'ep', 'sp', 'cp'];

export function formatCoins(coins: Coins): string {
  const parts = coinDenominations.filter(name => coins[name]).map(name => `${coins[name]} ${name.toUpperCase()}`);
  return parts.length ? parts.join(', ') : 'no coins';
}

/** A price in Copper Pieces written in Gold, Silver and Copper. It exchanges no coins. */
export function formatCoinValue(cp: number): string {
  return formatCoins({ pp: 0, gp: Math.floor(cp / 100), ep: 0, sp: Math.floor(cp % 100 / 10), cp: cp % 10 });
}

export function formatPounds(purse: CoinPurse): string {
  return purse.weight_pounds_denominator === 1 ? `${purse.weight_pounds_numerator} lb.` : `${purse.weight_pounds_numerator}/${purse.weight_pounds_denominator} lb.`;
}

/** The preview query form of the counted coins, such as "2pp,5gp". */
export function coinParameter(coins: Coins): string {
  return coinDenominations.filter(name => coins[name]).map(name => `${coins[name]}${name}`).join(',');
}

/** What the player does with an offer, such as "Buy Torch". */
export function tradeName(offer: SheetOffer): string {
  return `${offer.direction === 'sells' ? 'Buy' : 'Sell'} ${offer.name || 'a recorded object'}`;
}

/** The action that an offer prepares. */
export function tradeAction(offer: SheetOffer): { kind: string; entry_id: string } {
  return { kind: offer.direction === 'sells' ? 'trade-buy' : 'trade-sell', entry_id: offer.id };
}

export function offerLabel(offer: SheetOffer): string {
  return `${tradeName(offer)}${offer.unavailable ? ' (unavailable)' : ` · ${formatCoinValue(offer.price_cp ?? 0)}`}`;
}

/** What the player typed in each coin box. */
export type CoinEntry = Record<keyof CoinTender, Partial<Record<keyof Coins, string>>>;

export const emptyCoinEntry = (): CoinEntry => ({ paid: {}, change: {}, received: {} });

const noCoins = (): Coins => ({ pp: 0, gp: 0, ep: 0, sp: 0, cp: 0 });

/** The typed coins, or null while a box holds anything but a whole count. Undefined names no coins. */
export function readCoinEntry(entry: CoinEntry): CoinTender | null | undefined {
  const tender: CoinTender = { paid: noCoins(), change: noCoins(), received: noCoins() };
  let named = false;
  for (const part of ['paid', 'change', 'received'] as const) {
    for (const name of coinDenominations) {
      const text = (entry[part][name] ?? '').trim();
      if (!text) continue;
      if (!/^\d{1,10}$/.test(text) || Number(text) > 1_000_000_000) return null;
      tender[part][name] = Number(text);
      if (tender[part][name]) named = true;
    }
  }
  return named ? tender : undefined;
}
