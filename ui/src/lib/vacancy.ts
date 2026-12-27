export const vacancyLabels = { high: 'High', medium: 'Medium', low: 'Low', unknown: 'Unknown' } as const;
export type VacancyTier = keyof typeof vacancyLabels;

export function vacancyLabel(tier: VacancyTier | null | undefined) {
  return tier == null ? vacancyLabels.unknown : vacancyLabels[tier] ?? vacancyLabels.unknown;
}

export const vacancySignalLabels = { supports: 'Supports vacancy', opposes: 'Opposes vacancy', unused: 'Not used' } as const;
type VacancySignal = keyof typeof vacancySignalLabels;

type VacancyFacts = {
  year_built: number | null;
  sqft: number | null;
  structure_type: string | null;
  structure_style: string | null;
  parcel_reports_structure: boolean | null;
  building_value: number | null;
  reported_av_year: number | null;
  overlapping_footprint: boolean | null;
  uncertain_footprint: boolean | null;
  source_shape_incomplete: boolean | null;
  parcel_signal: VacancySignal;
  parcel_reason: string;
  assessment_signal: VacancySignal;
  assessment_reason: string;
  structure_signal: VacancySignal;
  structure_reason: string;
};

export type VacancyEvidence = {
  tier: VacancyTier;
  available: boolean;
  reason: string;
  dwelling_reported?: boolean | null;
  footprint_count?: number | null;
  footprint_area_sqft?: number | null;
  facts?: VacancyFacts | null;
  parcel_generation?: string | null;
  structure_generation?: string | null;
  assessment_generation?: string | null;
  structure_source_as_of?: string | null;
  assessment_source_as_of?: string | null;
  structures_retrieved_at?: string | null;
  assessment_retrieved_at?: string | null;
};
