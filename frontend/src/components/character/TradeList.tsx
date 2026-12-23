import type { SheetOffer } from '../../api/types';
import { offerLabel, tradeName } from '../../lib/coins';
import { cn } from '../../lib/cn';

interface TradeListProps {
  readonly offers: readonly SheetOffer[];
  readonly disabled: boolean;
  readonly className?: string;
  readonly onTrade?: (offer: SheetOffer) => void;
}

// Every offer here, each with the button that prepares the trade.
export function TradeList({ offers, disabled, className, onTrade }: TradeListProps) {
  return <ul aria-label="Trade offers" className={cn('space-y-1', className)}>{offers.map(offer => <li key={offer.id} className="flex flex-wrap items-center justify-between gap-x-3">
    <span>{offerLabel(offer)}{offer.unavailable && `: ${offer.unavailable}`}</span>
    {onTrade && !offer.unavailable && <button type="button" className="min-h-11 border border-gold/40 px-4 text-gold disabled:opacity-50" disabled={disabled} aria-label={tradeName(offer)} onClick={() => onTrade(offer)}>{offer.direction === 'sells' ? 'Buy' : 'Sell'}</button>}
  </li>)}</ul>;
}
