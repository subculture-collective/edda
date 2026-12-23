import { formatCoins, formatCoinValue, formatPounds } from '../../lib/coins';
import type { SheetEconomy, SheetOffer } from '../../api/types';
import { TradeList } from './TradeList';

export function CoinSection({ economy, disabled = false, onPay, onTrade }: {
  readonly economy: SheetEconomy;
  readonly disabled?: boolean;
  readonly onPay?: () => void;
  readonly onTrade?: (offer: SheetOffer) => void;
}) {
  const { purse, charge, offers, lifestyle } = economy;
  const chosen = lifestyle?.options.find(option => option.id === lifestyle.choice);
  return <section aria-label="Coins" className="space-y-2 wrap-break-word">
    <h3 className="font-heading text-gold">Coins</h3>
    <p>{purse ? `${formatCoins(purse.coins)} · worth ${formatCoinValue(purse.value_cp)} · ${purse.count} coins, ${formatPounds(purse)}` : economy.purse_unavailable}</p>
    {charge && <div className="flex flex-wrap items-center justify-between gap-x-3">
      <p>{charge.story ? `Asked for ${charge.label}` : `GM charge “${charge.label}”`}: {formatCoinValue(charge.price_cp)}.</p>
      {onPay && <button type="button" className="min-h-11 border border-gold/40 px-4 text-gold disabled:opacity-50" disabled={disabled} onClick={onPay}>Pay</button>}
    </div>}
    {!!offers?.length && <TradeList offers={offers} disabled={disabled} onTrade={onTrade} />}
    {lifestyle && <p>This {lifestyle.unit} is {lifestyle.days} days. {chosen ? `${chosen.name} lifestyle recorded.` : 'No lifestyle chosen yet.'}</p>}
    {lifestyle?.included_rows?.map(id => <p key={id}>The GM marked one {economy.provisions?.find(row => row.id === id)?.name ?? id} as included.</p>)}
    <p className="text-sm text-pewter">Pay, trade, choose a lifestyle or buy food and lodging from the action menu. Edda picks coins that fit, and you can name others. No denomination is exchanged for another.</p>
  </section>;
}
