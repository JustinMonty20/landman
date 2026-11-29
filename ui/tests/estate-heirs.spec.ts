import { expect, test } from '@playwright/test';

const origin = `http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
const ids = ['a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000003', 'a0000000-0000-4000-8000-000000000004'];
const parcels = ids.map((id, index) => ({ id, parcel_number: `PIN-${index + 1}`, address: `Fixture Lane ${index + 1}` }));

test('combined Owner filter, chip removal, and current-name evidence', async ({ page }, testInfo) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  const requests: URL[] = [];
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
    return route.continue();
  });
  await page.route('**/api/me', route => route.fulfill({ json: { id: ids[0], email: 'buyer@example.test', name: 'Fixture Buyer' } }));
  await page.route('**/api/me/parcel-detail-fields', route => route.fulfill({ json: { fields: ['owner_name'] } }));
  await page.route('**/api/me/parcel-owner/*', route => {
    const index = ids.findIndex(id => route.request().url().endsWith(id));
    return route.fulfill({ json: { current_name_1: 'Jane Doe', current_name_2: index === 0 ? 'Estate OF Jane Doe' : 'Jane Smith', estate_heirs_name_indicator: ['matched', 'unknown', null, 'not_detected'][index], estate_heirs_matched_term: index === 0 ? 'ESTATE OF' : null, estate_heirs_owner_line: index === 0 ? 2 : null } });
  });
  await page.route('**/api/v1/**', route => {
    const url = new URL(route.request().url());
    if (url.pathname === '/api/v1/parcels/soil-types') return route.fulfill({ json: { items: [] } });
    if (url.pathname === '/api/v1/parcels') {
      requests.push(url);
      const filtered = url.searchParams.has('estate_heirs_name_indicator');
      const items = url.searchParams.has('out_of_state_mailing') ? [] : filtered ? [parcels[0]] : parcels;
      return route.fulfill({ json: { items, count: items.length, source_stamp: 'fixture' } });
    }
    if (url.pathname === '/api/v1/parcels/map') {
      requests.push(url);
      return route.fulfill({ json: { mode: 'grid', cells: [], match_count: url.searchParams.has('out_of_state_mailing') ? 0 : 1, context_count: 3, source_stamp: 'fixture' } });
    }
    if (ids.some(id => url.pathname === `/api/v1/parcels/${id}`)) {
      const index = ids.findIndex(id => url.pathname.endsWith(id));
      if (index === 3) return route.fulfill({ status: 503 });
      return route.fulfill({ json: { parcel: { parcel_number: parcels[index].parcel_number, address: parcels[index].address, mapped_acres: '1', updated_at: '2026-01-01' }, location: null, source: 'synthetic fixture', source_parcel_id: `fixture-${index}`, owner_labels: { estate_heirs_name_indicator: 'matched', estate_heirs_matched_term: 'HEIRS', estate_heirs_owner_line: 1 }, sales: [] } });
    }
    return route.abort();
  });
  await page.goto('/');
  await page.getByRole('button', { name: 'Inspect Union, NC', exact: true }).click();
  const filters = page.getByRole('complementary', { name: 'Parcel filters' });
  await filters.getByRole('checkbox', { name: 'Estate / heirs' }).check();
  await expect(filters.getByRole('button', { name: 'Remove Estate / heirs' })).toBeVisible();
  for (const path of ['/api/v1/parcels', '/api/v1/parcels/map']) {
    await expect.poll(() => requests.some(url => url.pathname === path && url.searchParams.get('estate_heirs_name_indicator') === 'matched')).toBe(true);
  }
  await expect(page.getByRole('region', { name: 'Matching parcels' })).toContainText('PIN-1');
  await expect(page.getByRole('region', { name: 'Matching parcels' })).not.toContainText('PIN-2');
  await page.screenshot({ path: testInfo.outputPath('01-combined-filter.png'), fullPage: true });
  await filters.getByRole('checkbox', { name: 'Out-of-state mailing' }).check();
  await expect.poll(() => requests.some(url => url.pathname === '/api/v1/parcels/map' && url.searchParams.get('estate_heirs_name_indicator') === 'matched' && url.searchParams.get('out_of_state_mailing') === 'yes')).toBe(true);
  await expect.poll(() => requests.some(url => url.pathname === '/api/v1/parcels' && url.searchParams.get('estate_heirs_name_indicator') === 'matched' && url.searchParams.get('out_of_state_mailing') === 'yes')).toBe(true);
  await expect(page.getByRole('region', { name: 'Matching parcels' })).toContainText('No matching parcels.');
  await filters.getByRole('button', { name: 'Remove Estate / heirs' }).click();
  await expect(filters.getByRole('checkbox', { name: 'Estate / heirs' })).not.toBeChecked();
  await expect(filters.getByRole('checkbox', { name: 'Out-of-state mailing' })).toBeChecked();
  await expect(filters.getByRole('button', { name: 'Remove Out-of-state mailing' })).toBeFocused();
  await filters.getByRole('button', { name: 'Clear all' }).click();
  await expect(page.getByRole('region', { name: 'Matching parcels' })).toContainText('PIN-1');
  await page.getByRole('button', { name: /PIN-1 · Fixture Lane 1/ }).click();
  const panel = page.getByRole('region', { name: 'Parcel evidence' });
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).toContainText('Estate OF Jane Doe');
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).toContainText('ESTATE OF on current owner line 2');
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).not.toContainText('HEIRS on current owner line 1');
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).toContainText('not verified probate, inheritance, death, or seller motivation');
  await page.screenshot({ path: testInfo.outputPath('02-name-evidence.png'), fullPage: true });
  await panel.getByRole('button', { name: 'Close parcel details' }).click();
  await page.getByRole('button', { name: /PIN-2 · Fixture Lane 2/ }).click();
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).toContainText('unknown');
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).not.toContainText('current owner line');
  await panel.getByRole('button', { name: 'Close parcel details' }).click();
  await page.getByRole('button', { name: /PIN-3 · Fixture Lane 3/ }).click();
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).toContainText('Not classified');
  await expect(panel.getByRole('region', { name: 'Ownership and sales' })).not.toContainText('current owner line');
  await panel.getByRole('button', { name: 'Close parcel details' }).click();
  await page.getByRole('button', { name: /PIN-4 · Fixture Lane 4/ }).click();
  await expect(panel.getByRole('region', { name: 'Parcel identity' })).toContainText('Evidence temporarily unavailable.');
  const ownership = panel.getByRole('region', { name: 'Ownership and sales' });
  await expect(ownership).toContainText('not_detected');
  await expect(ownership).not.toContainText('current owner line');
  await expect(ownership).not.toContainText('Evidence temporarily unavailable.');
  await expect(ownership).not.toContainText('Loading evidence');
  await page.screenshot({ path: testInfo.outputPath('03-owner-evidence-without-general-facts.png'), fullPage: true });
});
