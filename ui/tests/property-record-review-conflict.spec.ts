import { expect, test } from '@playwright/test';

for (const surface of ['global', 'parcel'] as const) {
  test(`${surface} Tasks keeps changes unreviewed after stale settings revision`, async ({page}) => {
    const parcel = '33333333-3333-4333-8333-333333333333';
    const origin = `http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
    await page.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
      return route.continue();
    });
    await page.route('**/api/me', route => route.fulfill({json:{id:'fixture', name:'Buyer', email:'buyer@example.test'}}));
    await page.route('**/api/me/crm/tasks*', route => route.fulfill({json:{items:[],next:''}}));
    await page.route('**/api/me/records/checks*', route => route.fulfill({json:{items:[{parcel_id:parcel,parcel_number:'00012345',address:'1 Fixture Lane',enabled:false}],next:''}}));
    if (surface==='parcel') {
      await page.route('**/api/coverage*', route => route.fulfill({json:{counties:[]}}));
      await page.route(`**/api/me/favorites/${parcel}`, route => route.fulfill({json:{parcel_id:parcel,revision:1,favorite:true,excluded:false,state_id:'11111111-1111-4111-8111-111111111111'}}));
      await page.route(`**/api/me/favorites/${parcel}/notes*`, route => route.fulfill({json:{items:[],next:''}}));
      await page.route(`**/api/me/parcels/${parcel}/tasks*`, route => route.fulfill({json:{items:[],next:''}}));
    }
    let denied = 0;
    await page.route(`**/api/me/favorites/${parcel}/records/changes/review`, route => {
      expect(route.request().postDataJSON()).toEqual({through:1,revision:1});
      denied++;
      return route.fulfill({status:409,json:{error:'conflict'}});
    });
    await page.route(`**/api/me/favorites/${parcel}/records*`, route => route.fulfill({json:{settings:{enabled:false,interval_minutes:null,next_due:null,revision:1,reviewed_change_id:0},operation:null,attempts:[],snapshots:[],changes:[{id:1,source:'devnet',year:2025,field:'total_tax.state',old:'missing',new:'empty',changed_at:'2026-11-20T12:00:00Z'}],latest_change_id:1,unreviewed_changes:1}}));
    await page.goto(surface==='global'?'/tasks':`/?parcel=${parcel}&tab=tasks`);
    const panel=surface==='global'?page.getByRole('region',{name:'Property record checks'}):page.getByRole('region',{name:'Private property records'});
    if (surface==='global') await panel.locator('summary').first().click();
    await panel.getByRole('button',{name:'Mark changes reviewed'}).click();
    await expect(panel.getByText('Settings changed in another tab. Reload and try again.')).toBeVisible();
    await expect(panel.getByText('1 unreviewed change.')).toBeVisible();
    expect(denied).toBe(1);
  });
}
