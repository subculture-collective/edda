import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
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
  expect(screen.getByText(/Departure day travel 525 min 00 s; arrival day travel 30 min 00 s/)).toBeVisible();
  expect(screen.queryByText('No checks were made during the segment.')).not.toBeInTheDocument();
  const own=screen.getByRole('region',{name:'Your Extended Travel saves'});
  expect(within(own).getByText('Day 1, completed hour 9: DC 11 Constitution saving throw.')).toBeVisible();
  expect(within(own).getByText('Exhaustion 2 → 3.')).toBeVisible();
  await userEvent.click(within(own).getByText('constitution saving throw: 10 · failure'));
  expect(within(own).getByText('d20: 8 (kept)')).toBeVisible();
  expect(within(own).getByText('DC: 11')).toBeVisible();
});
