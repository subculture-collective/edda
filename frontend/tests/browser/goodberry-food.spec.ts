import {test,expect,signIn} from './fixtures';
import {campaign,character} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};

for(const width of [390,1440]){
 test(`actual Goodberry nourishment confirmation and lost receipt retry at ${width}px`,async({page,game})=>{
   await page.setViewportSize({width,height:844});
   const root='**/api/v1/campaigns/alpha';
   const current={...campaign(),rules_version:'srd-5.2.1'};
   const reason='Day 1: wholly sustained by actual consumed Goodberry coverage; no ration spent.';
   let posts=0,commits=0,saved=false;
   await page.route(root,r=>r.fulfill({json:current}));
   await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:fixture.sheet}}));
   await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],nutrition:{
       revision:saved?'day-2':'day-1',day:saved?2:1,seconds_remaining:saved?86400:57600,zero_streak:0,tracked:saved,goodberry_covered:!saved,
       ...(saved&&{last_reason:reason}),rations:[],
   }}}));
   await page.route(root+'/character/action-preview?*',r=>{const params=new URL(r.request().url()).searchParams;return r.fulfill({json:{intent:{actor_id:'hero',kind:params.get('kind')},available:false,reason:'No enrolled route or swim ruling in food fixture.',costs:[],options:[],targets:[],source_ids:[],rules_version:'srd-5.2.1',cost_status:'unavailable'}})});
   await page.route(root+'/rulings/nutrition-day',r=>{
     const body=r.request().postDataJSON();
     expect(body).toEqual({actor_id:'hero',location_id:'gate',revision:'day-1',portion_quarters:4,whole_day:true,goodberry_nourished:true});
     posts++;
     if(!saved){saved=true;commits++;return r.abort('failed');}
     return r.fulfill({json:{reason}});
   });
   await signIn(page);await page.goto('/play/alpha');
   const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
   await page.getByRole('button',{name:'GM rulings'}).click();
   const form=page.getByRole('region',{name:'Daily food settlement'});
   const review=async()=>{
     await form.getByRole('combobox',{name:"Whole day's food"}).selectOption('berry');
     await expect(form.getByRole('combobox',{name:'Known carried day-ration package'})).toHaveCount(0);
     await form.getByLabel('Adjudicated complete intake for the current day with stable known Small or Medium size').check();
     await form.getByRole('button',{name:'Review food day'}).click();
     await expect(form).toContainText('actual full-day Goodberry nourishment (no ration)');
   };
   await review();await form.getByRole('button',{name:'Cancel food day'}).click();expect(posts).toBe(0);
   await review();await form.getByRole('button',{name:'Confirm food day'}).click();
   await expect(form.getByRole('alert')).toContainText('Delivery unconfirmed');
   await form.getByRole('button',{name:'Retry same confirmation'}).click();
   await expect(form).toContainText('Campaign day 2');
   await expect(form).toContainText('Last private food receipt: '+reason);
   await page.reload();await tab.click();await page.getByRole('button',{name:'GM rulings'}).click();
   await expect(form).toContainText('Campaign day 2');
   await expect(form).toContainText('Last private food receipt: '+reason);
   expect(posts).toBe(2);expect(commits).toBe(1);expect(game.actions).toEqual([]);
   expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
