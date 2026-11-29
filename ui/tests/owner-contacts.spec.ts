import {expect,test,type Page,type Locator} from '@playwright/test';
const origin=`http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
const parcel='33333333-3333-4333-8333-333333333333';
const state='11111111-1111-4111-8111-111111111111';
const source={entity_owner:false,owner_1:'Ada Fixture',owner_2:'Second Recorded Owner',mailing:{line1:'4 County Mail Road',line2:'Suite 7',city:'Monroe',state:'NC',postal_code:'28112'},provider:'enformion',fingerprint:'a'.repeat(64)};
type AddressFixture={full_address?:string;last_reported_date?:string;house_number?:string;street_pre_direction?:string;street_name?:string;street_type?:string;street_post_direction?:string;unit_type?:string;unit?:string;city?:string;state?:string;zip?:string;zip4?:string};
const candidate=(id:string)=>({source_id:id,full_name:id==='alpha'?'Ada Fixture':'Sam Fixture',name:{first_name:'Ada',last_name:'Fixture'},name_variants:[`Alias ${id}`,`Other name ${id}`],addresses:[{full_address:`30 ${id} Road`,last_reported_date:'2025-01-01'} as AddressFixture],phones:[{number:`555-00${id==='alpha'?'01':'02'}`,type:'mobile',connected:true,last_reported_date:'2025-01-01'}],emails:[`${id}@example.test`],review_status:'Unreviewed'});
const lookup=(id:string,status:string,candidates:ReturnType<typeof candidate>[]=[],fingerprint='a'.repeat(64))=>({id,request_id:id,status,snapshot:{...source,fingerprint,recorded_owner:'Fixture Holdings LLC',owner_slot:1,submitted_address:source.mailing,page:1,provider:'enformion'},created_at:'2025-01-01T12:00:00Z',finished_at:'2025-01-01T12:00:01Z',candidates});
const current=lookup('stored','success',[candidate('alpha'),candidate('beta')],'b'.repeat(64));
test.use({video:'on'});
async function fixture(page:Page,opts:{enabled?:boolean;excluded?:boolean;removed?:boolean;history?:ReturnType<typeof lookup>[];research?:boolean;entityOwner?:boolean;postGate?:Promise<void>}={}){
 const calls:{method:string;url:string;body?:Record<string,unknown>}[]=[];
 let removed=opts.removed??false,readSource={...source,entity_owner:opts.entityOwner??false,owner_1:opts.entityOwner?'Fixture Holdings LLC':source.owner_1},boardExcluded=opts.excluded??false;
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
  return route.fulfill({json:{enabled:opts.enabled??true,business_enabled:false,business_reason:'Not available',source:readSource,excluded:opts.excluded??false,lookups:new URL(request.url()).searchParams.has('cursor')?[lookup('older','no_matches')]:opts.history??[current],next:new URL(request.url()).searchParams.has('cursor')?'':'older-cursor'}});
 });
 await page.route(`**/api/me/favorites/${parcel}/research`,route=>{
  const request=route.request();calls.push({method:request.method(),url:request.url(),body:request.method()==='POST'?request.postDataJSON():undefined});
  if(removed)return route.fulfill({status:404});
  if(request.method()==='POST')return route.fulfill({json:{results:[{title:'<b>Fixture filing</b>',url:'https://example.test/filing',description:'<script>alert(1)</script> tenant, not owner'},{title:'Unsafe link',url:'javascript:alert(1)',description:'Do not open'}],more_results_available:true,provider:'brave'}});
  return route.fulfill({json:{enabled:opts.research??true,reason:opts.research===false?'Research unavailable.':''}});
 });
 await page.goto('/leads');await expect(page.getByText('009845').first()).toBeVisible();
 return {calls,get reads(){return reads},setSource(value:typeof source){readSource=value},setRemoved(value:boolean){removed=value},setBoardExcluded(value:boolean){boardExcluded=value}};
}
async function postPerson(page:Page,popup:Locator){
 const response=page.waitForResponse(res=>res.url().endsWith(`/favorites/${parcel}/contacts`) && res.request().method()==='POST');
 await popup.getByRole('button',{name:'Search person (paid)'}).click();expect((await response).status()).toBe(200);
}
async function openPopup(page:Page){const trigger=page.getByRole('button',{name:'Owner contacts'}).first();await trigger.hover();const popup=page.locator('.owner-popup:visible');await expect(popup).toBeVisible();return {trigger,popup}}
async function bounds(page:Page){await expect.poll(()=>page.locator('.owner-popup:visible').evaluate(el=>{const r=el.getBoundingClientRect();return r.x>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight&&el.scrollWidth<=el.clientWidth&&Array.from(el.querySelectorAll('.popup-heading > *, .popup-body button, .popup-body input, .popup-body select, .candidate')).every(child=>{const c=child.getBoundingClientRect();return c.width===0||c.left>=r.left+9&&c.right<=r.right-9})})).toBe(true)}
test('saved contacts hidden until hover; portalled popup scrolls and retains all candidates and old history',async ({page},info)=>{
 await page.emulateMedia({reducedMotion:'reduce'});const api=await fixture(page);
 await expect(page.locator('.owner-popup').first()).toBeHidden();expect(api.calls).toHaveLength(0);
 await page.screenshot({path:info.outputPath('01-populated-board.png'),fullPage:true});
 const {trigger,popup}=await openPopup(page);await expect(popup.getByText('30 alpha Road')).toBeVisible();await expect(popup.getByText('30 beta Road')).toBeVisible();await expect(popup.getByText('Other name beta')).toBeVisible();await expect(popup.getByText('Owner or mailing address changed. Review this stored match.')).toBeVisible();
 await expect(popup.getByText('Person contact provider: enformion', {exact:false})).toBeVisible();
 const phone=popup.getByText('555-0001',{exact:false}),email=popup.getByText('alpha@example.test',{exact:false});
 await expect.poll(()=>popup.evaluate((root)=>{
  const body=root.querySelector('.popup-body')!,research=root.querySelector('[aria-label="Person search"] h3')!;
  const bodyBounds=body.getBoundingClientRect(),researchTop=research.getBoundingClientRect().top;
  return body.scrollTop===0&&['555-0001','alpha@example.test'].every(text=>{
   const node=Array.from(root.querySelectorAll('.candidate li, .candidate p')).find(el=>el.textContent?.includes(text));
   if(!node)return false;const rect=node.getBoundingClientRect();
   return rect.top>=bodyBounds.top&&rect.bottom<=bodyBounds.bottom&&rect.top>=0&&rect.bottom<=innerHeight&&rect.bottom<researchTop;
  });
 })).toBe(true);
 await expect(phone).toBeVisible();await expect(email).toBeVisible();
 await bounds(page);await page.screenshot({path:info.outputPath('02-open-popup.png')});
 const p=await popup.boundingBox();expect(p).not.toBeNull();const viewport=page.viewportSize()!;
 await page.screenshot({path:info.outputPath('02-open-popup-crop.png'),clip:{x:Math.max(0,p!.x-12),y:Math.max(0,p!.y-12),width:Math.min(viewport.width-Math.max(0,p!.x-12),p!.width+24),height:Math.min(viewport.height-Math.max(0,p!.y-12),p!.height+24)}});
 await page.mouse.move(p!.x+Math.min(p!.width-25,45),p!.y+40);await popup.locator('.popup-body').evaluate(el=>el.scrollTop=el.scrollHeight);await expect(popup).toBeVisible();await bounds(page);
 await page.screenshot({path:info.outputPath('03-open-scrolled.png')});
 await page.screenshot({path:info.outputPath('04-popup-bottom-crop.png'),clip:{x:Math.max(0,p!.x-12),y:Math.max(0,p!.y-12),width:Math.min(viewport.width-Math.max(0,p!.x-12),p!.width+24),height:Math.min(viewport.height-Math.max(0,p!.y-12),p!.height+24)}});
 await popup.getByRole('button',{name:'Load older history'}).click();await expect(popup.getByText('No matching people returned for this search.')).toBeVisible();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
 await popup.getByRole('button',{name:'Close owner contacts'}).click();await expect(popup).toBeHidden();if(info.project.name==='tablet'){await trigger.tap()}else{await page.getByRole('button',{name:'Actions for parcel 009845'}).first().focus();await page.keyboard.press('Tab');await expect(popup.getByRole('button',{name:'Close owner contacts'})).toBeFocused();await page.keyboard.press('Tab');await expect(popup.getByRole('combobox',{name:'Recorded owner'})).toBeFocused()}await expect(popup).toBeVisible();await page.keyboard.press('Escape');await expect(popup).toBeHidden();if(info.project.name==='desktop')await expect(trigger).toBeFocused();await page.getByRole('heading',{name:'Leads'}).click();await trigger.click();await expect(popup).toBeVisible();await page.getByRole('heading',{name:'Leads'}).click();await expect(popup).toBeHidden();
});
test('closed trigger opens by click or tap; dark popup palette holds under light and dark OS modes',async ({page},info)=>{
 await fixture(page);const trigger=page.getByRole('button',{name:'Owner contacts'}).first();const popup=page.locator('.owner-popup:visible');
 for(const scheme of ['light','dark'] as const){await page.emulateMedia({colorScheme:scheme,reducedMotion:'reduce'});if(info.project.name==='tablet')await trigger.tap();else await trigger.click();await expect(popup).toBeVisible();await expect(popup).toHaveCSS('background-color','rgb(48, 52, 56)');await bounds(page);await page.keyboard.press('Escape');await expect(popup).toBeHidden();await expect(trigger).toBeFocused()}
});
test('explicit research links and manual paid person action; reload never posts',async ({page,context})=>{
 let release!:()=>void;const postGate=new Promise<void>(resolve=>release=resolve);
 const api=await fixture(page,{postGate,entityOwner:true});const {popup}=await openPopup(page);
 await popup.getByRole('button',{name:'Use owner mailing address'}).click();await expect(popup.getByRole('textbox',{name:'Research query'})).toHaveValue(/4 County Mail Road/);await popup.getByRole('button',{name:'Use business name'}).click();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
 await popup.getByRole('button',{name:'Search business web'}).click();const link=popup.getByRole('link',{name:'<b>Fixture filing</b>'});await expect(link).toHaveAttribute('target','_blank');await expect(link).toHaveAttribute('rel','noopener noreferrer');await expect(link).toHaveAttribute('href','https://example.test/filing');await expect(popup.getByText('<script>alert(1)</script> tenant, not owner')).toBeVisible();await expect(popup.getByRole('link',{name:'Unsafe link'})).toHaveCount(0);
 await context.route('https://example.test/filing',route=>route.fulfill({contentType:'text/html',body:'<title>Fixture source</title><main>Buyer reviews this page</main>'}));
 const tabPromise=context.waitForEvent('page');await link.click();const tab=await tabPromise;await expect(tab.getByText('Buyer reviews this page')).toBeVisible();await tab.close();
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 const req=api.calls.filter(c=>c.method==='POST');expect(req).toHaveLength(1);expect(req[0].body?.query).toContain('Fixture Holdings LLC');
 api.setSource(source);await page.reload();await openPopup(page);
 await expect(popup.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('4 County Mail Road');await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeEnabled();const started=page.waitForRequest(req=>req.url().endsWith(`/favorites/${parcel}/contacts`) && req.method()==='POST');const finished=page.waitForResponse(res=>res.url().endsWith(`/favorites/${parcel}/contacts`) && res.request().method()==='POST');await popup.getByRole('button',{name:'Search person (paid)'}).click();await started;release();expect((await finished).status()).toBe(200);await expect(popup.locator('article.lookup')).toHaveCount(2);expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(2);
 const person=api.calls.at(-1)!.body!;expect(person).toMatchObject({kind:'person',owner_slot:1,source_fingerprint:'a'.repeat(64),first_name:'Ada',last_name:'Fixture',address_line1:'4 County Mail Road',page:1,confirm_uncertain:false});expect(String(person.request_id)).toMatch(/^[0-9a-f-]{36}$/);expect(JSON.stringify(person)).not.toContain('10 Fixture Situs Lane');
 await popup.getByRole('combobox',{name:'Results page (each page is a new search)'}).selectOption('2');await postPerson(page,popup);await expect(popup.locator('article.lookup')).toHaveCount(3);expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(3);const secondPerson=api.calls.at(-1)!.body!;expect(secondPerson).toMatchObject({page:2,kind:'person'});expect(secondPerson.request_id).not.toBe(person.request_id);
 await page.reload();await expect(page.getByRole('button',{name:'Owner contacts'}).first()).toBeVisible();expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(3);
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
 const api=await fixture(page,{entityOwner:true});const {popup}=await openPopup(page);await popup.getByRole('button',{name:'Search business web'}).click();await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toBeVisible();
 await page.route(`**/api/me/favorites/${parcel}/research`,route=>route.fulfill({status:503}));
 await page.screenshot({path:info.outputPath('research-after-result.png')});
 await popup.getByRole('button',{name:'Search business web'}).click();await expect(popup.getByRole('alert')).toContainText('Previous results remain available');await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toBeVisible();expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(1);
 await popup.getByRole('textbox',{name:'Research query'}).fill('  invalid ');await expect(popup.getByRole('button',{name:'Search business web'})).toBeDisabled();
});
test('removed favorite displays read failure and does not enable provider actions',async ({page})=>{
 const api=await fixture(page,{removed:true});await page.getByRole('button',{name:'Owner contacts'}).first().hover();const popup=page.locator('.owner-popup:visible');await expect(popup).toBeVisible();await expect(popup.getByRole('alert')).toContainText('no longer a saved lead');await expect(popup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);expect(api.calls.every(c=>c.method==='GET')).toBe(true);
});
test('changed source on older history clears old person review',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 api.setSource({...source,owner_1:'New County Owner',mailing:{...source.mailing,line1:'90 New County Mail Road'},fingerprint:'b'.repeat(64)});
 await popup.getByRole('button',{name:'Load older history'}).click();
 await expect(popup.locator('section.source [role="status"]')).toContainText('Recorded owner or mailing address changed');
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('90 New County Mail Road');
 await expect(popup.getByRole('combobox',{name:'Recorded owner'}).locator('option:checked')).toHaveText('Owner 1: New County Owner');
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await expect(popup.getByRole('link',{name:'<b>Fixture filing</b>'})).toHaveCount(0);
 expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(0);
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
 const removedPopup=page.locator('.owner-popup:visible');
 await expect(removedPopup.getByRole('alert')).toContainText('no longer a saved lead');
 await expect(removedPopup.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
 await expect(removedPopup.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(0);
});
test('empty person history precedes owner context and person actions',async ({page})=>{
 await fixture(page,{history:[]});const {popup}=await openPopup(page);
 const empty=popup.getByText('No person searches stored yet.');await expect(empty).toBeVisible();
 await expect(popup.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeVisible();
 expect(await empty.evaluate(el=>el.getBoundingClientRect().bottom)).toBeLessThan(await popup.getByRole('heading',{name:'County recorded owners and mailing address'}).evaluate(el=>el.getBoundingClientRect().top));
});
test('excluded/disabled source cannot initiate actions',async ({page})=>{
 const api=await fixture(page,{excluded:true,enabled:false,research:false});const {popup}=await openPopup(page);await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();await expect(popup.getByRole('button',{name:'Search business web'})).toHaveCount(0);expect(api.calls.every(c=>c.method==='GET')).toBe(true);
 await page.reload();await expect(page.locator('.owner-popup').first()).toBeHidden();
});

test('removed lead then re-saved under new owner never pairs old name with new source',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Old');await popup.getByRole('textbox',{name:'Last name'}).fill('Person');
 await page.route(`**/api/me/favorites/${parcel}/contacts?cursor=*`,route=>route.fulfill({status:404}));
 await popup.getByRole('button',{name:'Load older history'}).click();
 const removedPopup=page.locator('.owner-popup:visible');await expect(removedPopup.getByRole('alert')).toContainText('no longer a saved lead');
 api.setSource({...source,owner_1:'New County Owner',mailing:{...source.mailing,line1:'91 Fresh Mail Road'},fingerprint:'c'.repeat(64)});
 await removedPopup.getByRole('button',{name:'Reload saved history'}).click();
 await expect(popup.locator('section.source [role="status"]')).toContainText('Recorded owner or mailing address changed');
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('91 Fresh Mail Road');
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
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
 const api=await fixture(page,{entityOwner:true});const {popup}=await openPopup(page);
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 await page.route(`**/api/me/favorites/${parcel}/research`,async route=>{
  if(route.request().method()!=='POST')return route.fallback();
  await gate;return route.fulfill({json:{results:[{title:'Source A only',url:'https://example.test/a',description:'Old tenant'}],more_results_available:false}});
 });
 const started=page.waitForRequest(request=>request.url().endsWith(`/favorites/${parcel}/research`) && request.method()==='POST');
 await popup.getByRole('button',{name:'Search business web'}).click();await started;
 api.setBoardExcluded(true);await page.getByRole('button',{name:/Reload board/}).click();
 await expect(page.getByText('Excluded · Not a fit').first()).toBeVisible();
 const excluded=(await openPopup(page)).popup;
 await expect(excluded.getByRole('button',{name:'Search business web'})).toBeDisabled();
 await excluded.getByRole('button',{name:'Close owner contacts'}).click();
 api.setSource({...source,entity_owner:true,owner_1:'Source B Owner',fingerprint:'d'.repeat(64)});
 api.setBoardExcluded(false);await page.getByRole('button',{name:/Reload board/}).click();
 await expect(page.getByText('Excluded · Not a fit')).toHaveCount(0);
 const fresh=(await openPopup(page)).popup;
 release();await expect(fresh.getByRole('button',{name:'Search business web'})).toBeEnabled();
 await expect(fresh.getByRole('link',{name:'Source A only'})).toHaveCount(0);
 await expect(fresh.getByRole('textbox',{name:'Research query'})).toHaveValue(/Source B Owner/);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('board exclusion gates cached person actions and person 404 removes active lead',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');await popup.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 api.setBoardExcluded(true);await page.getByRole('button',{name:/Reload board/}).click();
 await expect(page.getByText('Excluded · Not a fit').first()).toBeVisible();
 const excluded=(await openPopup(page)).popup;
 await expect(excluded.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();await expect(excluded.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await expect(excluded.getByText('30 alpha Road')).toBeVisible();expect(api.calls.every(call=>call.method==='GET')).toBe(true);
 api.setBoardExcluded(false);await page.getByRole('button',{name:/Reload board/}).click();
 const restored=(await openPopup(page)).popup;
 if(await restored.getByRole('button',{name:'Reload saved history'}).count())await restored.getByRole('button',{name:'Reload saved history'}).click();
 await page.route(`**/api/me/favorites/${parcel}/contacts`,route=>route.request().method()==='POST'?route.fulfill({status:404}):route.fallback());
 await restored.getByRole('textbox',{name:'First name'}).fill('Ada');await restored.getByRole('textbox',{name:'Last name'}).fill('Fixture');
 await restored.getByRole('button',{name:'Search person (paid)'}).click();
 const removed=page.locator('.owner-popup:visible');await expect(removed.getByRole('alert')).toContainText('no longer a saved lead');
 await expect(removed.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await expect(removed.getByRole('button',{name:'Search person (paid)'})).toHaveCount(0);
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

test('a history GET begun before person 404 cannot resurrect removed lead; fresh read adopts new source',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 let release!:()=>void;const gate=new Promise<void>(resolve=>release=resolve);
 let oldReadStarted!:()=>void;const oldRead=new Promise<void>(resolve=>oldReadStarted=resolve);
 await page.route(`**/api/me/favorites/${parcel}/contacts?cursor=*`,async route=>{
  oldReadStarted();await gate;return route.fulfill({json:{enabled:true,business_enabled:false,business_reason:'',source,excluded:false,lookups:[lookup('older','no_matches')],next:''}});
 });
 await page.route(`**/api/me/favorites/${parcel}/contacts`,route=>route.request().method()==='POST'?route.fulfill({status:404}):route.fallback());
 await popup.getByRole('textbox',{name:'First name'}).fill('Old');await popup.getByRole('textbox',{name:'Last name'}).fill('Person');
 await popup.getByRole('button',{name:'Load older history'}).click();await oldRead;
 const postStarted=page.waitForRequest(request=>request.method()==='POST' && request.url().endsWith(`/favorites/${parcel}/contacts`));
 await popup.getByRole('button',{name:'Search person (paid)'}).click();await postStarted;
 const removed=page.locator('.owner-popup:visible');await expect(removed.getByRole('alert')).toContainText('no longer a saved lead');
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
 await expect(popup.getByRole('textbox',{name:'First name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(popup.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('91 Fresh Mail Road');
 await expect(popup.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await expect(popup.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await popup.locator('section.source').scrollIntoViewIfNeeded();
 await bounds(page);await page.screenshot({path:info.outputPath('02-fresh-blank-review.png')});
 await popup.screenshot({path:info.outputPath('02-fresh-popup-crop.png')});
 expect(api.reads).toBeGreaterThan(readsBeforeFresh);
 expect(api.calls.filter(call=>call.method==='POST')).toHaveLength(0);
});

test('excluded person card restored in the same component fetches fresh metadata',async ({page},info)=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Old');await popup.getByRole('textbox',{name:'Last name'}).fill('Person');
 const initialReads=api.reads;
 api.setBoardExcluded(true);await page.getByRole('button',{name:/Reload board/}).click();
 await expect(page.getByText('Excluded · Not a fit').first()).toBeVisible();
 const excluded=(await openPopup(page)).popup;
 await expect(excluded.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await excluded.getByRole('button',{name:'Close owner contacts'}).click();
 api.setSource({...source,owner_1:'Restored County Owner',mailing:{...source.mailing,line1:'92 Restored Mail Road'},fingerprint:'e'.repeat(64)});
 api.setBoardExcluded(false);await page.getByRole('button',{name:/Reload board/}).click();
 const restored=(await openPopup(page)).popup;
 if(await restored.getByRole('button',{name:'Reload saved history'}).count())await restored.getByRole('button',{name:'Reload saved history'}).click();
 await expect.poll(()=>api.reads).toBeGreaterThan(initialReads);
 await expect(restored.getByRole('textbox',{name:'Owner mailing line 1'})).toHaveValue('92 Restored Mail Road');
 await expect(restored.getByRole('textbox',{name:'First name'})).toBeEmpty();
 await expect(restored.getByRole('textbox',{name:'Last name'})).toBeEmpty();
 await expect(restored.getByRole('button',{name:'Search person (paid)'})).toBeDisabled();
 await expect(restored.getByRole('button',{name:'Search business web'})).toHaveCount(0);
 await bounds(page);await page.screenshot({path:info.outputPath('01-restored-blank-review.png')});
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});


test('owner flag change replaces person actions with business actions',async ({page})=>{
 const api=await fixture(page);const {popup}=await openPopup(page);
 await popup.getByRole('textbox',{name:'First name'}).fill('Ada');
 api.setSource({...source,entity_owner:true,owner_1:'Fixture Holdings LLC',fingerprint:'e'.repeat(64)});
 await popup.getByRole('button',{name:'Load older history'}).click();
 await expect(popup.getByRole('button',{name:'Search business web'})).toBeEnabled();
 await expect(popup.getByRole('region',{name:'Person search',exact:true})).toHaveCount(0);
 await expect(popup.getByRole('region',{name:'Stored person candidates'})).toHaveCount(0);
 expect(api.calls.every(call=>call.method==='GET')).toBe(true);
});

for(const entityOwner of [true,false]){
 test(`owner flag selects only ${entityOwner?'business':'person'} actions`,async ({page},info)=>{
  const api=await fixture(page,{entityOwner});const {popup}=await openPopup(page);
  await expect(popup.getByRole('region',{name:'Business research'})).toHaveCount(entityOwner?1:0);
  await expect(popup.getByRole('region',{name:'Person search',exact:true})).toHaveCount(entityOwner?0:1);
  await expect(popup.getByRole('region',{name:'Stored person candidates'})).toHaveCount(entityOwner?0:1);
  if(!entityOwner)expect(api.calls.some(call=>call.url.endsWith('/research'))).toBe(false);
  await bounds(page);
  await page.screenshot({path:info.outputPath('01-selected-actions.png')});
  await popup.screenshot({path:info.outputPath('02-popup-crop.png')});
 });
}
