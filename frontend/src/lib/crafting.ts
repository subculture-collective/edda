import { formatCoinValue } from './coins';
import type { SheetCraftOption, SheetCraftProject } from '../api/types';

export const isCraftWork = (kind: string) => kind === 'craft-workday';

/** A required day count of zero means the GM has not disclosed it. */
export function projectProgress(project: SheetCraftProject): string {
  const recorded = project.workdays.length;
  if (project.completed) return 'complete';
  if (project.required_days) return `${recorded} of ${project.required_days} workdays recorded`;
  return `${recorded} ${recorded === 1 ? 'workday' : 'workdays'} recorded · day count set by the GM, not disclosed`;
}

export function craftOptionLabel(option: SheetCraftOption): string {
  if (option.unavailable) return `Make ${option.name} (unavailable alone)`;
  const days = option.days ? `${option.days} ${option.days === 1 ? 'workday' : 'workdays'}` : 'day count not disclosed';
  return `Make ${option.name} · ${formatCoinValue(option.cost_cp ?? 0)} · ${days}`;
}
