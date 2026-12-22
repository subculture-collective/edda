import { render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import coverage from '../src/data/srd-coverage.json';
import { RulesModeStep } from '../src/components/start/RulesModeStep';

it('uses the checked server-coverage snapshot for the Crunch setup boundary', () => {
  render(<RulesModeStep selectedMode="crunch" onSelectMode={vi.fn()} onContinue={vi.fn()} />);

  const crunch = screen.getByRole('button', { name: /Crunch/ });
  expect(crunch).toHaveTextContent(coverage.supported_scope);
  expect(crunch).toHaveTextContent('This is part of the SRD 5.2.1 rules, not all of them.');
});
