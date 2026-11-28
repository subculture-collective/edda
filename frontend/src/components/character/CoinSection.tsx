import { formatCoins, formatCoinValue, formatPounds, offerLabel } from '../../lib/coins';
import type { SheetEconomy } from '../../api/types';

export function CoinSection({ economy }: { readonly economy: SheetEconomy }) {
  const { purse, charge, offers, lifestyle } = economy;
  const chosen = lifestyle?.options.find(option => option.id === lifestyle.choice);
  return <section aria-label="Coins" className="space-y-2 wrap-break-word">
    <h3 className="font-heading text-gold">Coins</h3>
    <p>{purse ? `${formatCoins(purse.coins)} · worth ${formatCoinValue(purse.value_cp)} · ${purse.count} coins, ${formatPounds(purse)}` : economy.purse_unavailable}</p>
    {charge && <p>GM charge “{charge.label}”: {formatCoinValue(charge.price_cp)}.</p>}
    {!!offers?.length && <ul aria-label="Trade offers">{offers.map(offer => <li key={offer.id}>{offerLabel(offer)}{offer.unavailable && `: ${offer.unavailable}`}</li>)}</ul>}
    {lifestyle && <p>This {lifestyle.unit} is {lifestyle.days} days. {chosen ? `${chosen.name} lifestyle recorded.` : 'No lifestyle chosen yet.'}</p>}
    {lifestyle?.included_rows?.map(id => <p key={id}>The GM marked one {economy.provisions?.find(row => row.id === id)?.name ?? id} as included.</p>)}
    <p className="text-sm text-pewter">Pay, trade, choose a lifestyle or buy food and lodging from the action menu. You name the exact coins; no denomination is exchanged for another.</p>
  </section>;
}
