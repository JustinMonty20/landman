import { test, expect } from './fixtures';

const first = 'a0000000-0000-4000-8000-000000000001';
const second = 'a0000000-0000-4000-8000-000000000002';
const origin = `http://127.0.0.1:${process.env.PLAYWRIGHT_PORT ?? '5174'}`;
const vacancyEvidence = {
  available: true, tier: 'medium', reason: 'supporting_and_opposing_categories',
  dwelling_reported: false, footprint_count: 1, footprint_area_sqft: 450,
  parcel_generation: 'fixture-parcel-generation',
  structure_generation: 'a0000000-0000-4000-8000-000000000101', structure_source_as_of: '2026-08-04', structures_retrieved_at: '2026-08-05T10:20:00Z',
  assessment_generation: null, assessment_source_as_of: null, assessment_retrieved_at: null,
  facts: {
    year_built: 0, sqft: 0, structure_type: null, structure_style: null, parcel_reports_structure: false,
    building_value: null, reported_av_year: null,
    overlapping_footprint: true, uncertain_footprint: false, source_shape_incomplete: false,
    parcel_signal: 'supports', parcel_reason: 'zero_year_built_and_sqft',
    assessment_signal: 'unused', assessment_reason: 'assessment_source_unavailable',
    structure_signal: 'opposes', structure_reason: 'overlapping_footprint',
  },
};
const missingVacancyEvidence = {
  ...vacancyEvidence,
  tier: 'unknown', reason: 'no_usable_building_evidence',
  footprint_count: null, footprint_area_sqft: null,
  structure_generation: null, structure_source_as_of: null, structures_retrieved_at: null,
  facts: {
    ...vacancyEvidence.facts, year_built: null, sqft: null, parcel_reports_structure: null,
    overlapping_footprint: null, uncertain_footprint: null, source_shape_incomplete: null,
    parcel_signal: 'unused', parcel_reason: 'parcel_building_fields_missing_or_ambiguous',
    structure_signal: 'unused', structure_reason: 'structure_source_or_parcel_boundary_unavailable',
  },
};
test('selected result keeps saved evidence when map layers change', async ({ page }, testInfo) => {
 await page.emulateMedia({ reducedMotion: 'reduce' });
 await page.route('**/*', route => {
  const url = new URL(route.request().url());
  if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
  return route.continue();
 });
 await page.route('**/api/me', route => route.fulfill({ json: { id: first, email: 'fixture@example.test', name: 'Fixture' } }));
 await page.route('**/api/me/parcel-detail-fields', route => route.fulfill({ json: { fields: ['mapped_acres', 'entity_indicator', 'vacancy_tier', 'vacancy_reason', 'dwelling_reported', 'footprint_count', 'footprint_area_sqft', 'building_value', 'soil_septic', 'delinquent_total', 'zoning_district', 'road_distance', 'flood_unknown'] } }));
 const requested: string[] = [];
 const externalRequests: string[] = [];
 page.on('request', request => { if (['property.spatialest.com', 'unionnc.devnetwedge.com', 'earth.google.com'].includes(new URL(request.url()).hostname)) externalRequests.push(request.url()); });
 await page.route('**/api/v1/**', route => {
  const url = new URL(route.request().url()); requested.push(url.pathname);
  if (url.pathname === '/api/v1/parcels') return route.fulfill({ json: { items: [{ id: first, parcel_number: '00123450', address: 'Fixture Way', vacancy_tier: 'medium' }, { id: second, parcel_number: 'SECOND', address: null, vacancy_tier: 'unknown' }], count: 2, source_stamp: 'fixture' } });
  if (url.pathname === '/api/v1/parcels/map') {
   const [west, south, east, north] = (url.searchParams.get('bbox') ?? '').split(',').map(Number);
   const atFirst = Number(url.searchParams.get('zoom')) >= 16 && west < -80.7 && east > -80.7 && south < 34.89 && north > 34.89;
   const ring = [[-80.701, 34.889], [-80.699, 34.889], [-80.699, 34.891], [-80.701, 34.891], [-80.701, 34.889]];
   return route.fulfill({ json: { features: atFirst ? [{ id: first, vacancy_tier: 'medium', geometry: { type: 'Polygon', coordinates: [ring] }, match: true }] : [], match_count: 2, source_stamp: 'fixture' } });
  }
  if (url.pathname.endsWith('/soil')) return route.fulfill({ json: { available: false, reason: 'no published assessment' } });
  if (url.pathname.endsWith('/tax')) return route.fulfill({ json: { bills: [], delinquent_balances: [], reported_delinquent_total: null, pipeline: [], foreclosure_cases: [], note: 'Missing evidence is not a verified zero or a payoff quote' } });
  if (url.pathname.endsWith('/vacancy')) return route.fulfill({ json: url.pathname.includes(first) ? vacancyEvidence : missingVacancyEvidence });
  if (url.pathname.endsWith('/zoning')) return route.fulfill({ json: { available: false, freshness: { stale: true, reasons: ['source_unavailable'], source_fetched_at: null, refresh_failed_at: null } } });
  if (url.pathname.endsWith('/roads')) return route.fulfill({ status: 503, body: 'Unavailable' });
  if (url.pathname.endsWith('/flood')) return route.fulfill({ json: { status: 'no_release', release: null, parcel_number: 'FIRST' } });
  if (url.pathname.match(/\/parcels\/[a-f0-9-]+$/)) return route.fulfill({ json: { location: url.pathname.endsWith(first) ? { type: 'Point', coordinates: [-80.7, 34.89] } : null, parcel: { parcel_number: url.pathname.endsWith(first) ? '00123450' : null, address: 'Fixture Way', mapped_acres: '2.50', vacancy_tier: url.pathname.endsWith(first) ? 'medium' : 'unknown', updated_at: '2026-01-01' }, source: 'union_county_gis', source_parcel_id: 'fixture-id', owner_labels: url.pathname.endsWith(first) ? { entity_name_indicator: 'matched', matched_suffix: 'LLC' } : null, sales: [] } });
  if (url.pathname === '/api/v1/qualification/map') return route.fulfill({ json: { type: 'FeatureCollection', features: [], generation: null } });
  if (url.pathname === '/api/v1/flood/map') return route.fulfill({ json: { type: 'FeatureCollection', features: [], release: null } });
  return route.abort();
 });
 await page.goto('/');
 await page.getByRole('button', { name: 'Inspect Union, NC', exact: true }).click();
 await page.getByRole('tab', { name: 'Filters', exact: true }).click();
 await page.getByRole('combobox', { name: 'Flood category' }).selectOption('sfha');
 await page.getByRole('tab', { name: 'Layers', exact: true }).click();
 await page.getByRole('checkbox', { name: 'FEMA flood zones' }).uncheck();
 const moved = page.waitForRequest(request => {
  const url = new URL(request.url());
  if (url.pathname !== '/api/v1/parcels/map' || Number(url.searchParams.get('zoom')) < 16) return false;
  const [west, south, east, north] = (url.searchParams.get('bbox') ?? '').split(',').map(Number);
  return west < -80.7 && east > -80.7 && south < 34.89 && north > 34.89 && url.searchParams.get('flood_category') === 'sfha';
 });
 const firstResult = page.getByRole('button', { name: /00123450 · Fixture Way/ });
 await expect(firstResult).toHaveAccessibleDescription('Vacancy likelihood: Medium');
 await expect(page.getByRole('button', { name: 'SECOND' })).toHaveAccessibleDescription('Vacancy likelihood: Unknown');
 await page.getByRole('list', { name: 'Matching parcels', exact: true }).screenshot({ path: testInfo.outputPath('vacancy-results.png') });
 await firstResult.click();
 await moved;
 const panel = page.getByRole('region', { name: 'Parcel evidence' });
 await expect(panel).toContainText('00123450 · Site address: Fixture Way');
 const land = panel.getByRole('region', { name: 'Land and value' });
 await expect(land).toContainText('Union County GIS · Updated Jan 1, 2026');
 await expect(land.getByText('Mapped acreage is not a survey.')).not.toBeVisible();
 await land.getByText('Source and limits').click();
 await expect(land.getByText('Mapped acreage is not a survey.')).toBeVisible();
 const ownership = panel.getByRole('region', { name: 'Ownership and sales' });
 await expect(ownership).toContainText('Business name signalLLC in owner name');
 await expect(ownership).toContainText('Name matches do not verify ownership.');
 await ownership.screenshot({ path: testInfo.outputPath('ownership-evidence.png') });
 const tax = panel.getByRole('region', { name: 'Tax and foreclosure' });
 await expect(tax).toContainText('Reported delinquent balanceNot recorded');
 await expect(tax).toContainText('Absent years in this source do not prove taxes are paid.');
 await expect(tax).not.toContainText('Fetched Date not recorded');
 await expect(panel.getByRole('link', { name: 'Satellite view' })).toHaveCount(0);
 const screening = panel.getByRole('region', { name: 'Vacancy screening' });
 await expect(screening).toContainText('Vacancy likelihoodMedium');
 await expect(screening).toContainText('Source signals disagree.');
 await expect(screening).toContainText('No reported dwelling');
 await expect(screening).toContainText('450 sq ft');
 await expect(screening).toContainText('Assessed building valueUnknown');
 await expect(screening).toContainText('Mapped footprints1');
 await screening.screenshot({ path: testInfo.outputPath('vacancy-medium-summary.png') });
 await screening.getByText('Contributing vacancy evidence').click();
 const parcelVote = screening.getByRole('listitem').filter({ hasText: 'Parcel building record' });
 await expect(parcelVote).toContainText('Supports vacancy');
 await expect(parcelVote).toContainText('The parcel record reports zero for both year built and floor area.');
 await expect(parcelVote).toContainText('Year built (YEARBLT)0');
 await expect(parcelVote).toContainText('Building square feet (SQFT)0');
 const assessmentVote = screening.getByRole('listitem').filter({ hasText: 'Assessed building value' });
 await expect(assessmentVote).toContainText('Not used');
 await expect(assessmentVote).toContainText('No usable appraisal source is available.');
 await expect(assessmentVote).toContainText('Source as ofDate not recorded');
 await expect(assessmentVote).toContainText('Reported AV yearNot recorded');
 const structureVote = screening.getByRole('listitem').filter({ hasText: 'Mapped structures' });
 await expect(structureVote).toContainText('Opposes vacancy');
 await expect(structureVote).toContainText('Overlapping footprintYes');
 await expect(structureVote).toContainText('Source as of2026-08-04');
 await expect(structureVote).toContainText('Mapped footprints1');
 await parcelVote.screenshot({ path: testInfo.outputPath('vacancy-parcel-supports.png') });
 await assessmentVote.screenshot({ path: testInfo.outputPath('vacancy-assessment-unused.png') });
 await structureVote.screenshot({ path: testInfo.outputPath('vacancy-structure-opposes.png') });
 const evidenceRequests = requested.filter(path => path.startsWith('/api/v1/parcels/') && path.includes(first)).length;
 await panel.getByRole('tab', { name: 'Research' }).focus();
 await page.keyboard.press('Enter');
 const sites = panel.getByRole('list', { name: 'External research sites' });
 await expect(sites.getByRole('listitem')).toHaveCount(3);
 for (const [name, url] of [['County property record', 'https://property.spatialest.com/nc/union#/property/00123450'], ['County tax record (2026)', 'https://unionnc.devnetwedge.com/parcel/view/00123450/2026']] as const) {
  const link = sites.getByRole('link', { name });
  await expect(link).toHaveAttribute('href', url);
  await expect(link).toHaveAttribute('target', '_blank');
  await expect(link).toHaveAttribute('rel', 'noopener noreferrer');
 }
 await expect(sites.getByRole('link', { name: 'Satellite view' })).toHaveAttribute('href', 'https://earth.google.com/web/search/34.89,-80.7');
 expect(requested.filter(path => path.startsWith('/api/v1/parcels/') && path.includes(first))).toHaveLength(evidenceRequests);
 expect(externalRequests).toEqual([]);
 await sites.screenshot({ path: testInfo.outputPath('research-links.png') });
 await page.screenshot({ path: testInfo.outputPath('research-links.png'), fullPage: true });
 for (const [name, url, pattern] of [
   ['County property record', 'https://property.spatialest.com/nc/union#/property/00123450', 'https://property.spatialest.com/**'],
   ['County tax record (2026)', 'https://unionnc.devnetwedge.com/parcel/view/00123450/2026', 'https://unionnc.devnetwedge.com/**'],
   ['Satellite view', 'https://earth.google.com/web/search/34.89,-80.7', 'https://earth.google.com/**']
 ] as const) {
   await page.context().route(pattern, route => route.fulfill({ contentType: 'text/html', body: '<title>County record fixture</title>' }));
   const newTab = page.waitForEvent('popup');
   await sites.getByRole('link', { name }).click();
   const recordTab = await newTab;
   await expect(recordTab).toHaveURL(url);
   await recordTab.close();
 }
 const canvas = page.locator('canvas.maplibregl-canvas');
 const bounds = (await canvas.boundingBox())!;
 const center = { x: bounds.x + bounds.width / 2, y: bounds.y + bounds.height / 2 };
 await expect(async () => {
  await page.mouse.move(center.x, center.y);
  await expect(canvas).toHaveCSS('cursor', 'pointer', { timeout: 250 });
 }).toPass({ timeout: 5000 });
 await page.mouse.click(center.x, center.y);
 await expect(sites.getByRole('link', { name: 'County property record' })).toHaveAttribute('href', 'https://property.spatialest.com/nc/union#/property/00123450');
 await expect(sites.getByRole('link', { name: 'Satellite view' })).toHaveAttribute('href', 'https://earth.google.com/web/search/34.89,-80.7');
 expect(requested.filter(path => path.startsWith('/api/v1/parcels/') && path.includes(first))).toHaveLength(evidenceRequests);
 await page.screenshot({ path: testInfo.outputPath('research-map-reselected.png'), fullPage: true });
 await panel.getByRole('tab', { name: 'Evidence', exact: true }).click();
 await expect(panel.getByRole('link', { name: 'Satellite view' })).toHaveCount(0);
 await expect(panel).toContainText('No published soil assessment');
 await expect(panel).toContainText('Not recorded');
 await expect(panel).toContainText('No FEMA release stored');
 expect(requested.some(path => path.endsWith('/flood'))).toBe(true);
 expect(requested.some(path => path.endsWith('/zoning'))).toBe(true);
 await page.screenshot({ path: testInfo.outputPath('parcel-core.png'), fullPage: true });
 await page.getByRole('checkbox', { name: 'Zoning and jurisdiction' }).check();
 await page.getByRole('checkbox', { name: 'Roads' }).check();
 await page.getByRole('checkbox', { name: 'FEMA flood zones' }).check();
 await expect(panel).toContainText('No published zoning assessment');
 await expect(panel).toContainText('Evidence temporarily unavailable');
 await expect(panel).toContainText('No FEMA release stored');
 await page.screenshot({ path: testInfo.outputPath('parcel-layers.png'), fullPage: true });
 await panel.getByRole('region', { name: 'Mapped roads' }).scrollIntoViewIfNeeded();
 await expect(panel.getByRole('region', { name: 'Mapped roads' })).toBeVisible();
 await page.screenshot({ path: testInfo.outputPath('parcel-layers-bottom.png'), fullPage: true });
 await page.getByRole('checkbox', { name: 'FEMA flood zones' }).uncheck();
 await expect(panel.getByRole('region', { name: 'FEMA flood mapping' })).toBeVisible();
 await page.getByRole('button', { name: 'Close parcel details' }).click();
 await expect(page.getByRole('region', { name: 'Matching parcels' })).toContainText('00123450');
 await page.getByRole('button', { name: /SECOND/ }).click();
 await expect(page.getByRole('region', { name: 'Parcel evidence' })).toContainText('Parcel');
 await panel.getByRole('tab', { name: 'Research' }).click();
 await expect(panel.getByRole('link', { name: 'County property record' })).toHaveCount(0);
 await expect(panel.getByRole('link', { name: 'County tax record (2026)' })).toHaveCount(0);
 await expect(panel).toContainText('A parcel number is required to open county links.');
 await expect(panel.getByRole('link', { name: 'Satellite view' })).toHaveCount(0);
 await expect(panel).not.toContainText('00123450');
 await page.screenshot({ path: testInfo.outputPath('research-missing.png'), fullPage: true });
 await panel.getByRole('tab', { name: 'Evidence', exact: true }).click();
 await expect(panel.getByRole('status').filter({ hasText: 'Parcel location is unavailable.' })).toBeVisible();
 await expect(screening).toContainText('Vacancy likelihoodUnknown');
 await expect(screening).not.toContainText('Source signals disagree.');
 await screening.screenshot({ path: testInfo.outputPath('vacancy-unknown-summary.png') });
 await screening.getByText('Contributing vacancy evidence').click();
 await expect(screening.getByRole('heading', { name: /Not used/ })).toHaveCount(3);
 await expect(parcelVote).toContainText('Year built (YEARBLT)Not recorded');
 await expect(structureVote).toContainText('The structure map or parcel boundary is unavailable.');
 await expect(structureVote).toContainText('Overlapping footprintNot recorded');
 await expect(structureVote).toContainText('Source generationNot recorded');
 await structureVote.screenshot({ path: testInfo.outputPath('vacancy-structure-missing.png') });

 await page.route(`**/api/v1/parcels/${second}`, route => route.abort());
 await page.goto(`/?parcel=${second}&tab=research`);
 await expect(panel.getByRole('status').filter({ hasText: 'Parcel details unavailable.' })).toBeVisible();
 await expect(panel.getByText('Loading parcel details…')).toBeHidden();
 await expect(panel.getByText('A parcel number is required to open county links.')).toBeHidden();
 await expect(panel.getByRole('link', { name: 'County property record' })).toHaveCount(0);
 await expect(panel.getByRole('link', { name: 'County tax record (2026)' })).toHaveCount(0);
});

test('owner mailing caveat shows when owner_mailing is selected alone', async ({ page }, testInfo) => {
 await page.emulateMedia({ reducedMotion: 'reduce' });
 await page.route('**/*', route => {
  const url = new URL(route.request().url());
  if (url.origin !== origin || /^\/(api|auth)(\/|$)/.test(url.pathname)) return route.abort();
  return route.continue();
 });
 await page.route('**/api/me', route => route.fulfill({ json: { id: first, email: 'fixture@example.test', name: 'Fixture' } }));
 await page.route('**/api/me/parcel-detail-fields', route => route.fulfill({ json: { fields: ['owner_mailing', 'delinquent_total'] } }));
 await page.route(`**/api/me/parcel-owner/${first}`, route => route.fulfill({ json: {
  current_name_1: 'Fixture Owner', current_name_2: null,
  estate_heirs_name_indicator: 'not_detected', estate_heirs_matched_term: null, estate_heirs_owner_line: null,
  mailing_line_1: '100 Mailing Rd', mailing_line_2: null, mailing_city: 'Monroe', mailing_state: 'NC', mailing_postal_code: '28110',
 } }));
 await page.route(`**/api/v1/parcels/${first}`, route => route.fulfill({ json: {
  location: null,
  parcel: { parcel_number: '00123450', address: 'Fixture Way', mapped_acres: '2.50', updated_at: '2026-01-01' },
  source: 'union_county_gis', source_parcel_id: 'fixture-id', owner_labels: null, sales: [],
 } }));
 await page.route(`**/api/v1/parcels/${first}/tax`, route => route.fulfill({ json: {
  bills: [],
  delinquent_balances: [{ year: 2024, balance_due: '250.00', fetched_at: '2026-02-01' }],
  reported_delinquent_total: '250.00',
  pipeline: [],
  foreclosure_cases: [],
  note: 'Not a payoff quote',
 } }));
 await page.goto(`/?parcel=${first}&tab=evidence`);
 const panel = page.getByRole('region', { name: 'Parcel evidence' });
 const ownership = panel.getByRole('region', { name: 'Ownership and sales' });
 await expect(ownership).toContainText('100 Mailing Rd, Monroe, NC, 28110');
 await expect(ownership).toContainText('County mailing addresses are not verified contacts or residences.');
 await expect(ownership).not.toContainText('Name matches do not verify ownership');
 await ownership.screenshot({ path: testInfo.outputPath('owner-mailing-caveat.png') });
 const tax = panel.getByRole('region', { name: 'Tax and foreclosure' });
 await expect(tax).toContainText('$250.00');
 await expect(tax).toContainText('Not a payoff quote');
 await expect(tax).toContainText('Absent years in this source do not prove taxes are paid.');
 await tax.screenshot({ path: testInfo.outputPath('tax-caveats.png') });
});
