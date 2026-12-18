import {test,expect,signIn} from './fixtures';
import {campaign,character} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};

for(const width of [390,1440]){
 test(`daily combined water and ration confirmation and lost receipt retry at ${width}px`,async({page,game})=>{
   await page.setViewportSize({width,height:844});
   const root='**/api/v1/campaigns/alpha';
   const current={...campaign(),rules_version:'srd-5.2.1'};
   const reason='Day 1: half ration; drank 8 of 8 required pints; unlock dehydration recovery only.';
   let posts=0,commits=0,saved=false;
   await page.route(root,r=>r.fulfill({json:current}));
   await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:fixture.sheet}}));
   await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],nutrition:{
       revision:saved?'day-2':'day-1',day:saved?2:1,seconds_remaining:saved?86400:57600,zero_streak:0,tracked:true,water_tracked:saved,waterskins:[{id:"skin",name:"Waterskin",quantity:1}],
       ...(saved&&{last_reason:reason}),rations:[{id:'ration',name:'Rations',quantity:saved?9:10}],
   }}}));
   await page.route(root+'/character/action-preview?*',r=>{const params=new URL(r.request().url()).searchParams;return r.fulfill({json:{intent:{actor_id:'hero',kind:params.get('kind')},available:false,reason:'No enrolled route or swim ruling in food fixture.',costs:[],options:[],targets:[],source_ids:[],rules_version:'srd-5.2.1',cost_status:'unavailable'}})});
   await page.route(root+'/rulings/nutrition-day',r=>{
     const body=r.request().postDataJSON();
     expect(body).toEqual({actor_id:'hero',location_id:'gate',revision:'day-1',portion_quarters:2,whole_day:true,item_id:'ration',discard_remaining:true,water:{pints:8,source:'Potable spring',available_pints:8,waterskin_id:'skin',fills:[4,4],empty_before_after:true}});
     posts++;
     if(!saved){saved=true;commits++;return r.abort('failed');}
     return r.fulfill({json:{reason}});
   });
   await signIn(page);await page.goto('/play/alpha');
   const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
   await page.getByRole('button',{name:'GM rulings'}).click();
   const form=page.getByRole('region',{name:'Daily food settlement'});
   const review=async()=>{
     await form.getByRole('combobox',{name:'Daily intake records'}).selectOption('both');
     await form.getByRole('combobox',{name:"Whole day's food"}).selectOption('2');
     await form.getByRole('combobox',{name:"Whole day's water in pints"}).selectOption('8');
     await form.getByLabel('Actual potable source at this location').fill('Potable spring');
     await form.getByLabel('Measured available source pints').fill('8');
     await form.getByRole('combobox',{name:'Known carried waterskin'}).selectOption('skin');
     await form.getByLabel('Actual fills (1–4 pints each, comma separated)').fill('4,4');
     await form.getByLabel('Started and ended with an empty waterskin; each measured fill was fully drunk').check();
     await form.getByRole('combobox',{name:'Known carried day-ration package'}).selectOption('ration');
     await form.getByLabel('The remainder was discarded, not retained').check();
     await form.getByLabel('Adjudicated complete intake for the current day with stable known Small or Medium size').check();
     await form.getByRole('button',{name:'Review daily intake'}).click();
     await expect(form).toContainText('eat 2/4 of one actual day package');
     await expect(form).toContainText('Discard the remaining 2/4');
     await expect(form).toContainText('drank 8 of 8 required pints');
     await expect(form).toContainText('4, 4 pint fills');
   };
   await review();await form.getByRole('button',{name:'Cancel daily intake'}).click();expect(posts).toBe(0);
   await review();await form.getByRole('button',{name:'Confirm daily intake'}).click();
   await expect(form.getByRole('alert')).toContainText('Delivery unconfirmed');
   await form.getByRole('button',{name:'Retry same confirmation'}).click();
   await expect(form).toContainText('Campaign day 2');
   await expect(form).toContainText('Last private intake receipt: '+reason);
   await page.reload();await tab.click();await page.getByRole('button',{name:'GM rulings'}).click();
   await expect(form).toContainText('Campaign day 2');
   await expect(form).toContainText('Last private intake receipt: '+reason);
   expect(posts).toBe(2);expect(commits).toBe(1);expect(game.actions).toEqual([]);
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
