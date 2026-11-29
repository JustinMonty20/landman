import {expect,test} from '@playwright/test';
const origin=`http://127.0.0.1:${process.env.PLAYWRIGHT_PORT??'5174'}`;
const parcel='33333333-3333-4333-8333-333333333333';
const state='11111111-1111-4111-8111-111111111111';
const stamp='2026-11-20T12:00:00Z';
const settings=():{enabled:boolean;interval_minutes:number|null;next_due:string|null;revision:number;spatialest_paused:boolean;devnet_paused:boolean;spatialest_last_success_at:string|null;devnet_last_success_at:string|null;reviewed_change_id:number}=>({enabled:false,interval_minutes:null,next_due:null,revision:1,spatialest_paused:false,devnet_paused:false,spatialest_last_success_at:stamp,devnet_last_success_at:null,reviewed_change_id:0});
const spatial={identity:{PID:'00012345',PHYSSTRADD:'1 Fixture Lane',ownernames:'Fixture Owner'},classification:{PropClassDesc:'Fixture',LEGDESC_1:'Fixture lot'},values:{market_total:{state:'value',cents:10000000},assessed_total:{state:'value',cents:9000000}},land:[],structures:[],sales:[],assessments:[]};
function card(enabled=false,status='partial'){return {parcel_id:parcel,parcel_number:'00012345',address:'1 Fixture Lane',enabled,next_due:enabled?'2026-12-01T12:00:00Z':null,spatialest_paused:false,devnet_paused:status==='partial',latest_status:status,latest_at:stamp,unreviewed_changes:1}}
async function base(page:import('@playwright/test').Page){
 await page.emulateMedia({reducedMotion:'reduce'});
 await page.route('**/*',route=>{const url=new URL(route.request().url());if(url.origin!==origin||/^\/(api|auth)(\/|$)/.test(url.pathname))return route.abort();return route.continue()});
 await page.route('**/api/me',route=>route.fulfill({json:{id:'fixture-buyer',name:'Buyer',email:'buyer@example.test'}}));
 await page.route('**/api/me/crm/tasks*',route=>route.fulfill({json:{items:[],next:''}}));
}
test('global Tasks manages off, manual, pause, next due, error and saved facts from private API',async({page},info)=>{
 await base(page);let current={...settings(),devnet_paused:true},operation:{id:string;status:string;trigger:string;created_at:string}|null=null,reads=0,posts=0,puts=0,reviewed=false;
 const snapshots=[{id:2,source:'spatialest',year:null,source_date:'',observed_at:stamp,facts:spatial},{id:1,source:'devnet_history',year:null,source_date:'',observed_at:stamp,facts:[{year:2025,due:{state:'value',cents:100000},paid:{state:'value',cents:0},unpaid:{state:'value',cents:100000},date_paid:''}]}];
 await page.route('**/api/me/records/checks*',route=>{expect(route.request().method()).toBe('GET');return route.fulfill({json:{items:[card(current.enabled)],next:''}})});
 await page.route(`**/api/me/favorites/${parcel}/records/settings`,route=>{puts++;expect(route.request().method()).toBe('PUT');const body=route.request().postDataJSON();expect(body.revision).toBe(current.revision);current={...current,enabled:body.enabled,interval_minutes:body.enabled?body.interval_minutes:null,next_due:body.enabled?'2026-12-01T12:00:00Z':null,devnet_paused:body.resume_devnet?false:current.devnet_paused,revision:current.revision+1};return route.fulfill({json:current})});
 await page.route(`**/api/me/favorites/${parcel}/records/changes/review`,route=>{expect(route.request().postDataJSON()).toEqual({through:1,revision:current.revision});reviewed=true;current.revision++;return route.fulfill({json:{reviewed_change_id:1,revision:current.revision}})});
 await page.route(`**/api/me/favorites/${parcel}/records*`,route=>{if(route.request().method()==='POST'){expect(route.request().postDataJSON()).toEqual({});posts++;operation={id:'fixture-operation',status:'partial',trigger:'manual',created_at:stamp};return route.fulfill({status:202,json:operation})}reads++;return route.fulfill({json:{settings:current,operation,attempts:[{source:'devnet',year:2025,status:'failed',stage:'year',error:'failed at year',attempted_at:stamp}],snapshots,next_snapshot:0,changes:[{id:1,source:'spatialest',year:null,field:'identity.PHYSSTRADD',old:'0 Fixture Lane',new:'1 Fixture Lane',changed_at:stamp}],next_change:0,latest_change_id:1,unreviewed_changes:reviewed?0:1}})});
 await page.goto('/tasks');const checks=page.getByRole('region',{name:'Property record checks'});await expect(checks.getByText('Automatic checks off',{exact:false})).toBeVisible();await expect(checks.getByText('Latest partial',{exact:false})).toBeVisible();await expect(checks.getByText('Source paused',{exact:false})).toBeVisible();
 await page.screenshot({path:info.outputPath('01-tasks-off.png'),fullPage:true});expect(reads).toBe(0);
 const summary=checks.locator('summary');await summary.focus();await page.keyboard.press('Enter');await expect(checks.getByRole('button',{name:'Fetch property records'})).toBeVisible();await expect(checks.getByText('Fixture Owner')).toBeHidden();
 await checks.getByText(/Spatialest · Saved/).click();await expect(checks.getByText('Fixture Owner')).toBeVisible();await checks.getByText(/DevNet payment history · Saved/).click();await expect(checks.getByText('Due $1,000.00')).toBeVisible();await expect(checks.getByText('failed at year')).toBeVisible();await expect(checks.getByText('Previous: 0 Fixture Lane')).toBeVisible();await expect(checks.getByText('Current: 1 Fixture Lane')).toBeVisible();
 await page.screenshot({path:info.outputPath('02-expanded-partial-saved.png'),fullPage:true});
 await checks.getByRole('button',{name:'Fetch property records'}).focus();await page.keyboard.press('Enter');await expect(checks.getByText(/Last request: partial/)).toBeVisible();expect(posts).toBe(1);
 await checks.getByRole('spinbutton',{name:'Days between checks'}).fill('7');await checks.getByRole('button',{name:'Enable or update'}).click();await expect(checks.getByText(/Next check:/).first()).toBeVisible();expect(puts).toBe(1);
 await page.screenshot({path:info.outputPath('03-scheduled-next-due.png'),fullPage:true});
 await checks.getByRole('button',{name:'Turn off'}).click();await expect(checks.getByText('Automatic checks are off.',{exact:false})).toBeVisible();expect(puts).toBe(2);
 await checks.getByRole('button',{name:'Resume paused sources'}).click();expect(puts).toBe(3);await checks.getByRole('button',{name:'Mark changes reviewed'}).click();await expect(checks.getByText('No unreviewed changes.')).toBeVisible();
 await expect(checks.getByRole('link',{name:'Open parcel Tasks'})).toHaveAttribute('href',`/?parcel=${parcel}&tab=tasks`);
 expect(reads).toBeGreaterThan(0);
});
test('parcel Tasks keeps record controls separate from follow-up Clear all',async({page},info)=>{
 await base(page);
 await page.route('**/api/coverage*',route=>route.fulfill({json:{counties:[]}}));
 await page.route(`**/api/me/favorites/${parcel}`,route=>route.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,exclusion_reason:'',state_id:state}}));
 await page.route(`**/api/me/favorites/${parcel}/notes*`,route=>route.fulfill({json:{items:[],next:''}}));
 await page.route(`**/api/me/favorites/${parcel}/records*`,route=>route.fulfill({json:{settings:settings(),operation:null,attempts:[],snapshots:[],next_snapshot:0,changes:[],next_change:0,latest_change_id:0,unreviewed_changes:0}}));
 let clears=0;
 await page.route(`**/api/me/parcels/${parcel}/tasks/clear`,route=>{if(route.request().method()==='POST'){clears++;return route.fulfill({json:{canceled:1}})}return route.fulfill({json:{count:1,snapshot:'0123456789abcdef0123456789abcdef'}})});
 await page.route(`**/api/me/parcels/${parcel}/tasks*`,route=>route.fulfill({json:{items:clears?[]:[{id:'44444444-4444-4444-8444-444444444444',parcel_id:parcel,parcel_number:'00012345',message:'Fixture follow-up',due_at:'2030-12-08T14:00:00Z',timezone:'UTC',status:'open',reminder_state:'queued',revision:1,schedule_version:1}],next:''}}));
 await page.goto(`/?parcel=${parcel}&tab=tasks`);await expect(page.getByRole('tab',{name:'Tasks'})).toHaveAttribute('aria-selected','true');await expect(page.getByRole('region',{name:'Private property records'})).toBeVisible();await page.getByRole('button',{name:'Fetch property records'}).scrollIntoViewIfNeeded();await expect(page.getByRole('button',{name:'Fetch property records'})).toBeInViewport();await expect(page.getByRole('button',{name:'Clear all tasks…'})).toBeVisible();await page.screenshot({path:info.outputPath('04-parcel-tasks-separated.png'),fullPage:true});await page.getByRole('region',{name:'Private property records'}).screenshot({path:info.outputPath('04-parcel-record-controls-crop.png')});
 await page.getByRole('button',{name:'Clear all tasks…'}).click();await page.getByRole('button',{name:'Confirm clear all'}).click();await expect(page.getByRole('button',{name:'Fetch property records'})).toBeVisible();expect(clears).toBe(1);
 await page.getByRole('button',{name:'Fetch property records'}).scrollIntoViewIfNeeded();await page.screenshot({path:info.outputPath('05-clear-followups-check-stays.png'),fullPage:true});await page.getByRole('region',{name:'Private property records'}).screenshot({path:info.outputPath('05-record-controls-after-clear-crop.png')});
 await page.getByRole('tab',{name:'Research'}).click();await expect(page.getByRole('button',{name:'Fetch property records'})).toHaveCount(0);
});

test('global Tasks shows empty favorites and pages checks without collecting',async({page},info)=>{
 await base(page);let pageNumber=0;await page.route('**/api/me/records/checks*',route=>{pageNumber++;const after=new URL(route.request().url()).searchParams.get('after');return route.fulfill({json:after?{items:[{...card(),parcel_id:'55555555-5555-4555-8555-555555555555',parcel_number:'00099999',unreviewed_changes:0}],next:''}:{items:[{...card(),unreviewed_changes:0}],next:parcel}})});
 await page.goto('/tasks');const checks=page.getByRole('region',{name:'Property record checks'});await expect(checks.getByRole('button',{name:'More property record checks'})).toBeVisible();await checks.getByRole('button',{name:'More property record checks'}).click();await expect(checks.getByText('Parcel 00099999')).toBeVisible();expect(pageNumber).toBe(2);await page.screenshot({path:info.outputPath('06-paged-property-checks.png'),fullPage:true});
 await page.unroute('**/api/me/records/checks*');await page.route('**/api/me/records/checks*',route=>route.fulfill({json:{items:[],next:''}}));await page.reload();await expect(checks.getByText(/No eligible Union County favorites yet/)).toBeVisible();await page.screenshot({path:info.outputPath('07-empty-property-checks.png'),fullPage:true});
});
