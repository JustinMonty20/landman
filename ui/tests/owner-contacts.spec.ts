import {expect,test,type Page,type Locator} from '@playwright/test';
const origin=`http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
const parcel='33333333-3333-4333-8333-333333333333';
const state='11111111-1111-4111-8111-111111111111';
const source={owner_1:'Fixture Holdings LLC',owner_2:'Second Recorded Owner',mailing:{line1:'4 County Mail Road',line2:'Suite 7',city:'Monroe',state:'NC',postal_code:'28112'},provider:'enformion',fingerprint:'a'.repeat(64),entity_owner:false};
type AddressFixture={full_address?:string;last_reported_date?:string;house_number?:string;street_pre_direction?:string;street_name?:string;street_type?:string;street_post_direction?:string;unit_type?:string;unit?:string;city?:string;state?:string;zip?:string;zip4?:string};
const candidate=(id:string)=>({source_id:id,full_name:id==='alpha'?'Ada Fixture':'Sam Fixture',name:{first_name:'Ada',last_name:'Fixture'},name_variants:[`Alias ${id}`,`Other name ${id}`],addresses:[{full_address:`30 ${id} Road`,last_reported_date:'2025-01-01'} as AddressFixture],phones:[{number:`555-00${id==='alpha'?'01':'02'}`,type:'mobile',connected:true,last_reported_date:'2025-01-01'}],emails:[`${id}@example.test`],review_status:'Unreviewed'});
const lookup=(id:string,status:string,candidates:ReturnType<typeof candidate>[]=[],fingerprint='a'.repeat(64))=>({id,request_id:id,status,snapshot:{...source,fingerprint,recorded_owner:'Fixture Holdings LLC',owner_slot:1,submitted_address:source.mailing,page:1,provider:'enformion'},created_at:'2025-01-01T12:00:00Z',finished_at:'2025-01-01T12:00:01Z',candidates});
const current=lookup('stored','success',[candidate('alpha'),candidate('beta')],'b'.repeat(64));
test.use({video:'on'});
async function fixture(page:Page,opts:{enabled?:boolean;excluded?:boolean;removed?:boolean;history?:ReturnType<typeof lookup>[];research?:boolean;postGate?:Promise<void>}={}){
 const calls:{method:string;url:string;body?:Record<string,unknown>}[]=[];
 let removed=opts.removed??false,readSource=source,boardExcluded=opts.excluded??false,excluded=opts.excluded??false;
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(url.origin!==origin || /^\/(api|auth)(\/|$)/.test(url.pathname))return route.abort();return route.continue()});
 await page.route('**/api/me',route=>route.fulfill({json:{id:'fixture',email:'buyer@example.test',name:'Buyer'}}));
 const states=[{id:state,name:'New',position:0,revision:1,count:1},{id:'22222222-2222-4222-8222-222222222222',name:'Reviewed',position:1,revision:1,count:1}];
 await page.route('**/api/me/crm/board',route=>route.fulfill({json:{states,default_state_id:state,revision:1,next:''}}));
 await page.route('**/api/me/crm/board/*',route=>route.fulfill({json:{items:[{parcel_id:route.request().url().includes(state)?parcel:'44444444-4444-4444-8444-444444444444',parcel_number:route.request().url().includes(state)?'009845':'009846',address:'10 Fixture Situs Lane',state_id:route.request().url().includes(state)?state:states[1].id,revision:1,excluded:boardExcluded,exclusion_reason:boardExcluded?'Not a fit':'',favorited_at:'2025-01-01'}],next:''}}));
 await page.route('**/api/me/crm/tasks*',route=>route.fulfill({json:{items:[],next:''}}));
 let reads=0;
 await page.route(`**/api/me/favorites/${parcel}/contacts*`,async route=>{
  const request=route.request();if(request.method()==='POST')await opts.postGate;
  calls.push({method:request.method(),url:request.url(),body:request.method()==='POST'?request.postDataJSON():undefined});
  if(removed)return route.fulfill({status:404});
  if(request.method()==='POST')return route.fulfill({json:{...lookup(`new-${calls.length}`,'success',[candidate('alpha')]),request_id:request.postDataJSON().request_id}});
  reads++;
  return route.fulfill({json:{enabled:opts.enabled??true,business_enabled:false,business_reason:'Not available',source:readSource,excluded,lookups:new URL(request.url()).searchParams.has('cursor')?[lookup('older','no_matches')]:opts.history??[current],next:new URL(request.url()).searchParams.has('cursor')?'':'older-cursor'}});
 });
 await page.route(`**/api/me/favorites/${parcel}/research`,route=>{
  const request=route.request();calls.push({method:request.method(),url:request.url(),body:request.method()==='POST'?request.postDataJSON():undefined});
  if(removed)return route.fulfill({status:404});
  if(request.method()==='POST')return route.fulfill({json:{results:[{title:'<b>Fixture filing</b>',url:'https://example.test/filing',description:'<script>alert(1)</script> tenant, not owner'},{title:'Unsafe link',url:'javascript:alert(1)',description:'Do not open'}],more_results_available:true,provider:'brave'}});
  return route.fulfill({json:{enabled:opts.research??true,reason:opts.research===false?'Research unavailable.':''}});
 });
 await page.goto('/leads');await expect(page.getByText('009845').first()).toBeVisible();
 return {calls,get reads(){return reads},setSource(value:typeof source){readSource=value},setRemoved(value:boolean){removed=value},setExcluded(value:boolean){excluded=value},setBoardExcluded(value:boolean){boardExcluded=value}};
}
async function postPerson(page:Page,popup:Locator){
 const response=page.waitForResponse(res=>res.url().endsWith(`/favorites/${parcel}/contacts`) && res.request().method()==='POST');
 await popup.getByRole('button',{name:'Search person (paid)'}).click();expect((await response).status()).toBe(200);
}
async function openPopup(page:Page){await page.goto(`/leads/owner?parcel=${parcel}`);const popup=page.locator('.owner-details');await expect(popup.getByRole('heading',{name:'Owner details'})).toBeVisible();await expect(popup.getByRole('heading',{name:'Separate person search'})).toBeVisible();return {popup}}
async function bounds(page:Page){await expect.poll(()=>page.locator('.owner-details').evaluate(el=>{const r=el.getBoundingClientRect();return r.x>=0&&r.right<=innerWidth&&el.scrollWidth<=el.clientWidth&&Array.from(el.querySelectorAll('input,select,button,.candidate')).every(child=>{const c=child.getBoundingClientRect();return !c.width || c.left>=r.left+8&&c.right<=r.right-8})})).toBe(true)}
test('card menu owns navigation and saved contacts hover remains read-only',async ({page},info)=>{
 await page.emulateMedia({reducedMotion:'reduce'});const api=await fixture(page);
 const trigger=page.getByRole('button',{name:'Owner contacts'}).first();await expect(page.locator('.owner-popup').first()).toBeHidden();expect(api.calls).toHaveLength(0);
 await page.screenshot({path:info.outputPath('01-populated-board.png'),fullPage:true});
 const card=page.locator('.card').filter({has:page.getByText('009845',{exact:true})});
 await expect(card.getByRole('link',{name:/Owner details|Follow-up tasks/})).toHaveCount(0);
 const menuTrigger=card.getByRole('button',{name:'Actions for parcel 009845'});
 if(info.project.name==='tablet')await menuTrigger.tap();else await menuTrigger.click();
 const menu=page.getByRole('menu');
 await expect(menu.getByRole('menuitem',{name:'Owner details',exact:true})).toBeVisible();
 await expect(menu.getByRole('menuitem',{name:'Follow-up tasks',exact:true})).toBeVisible();
 await expect(menu.getByRole('menuitem',{name:'Add task'})).toHaveCount(0);
 await expect.poll(()=>menu.evaluate(el=>{const r=el.getBoundingClientRect();return r.left>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight&&el.scrollWidth<=el.clientWidth&&[...el.querySelectorAll('[role="menuitem"]')].every(child=>{const c=child.getBoundingClientRect();return c.left>=r.left&&c.right<=r.right})})).toBe(true);
 await page.screenshot({path:info.outputPath('01-board-menu.png'),fullPage:true});await menu.screenshot({path:info.outputPath('01-menu-crop.png')});
 if(info.project.name==='tablet')await menu.getByRole('menuitem',{name:'Owner details'}).tap();else await menu.getByRole('menuitem',{name:'Owner details'}).click();
 await expect(page).toHaveURL(`/leads/owner?parcel=${parcel}`);await expect(page.getByRole('heading',{name:'Owner details'})).toBeVisible();await page.screenshot({path:info.outputPath('03-owner-page.png'),fullPage:true});
 await page.getByRole('tab',{name:'Brave Search'}).click();await expect(page.getByRole('heading',{name:'Business research'})).toBeVisible();await page.screenshot({path:info.outputPath('04-brave-tab.png'),fullPage:true});
 await page.getByRole('link',{name:'Back to Leads'}).click();await expect(page).toHaveURL('/leads');
 await trigger.hover();const popup=page.locator('.owner-popup:visible');await expect(popup).toBeVisible();await expect(popup.getByText('555-0001',{exact:false})).toBeVisible();await expect(popup.getByText('alpha@example.test',{exact:false})).toBeVisible();await expect(popup.getByText('Unreviewed').first()).toBeVisible();await expect(popup.getByText('No saved contacts yet.')).toHaveCount(0);
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);await expect(popup.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await expect(popup.getByRole('link')).toHaveCount(0);
 await page.screenshot({path:info.outputPath('02-saved-hover.png')});await popup.screenshot({path:info.outputPath('02-hover-crop.png')});
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});
test('keyboard opens card menu and navigates to owner without a provider charge',async ({page},info)=>{
 test.skip(info.project.name==='tablet','Keyboard navigation uses the desktop project; tablet checks touch navigation.');
 const api=await fixture(page);const trigger=page.getByRole('button',{name:'Actions for parcel 009845'});
 await trigger.focus();await page.keyboard.press('Enter');
 const item=page.getByRole('menuitem',{name:'Owner details'});await expect(item).toBeVisible();await expect(item).toHaveAttribute('data-highlighted','');await expect(page.getByRole('menu')).toBeFocused();await page.keyboard.press('Enter');
 await expect(page).toHaveURL(`/leads/owner?parcel=${parcel}`);await expect(page.getByRole('heading',{name:'Owner details'})).toBeVisible();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});
test('hover opens by click or tap, stays in viewport and closes on Escape under both palettes',async ({page},info)=>{
 await fixture(page);const trigger=page.getByRole('button',{name:'Owner contacts'}).first();const popup=page.locator('.owner-popup:visible');
 for(const scheme of ['light','dark'] as const){await page.emulateMedia({colorScheme:scheme,reducedMotion:'reduce'});if(info.project.name==='tablet')await trigger.tap();else await trigger.click();await expect(popup).toBeVisible();await expect(popup).toHaveCSS('background-color','rgb(48, 52, 56)');await expect.poll(()=>popup.evaluate(el=>{const r=el.getBoundingClientRect();return r.left>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight&&el.scrollWidth<=el.clientWidth})).toBe(true);await page.keyboard.press('Escape');await expect(popup).toBeHidden()}
});
test('explicit research links and manual paid person action; reload never posts',async ({page,context})=>{
 let release!:()=>void;const postGate=new Promise<void>(resolve=>release=resolve);
 const api=await fixture(page,{postGate});const {popup}=await openPopup(page);await popup.getByRole('tab',{name:'Brave Search'}).click();
 await popup.getByRole('button',{name:'Use owner mailing address'}).click();await expect(popup.getByRole('textbox',{name:'Research query'})).toHaveValue(/4 County Mail Road/);await popup.getByRole('button',{name:'Use business name'}).click();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
 await popup.getByRole('button',{name:'Search business web'}).click();const link=popup.getByRole('link',{name:'<b>Fixture filing</b>'});await expect(link).toHaveAttribute('target','_blank');await expect(link).toHaveAttribute('rel','noopener noreferrer');await expect(link).toHaveAttribute('href','https://example.test/filing');await expect(popup.getByText('<script>alert(1)</script> tenant, not owner')).toBeVisible();await expect(popup.getByRole('link',{name:'Unsafe link'})).toHaveCount(0);
 await context.route('https://example.test/filing',route=>route.fulfill({contentType:'text/html',body:'<title>Fixture source</title><main>Buyer reviews this page</main>'}));
 const tabPromise=context.waitForEvent('page');await link.click();const tab=await tabPromise;await expect(tab.getByText('Buyer reviews this page')).toBeVisible();await tab.close();
 const req=api.calls.filter(c=>c.method==='POST');expect(req).toHaveLength(1);expect(req[0].body?.query).toContain('Fixture Holdings LLC');await popup.getByRole('tab',{name:'Enformion'}).click();
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('4 County Mail Road');await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeEnabled();const started=page.waitForRequest(req=>req.url().endsWith(`/favorites/${parcel}/contacts`) && req.method()==='POST');const finished=page.waitForResponse(res=>res.url().endsWith(`/favorites/${parcel}/contacts`) && res.request().method()==='POST');await popup.getByRole('button',{name:'Search person (paid)'}).click();await started;release();expect((await finished).status()).toBe(200);await expect(popup.locator('article.lookup')).toHaveCount(2);expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(2);
 const person=api.calls.at(-1)!.body!;expect(person).toMatchObject({kind:'person',owner_slot:1,source_fingerprint:'a'.repeat(64),first_name:'Ada',last_name:'Fixture',address_line1:'4 County Mail Road',page:1,confirm_uncertain:false});expect(String(person.request_id)).toMatch(/^[0-9a-f-]{36}$/);expect(JSON.stringify(person)).not.toContain('10 Fixture Situs Lane');
 await popup.getByRole('combobox',{name:'Results page (each page is a new search)'}).selectOption('2');await postPerson(page,popup);await expect(popup.locator('article.lookup')).toHaveCount(3);expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(3);const secondPerson=api.calls.at(-1)!.body!;expect(secondPerson).toMatchObject({page:2,kind:'person'});expect(secondPerson.request_id).not.toBe(person.request_id);
 await page.reload();await expect(page.getByRole('heading',{name:'Owner details'})).toBeVisible();expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(3);
});
test('failure and uncertain history preserve older successes; disabled and removed favorite block paid actions',async ({page})=>{
 const api=await fixture(page,{history:[lookup('failed','failed'),lookup('unknown','unknown'),current]});const {popup}=await openPopup(page);
 await expect(popup.getByText('Search failed. Older stored results remain below. Do not assume no contacts.')).toBeVisible();await expect(popup.getByText('Search unknown. Older stored results remain below. Do not assume no contacts.')).toBeVisible();await expect(popup.getByText('30 alpha Road')).toBeVisible();
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(0);
 await page.reload();expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(0);
});
test('uncertain search requires an explicit duplicate-charge acknowledgement',async ({page})=>{
 const api=await fixture(page,{history:[lookup('uncertain','unknown'),current]});const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await popup.getByRole('checkbox',{name:/previous search is pending or uncertain/}).check();await postPerson(page,popup);const posted=api.calls.find(c=>c.method==='POST');expect(posted?.body).toMatchObject({confirm_uncertain:true,kind:'person'});
});
test('research failure retains prior links, unsafe links are blocked',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);await popup.getByRole('tab',{name:'Brave Search'}).click();await popup.getByRole('button',{name:'Search business web'}).click();await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toBeVisible();
 await page.route(`**/api/me/favorites/${parcel}/research`,route=>route.fulfill({status:503}));
 await page.screenshot({path:info.outputPath('research-after-result.png')});
 await popup.getByRole('button',{name:'Search business web'}).click();await expect(popup.getByRole('alert')).toContainText('Previous results remain available');await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toBeVisible();expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(1);
 await popup.getByRole('textbox',{name:'Research query'}).fill('  invalid ');await expect(popup.getByRole('button',{name:'Search business web'})).toBeDisabled();
});
test('removed favorite displays read failure and does not enable provider actions',async ({page})=>{
 const api=await fixture(page,{removed:true});await page.goto(`/leads/owner?parcel=${parcel}`);const popup=page.locator('.owner-details');await expect(popup).toBeVisible();await expect(popup.getByRole('alert')).toContainText('no longer a saved lead');await expect(popup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);expect(api.calls.every(c=>c.method==='GET')).toBe(true);
});
test('changed source on older history clears old person review and transient research',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 await popup.getByRole('tab',{name:'Brave Search'}).click();await popup.getByRole('button',{name:'Search business web'}).click();await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toBeVisible();
 api.setSource({...source,owner_1:'New County Owner',mailing:{...source.mailing,line1:'90 New County Mail Road'},fingerprint:'b'.repeat(64)});
 await popup.getByRole('tab',{name:'Enformion'}).click();await popup.getByRole('button',{name:'Load older history'}).click();
 await expect(popup.locator('section.source [role="status"]')).toContainText('Recorded owner or mailing address changed');
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('90 New County Mail Road');
 await expect(popup.getByRole('combobox',{name:'Recorded owner'}).locator('option:checked')).toHaveText('Owner 1: New County Owner');
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await popup.getByRole('tab',{name:'Brave Search'}).click();await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toHaveCount(0);
 expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(1);
});
test('reload with changed source resets old names, and a removed lead disables cached actions',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 await page.route(`**/api/me/favorites/${parcel}/contacts`,route=>route.request().method()==='POST'?route.fulfill({status:409}):route.fallback());
 await popup.getByRole('button',{name:'Search person (paid)'}).click();await expect(popup.getByRole('alert')).toContainText('Search not started');
 api.setSource({...source,owner_1:'Reloaded County Owner',mailing:{...source.mailing,line1:'91 Fresh Mail Road'},fingerprint:'b'.repeat(64)});
 await popup.getByRole('button',{name:'Reload saved history'}).click();
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('91 Fresh Mail Road');
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 api.setRemoved(true);await popup.getByRole('button',{name:'Reload saved history'}).click();
 const removedPopup=page.locator('.owner-details');
 await expect(removedPopup.getByRole('alert')).toContainText('no longer a saved lead');
 await expect(removedPopup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 await expect(removedPopup.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(0);
});
test('empty saved history precedes the retained owner context and research forms',async ({page})=>{
 await fixture(page,{history:[]});const {popup}=await openPopup(page);
 const empty=popup.getByText('No person searches stored yet.');await expect(empty).toBeVisible();
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeVisible();
 expect(await empty.evaluate(el=>el.getBoundingClientRect().top)).toBeGreaterThan(await popup.getByRole('heading',{name:'County recorded owners and mailing address'}).evaluate(el=>el.getBoundingClientRect().bottom));
 await popup.getByRole('tab',{name:'Brave Search'}).click();await expect(popup.getByRole('button',{name:'Search business web'})).toBeVisible();
});
test('excluded/disabled source cannot initiate actions',async ({page})=>{
 const api=await fixture(page,{excluded:true,enabled:false,research:false});const {popup}=await openPopup(page);await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();await popup.getByRole('tab',{name:'Brave Search'}).click();await expect(popup.getByRole('button',{name:'Search business web'})).toBeDisabled();expect(api.calls.every(c=>c.method==='GET')).toBe(true);
 await page.reload();await expect(page.getByRole('heading',{name:'Owner details'})).toBeVisible();
});

test('removed lead then re-saved under new owner never pairs old name with new source',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Old');await popup.getByRole('textbox',{name:'Last name'}).fill('Person');
 await page.route(`**/api/me/favorites/${parcel}/contacts?cursor=*`,route=>route.fulfill({status:404}));
 await popup.getByRole('button',{name:'Load older history'}).click();
 const removedPopup=page.locator('.owner-details');await expect(removedPopup.getByRole('alert')).toContainText('no longer a saved lead');
 api.setSource({...source,owner_1:'New County Owner',mailing:{...source.mailing,line1:'91 Fresh Mail Road'},fingerprint:'c'.repeat(64)});
 await removedPopup.getByRole('button',{name:'Reload saved history'}).click();
 await expect(popup.locator('section.source [role="status"]')).toContainText('Recorded owner or mailing address changed');
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('91 Fresh Mail Road');
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await popup.locator('section.source').scrollIntoViewIfNeeded();
 await page.screenshot({path:info.outputPath('04-rebound-source.png')});
 await popup.getByRole('textbox',{name:'First name'}).fill('New');await popup.getByRole('textbox',{name:'Last name'}).fill('Owner');
 await postPerson(page,popup);
 expect(api.calls.filter(call=>call.method==='POST').map(call=>call.body)).toEqual([expect.objectContaining({first_name:'New',last_name:'Owner',address_line1:'91 Fresh Mail Road',source_fingerprint:'c'.repeat(64)})]);
});

test('each uncertain paid attempt requires a new acknowledgement after a lost response',async ({page})=>{
 const api=await fixture(page,{history:[lookup('old-unknown','unknown'),current]});const {popup}=await openPopup(page);
 let fail=true;const lostBodies:Record<string,unknown>[]=[];
 await page.route(`**/api/me/favorites/${parcel}/contacts`,route=>{
  if(route.request().method()==='POST' && fail){fail=false;lostBodies.push(route.request().postDataJSON());return route.fulfill({status:503})}return route.fallback();
 });
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 const ack=popup.getByRole('checkbox',{name:/previous search is pending or uncertain/}),submit=popup.getByRole('button',{name:'Search person (paid)'});
 await ack.check();await submit.click();await expect(popup.getByRole('alert')).toContainText('Search outcome uncertain');
 await expect(ack).not.toBeChecked();await expect(submit).toBeDisabled();
 await popup.getByRole('button',{name:'Reload saved history'}).click();await expect(ack).not.toBeChecked();
 expect(lostBodies).toHaveLength(1);expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
 await ack.check();await postPerson(page,popup);await expect(popup.getByText('30 alpha Road').first()).toBeVisible();await expect(popup.locator('article.lookup')).toHaveCount(3);
 const posts=api.calls.filter(call=>call.method==='POST');expect(posts).toHaveLength(1);
 expect([lostBodies[0].confirm_uncertain,posts[0].body?.confirm_uncertain]).toEqual([true,true]);expect(posts[0].body?.request_id).not.toBe(lostBodies[0].request_id);
});

test('late research from old source cannot replace current-source results',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 await page.route(`**/api/me/favorites/${parcel}/research`,async route=>{
  if(route.request().method()!=='POST')return route.fallback();
  await gate;return route.fulfill({json:{results:[{title:'Source A only',url:'https://example.test/a',description:'Old tenant'}],more_results_available:false}});
 });
 const started=page.waitForRequest(request=>request.url().endsWith(`/favorites/${parcel}/research`) && request.method()==='POST');
 await popup.getByRole('tab',{name:'Brave Search'}).click();await popup.getByRole('button',{name:'Search business web'}).click();await started;
 api.setSource({...source,owner_1:'Source B Owner',fingerprint:'d'.repeat(64)});
 await popup.getByRole('tab',{name:'Enformion'}).click();await popup.getByRole('button',{name:'Load older history'}).click();await expect(popup.locator('section.source [role="status"]')).toContainText('Recorded owner or mailing address changed');
 release();await popup.getByRole('tab',{name:'Brave Search'}).click();await expect(popup.getByRole('button',{name:'Search business web'})).toBeEnabled();
 await expect(popup.getByRole('link',{name:'Source A only'})).toHaveCount(0);
 await expect(popup.getByRole('textbox',{name:'Research query'})).toHaveValue(/Source B Owner/);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('excluded saved lead blocks paid and Brave actions and 404 clears cached page',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 api.setExcluded(true);await page.reload();await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();await expect(popup.getByText('30 alpha Road')).toBeVisible();
 await popup.getByRole('tab',{name:'Brave Search'}).click();await expect(popup.getByRole('button',{name:'Search business web'})).toBeDisabled();
 api.setExcluded(false);await page.reload();await popup.getByRole('tab',{name:'Brave Search'}).click();
 await page.route(`**/api/me/favorites/${parcel}/research`,route=>route.request().method()==='POST'?route.fulfill({status:404}):route.fallback());
 await popup.getByRole('button',{name:'Search business web'}).click();await expect(popup.getByRole('alert')).toContainText('no longer a saved lead');
 await expect(popup.getByRole('button',{name:'Search business web'})).toHaveCount(0);await expect(popup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('structured-only normalized address retains directions unit type and ZIP+4',async ({page})=>{
 await fixture(page,{history:[lookup('structured','success',[{...candidate('alpha'),addresses:[{house_number:'12',street_pre_direction:'N',street_name:'Fixture',street_type:'Rd',street_post_direction:'SW',unit_type:'Suite',unit:'7',city:'Monroe',state:'NC',zip:'28112',zip4:'1234'}]}])]});
 const {popup}=await openPopup(page);
 await expect(popup.getByText('12 N Fixture Rd SW, Suite 7, Monroe NC 28112-1234')).toBeVisible();
 await expect(popup.getByText('Ada Fixture · Unreviewed')).toBeVisible();
});

test('history read of in-flight paid attempt is replaced by its completion, not duplicated',async ({page})=>{
 await fixture(page);const {popup}=await openPopup(page);
 let requestId='',release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 await page.route(`**/api/me/favorites/${parcel}/contacts*`,async route=>{
  if(route.request().method()==='POST'){
   requestId=route.request().postDataJSON().request_id;await gate;
   return route.fulfill({json:{...lookup('same-attempt','success',[candidate('alpha')]),request_id:requestId}});
  }
  if(new URL(route.request().url()).searchParams.has('cursor'))return route.fulfill({json:{enabled:true,business_enabled:false,business_reason:'',source,excluded:false,lookups:[{...lookup('same-attempt','pending'),request_id:requestId}],next:''}});
  return route.fallback();
 });
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 const started=page.waitForRequest(request=>request.method()==='POST' && request.url().endsWith(`/favorites/${parcel}/contacts`));
 await popup.getByRole('button',{name:'Search person (paid)'}).click();await started;
 await popup.getByRole('button',{name:'Load older history'}).click();
 await expect(popup.getByText('Search pending. Older stored results remain below. Do not assume no contacts.')).toBeVisible();
 release();await expect(popup.getByText('Search pending. Older stored results remain below. Do not assume no contacts.')).toHaveCount(0);
 await expect(popup.locator('.lookup')).toHaveCount(2);
 await expect(popup.getByText('30 alpha Road')).toHaveCount(2);
});

test('changing recorded owner requires new person entry even when mailing is unchanged',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 await popup.getByRole('combobox',{name:'Recorded owner'}).selectOption('2');
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

test('a paid request consumes the prior acknowledgement; its uncertain outcome requires a new check',async ({page},info)=>{
 const api=await fixture(page,{history:[lookup('old-unknown','unknown'),current]});const {popup}=await openPopup(page);
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 const posts:Record<string,unknown>[]=[];
 await page.route(`**/api/me/favorites/${parcel}/contacts`,async route=>{
  if(route.request().method()!=='POST')return route.fallback();
  posts.push(route.request().postDataJSON());
  if(posts.length===1){await gate;return route.fulfill({status:503})}
  return route.fulfill({json:{...lookup('second-success','success',[candidate('alpha')]),request_id:posts[1].request_id}});
 });
 const submit=popup.getByRole('button',{name:'Search person (paid)'}),ack=popup.getByRole('checkbox',{name:/previous search is pending or uncertain/});
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 await ack.check();await submit.click();await expect.poll(()=>posts.length).toBe(1);
 await expect(ack).toBeDisabled();await bounds(page);await page.screenshot({path:info.outputPath('01-paid-pending.png')});
 await ack.evaluate(el=>{(el as HTMLInputElement).checked=true;el.dispatchEvent(new Event('change',{bubbles:true}))});
 release();await expect(popup.getByRole('alert')).toContainText('Search outcome uncertain');
 await expect(ack).not.toBeChecked();await expect(submit).toBeDisabled();await bounds(page);await page.screenshot({path:info.outputPath('02-fresh-ack-required.png')});
 expect(posts).toHaveLength(1);
 await ack.check();await submit.click();await expect(popup.getByText('30 alpha Road').first()).toBeVisible();
 expect(posts).toHaveLength(2);expect(posts.map(body=>body.confirm_uncertain)).toEqual([true,true]);
 expect(posts[1].request_id).not.toBe(posts[0].request_id);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('a history GET begun before research 404 cannot resurrect removed lead; fresh read adopts new source',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 let oldReadStarted!:()=>void;const oldRead=new Promise<void>(resolve=>oldReadStarted=resolve);
 await page.route(`**/api/me/favorites/${parcel}/contacts?cursor=*`,async route=>{
  oldReadStarted();await gate;return route.fulfill({json:{enabled:true,business_enabled:false,business_reason:'',source,excluded:false,lookups:[lookup('older','no_matches')],next:''}});
 });
 await page.route(`**/api/me/favorites/${parcel}/research`,route=>route.request().method()==='POST'?route.fulfill({status:404}):route.fallback());
 await popup.getByRole('textbox',{name:'First name'}).fill('Old');await popup.getByRole('textbox',{name:'Last name'}).fill('Person');
 await popup.getByRole('button',{name:'Load older history'}).click();await oldRead;
 const postStarted=page.waitForRequest(request=>request.method()==='POST' && request.url().endsWith(`/favorites/${parcel}/research`));
 await popup.getByRole('tab',{name:'Brave Search'}).click();await popup.getByRole('button',{name:'Search business web'}).click();await postStarted;
 const removed=page.locator('.owner-details');await expect(removed.getByRole('alert')).toContainText('no longer a saved lead');
 const reload=removed.getByRole('button',{name:'Reload saved history'});
 await reload.focus();await expect(reload).toBeFocused();
 const oldCompleted=page.waitForResponse(response=>response.url().includes('cursor=') && response.url().includes(`/favorites/${parcel}/contacts`));
 release();await oldCompleted;
 await expect(removed.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 await expect(removed.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 const readsBeforeFresh=api.reads;
 await bounds(page);await page.screenshot({path:info.outputPath('01-removed-after-old-get.png')});
 await removed.screenshot({path:info.outputPath('01-removed-popup-crop.png')});
 expect(api.reads).toBe(readsBeforeFresh);
 api.setSource({...source,owner_1:'New County Owner',mailing:{...source.mailing,line1:'91 Fresh Mail Road'},fingerprint:'c'.repeat(64)});
 await reload.click();
 await expect(popup.locator('section.source [role="status"]')).toContainText('Recorded owner or mailing address changed');
 await popup.getByRole('tab',{name:'Enformion'}).click();await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('91 Fresh Mail Road');
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();await popup.getByRole('tab',{name:'Brave Search'}).click();
 await expect(popup.getByRole('textbox',{name:'Research query'})).toHaveValue(/New County Owner/);
 await expect(popup.getByRole('button',{name:'Search business web'})).toBeEnabled();
 await popup.locator('section.source').scrollIntoViewIfNeeded();
 await bounds(page);await page.screenshot({path:info.outputPath('02-fresh-blank-review.png')});
 await popup.screenshot({path:info.outputPath('02-fresh-popup-crop.png')});
 expect(api.reads).toBeGreaterThan(readsBeforeFresh);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('page refresh after exclusion restores current source and blank paid form',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Old');await popup.getByRole('textbox',{name:'Last name'}).fill('Person');const initialReads=api.reads;
 api.setExcluded(true);await page.reload();await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 api.setSource({...source,owner_1:'Restored County Owner',mailing:{...source.mailing,line1:'92 Restored Mail Road'},fingerprint:'e'.repeat(64)});api.setExcluded(false);await page.reload();
 await expect.poll(()=>api.reads).toBeGreaterThan(initialReads);await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('92 Restored Mail Road');
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await popup.getByRole('tab',{name:'Brave Search'}).click();await expect(popup.getByRole('button',{name:'Search business web'})).toBeEnabled();
 await bounds(page);await page.screenshot({path:info.outputPath('01-restored-blank-review.png')});expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

test('entity label hides paid actions, preserves history, and keeps Brave available',async ({page},info)=>{
 const api=await fixture(page);api.setSource({...source,entity_owner:true});await page.goto(`/leads/owner?parcel=${parcel}`);
 const details=page.locator('.owner-details');await expect(details.getByRole('tab',{name:'Brave Search'})).toHaveAttribute('aria-selected','true');
 await expect(details.getByRole('button',{name:'Search business web'})).toBeEnabled();await expect(details.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 await details.getByRole('button',{name:'Search business web'}).click();await expect(details.getByRole('link',{name:'<b>Fixture filing</b>'})).toBeVisible();
 await details.getByRole('tab',{name:'Enformion'}).click();await expect(details.getByText('30 alpha Road')).toBeVisible();await expect(details.getByText('Owner or mailing address changed. Review this stored match.')).toBeVisible();
 await expect(details.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);await bounds(page);
 await page.screenshot({path:info.outputPath('entity-saved-history.png'),fullPage:true});await details.getByRole('tab',{name:'Brave Search'}).click();await page.screenshot({path:info.outputPath('entity-brave.png'),fullPage:true});
 expect(api.calls.filter(call=>call.method==='POST').map(call=>call.url)).toEqual([expect.stringContaining('/research')]);
});
test('entity label change clears paid review without changing source fingerprint',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 api.setSource({...source,entity_owner:true});await popup.getByRole('button',{name:'Load older history'}).click();
 await expect(popup.getByRole('tab',{name:'Brave Search'})).toHaveAttribute('aria-selected','true');await popup.getByRole('tab',{name:'Enformion'}).click();await expect(popup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 api.setSource({...source,entity_owner:false});await page.reload();await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});
test('direct entry validates parcel and tabs work with keyboard',async ({page})=>{
 const api=await fixture(page);
 for(const path of ['/leads/owner','/leads/owner?parcel=bad']){await page.goto(path);await expect(page.getByRole('heading',{name:'Owner details unavailable'})).toBeVisible()}
 expect(api.calls).toHaveLength(0);
 await page.goto(`/leads/owner?parcel=${parcel}`);const tabs=page.getByRole('tablist',{name:'Owner research providers'});
 await tabs.getByRole('tab',{name:'Enformion'}).focus();await page.keyboard.press('ArrowRight');await expect(tabs.getByRole('tab',{name:'Brave Search'})).toBeFocused();await expect(tabs.getByRole('tab',{name:'Brave Search'})).toHaveAttribute('aria-selected','true');
 await page.reload();await expect(page.getByRole('heading',{name:'Owner details'})).toBeVisible();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});
test('route to another parcel cannot reuse old source, form, or late research',async ({page})=>{
 const other='55555555-5555-4555-8555-555555555555';const api=await fixture(page);const {popup}=await openPopup(page);
 await page.route(`**/api/me/favorites/${other}/contacts*`,route=>route.fulfill({json:{enabled:true,business_enabled:false,business_reason:'',source:{...source,owner_1:'Other Parcel Owner',fingerprint:'d'.repeat(64),entity_owner:true},excluded:false,lookups:[],next:''}}));
 await page.route(`**/api/me/favorites/${other}/research`,route=>route.fulfill({json:{enabled:true,reason:''}}));
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('tab',{name:'Brave Search'}).click();
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 await page.route(`**/api/me/favorites/${parcel}/research`,async route=>{if(route.request().method()!=='POST')return route.fallback();await gate;return route.fulfill({json:{results:[{title:'Old source link',url:'https://example.test/old',description:'Old result'}],more_results_available:false}})});
 const started=page.waitForRequest(request=>request.method()==='POST' && request.url().endsWith(`/favorites/${parcel}/research`));await popup.getByRole('button',{name:'Search business web'}).click();await started;
 await page.goto(`/leads/owner?parcel=${other}`);await expect(page.getByText('Other Parcel Owner')).toBeVisible();release();
 await expect(page.getByRole('tab',{name:'Brave Search'})).toHaveAttribute('aria-selected','true');await expect(page.getByRole('link',{name:'Old source link'})).toHaveCount(0);
 await page.getByRole('tab',{name:'Enformion'}).click();await expect(page.getByRole('textbox',{name:'First name'})).toHaveCount(0);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});
test('hover bounds saved candidates and reports omitted count',async ({page})=>{
 await fixture(page,{history:[lookup('many','success',[candidate('alpha'),candidate('beta'),candidate('c'),candidate('d')])]});await page.getByRole('button',{name:'Owner contacts'}).first().hover();const popup=page.locator('.owner-popup:visible');
 await expect(popup.locator('.candidate')).toHaveCount(3);await expect(popup.getByText('1 more saved candidate omitted.')).toBeVisible();await expect(popup.getByRole('button',{name:'Load older history'})).toHaveCount(0);
});

test('saved hover revalidates source on each open and clears contacts after removal',async ({page},info)=>{
 const api=await fixture(page,{history:[lookup('matching','success',[candidate('alpha')])]});
 const trigger=page.getByRole('button',{name:'Owner contacts'}).first();
 const popup=page.locator('.owner-popup').first();
 await trigger.click();await expect(popup.getByText('alpha@example.test')).toBeVisible();
 await popup.getByRole('button',{name:'Close owner contacts'}).click();await expect(popup).toBeHidden();
 const reads=api.reads;
 api.setSource({...source,owner_1:'Fresh County Owner',mailing:{...source.mailing,line1:'90 New County Mail Road'},fingerprint:'b'.repeat(64)});
 await trigger.click();await expect.poll(()=>api.reads).toBe(reads+1);
 await expect(popup.getByText('Owner or mailing address changed. Review stored matches.')).toBeVisible();
 await page.screenshot({path:info.outputPath('revalidated-source.png')});
 await popup.getByRole('button',{name:'Close owner contacts'}).click();await expect(popup).toBeHidden();
 api.setRemoved(true);await trigger.click();await expect.poll(()=>api.calls.filter(call=>call.url.includes('/contacts') && call.method==='GET').length).toBe(reads+2);
 await expect(popup.getByRole('alert')).toContainText('no longer a saved lead');
 await expect(popup.locator('.candidate')).toHaveCount(0);
 await expect(popup.getByText('alpha@example.test')).toHaveCount(0);
 await expect(popup.getByText('555-0001')).toHaveCount(0);
 await page.screenshot({path:info.outputPath('removed-contacts.png')});
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

test('retry removes its focused button without trapping pointer dismissal or moving unrelated focus',async ({page},info)=>{
 const api=await fixture(page);await page.clock.install();
 let reads=0, retryStarted!:()=>void, release!:()=>void;
 const retryRequest=new Promise<void>(resolve=>retryStarted=resolve);
 const pending=new Promise<void>(resolve=>release=resolve);
 await page.route(`**/api/me/favorites/${parcel}/contacts*`,async route=>{
  if(route.request().method()!=='GET')return route.fallback();
  if(++reads===1)return route.fulfill({status:503});
  retryStarted();await pending;return route.fallback();
 });
 const trigger=page.getByRole('button',{name:'Owner contacts'}).first();const popup=page.locator('.owner-popup').first();
 const otherCard=page.getByRole('button',{name:'Actions for parcel 009846'});
 await trigger.hover();await page.clock.runFor(120);
 await expect(popup.getByRole('alert')).toContainText('Could not load saved contacts.');
 const reload=popup.getByRole('button',{name:'Reload saved contacts'});
 await reload.focus();await expect(reload).toBeFocused();
 await page.screenshot({path:info.outputPath('retry-focused.png')});
 await reload.press('Enter');await retryRequest;
 await expect(reload).toHaveCount(0);await expect(popup.getByRole('status')).toContainText('Loading saved contacts');
 await otherCard.focus();await expect(otherCard).toBeFocused();
 await page.getByRole('heading',{name:'Leads',exact:true}).hover();
 expect(await trigger.evaluate(el=>el.matches(':hover'))).toBe(false);
 expect(await popup.evaluate(el=>el.matches(':hover'))).toBe(false);
 await page.clock.runFor(350+32);await expect(popup).toBeHidden();
 await page.clock.runFor(32);await expect(otherCard).toBeFocused();
 const freshResponse=page.waitForResponse(response=>response.url().endsWith(`/favorites/${parcel}/contacts`) && response.request().method()==='GET');
 release();await freshResponse;await page.clock.runFor(32);
 await expect(popup).toBeHidden();await expect(popup.locator('.candidate')).toHaveCount(0);await expect(otherCard).toBeFocused();
 await page.screenshot({path:info.outputPath('retry-dismissed.png')});
 expect(reads).toBe(2);expect(api.calls.filter(call=>call.method==='GET' && call.url.includes('/contacts'))).toHaveLength(1);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('hover does not move focus and a late closed-open read cannot overwrite a fresh source',async ({page})=>{
 const api=await fixture(page,{history:[lookup('matching','success',[candidate('alpha')])]});
 const trigger=page.getByRole('button',{name:'Owner contacts'}).first();const popup=page.locator('.owner-popup').first();
 const otherCard=page.getByRole('button',{name:'Actions for parcel 009846'});
 await otherCard.focus();await trigger.hover();await expect(popup).toBeVisible();await expect(otherCard).toBeFocused();
 await popup.getByRole('button',{name:'Close owner contacts'}).click();await expect(popup).toBeHidden();
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 let started!:()=>void;const oldStarted=new Promise<void>(resolve=>started=resolve);
 let intercepted=false;
 await page.route(`**/api/me/favorites/${parcel}/contacts*`,async route=>{
  if(intercepted)return route.fallback();intercepted=true;started();await gate;
  return route.fulfill({json:{enabled:true,business_enabled:false,business_reason:'',source,excluded:false,lookups:[lookup('old','success',[candidate('beta')])],next:''}});
 });
 await trigger.click();await oldStarted;await popup.getByRole('button',{name:'Close owner contacts'}).click();await expect(popup).toBeHidden();
 api.setSource({...source,owner_1:'Latest County Owner',fingerprint:'b'.repeat(64)});
 await trigger.click();await expect(popup.getByText('Owner or mailing address changed. Review stored matches.')).toBeVisible();
 const oldResponse=page.waitForResponse(response=>response.url().includes(`/favorites/${parcel}/contacts`) && response.request().method()==='GET');
 release();await oldResponse;
 await expect(popup.getByText('beta@example.test')).toHaveCount(0);
 await expect(popup.getByText('Owner or mailing address changed. Review stored matches.')).toBeVisible();
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

test('pointer exit does not restore a hover card over another card’s keyboard focus',async ({page},info)=>{
 const api=await fixture(page);await page.clock.install();
 const trigger=page.getByRole('button',{name:'Owner contacts'}).first();
 const popup=page.locator('.owner-popup').first();
 const otherCard=page.getByRole('button',{name:'Actions for parcel 009846'});
 await otherCard.focus();await trigger.hover();await page.clock.runFor(120);
 await expect(popup).toBeVisible();await expect(otherCard).toBeFocused();
 await page.getByRole('heading',{name:'Leads',exact:true}).hover();await expect(otherCard).toBeFocused();
 expect(await trigger.evaluate(el=>el.matches(':hover'))).toBe(false);
 expect(await popup.evaluate(el=>el.matches(':hover'))).toBe(false);
 await page.clock.runFor(350+32);await expect(popup).toBeHidden();
 await page.clock.runFor(32);await expect(otherCard).toBeFocused();
 await page.screenshot({path:info.outputPath('hover-exit-focus.png')});
 expect(api.calls.filter(call=>call.method==='GET' && call.url.includes('/contacts'))).toHaveLength(1);
});

test('mixed pointer and keyboard dismissal cancels pending opens',async ({page},info)=>{
 test.skip(info.project.name==='tablet','Keyboard tab order is verified on desktop; tablet verifies pointer and touch.');
 const api=await fixture(page);await page.clock.install();
 const trigger=page.getByRole('button',{name:'Owner contacts'}).first();
 const popup=page.locator('.owner-popup').first();
 const actions=page.getByRole('button',{name:'Actions for parcel 009845'});
 const next=page.getByRole('link',{name:/View parcel/}).first();
 for(const dismissal of ['Escape','Enter'] as const){
  await actions.focus();await page.keyboard.press('Tab');
  await expect(popup).toBeVisible();await expect(popup.getByRole('button',{name:'Close owner contacts'})).toBeFocused();
  await trigger.hover();await page.keyboard.press(dismissal);
  await expect(popup).toBeHidden();await page.clock.runFor(120+350+32);
  await expect(popup).toBeHidden();await expect(trigger).toBeFocused();
  await page.keyboard.press('Tab');await expect(next).toBeFocused();
  await expect(popup).toBeHidden();
 }
 await page.screenshot({path:info.outputPath('mixed-dismissed.png')});
 expect(api.calls.filter(call=>call.method==='GET' && call.url.includes('/contacts'))).toHaveLength(2);
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

test('keyboard dismissal restores trigger without reopening and Tab advances',async ({page},info)=>{
 test.skip(info.project.name==='tablet','Keyboard tab order is verified on desktop; tablet verifies pointer and touch.');
 const api=await fixture(page);const trigger=page.getByRole('button',{name:'Owner contacts'}).first();const popup=page.locator('.owner-popup').first();
 const actions=page.getByRole('button',{name:'Actions for parcel 009845'});
 const next=page.getByRole('link',{name:/View parcel/}).first();
 for(const dismissal of ['Escape','Enter'] as const){
  await actions.focus();await page.keyboard.press('Tab');
  await expect(popup).toBeVisible();const close=popup.getByRole('button',{name:'Close owner contacts'});await expect(close).toBeFocused();
  await page.keyboard.press(dismissal);
  await expect(popup).toBeHidden();await expect(trigger).toBeFocused();
  await page.keyboard.press('Tab');await expect(next).toBeFocused();await expect(popup).toBeHidden();
 }
 await page.screenshot({path:info.outputPath('keyboard-dismissed.png')});
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

test('hover pointer transfer and keyboard focus retain saved popup',async ({page})=>{
 await fixture(page);await page.clock.install();const trigger=page.getByRole('button',{name:'Owner contacts'}).first();const popup=page.locator('.owner-popup:visible');
 await trigger.hover();await page.clock.fastForward(200);await expect(popup).toBeVisible();
 await popup.getByText('Saved contacts',{exact:true}).hover();await page.clock.fastForward(500);await expect(popup).toBeVisible();
 await popup.getByRole('button',{name:'Close owner contacts'}).click();await expect(popup).toBeHidden();
 await page.clock.runFor(32);await expect(trigger).toBeFocused();
 await page.getByRole('button',{name:'Actions for parcel 009845'}).first().focus();await page.keyboard.press('Tab');
 await expect(popup).toBeVisible();await expect(popup.getByRole('button',{name:'Close owner contacts'})).toBeFocused();await expect(popup.getByRole('link')).toHaveCount(0);
});
