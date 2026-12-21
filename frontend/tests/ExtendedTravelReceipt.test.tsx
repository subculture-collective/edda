import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { TravelReceipt as Receipt } from '../src/api/types';
import { TravelReceipt } from '../src/components/character/TravelReceipt';

it('displays the actual actor-only extended save and a reset day without implying no checks occurred', async () => {
  render(<TravelReceipt receipt={{
    rules_version:'srd-5.2.1',kind:'travel-hour',reason:'Travelled.',route_id:'r',
    from_id:'gate',from:'Gate',to_id:'wood',to:'Wood',
    plan:{pace:'slow',maximum_pace:'slow',distance_feet:7920,terrain:'grassland',good_road:true,miles_per_hour:2,seconds:2700,effects:[]},
    time_before:85500,time_after:88200,day_travel_before:31500,day_travel_after:1800,source_ids:[],
    extended_travel:true,extended_saves:[{day:1,hour:9,dc:11,
      check:{rules_version:'srd-5.2.1',kind:'saving-throw',ability:'constitution',mode:'ordinary',dice:[{sides:20,value:8,kept:true}],modifier:{value:2,derivation:[]},total:10,dc:11,outcome:'failure',source_ids:[]},
      exhaustion:{before:2,after:3},
    }],
  }} />);
  expect(screen.getByText(/Departure day total before this leg: 525 min 00 s\. Arrival day total after this leg: 30 min 00 s/)).toBeVisible();
  expect(screen.queryByText('No checks were made during the segment.')).not.toBeInTheDocument();
  const own=screen.getByRole('region',{name:'Your Extended Travel saves'});
  expect(within(own).getByText('Day 1, completed hour 9: DC 11 Constitution saving throw.')).toBeVisible();
  expect(within(own).getByText('Exhaustion 2 → 3.')).toBeVisible();
  await userEvent.click(within(own).getByText('constitution saving throw: 10 · failure'));
  expect(within(own).getByText('d20: 8 (kept)')).toBeVisible();
  expect(within(own).getByText('DC: 11')).toBeVisible();
});

// Receipt values from the native first-segment-crosses solo travel case.
const soloReceipt: Receipt = {
  rules_version: 'srd-5.2.1', kind: 'travel-hour', reason: 'Travelled.', route_id: 'r',
  from_id: 'gate', from: 'Gate', to_id: 'crossing', to: 'Midnight crossing',
  plan: {
    pace: 'normal', maximum_pace: 'normal', distance_feet: 7920, terrain: 'forest',
    good_road: false, miles_per_hour: 3, seconds: 1800, effects: [],
  },
  time_before: 85500, time_after: 87300, day_travel_before: 0, day_travel_after: 900,
  source_ids: [],
};

it('labels cumulative midnight travel totals by when each was recorded', () => {
  render(<TravelReceipt receipt={soloReceipt} />);
  expect(screen.getByText(/Departure day total before this leg: 0 min 00 s\. Arrival day total after this leg: 15 min 00 s\./)).toBeVisible();
  expect(screen.queryByText(/Travel today/)).not.toBeInTheDocument();
});

it('keeps the same-day cumulative before and after counters', () => {
  render(<TravelReceipt receipt={{
    ...soloReceipt, time_before: 28800, time_after: 30600, day_travel_before: 600, day_travel_after: 2400,
  }} />);
  expect(screen.getByText(/Travel today 10 min 00 s → 40 min 00 s\./)).toBeVisible();
  expect(screen.queryByText(/Departure day total/)).not.toBeInTheDocument();
});
