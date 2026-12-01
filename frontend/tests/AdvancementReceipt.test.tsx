import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { AdvancementReceipt } from '../src/components/character/AdvancementReceipt';

it('labels a multiclass entry by the later class and the character level', () => {
 render(<AdvancementReceipt receipt={{ rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'sorcerer', entered: 'sorcerer', level: 5, choice: 'fixed', die: 4, hp_gain: 6, level_before: 4, level_after: 5, max_hp_before: 36, max_hp_after: 42, source_ids: ['srd-5.2.1:content/character/multiclassing'] }} />);
 expect(screen.getByText(/Entered Sorcerer at class level 1; character level 4 → 5\. Fixed HP: d6 value 4, gain 6/)).toBeVisible();
 expect(screen.getByText(/reduced proficiencies and level 1 features only/)).toBeVisible();
});
