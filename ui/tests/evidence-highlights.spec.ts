import { test, expect, type Page, type Route } from '@playwright/test';
import type { Geometry } from 'geojson';

const first = 'd0000000-0000-4000-8000-000000000001';
const second = 'd0000000-0000-4000-8000-000000000002';
const zoning = 'd0000000-0000-4000-8000-000000000003';
const roads = 'd0000000-0000-4000-8000-000000000004';
const flood = 'd0000000-0000-4000-8000-000000000005';
const fingerprint = 'a'.repeat(32);
const release = { id: flood, issued_at: '2026-09-14', observed_at: '2026-09-15' };
const fresh = { stale: false, reasons: [], source_fetched_at: '2026-09-15', refresh_failed_at: null };
const polygon = (west: number, east: number, south = 34.889, north = 34.891): Geometry => ({ type: 'Polygon', coordinates: [[[west, south], [east, south], [east, north], [west, north], [west, south]]] });
const parcel = polygon(-80.7007, -80.6993);

function response(url: URL) {
  const kind = url.searchParams.get('kind')!;
  const version = url.searchParams.get('version')!;
  const layer = Number(url.searchParams.get('layer') || 0);
  const ids = url.searchParams.getAll('feature');
  return { type: 'FeatureCollection', parcel_id: url.pathname.split('/')[4], version, geometry_fingerprint: fingerprint,
    features: [...ids.flatMap((id, i) => {
      const properties = { kind, version, source_id: id, ...(layer ? { layer_id: layer } : {}) };
      const source = kind === 'roads' ? { type: 'LineString', coordinates: [[-80.702, 34.8895 + i * .001], [-80.698, 34.8895 + i * .001]] } : polygon(-80.7015 + i * .0005, -80.6985, 34.8885, 34.8915);
      return [{ type: 'Feature', geometry: source, properties: { ...properties, role: 'source' } },
        ...(kind === 'roads' ? [] : [{ type: 'Feature', geometry: polygon(-80.7007 + i * .0005, -80.6993), properties: { ...properties, role: 'overlap' } }])];
    }), { type: 'Feature', geometry: parcel, properties: { kind, version, role: 'parcel' } }]
  };
}

async function fixture(page: Page, baseURL: string, evidence?: (route: Route, url: URL) => Promise<void>) {
  const reads: URL[] = [], writes: string[] = [], unexpected: string[] = [], errors: string[] = [];
  const state = { zoningVersion: zoning, floodVersion: flood, stale: false, missingIDs: false, manyFloodFeatures: false };
  page.on('pageerror', error => errors.push(error.message));
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== baseURL || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
    return route.continue();
  });
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url());
    if (route.request().method() !== 'GET') { writes.push(url.pathname); await route.abort(); return; }
    reads.push(url);
    const fulfill = (json: unknown) => route.fulfill({ json });
    if (url.pathname === '/api/me') return fulfill({ id: first, name: 'Fixture', email: 'fixture@example.test' });
    if (url.pathname === '/api/me/parcel-detail-fields') return fulfill({ fields: ['zoning_district', 'zoning_jurisdiction', 'road_name', 'road_distance', 'flood_zones', 'floodway_acres'] });
    if (url.pathname.startsWith('/api/me/favorites/')) return fulfill({ revision: 7, favorite: true, state_id: 'researching', excluded: false, exclusion_reason: '' });
    if (/\/api\/me\/parcels\/[^/]+\/tasks$/.test(url.pathname)) return fulfill({ items: [{ id: 'fixture-task', parcel_id: first, parcel_number: 'FIRST', message: 'Review fixture evidence', due_at: '2099-01-01T12:00:00Z', timezone: 'UTC', status: 'open', reminder_state: 'stubbed', revision: 3, schedule_version: 1 }], next: '' });
    if (url.pathname === '/api/v1/parcels/soil-types') return fulfill({ items: [] });
    if (url.pathname === '/api/v1/parcels') return fulfill({ items: [{ id: first, parcel_number: 'FIRST', address: 'Fixture Way' }, { id: second, parcel_number: 'SECOND', address: 'Fixture Lane' }], count: 2, source_stamp: 'same' });
    if (url.pathname === '/api/v1/parcels/map') return fulfill({ features: Number(url.searchParams.get('zoom')) >= 13 ? [{ id: first, parcel_number: 'FIRST', geometry: parcel, match: true }] : [], match_count: 2, source_stamp: 'same' });
    if (url.pathname === '/api/v1/qualification/map') return fulfill({ type: 'FeatureCollection', features: [], generation: { id: url.searchParams.get('layer') === 'roads' ? roads : state.zoningVersion, fetched_at: '2026-09-15', refresh_failed_at: null }, overview: false });
    if (url.pathname === '/api/v1/flood/map') return fulfill({ type: 'FeatureCollection', features: [], release: { ...release, id: state.floodVersion }, overview: false });
    if (url.pathname.endsWith('/evidence')) { if (evidence) return evidence(route, url); return fulfill(response(url)); }
    if (url.pathname.endsWith('/zoning')) return fulfill({ available: true, generation_id: zoning, geometry_fingerprint: fingerprint, unmapped_acres: 0,
      zones: [{ layer_id: 190, source_id: state.missingIDs ? undefined : 11, jurisdiction: 'Union County', district_code: 'R-20', area: { acres: 1 } }, { layer_id: 173, source_id: 22, jurisdiction: 'Fairview', district_code: 'RA-40', area: { acres: 1 } }],
      jurisdictions: [{ layer_id: 195, source_id: 33, name: 'Fixture Town' }], freshness: { ...fresh, stale: state.stale } });
    if (url.pathname.endsWith('/roads')) return fulfill({ available: true, state: 'nearest', generation_id: roads, geometry_fingerprint: fingerprint, distance_feet: 0, ties: [{ source_id: 44, Name: 'West Road' }, { source_id: 55, Name: 'East Road' }], freshness: fresh });
    if (url.pathname.endsWith('/flood')) return fulfill({ status: 'available', release, geometry_fingerprint: fingerprint, acres: { parcel: 2, unknown: 0, floodway: .2 }, zones: [
      { code: 'AE', subtype: '', sfha: 'T', acres: 1, source_ids: state.manyFloodFeatures ? Array.from({ length: 65 }, (_, i) => `ae-${i}`) : ['ae-1', 'ae-2'] },
      { code: 'AE', subtype: 'FLOODWAY', sfha: 'T', acres: .2, source_ids: ['way-1'] }
    ], panels: [] });
    if (/\/parcels\/[a-f0-9-]+$/.test(url.pathname)) return fulfill({ location: { coordinates: [-80.7, 34.89] }, parcel: { parcel_number: url.pathname.endsWith(first) ? 'FIRST' : 'SECOND', address: 'Fixture Way', mapped_acres: '2', updated_at: '2026-09-15' }, source: 'union_county_gis', owner_labels: null, sales: [] });
    unexpected.push(url.pathname); return route.abort();
  });
  return { reads, writes, unexpected, errors, state };
}

async function openParcel(page: Page) {
  await page.goto('/?county=37179');
  await page.getByRole('checkbox', { name: 'Entity-name signal' }).check();
  await page.getByRole('button', { name: /FIRST · Fixture Way/ }).click();
  await expect(page.getByRole('region', { name: 'Parcel identity' })).toContainText('FIRST');
  await expect(page.getByRole('button', { name: 'Locate selected county' })).toBeEnabled();
  await page.getByRole('tab', { name: 'Layers', exact: true }).click();
}

async function select(page: Page, name: string) {
  const action = page.getByRole('button', { name, exact: true });
  await action.focus(); await page.keyboard.press('Enter');
  await expect(action).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toContainText('Highlighted on map.');
}

test('evidence selection preserves hidden overlays, filters, matching parcels, and private records', async ({ page, baseURL }, testInfo) => {
  const data = await fixture(page, baseURL!);
  await openParcel(page);
  const floodToggle = page.getByRole('checkbox', { name: 'FEMA flood zones' });
  const zoningToggle = page.getByRole('checkbox', { name: 'Zoning and jurisdiction' });
  const roadsToggle = page.getByRole('checkbox', { name: 'Roads', exact: true });
  await roadsToggle.check();
  await expect(floodToggle).not.toBeChecked(); await expect(zoningToggle).not.toBeChecked();
  await page.getByRole('button', { name: 'Hide map panel' }).click();
  const discoveryReads = () => data.reads.filter(url => ['/api/v1/parcels', '/api/v1/parcels/map'].includes(url.pathname));
  await expect.poll(() => discoveryReads().some(url => Number(url.searchParams.get('zoom')) >= 16)).toBe(true);
  const before = discoveryReads().length;
  await select(page, 'Highlight zoning R-20 · Union County');
  await page.screenshot({ path: testInfo.outputPath('01-zoning-hidden-overlay.png'), fullPage: true });
  await select(page, 'Highlight zoning RA-40 · Fairview');
  await select(page, 'Highlight jurisdiction Fixture Town');
  await select(page, 'Highlight flood AE · subtype not recorded');
  await page.screenshot({ path: testInfo.outputPath('02-flood-hidden-overlay.png'), fullPage: true });
  await select(page, 'Highlight regulatory floodway');
  await select(page, 'Highlight flood AE · FLOODWAY');
  await select(page, 'Highlight nearest mapped roads (tied): West Road, East Road');
  const banner = page.getByRole('region', { name: 'Selected map evidence' });
  await expect(banner).toContainText('Violet: source geometry.');
  await expect(banner).not.toContainText('Green: parcel overlap.');
  const clear = banner.getByRole('button', { name: 'Clear evidence highlight' });
  await clear.focus(); await expect(clear).toBeFocused();
  const panelBounds = await page.getByRole('region', { name: 'Parcel evidence', exact: true }).boundingBox();
  const clearBounds = await clear.boundingBox();
  expect(panelBounds).not.toBeNull(); expect(clearBounds).not.toBeNull();
  expect(clearBounds!.x).toBeGreaterThanOrEqual(panelBounds!.x);
  expect(clearBounds!.x + clearBounds!.width).toBeLessThanOrEqual(panelBounds!.x + panelBounds!.width);
  expect(clearBounds!.y + clearBounds!.height).toBeLessThanOrEqual(panelBounds!.y + panelBounds!.height);
  expect(await banner.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  await expect(page.getByText('Map unavailable. Open County coverage to select a county.')).toHaveCount(0);
  await banner.screenshot({ path: testInfo.outputPath('03-road-description.png') });
  await page.screenshot({ path: testInfo.outputPath('04-tied-roads.png'), fullPage: true });
  expect(discoveryReads()).toHaveLength(before);
  const selected = data.reads.filter(url => url.pathname.endsWith('/evidence'));
  expect(selected.map(url => ({ kind: url.searchParams.get('kind'), layer: url.searchParams.get('layer'), version: url.searchParams.get('version'), ids: url.searchParams.getAll('feature') }))).toEqual([
    { kind: 'zoning', layer: '190', version: zoning, ids: ['11'] },
    { kind: 'zoning', layer: '173', version: zoning, ids: ['22'] },
    { kind: 'jurisdiction', layer: '195', version: zoning, ids: ['33'] },
    { kind: 'flood', layer: null, version: flood, ids: ['ae-1', 'ae-2'] },
    { kind: 'flood', layer: null, version: flood, ids: ['way-1'] },
    { kind: 'flood', layer: null, version: flood, ids: ['way-1'] },
    { kind: 'roads', layer: null, version: roads, ids: ['44', '55'] }
  ]);
  for (const url of selected) expect(url.searchParams.get('geometry')).toBe(fingerprint);
  await page.getByRole('button', { name: 'Clear evidence highlight' }).focus(); await page.keyboard.press('Enter');
  await expect(banner).toHaveCount(0);
  await page.getByRole('button', { name: 'Show map panel' }).click();
  await expect(roadsToggle).toBeChecked(); await expect(zoningToggle).not.toBeChecked(); await expect(floodToggle).not.toBeChecked();
  await page.getByRole('tab', { name: 'Filters', exact: true }).click();
  await expect(page.getByRole('checkbox', { name: 'Entity-name signal' })).toBeChecked();
  await expect(page.getByRole('button', { name: 'Remove favorite', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('tab', { name: 'Tasks', exact: true }).click();
  await expect(page.getByText('Review fixture evidence', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Close parcel details' }).click();
  const matches = page.getByRole('region', { name: 'Matching parcels' });
  await expect(matches).toContainText('2 matches');
  await expect(matches).toContainText('2 in map view');
  await expect(matches.getByRole('button', { name: /FIRST/ })).toBeVisible();
  await expect(matches.getByRole('button', { name: /SECOND/ })).toBeVisible();
  expect(data.writes).toEqual([]); expect(data.unexpected).toEqual([]); expect(data.errors).toEqual([]);
});

test('rapid selections across parcels and clearing cannot restore an old highlight', async ({ page, baseURL }) => {
  let release!: () => void;
  const gate = new Promise<void>(resolve => release = resolve);
  let firstRequested = false;
  const data = await fixture(page, baseURL!, async (route, url) => {
    if (url.pathname.includes(first) && url.searchParams.get('feature') === '11') { firstRequested = true; await gate; }
    await route.fulfill({ json: response(url) }).catch(() => {});
  });
  await openParcel(page);
  await page.getByRole('button', { name: 'Highlight zoning R-20 · Union County' }).click();
  await expect.poll(() => firstRequested).toBe(true);
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toContainText('Loading geometry');
  await page.getByRole('button', { name: 'Close parcel details' }).click();
  await page.getByRole('button', { name: /SECOND · Fixture Lane/ }).click();
  await expect(page.getByRole('region', { name: 'Parcel identity' })).toContainText('SECOND');
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toHaveCount(0);
  await select(page, 'Highlight zoning RA-40 · Fairview');
  release();
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toContainText('zoning RA-40 · Fairview');
  await expect(page.getByRole('button', { name: 'Highlight zoning R-20 · Union County' })).toHaveAttribute('aria-pressed', 'false');
  await page.getByRole('button', { name: 'Clear evidence highlight' }).click();
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toHaveCount(0);
  expect(data.writes).toEqual([]); expect(data.errors).toEqual([]);
});

test('missing, stale, failed, and mismatched geometry has a clear explanation', async ({ page, baseURL }, testInfo) => {
  let code = 422;
  const data = await fixture(page, baseURL!, (route, url) => code === 200
    ? route.fulfill({ json: { ...response(url), version: 'wrong-version' } })
    : route.fulfill({ status: code, body: 'Fixture failure' }));
  await openParcel(page);
  const action = page.getByRole('button', { name: 'Highlight zoning R-20 · Union County' });
  const banner = page.getByRole('region', { name: 'Selected map evidence' });
  for (const [status, text] of [[422, 'Stored geometry is unavailable'], [409, 'Evidence changed or is stale'], [503, 'could not be loaded'], [413, 'display limit'], [200, 'Evidence versions differ']] as const) {
    code = status; await action.click();
    await expect(banner).toContainText(text);
    await expect(action).toHaveAttribute('aria-pressed', 'false');
  }
  await banner.screenshot({ path: testInfo.outputPath('05-version-mismatch.png') });
  await page.getByRole('button', { name: 'Clear evidence highlight' }).click();
  data.state.stale = true;
  await page.getByRole('button', { name: 'Close parcel details' }).click(); await page.getByRole('button', { name: /SECOND/ }).click();
  await expect(page.getByRole('region', { name: 'Zoning', exact: true })).toContainText('Stale evidence. Current geometry is unavailable.');
  await expect(action).toHaveCount(0);
  data.state.stale = false; data.state.missingIDs = true; data.state.manyFloodFeatures = true;
  await page.getByRole('button', { name: 'Close parcel details' }).click(); await page.getByRole('button', { name: /FIRST · Fixture Way/ }).click();
  await expect(page.getByRole('region', { name: 'Zoning', exact: true })).toContainText('Geometry identity is unavailable.');
  const oversized = page.getByRole('button', { name: 'Highlight flood AE · subtype not recorded', exact: true });
  await expect(oversized).toBeDisabled();
  const floodPanel = page.getByRole('region', { name: 'FEMA flood mapping' });
  await expect(floodPanel).toContainText('more than 64 source features. Geometry exceeds the map display limit.');
  await oversized.scrollIntoViewIfNeeded(); await expect(oversized).toBeVisible();
  expect(await floodPanel.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  await page.screenshot({ path: testInfo.outputPath('06-contributor-limit.png'), fullPage: true });
  expect(data.writes).toEqual([]); expect(data.errors).toEqual([]);
});

test('a new visible source version clears the selected geometry without changing switches', async ({ page, baseURL }) => {
  const data = await fixture(page, baseURL!);
  await openParcel(page);
  await select(page, 'Highlight zoning R-20 · Union County');
  data.state.zoningVersion = 'd0000000-0000-4000-8000-000000000099';
  const toggle = page.getByRole('checkbox', { name: 'Zoning and jurisdiction' });
  await toggle.check();
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toContainText('Evidence versions differ.');
  await expect(page.getByRole('button', { name: 'Highlight zoning R-20 · Union County' })).toHaveAttribute('aria-pressed', 'false');
  await expect(toggle).toBeChecked();
  await select(page, 'Highlight flood AE · subtype not recorded');
  data.state.floodVersion = 'd0000000-0000-4000-8000-000000000098';
  const floodToggle = page.getByRole('checkbox', { name: 'FEMA flood zones' });
  await floodToggle.check();
  await expect(page.getByRole('region', { name: 'Selected map evidence' })).toContainText('Evidence versions differ.');
  await expect(page.getByRole('region', { name: 'FEMA flood mapping' })).toContainText('FEMA data changed.');
  await expect(floodToggle).toBeChecked(); await expect(toggle).toBeChecked();
  await expect(page.getByRole('checkbox', { name: 'Roads', exact: true })).not.toBeChecked();
  expect(data.writes).toEqual([]); expect(data.errors).toEqual([]);
});
