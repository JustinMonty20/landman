import { expect, test } from './fixtures';
const parcel = '11111111-1111-4111-8111-111111111111';
const origin = `http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
const second = '22222222-2222-4222-8222-222222222222';
test.use({ video: 'on' });

for (const scenario of ['stored', 'missing', 'failed'] as const) {
 test(`notes identity: ${scenario}`, async ({ page }, info) => {
  await page.route('**/*', route => {
   const url = new URL(route.request().url());
   if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
   return route.continue();
  });
  await page.route('**/api/me', route => route.fulfill({ json: { id: 'fixture', email: 'buyer@example.test', name: 'Buyer' } }));
  await page.route(`**/api/me/favorites/${parcel}/notes*`, route => route.fulfill({ json: { items: [], next: '' } }));
  await page.route(`**/api/v1/parcels/${parcel}`, route => scenario === 'failed'
   ? route.fulfill({ status: 503 })
   : route.fulfill({ json: { parcel: scenario === 'stored' ? { parcel_number: '00123450', address: '10 Fixture Lane' } : { parcel_number: null, address: null }, site_address: scenario === 'stored' ? { line_1: '10 Fixture Lane', line_2: 'Unit 2', city: 'Monroe', state: 'NC', postal_code: '02811' } : { line_1: null, line_2: null, city: null, state: null, postal_code: null } } }));
  await page.goto(`/notes?parcel=${parcel}`);
  const identity = page.getByRole('region', { name: 'Parcel identity' });
  if (scenario === 'failed') await expect(identity).toContainText('Parcel details unavailable.');
  else {
   await expect(identity).toContainText(scenario === 'stored' ? 'Parcel 00123450' : 'Parcel ID not recorded');
   await expect(identity).toContainText(scenario === 'stored' ? 'Site address: 10 Fixture Lane, Unit 2, Monroe, NC 02811' : 'Site address: Not recorded');
  }
  await expect(page.locator('body')).not.toContainText(parcel);
  await expect(page.getByRole('link', { name: 'Return to parcel' })).toHaveAttribute('href', `/?parcel=${parcel}`);
  await expect(page.getByRole('textbox', { name: 'Note text' })).toBeVisible();
  await page.screenshot({ path: info.outputPath(`notes-${scenario}.png`), fullPage: true });
 });
}

test('invalid parcel UUID cannot request identity or notes', async ({ page }, info) => {
 const requests: string[] = [];
 await page.route('**/*', route => {
  const url = new URL(route.request().url());
  if (/^\/(api|auth)(\/|$)/.test(url.pathname)) { requests.push(url.pathname); return route.abort(); }
  if (url.origin !== origin) return route.abort();
  return route.continue();
 });
 await page.route('**/api/me', route => route.fulfill({ json: { id: 'fixture', email: 'buyer@example.test', name: 'Buyer' } }));
 await page.goto('/notes?parcel=not-a-uuid');
 await expect(page.getByRole('heading', { name: 'Parcel notes unavailable' })).toBeVisible();
 await expect(page.getByRole('link', { name: 'Return to parcel' })).toHaveAttribute('href', '/');
 expect(requests.filter(path => path.startsWith('/api/v1/parcels/') || path.includes('/notes'))).toEqual([]);
 await page.screenshot({ path: info.outputPath('invalid-parcel.png'), fullPage: true });
});

test('switching notes parcel rejects a late identity response', async ({ page }, info) => {
 await page.route('**/*', route => {
  const url = new URL(route.request().url());
  if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
  return route.continue();
 });
 await page.route('**/api/me', route => route.fulfill({ json: { id: 'fixture', email: 'buyer@example.test', name: 'Buyer' } }));
 await page.route('**/api/me/favorites/*/notes*', route => route.fulfill({ json: { items: [], next: '' } }));
 let releaseOld!: () => void;
 const oldPending = new Promise<void>(resolve => { releaseOld = resolve; });
 let oldStarted!: () => void;
 const oldRequested = new Promise<void>(resolve => { oldStarted = resolve; });
 await page.route(`**/api/v1/parcels/${parcel}`, async route => {
  oldStarted();
  await oldPending;
  return route.fulfill({ json: { parcel: { parcel_number: 'OLD', address: 'Old Road' }, site_address: { line_1: 'Old Road' } } }).catch(() => {});
 });
 await page.route(`**/api/v1/parcels/${second}`, route => route.fulfill({ json: { parcel: { parcel_number: '0002', address: 'New Road' }, site_address: { line_1: 'New Road', line_2: 'Unit 4', city: 'Monroe', state: 'NC', postal_code: '28112' } } }));
 await page.goto(`/notes?parcel=${parcel}`);
 await oldRequested;
 await expect(page.getByRole('region', { name: 'Parcel identity' })).toContainText('Loading parcel details…');
 await page.screenshot({ path: info.outputPath('loading-identity.png'), fullPage: true });
 await page.evaluate(id => { const link = document.createElement('a'); link.href = `/notes?parcel=${id}`; document.body.append(link); link.click(); link.remove(); }, second);
 const identity = page.getByRole('region', { name: 'Parcel identity' });
 await expect(identity).toContainText('Parcel 0002');
 await expect(identity).toContainText('New Road, Unit 4, Monroe, NC 28112');
 releaseOld();
 await expect(identity).not.toContainText('OLD');
 await expect(page.locator('body')).not.toContainText(parcel);
 await expect(page.getByRole('link', { name: 'Return to parcel' })).toHaveAttribute('href', `/?parcel=${second}`);
 await page.screenshot({ path: info.outputPath('switched-identity.png'), fullPage: true });
});

test('Leads card without county number keeps contacts and UUID only in links', async ({ page }, info) => {
 await page.route('**/*', route => {
  const url = new URL(route.request().url());
  if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
  return route.continue();
 });
 await page.route('**/api/me', route => route.fulfill({ json: { id: 'fixture', email: 'buyer@example.test', name: 'Buyer' } }));
 await page.route('**/api/me/crm/board', route => route.fulfill({ json: { states: [{ id: second, name: 'New', position: 0, revision: 1, count: 1 }], default_state_id: second, revision: 1, next: '' } }));
 await page.route(`**/api/me/crm/board/${second}*`, route => route.fulfill({ json: { items: [{ parcel_id: parcel, parcel_number: null, address: '10 Fixture Lane', state_id: second, revision: 1, excluded: false, exclusion_reason: '', favorited_at: '2026-01-01' }], next: '' } }));
 await page.route('**/api/me/crm/tasks*', route => route.fulfill({ json: { items: [], next: '' } }));
 await page.goto('/leads');
 const card = page.getByRole('article');
 await expect(card.locator('.parcel-id')).toHaveText('Parcel ID not recorded');
 await expect(card.getByRole('button', { name: 'Actions for parcel Parcel ID not recorded' })).toBeVisible();
 await expect(card.getByRole('combobox', { name: 'Change state for Parcel ID not recorded' })).toBeVisible();
 await expect(card.getByRole('button', { name: 'Owner contacts' })).toBeVisible();
 await expect(card.getByRole('link', { name: 'View parcel' })).toHaveAttribute('href', `/?parcel=${parcel}`);
 await expect(card).not.toContainText(parcel);
 await page.screenshot({ path: info.outputPath('leads-missing-number.png'), fullPage: true });
});

test('map list and finder show missing county number without a UUID label', async ({ page }, info) => {
 await page.route('**/*', route => {
  const url = new URL(route.request().url());
  if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
  return route.continue();
 });
 await page.route('**/api/me', route => route.fulfill({ json: { id: 'fixture', email: 'buyer@example.test', name: 'Buyer' } }));
 await page.route('**/api/me/parcel-detail-fields', route => route.fulfill({ json: { fields: [] } }));
 await page.route('**/api/v1/parcels?*', route => route.fulfill({ json: { items: [{ id: parcel, parcel_number: null, address: '10 Fixture Lane' }], count: 1, source_stamp: 'fixture' } }));
 await page.route('**/api/v1/parcels/map?*', route => route.fulfill({ json: { features: [], match_count: 1, source_stamp: 'fixture' } }));
 await page.route('**/api/v1/parcels/lookup*', route => route.fulfill({ json: { items: [{ id: parcel, parcel_number: null, address: '10 Fixture Lane' }] } }));
 await page.goto('/?county=37179');
 const list = page.getByRole('list', { name: 'Matching parcels' });
 await expect(list.getByRole('button', { name: 'Parcel ID not recorded · 10 Fixture Lane' })).toBeVisible();
 const finder = page.getByRole('combobox', { name: 'Find parcel ID or address' });
 await finder.fill('Fixture');
 await expect(page.getByRole('option', { name: '10 Fixture Lane · Parcel ID not recorded' })).toBeVisible();
 await expect(page.locator('body')).not.toContainText(parcel);
 await page.screenshot({ path: info.outputPath('map-missing-number.png'), fullPage: true });
});
