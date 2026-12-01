import { describe, expect, it } from 'vitest';
import { athleticsPreview, athleticsResult, deathSavePreview, deathSaveResult, startingEquipmentPreview, startingEquipmentResult } from './fixtures/actions';
import { campaign, campaignList, character, srdCharacter } from './fixtures/data';
import { shapeDrift } from './fixtures/shape';

// Real server replies, written by TestIntegrationBrowserContracts. See
// docs/browser-test-contracts.md.
const goldens = import.meta.glob<unknown>('./contracts/*.json', { eager: true, import: 'default' });

// The fake reply the browser tests build on, for each golden file.
const fakes: Record<string, unknown> = {
  'campaign': campaign(),
  'campaign-list': campaignList(),
  'character': character(),
  'character-srd': srdCharacter(),
  'action-preview-ability-check': athleticsPreview(),
  'action-confirm-ability-check': athleticsResult('action'),
  'action-preview-death-save': deathSavePreview(),
  'action-confirm-death-save': deathSaveResult('action'),
  'action-preview-starting-equipment': startingEquipmentPreview(),
  'action-confirm-starting-equipment': startingEquipmentResult('action'),
};

describe('browser test fakes match real server replies', () => {
  it('pairs every golden file with a fake', () => {
    expect(Object.keys(goldens).sort()).toEqual(Object.keys(fakes).map(name => `./contracts/${name}.json`).sort());
  });

  it.each(Object.entries(fakes))('%s', (name, fake) => {
    // A fake is compared as the browser receives it: JSON drops undefined fields.
    expect(shapeDrift(goldens[`./contracts/${name}.json`], JSON.parse(JSON.stringify(fake)))).toEqual({ onlyServer: [], onlyFake: [] });
  });
});

describe('shapeDrift', () => {
  const server = { id: 'a', hp: 1, events: [{ type: 'srd_death_save', details: { die: 2 } }], stats: { any: 1 } };

  it('ignores values and the contents of stored stats', () => {
    expect(shapeDrift(server, { id: 'b', hp: 9, events: [{ type: 'srd_death_save', details: { die: 20 } }], stats: {} })).toEqual({ onlyServer: [], onlyFake: [] });
  });

  it.each<[string, unknown, string[], string[]]>([
    ['a missing field', { id: 'a', events: server.events, stats: {} }, ['$.hp: number'], []],
    ['an invented field', { ...server, extra: true }, [], ['$.extra: boolean']],
    ['a changed type', { ...server, hp: '1' }, ['$.hp: number'], ['$.hp: string']],
    ['another event type', { ...server, events: [{ type: 'srd_check', details: { die: 2 } }] }, ['$.events[].type: "srd_death_save"'], ['$.events[].type: "srd_check"']],
    ['an event the server never sends', { ...server, events: [] }, ['$.events[].details.die: number', '$.events[].details: object', '$.events[].type: "srd_death_save"', '$.events[]: object'], []],
  ])('reports %s', (_, fake, onlyServer, onlyFake) => {
    expect(shapeDrift(server, fake)).toEqual({ onlyServer, onlyFake });
  });
});
