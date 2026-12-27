<script module lang="ts">
export type ParcelResearch =
 | { id: string; status: 'loading' }
 | { id: string; status: 'unavailable' }
 | { id: string; status: 'ready'; parcelNumber: string | null; coordinates: [number, number] | null };
</script>
<script lang="ts">
import { vacancyLabel, vacancySignalLabels, type VacancyEvidence } from './vacancy';
import { readMapData, type FloodDetail } from './flood';
import type { DetailField } from './detailGroups';
import { evidenceFeatureLimit, sameEvidence, type EvidenceSelection } from './evidenceHighlight';
let { id, fields, releaseId, highlighted, onevidence, onlocation, onresearch }: { id: string; fields: DetailField[]; releaseId?: string; highlighted?: EvidenceSelection; onevidence: (selection: EvidenceSelection) => void; onlocation: (id: string, point: [number, number] | null) => void; onresearch: (state: ParcelResearch) => void } = $props();
type Section<T> = { status: 'loading' } | { status: 'unavailable' } | { status: 'ready'; data: T };
type Facts = { location?: { coordinates: [number, number] } | null; parcel: { parcel_number: string | null; address: string | null; mapped_acres: string | null; updated_at: string }; source: string; owner_labels: null | { entity_name_indicator: string | null; matched_suffix?: string | null }; valuation?: { land: string | null; improvement: string | null; total: string | null; assessed: string | null }; sales: { date: string | null; amount: string | null; deed_book: string | null; deed_page: string | null }[] };
type Tax = { bills: { year: number; total_taxes: string; fetched_at: string }[]; foreclosure_cases: { case_number: string | null; status: string | null; sale_on: string | null; fetched_at: string | null }[]; pipeline?: { case_number: string | null; status: string | null; sale_on: string | null; fetched_at: string | null }[]; delinquent_balances?: { year: number; balance_due: string; fetched_at: string }[]; reported_delinquent_total: string | null; note: string };
type Soil = { calculated_at?: string; available: boolean; reason?: string; total_acres: number | null; uses: { use: string; rated: { rating: string; area: { acres: number } }[]; unrated: { acres: number }; uncovered: { acres: number }; ambiguous: { acres: number }; next_step: string; map_units?: { map_unit_key: string; interpretation: { fetched_at?: string; revision?: { survey_saved_on?: string | null }; components?: { name: string; reason_name?: string; reason?: string }[] } }[] }[]; freshness: { stale: boolean; reasons: string[]; refresh_failed_at: string | null } };
type Freshness = { stale: boolean; reasons: string[]; source_fetched_at: string | null; refresh_failed_at: string | null };
type Zoning = { generation_id?: string; geometry_fingerprint?: string; available: boolean; unmapped_acres: number; zones: { layer_id?: number; source_id?: number; jurisdiction: string; district_code: string | null; description?: string | null; case_reference?: string | null; area: { acres: number } }[]; jurisdictions: { layer_id?: number; source_id?: number; name: string | null }[]; freshness: Freshness };
type Roads = { generation_id?: string; geometry_fingerprint?: string; available: boolean; state: string; distance_feet: number | null; ties: { source_id?: number; name?: string | null; Name?: string | null; status?: string | null; Status?: string | null }[]; freshness: Freshness };
type Owner = { current_name_1: string | null; current_name_2: string | null; estate_heirs_name_indicator: string | null; estate_heirs_matched_term: string | null; estate_heirs_owner_line: number | null; mailing_line_1?: string | null; mailing_line_2?: string | null; mailing_city?: string | null; mailing_state?: string | null; mailing_postal_code?: string | null };
let facts = $state<Section<Facts>>({ status: 'loading' });
let owner = $state<Section<Owner>>({ status: 'loading' });
let tax = $state<Section<Tax>>({ status: 'loading' });
let vacancy = $state<Section<VacancyEvidence>>({ status: 'loading' });
let soil = $state<Section<Soil>>({ status: 'loading' });
let flood = $state<Section<FloodDetail>>({ status: 'loading' });
let zoning = $state<Section<Zoning>>({ status: 'loading' });
let roads = $state<Section<Roads>>({ status: 'loading' });
const has = (field: DetailField) => fields.includes(field);
const showVacancy = $derived(has('vacancy_tier') || has('vacancy_reason') || has('dwelling_reported') || has('footprint_count') || has('footprint_area_sqft') || has('building_value'));
function selection(kind: EvidenceSelection['kind'], version: string | undefined, fingerprint: string | undefined, ids: (string | number | undefined)[], description: string, layer?: number): EvidenceSelection | undefined {
if (!version || !fingerprint || !ids.length || ids.some(value => value === undefined || (typeof value === 'number' && !Number.isSafeInteger(value)))) return;
const base = { parcelID: id, version, fingerprint, ids: ids.map(String), description };
if (kind === 'zoning' || kind === 'jurisdiction') return layer === undefined ? undefined : { ...base, kind, layer };
return { ...base, kind };
}
function load<T>(id: string, path: string, assign: (state: Section<T>) => void) {
 const task = new AbortController();
 assign({ status: 'loading' });
 readMapData<T>(path, task.signal).then(data => { if (!task.signal.aborted) assign({ status: 'ready', data }); })
 .catch(() => { if (!task.signal.aborted) assign({ status: 'unavailable' }); });
 return () => task.abort();
}
$effect(() => { if (!id) return; const selected = id; return load<Facts>(id, `/api/v1/parcels/${encodeURIComponent(id)}`, state => {
 facts = state;
 if (state.status === 'loading') onresearch({ id: selected, status: 'loading' });
 if (state.status === 'ready') { onlocation(selected, state.data.location?.coordinates ?? null); onresearch({ id: selected, status: 'ready', parcelNumber: state.data.parcel.parcel_number, coordinates: state.data.location?.coordinates ?? null }); }
 if (state.status === 'unavailable') { onlocation(selected, null); onresearch({ id: selected, status: 'unavailable' }); }
}); });
$effect(() => { if (id && (has('owner_name') || has('owner_mailing'))) return load<Owner>(id, `/api/me/parcel-owner/${encodeURIComponent(id)}`, state => owner = state); });
$effect(() => { if (id && (has('delinquent_total') || has('tax_bill_count') || has('foreclosure_count'))) return load<Tax>(id, `/api/v1/parcels/${encodeURIComponent(id)}/tax`, state => tax = state); });
$effect(() => { if (id && showVacancy) return load<VacancyEvidence>(id, `/api/v1/parcels/${encodeURIComponent(id)}/vacancy`, state => vacancy = state); });
$effect(() => { if (id && (has('soil_acres') || has('soil_septic') || has('soil_dwelling_without') || has('soil_dwelling_with'))) return load<Soil>(id, `/api/v1/parcels/${encodeURIComponent(id)}/soil`, state => soil = state); });
$effect(() => { if (id && (has('flood_unknown') || has('floodway_acres') || has('flood_zones'))) return load<FloodDetail>(id, `/api/v1/parcels/${encodeURIComponent(id)}/flood`, state => flood = state); });
$effect(() => { if (id && (has('zoning_district') || has('zoning_jurisdiction') || has('zoning_unmapped'))) return load<Zoning>(id, `/api/v1/parcels/${encodeURIComponent(id)}/zoning`, state => zoning = state); });
$effect(() => { if (id && (has('road_distance') || has('road_name') || has('road_status'))) return load<Roads>(id, `/api/v1/parcels/${encodeURIComponent(id)}/roads`, state => roads = state); });
const text = (value: unknown) => value == null || value === '' ? 'Not recorded' : String(value);
const yesNo = (value: boolean | null | undefined) => value == null ? 'Not recorded' : value ? 'Yes' : 'No';
const vacancyReasons: Record<string, string> = {
    multiple_supporting_categories_without_opposition: 'At least two sources support vacancy. No usable signal indicates a building.',
    building_evidence_outweighs_vacancy_evidence: 'More sources indicate a building than support vacancy.',
    no_usable_building_evidence: 'No source has usable building evidence.',
    one_supporting_category_without_opposition: 'One source supports vacancy. The others have no usable evidence.',
    supporting_and_opposing_categories: 'At least one source indicates a building and another supports vacancy.',
    validated_evidence_not_published: 'No current result is available.',
    parcel_identity_ambiguous: 'The records do not identify one parcel reliably.',
    parcel_observation_unavailable: 'No current parcel record is available.',
    positive_year_built_or_sqft: 'The parcel record reports a year built or positive floor area.',
    zero_year_built_and_sqft: 'The parcel record reports zero for both year built and floor area.',
    parcel_building_fields_missing_or_ambiguous: 'The parcel building records are incomplete or inconsistent.',
    assessment_source_unavailable: 'No usable appraisal source is available.',
    reported_av_values_ambiguous: 'Appraisal records disagree or lack a building value.',
    usable_reported_av_value_missing: 'No usable building value is available for this appraisal year.',
    positive_reported_av_building_value: 'The appraisal reports a building value above zero.',
    zero_reported_av_building_value: 'The appraisal reports a building value of zero.',
    structure_source_or_parcel_boundary_unavailable: 'The structure map or parcel boundary is unavailable.',
    footprint_evidence_ambiguous: 'The mapped structures cannot be matched reliably to this parcel.',
    overlapping_footprint: 'A mapped building overlaps this parcel.',
    structure_coverage_unverified: 'No mapped building overlaps this parcel. Map coverage is unverified, so this did not affect the result.',
    no_overlapping_footprint: 'No mapped building overlaps this parcel.',
  };
  const vacancyReason = (value: string) => vacancyReasons[value] ?? 'No explanation is available.';
const areaText = (value: string | null) => value == null ? 'Not recorded' : acres(Number(value));
const acres = (value: number | null | undefined) => value == null ? 'Not recorded' : value > 0 && value < 0.01 ? '<0.01' : value.toFixed(2);
const date = (value: string | null | undefined) => value ? /^\d{4}-\d{2}-\d{2}/.test(value) ? value.slice(0,10) : value : 'Date not recorded';
function nameSignal(status: string | null | undefined, term: string | null | undefined, noMatch: string) {
  if (status === 'matched') return term ? `${term} in owner name` : 'Match in owner name';
  return status === 'not_detected' ? noMatch : 'Unknown';
}
const sourceDate = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: 'UTC' });
const money = (value: string | null | undefined) => value == null ? 'Not recorded' : '$' + Number(value).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const freshness = (value: Freshness) => `${value.stale ? 'Stale' : 'Stored source'} · Fetched ${date(value.source_fetched_at)}${value.refresh_failed_at ? ' · Refresh failed ' + date(value.refresh_failed_at) : ''}${value.reasons.length ? ' · ' + value.reasons.join(', ') : ''}`;
const soilUse = (field: DetailField) => ({ soil_septic: 'conventional-septic', soil_dwelling_without: 'dwelling-without-basement', soil_dwelling_with: 'dwelling-with-basement' } as Partial<Record<DetailField, string>>)[field];
</script>
{#snippet mapAction(value: EvidenceSelection | undefined, stale = false)}
{#if stale}<small>Stale evidence. Current geometry is unavailable.</small>
{:else if value && value.ids.length > evidenceFeatureLimit}<button class="btn btn-sm preset-outlined-surface-300-700 evidence-map-action" aria-label={`Highlight ${value.description}`} disabled>Show on map</button><small>Too many features to show on the map (limit: {evidenceFeatureLimit}).</small>
{:else if value}<button class="btn btn-sm preset-outlined-surface-300-700 evidence-map-action" aria-label={`Highlight ${value.description}`} aria-pressed={sameEvidence(highlighted, value)} onclick={() => onevidence(value)}>Show on map</button>
{:else}<small>Map highlight unavailable.</small>{/if}
{/snippet}
{#snippet status<T>(section: Section<T>)}
  {#if section.status === 'loading'}<p>Loading evidence…</p>
  {:else if section.status === 'unavailable'}<p>Evidence temporarily unavailable.</p>{/if}
{/snippet}
<section aria-label="Parcel identity">
  <h2>Parcel</h2>
  {@render status(facts)}
  {#if facts.status === 'ready'}
    <p>{text(facts.data.parcel.parcel_number)} · Site address: {text(facts.data.parcel.address)}</p>

  {/if}
</section>
{#if has('mapped_acres') || has('valuation_land') || has('valuation_improvement') || has('valuation_total') || has('valuation_assessed')}
<section class="evidence-group" aria-label="Land and value">
  <h2>Land and value</h2>
  {@render status(facts)}
  {#if facts.status === 'ready'}
    <dl>
      {#if has('mapped_acres')}<dt>Mapped acreage</dt><dd>{facts.data.parcel.mapped_acres == null ? 'Not recorded' : `${areaText(facts.data.parcel.mapped_acres)} acres`}</dd>{/if}
      {#each [{ id: 'valuation_land', title: 'Parcel land value', key: 'land' }, { id: 'valuation_improvement', title: 'Parcel improvement value', key: 'improvement' }, { id: 'valuation_total', title: 'Parcel total value', key: 'total' }, { id: 'valuation_assessed', title: 'Parcel assessed value', key: 'assessed' }] as value}
        {#if has(value.id as DetailField)}<dt>{value.title}</dt><dd>{money(facts.data.valuation?.[value.key as keyof NonNullable<Facts['valuation']>])}</dd>{/if}
      {/each}
    </dl>
    <small>{facts.data.source === 'union_county_gis' ? 'Union County GIS' : 'Parcel source'}{Number.isFinite(Date.parse(facts.data.parcel.updated_at)) ? ` · Updated ${sourceDate.format(new Date(facts.data.parcel.updated_at))}` : ''}</small>
    <details><summary>Source and limits</summary><p>{has('mapped_acres') ? 'Mapped acreage is not a survey. ' : ''}{has('valuation_land') || has('valuation_improvement') || has('valuation_total') || has('valuation_assessed') ? 'County values are not an appraisal.' : ''}</p></details>
  {/if}
</section>
{/if}
{#if has('owner_name') || has('owner_mailing') || has('entity_indicator') || has('sale_count')}
<section class="evidence-group" aria-label="Ownership and sales">
  <h2>Ownership and sales</h2>
  {#if has('owner_name') || has('owner_mailing')}{@render status(owner)}{/if}
  {#if has('entity_indicator') || has('sale_count')}{@render status(facts)}{/if}
  <dl>
    {#if has('owner_name') && owner.status === 'ready'}<dt>Owner name</dt><dd>{[owner.data.current_name_1, owner.data.current_name_2].filter(Boolean).join(' · ') || 'Not recorded'}</dd>{/if}
    {#if has('owner_name') && owner.status === 'ready'}
      <dt>Estate / heirs name signal</dt>
      <dd>{nameSignal(owner.data.estate_heirs_name_indicator, owner.data.estate_heirs_matched_term, 'No estate or heirs term found')}</dd>
    {/if}
    {#if has('owner_mailing') && owner.status === 'ready'}<dt>County mailing address</dt><dd>{[owner.data.mailing_line_1, owner.data.mailing_line_2, owner.data.mailing_city, owner.data.mailing_state, owner.data.mailing_postal_code].filter(Boolean).join(', ') || 'Not recorded'}</dd>{/if}
    {#if has('entity_indicator') && facts.status === 'ready'}
      <dt>Business name signal</dt><dd>{nameSignal(facts.data.owner_labels?.entity_name_indicator, facts.data.owner_labels?.matched_suffix, 'No business suffix found')}</dd>
    {/if}
    {#if has('sale_count') && facts.status === 'ready'}
      {@const latest = [...facts.data.sales].filter(item => item.date).sort((a,b) => (b.date ?? '').localeCompare(a.date ?? ''))[0]}
      <dt>Sales history</dt><dd>{latest ? `Latest dated sale ${date(latest.date)} · ${money(latest.amount)}` : 'No dated sale recorded'}</dd>
    {/if}
  </dl>
  {#if has('sale_count') && facts.status === 'ready'}<details><summary>Stored sale records ({facts.data.sales.length})</summary>{#each facts.data.sales as sale}<p>{date(sale.date)} · {money(sale.amount)} · Deed {text(sale.deed_book)}/{text(sale.deed_page)}</p>{/each}<small>Stored sales may not be complete or reflect market value.</small></details>{/if}
  {#if (has('owner_name') && owner.status === 'ready') || (has('entity_indicator') && facts.status === 'ready')}<small>Name matches do not verify ownership{has('owner_name') && owner.status === 'ready' ? ' or probate' : ''}.</small>{/if}
  {#if has('owner_mailing') && owner.status === 'ready'}<small>County mailing addresses are not verified contacts or residences.</small>{/if}
</section>
{/if}
{#if has('delinquent_total') || has('tax_bill_count') || has('foreclosure_count')}
<section class="evidence-group" aria-label="Tax and foreclosure">
  <h2>Tax and foreclosure</h2>{@render status(tax)}
  {#if tax.status === 'ready'}
    <dl>
      {#if has('delinquent_total')}
        {@const fetched = (tax.data.delinquent_balances ?? []).map(b => b.fetched_at).filter(Boolean).sort().at(-1)}
        <dt>Reported delinquent balance</dt><dd>{money(tax.data.reported_delinquent_total)}{fetched ? ` · Fetched ${date(fetched)}` : ''}{tax.data.reported_delinquent_total != null ? ' · Not a payoff quote' : ''}</dd>
      {/if}
      {#if has('foreclosure_count')}
        {@const count = tax.data.foreclosure_cases.length + (tax.data.pipeline?.length ?? 0)}
        <dt>Foreclosure records</dt><dd>{count ? `${count} ${count === 1 ? 'record' : 'records'} · Confirm status with the county` : 'No foreclosure records in this source'}</dd>
      {/if}
    </dl>
    {#if has('delinquent_total') && tax.data.delinquent_balances?.length}<details><summary>Reported delinquent years</summary>{#each tax.data.delinquent_balances ?? [] as balance}<p>{balance.year} · {money(balance.balance_due)} · Fetched {date(balance.fetched_at)}</p>{/each}</details>{/if}
    {#if has('delinquent_total')}<small>Absent years in this source do not prove taxes are paid.</small>{/if}
    {#if has('tax_bill_count')}
      {#if tax.data.bills.length}<details><summary>Tax bills ({tax.data.bills.length} stored)</summary>{#each tax.data.bills as bill}<p>{bill.year} · Billed {money(bill.total_taxes)} · Fetched {date(bill.fetched_at)}</p>{/each}<small>Billed amounts are not unpaid balances.</small></details>
      {:else}<p>No tax bills in this source.</p>{/if}
    {/if}
    {#if has('foreclosure_count') && (tax.data.foreclosure_cases.length || tax.data.pipeline?.length)}<details><summary>Case and pipeline details</summary>{#each [...tax.data.foreclosure_cases, ...(tax.data.pipeline ?? [])] as item}<p>Case {text(item.case_number)} · {text(item.status)} · Sale {date(item.sale_on)} · Fetched {date(item.fetched_at)}</p>{/each}</details>{/if}
  {/if}
</section>
{/if}
{#if showVacancy}
<section class="evidence-group" aria-label="Vacancy screening">
  <h2>Vacancy screening</h2>{@render status(vacancy)}
  {#if vacancy.status === 'ready'}
    {@const evidence = vacancy.data}
    {@const raw = evidence.facts}
    {@const footprintArea = evidence.footprint_area_sqft == null ? 'Unknown' : evidence.footprint_area_sqft.toLocaleString('en-US', { maximumFractionDigits: 1 }) + ' sq ft'}
    {@const buildingValue = raw?.building_value == null ? 'Unknown' : money(String(raw.building_value))}
    {@const signals = [raw?.parcel_signal, raw?.assessment_signal, raw?.structure_signal]}
    <dl>
      {#if has('vacancy_tier')}<dt>Vacancy likelihood</dt><dd>{vacancyLabel(evidence.tier)}</dd>{/if}
      {#if has('dwelling_reported')}<dt>Dwelling</dt><dd>{evidence.dwelling_reported == null ? 'Unknown' : evidence.dwelling_reported ? 'Housing reported' : 'No reported dwelling'}</dd>{/if}
      {#if has('footprint_count')}<dt>Mapped footprints</dt><dd>{evidence.footprint_count ?? 'Unknown'}</dd>{/if}
      {#if has('footprint_area_sqft')}<dt>Footprint area on parcel</dt><dd>{footprintArea}</dd>{/if}
      {#if has('building_value')}<dt>Assessed building value</dt><dd>{buildingValue}</dd>{/if}
    </dl>
    {#if !evidence.available && (has('vacancy_tier') || has('vacancy_reason'))}<p>No current vacancy assessment.</p>{/if}
    {#if has('vacancy_tier') || (has('dwelling_reported') && evidence.dwelling_reported === false)}<small>This does not verify that the land is vacant.</small>{/if}
    {#if has('vacancy_reason')}
      {#if signals.includes('supports') && signals.includes('opposes')}<p>Source signals disagree.</p>{/if}
      <details>
        <summary>Contributing vacancy evidence</summary>
        <p>Assessment reason: {vacancyReason(evidence.reason)}</p>
        <ul class="vacancy-sources">
          <li>
            <h3>Parcel building record — {raw?.parcel_signal ? vacancySignalLabels[raw.parcel_signal] : 'Signal not recorded'}</h3>
            {#if raw?.parcel_reason}<p>{vacancyReason(raw.parcel_reason)}</p>{/if}
            <dl>
              <dt>Year built (YEARBLT)</dt><dd>{text(raw?.year_built)}</dd>
              <dt>Building square feet (SQFT)</dt><dd>{text(raw?.sqft)}</dd>
              <dt>Structure type</dt><dd>{text(raw?.structure_type)}</dd>
              <dt>Structure style</dt><dd>{text(raw?.structure_style)}</dd>
              <dt>Parcel reports a structure</dt><dd>{yesNo(raw?.parcel_reports_structure)}</dd>
              <dt>Source generation</dt><dd>{text(evidence.parcel_generation)}</dd>
            </dl>
          </li>
          <li>
            <h3>Assessed building value — {raw?.assessment_signal ? vacancySignalLabels[raw.assessment_signal] : 'Signal not recorded'}</h3>
            {#if raw?.assessment_reason}<p>{vacancyReason(raw.assessment_reason)}</p>{/if}
            <dl>
              <dt>Latest AV building value</dt><dd>{buildingValue}</dd>
              <dt>Reported AV year</dt><dd>{text(raw?.reported_av_year)}</dd>
              <dt>Source as of</dt><dd>{date(evidence.assessment_source_as_of)}</dd>
              <dt>Retrieved</dt><dd>{date(evidence.assessment_retrieved_at)}</dd>
              <dt>Source generation</dt><dd>{text(evidence.assessment_generation)}</dd>
            </dl>
          </li>
          <li>
            <h3>Mapped structures — {raw?.structure_signal ? vacancySignalLabels[raw.structure_signal] : 'Signal not recorded'}</h3>
            {#if raw?.structure_reason}<p>{vacancyReason(raw.structure_reason)}</p>{/if}
            <dl>
              <dt>Overlapping footprint</dt><dd>{yesNo(raw?.overlapping_footprint)}</dd>
              <dt>Uncertain footprint</dt><dd>{yesNo(raw?.uncertain_footprint)}</dd>
              <dt>Source shape incomplete</dt><dd>{yesNo(raw?.source_shape_incomplete)}</dd>
              <dt>Mapped footprints</dt><dd>{evidence.footprint_count ?? 'Unknown'}</dd>
              <dt>Footprint area on parcel</dt><dd>{footprintArea}</dd>
              <dt>Source as of</dt><dd>{date(evidence.structure_source_as_of)}</dd>
              <dt>Retrieved</dt><dd>{date(evidence.structures_retrieved_at)}</dd>
              <dt>Source generation</dt><dd>{text(evidence.structure_generation)}</dd>
            </dl>
          </li>
        </ul>
      </details>
    {/if}
  {/if}
</section>
{/if}
{#if has('soil_acres') || has('soil_septic') || has('soil_dwelling_without') || has('soil_dwelling_with')}
<section class="evidence-group" aria-label="Soil screening">
  <h2>Soil screening</h2>{@render status(soil)}
  {#if soil.status === 'ready'}
    {#if !soil.data.available}<p>No published soil assessment.</p>
      {#if soil.data.reason}<details><summary>Assessment details</summary><p>{soil.data.reason.replaceAll('_', ' ')}</p></details>{/if}
    {:else}
      {#if soil.data.freshness.stale}<small>Soil data is out of date.</small>{/if}
      <dl>
        {#each ['soil_septic','soil_dwelling_without','soil_dwelling_with'] as field}
          {#if has(field as DetailField)}
            {@const use = soil.data.uses.find(item => item.use === soilUse(field as DetailField))}
            <dt>{field === 'soil_septic' ? 'Septic field rating' : field === 'soil_dwelling_without' ? 'Dwelling without basement rating' : 'Dwelling with basement rating'}</dt>
            <dd>{use ? use.rated.map(r => `${r.rating}: ${acres(r.area.acres)} acres`).join('; ') || 'No rated area' : 'No use-specific rating recorded'}
              {#if use && (use.unrated.acres > 0 || use.uncovered.acres > 0 || use.ambiguous.acres > 0)}<span class="warning"> · Coverage gap: unrated {acres(use.unrated.acres)}, uncovered {acres(use.uncovered.acres)}, ambiguous {acres(use.ambiguous.acres)} acres.</span>{/if}
            </dd>
          {/if}
        {/each}
      </dl>
      <details><summary>Soil sources and next checks</summary>
        <p>Calculated {date(soil.data.calculated_at)}. Confirm site conditions with the county health department.</p>
        {#if soil.data.freshness.reasons.length}<p>{soil.data.freshness.reasons.map(reason => reason.replaceAll('_', ' ')).join(', ')}</p>{/if}
        {#if has('soil_acres')}<p>Measured parcel polygon area {acres(soil.data.total_acres)} acres. This is not rated soil coverage or county parcel acreage.</p>{/if}
        {#each ['soil_septic','soil_dwelling_without','soil_dwelling_with'] as field}
          {#if has(field as DetailField)}
            {@const use = soil.data.uses.find(item => item.use === soilUse(field as DetailField))}
            {#if use}<p>{field.replaceAll('_',' ')}: {use.next_step}</p>
              {#each use.map_units ?? [] as unit}<p>Map unit {unit.map_unit_key} · USDA fetched {date(unit.interpretation.fetched_at)} · Survey saved {date(unit.interpretation.revision?.survey_saved_on)}</p>
                {#each unit.interpretation.components ?? [] as component}{#if component.reason || component.reason_name}<p>{component.name}: {text(component.reason_name)} · {text(component.reason)} (component reason, not located parcel acreage)</p>{/if}{/each}
              {/each}
            {/if}
          {/if}
        {/each}
      </details>
    {/if}
  {/if}
</section>
{/if}
{#if has('zoning_district') || has('zoning_jurisdiction') || has('zoning_unmapped')}
<section class="evidence-group" aria-label="Zoning">
  <h2>Zoning</h2>{@render status(zoning)}
  {#if zoning.status === 'ready'}
    {#if !zoning.data.available}<p>No published zoning assessment</p>{:else}
      <dl>
        {#if has('zoning_district')}<dt>Zoning district</dt><dd>{#each zoning.data.zones as zone}<div class="mapped-result">{text(zone.district_code)} ({acres(zone.area?.acres)} acres){zone.description ? ' · ' + zone.description : ''}{zone.case_reference ? ' · Case ' + zone.case_reference : ''}
{@render mapAction(selection('zoning', zoning.data.generation_id, zoning.data.geometry_fingerprint, [zone.source_id], `zoning ${text(zone.district_code)} · ${zone.jurisdiction}`, zone.layer_id), zoning.data.freshness.stale)}</div>{:else}No district recorded{/each}{#if zoning.data.zones.some(z => z.district_code === 'CITY')} · CITY is an unverified source code, not a verified district.{/if}</dd>{/if}
        {#if has('zoning_jurisdiction')}<dt>Jurisdiction</dt><dd>{#each zoning.data.jurisdictions as area}<div class="mapped-result">{text(area.name)}
{@render mapAction(selection('jurisdiction', zoning.data.generation_id, zoning.data.geometry_fingerprint, [area.source_id], `jurisdiction ${text(area.name)}`, area.layer_id), zoning.data.freshness.stale)}</div>{:else}Not recorded{/each}</dd>{/if}
        {#if has('zoning_unmapped')}<dt>Zoning coverage gap</dt><dd class:warning={zoning.data.unmapped_acres > 0}>{acres(zoning.data.unmapped_acres)} acres</dd>{/if}
      </dl>
      {#if zoning.data.freshness.stale}<small>Zoning data is out of date.</small>{/if}
      {#if has('zoning_district') || has('zoning_jurisdiction')}<small>Mapped zoning does not confirm permitted use.</small>{/if}
      <details><summary>Zoning sources</summary>
        {#if has('zoning_district') || has('zoning_jurisdiction')}
          {#if zoning.data.zones.some(z => z.jurisdiction === 'Union County')}<a href="https://www.unioncountync.gov/government/departments-f-p/planning-development/unified-development-ordinance" target="_blank" rel="noopener noreferrer">Union County official ordinance page</a> · <a href="https://ucnc-gis.maps.arcgis.com/apps/webappviewer/index.html?id=a1362cc333e04c79a176b1eb6feeddf0" target="_blank" rel="noopener noreferrer">County zoning map</a>.{/if}
          {#if zoning.data.zones.some(z => z.jurisdiction === 'Weddington')}<a href="https://www.townofweddington.com/unified-development-ordinance" target="_blank" rel="noopener noreferrer">Weddington ordinance and use table</a>.{/if}
          {#if !zoning.data.zones.some(z => z.jurisdiction === 'Union County' || z.jurisdiction === 'Weddington')}Official planning link for this mapped jurisdiction is not verified.{/if}
        {/if}
        <p>{freshness(zoning.data.freshness)}</p>
      </details>
    {/if}
  {/if}
</section>
{/if}
{#if has('road_distance') || has('road_name') || has('road_status')}
<section class="evidence-group" aria-label="Mapped roads">
  <h2>Mapped roads</h2>{@render status(roads)}
  {#if roads.status === 'ready'}
    {#if !roads.data.available}<p>No published road assessment</p>{:else}
      <dl>
        {#if has('road_name')}<dt>Nearest road name</dt><dd>{text(roads.data.ties[0]?.name ?? roads.data.ties[0]?.Name)}</dd>{/if}
        {#if has('road_distance')}<dt>Mapped road distance</dt><dd>{roads.data.distance_feet == null ? 'Distance not recorded' : roads.data.distance_feet.toFixed(0) + ' feet'}</dd>{/if}
      </dl>
      {#if roads.data.state === 'nearest'}{@render mapAction(selection('roads', roads.data.generation_id, roads.data.geometry_fingerprint, roads.data.ties.map(tie => tie.source_id), `nearest mapped road${roads.data.ties.length > 1 ? 's (tied)' : ''}: ${roads.data.ties.map(tie => text(tie.name ?? tie.Name)).join(', ')}`), roads.data.freshness.stale)}{/if}
{#if roads.data.freshness.stale}<small>Road data is out of date.</small>{/if}
      <small>A nearby road does not prove legal access.</small>
      <details><summary>Road status and source</summary>
        {#if has('road_status')}<p>Road status: {text(roads.data.ties[0]?.status ?? roads.data.ties[0]?.Status)}</p>{/if}
        {#if roads.data.ties.length > 1 && (has('road_name') || has('road_status'))}{#each roads.data.ties as tie}<p>{#if has('road_name')}{text(tie.name ?? tie.Name)}{/if}{#if has('road_name') && has('road_status')} · {/if}{#if has('road_status')}{text(tie.status ?? tie.Status)}{/if}</p>{/each}{/if}
        <p>{freshness(roads.data.freshness)}</p>
      </details>
    {/if}
  {/if}
</section>
{/if}
{#if has('flood_unknown') || has('floodway_acres') || has('flood_zones')}
<section class="evidence-group" aria-label="FEMA flood mapping">
  <h2>FEMA flood mapping</h2>{@render status(flood)}
  {#if flood.status === 'ready'}
    {#if releaseId && flood.data.release?.id !== releaseId}<p>FEMA data changed. Refresh map to compare releases.</p>
    {:else if flood.data.status !== 'available'}<p>{flood.data.status === 'no_release' ? 'No FEMA release stored' : 'Parcel geometry unavailable'}.</p>
    {:else}
      <dl>
        {#if has('flood_unknown') && flood.data.acres.unknown > 0}<dt>Unknown coverage acreage</dt><dd class="warning">{acres(flood.data.acres.unknown)} acres</dd>{/if}
        {#if has('floodway_acres') && flood.data.acres.floodway > 0}<dt>Mapped floodway acreage</dt><dd class="warning">{acres(flood.data.acres.floodway)} acres
{@render mapAction(selection('flood', flood.data.release?.id, flood.data.geometry_fingerprint, flood.data.zones.filter(zone => zone.subtype === 'FLOODWAY').flatMap(zone => zone.source_ids ?? []), 'regulatory floodway'))}</dd>{/if}
        {#if has('flood_zones')}<dt>Mapped flood zones</dt><dd>{#each flood.data.zones as zone}<div class="mapped-result">{zone.code || 'unknown'} {zone.subtype || 'subtype not recorded'}: {acres(zone.acres)} acres
{@render mapAction(selection('flood', flood.data.release?.id, flood.data.geometry_fingerprint, zone.source_ids ?? [], `flood ${zone.code || 'unknown'} · ${zone.subtype || 'subtype not recorded'}`))}</div>{:else}No mapped zone overlap{/each}</dd>{/if}
      </dl>
      <small>Blank areas or no mapped overlap do not mean there is no flood risk.</small>
      <details><summary>FEMA source and panels</summary>
        {#if has('flood_unknown') && flood.data.acres.unknown === 0}<p>Coverage gap: 0 acres.</p>{/if}
        {#if has('floodway_acres') && flood.data.acres.floodway === 0}<p>Mapped floodway: 0 acres.</p>{/if}
        {#if has('flood_zones')}<p>Zone X does not distinguish minimal hazard from 0.2% annual-chance area.</p>{#each flood.data.panels as panel}<p>Panel {panel.number} · Effective {date(panel.effective_date)}</p>{/each}{/if}
        <p>FEMA archive {date(flood.data.release?.issued_at)} · Zones may overlap.</p>
      </details>
    {/if}
  {/if}
</section>
{/if}
<style>
.vacancy-sources li { border-top: 1px solid var(--border); margin-top: 6px; padding-top: 6px; }
.vacancy-sources h3 { font-weight: 650; }
.mapped-result { margin-bottom: 8px; }
.evidence-map-action { display: block; margin: 4px 0 4px auto; max-width: 100%; }

  .warning { color: #f4aa59; }
  .evidence-group { border: 1px solid var(--border); border-radius: 6px; margin: 10px 0; padding: 8px; }
  section { border-bottom: 1px solid var(--border); padding: 8px 0; overflow-wrap: anywhere; }
  h2 { font-size: 14px; font-weight: 650; }
  dl { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 6px 8px; font-size: 12px; line-height: 1.5; }
  dt { color: var(--muted, #bbb); }
  dd { margin: 0; text-align: right; }
  p, small { font-size: 12px; line-height: 1.5; }
  details { font-size: 12px; }
</style>
