import type { FeatureCollection } from 'geojson';
import { readMapData } from './flood';

export const evidenceFeatureLimit = 64;

type SelectionBase = { parcelID: string; version: string; fingerprint: string; ids: string[]; description: string };
export type EvidenceSelection = SelectionBase & (
  | { kind: 'zoning' | 'jurisdiction'; layer: number }
  | { kind: 'roads' | 'flood'; layer?: never }
);
export type EvidenceGeometry = FeatureCollection & { parcel_id: string; version: string; geometry_fingerprint: string };
export type EvidenceState =
  | { status: 'idle' }
  | { status: 'loading'; selection: EvidenceSelection }
  | { status: 'ready'; selection: EvidenceSelection; data: EvidenceGeometry }
  | { status: 'error'; selection: EvidenceSelection; message: string };
export type EvidenceVersions = Partial<Record<'zoning' | 'roads' | 'flood', string | null>>;
type ReadEvidence = (path: string, signal: AbortSignal) => Promise<EvidenceGeometry>;

export function sameEvidence(a: EvidenceSelection | undefined, b: EvidenceSelection): boolean {
  if (!a || a.parcelID !== b.parcelID || a.kind !== b.kind || a.layer !== b.layer || a.version !== b.version ||
      a.fingerprint !== b.fingerprint || a.ids.length !== b.ids.length) return false;
  const otherIDs = new Set(b.ids);
  return a.ids.every(id => otherIDs.has(id));
}

export function evidencePath(selection: EvidenceSelection): string {
  const params = new URLSearchParams({ kind: selection.kind, version: selection.version, geometry: selection.fingerprint });
  if (selection.layer !== undefined) params.set('layer', String(selection.layer));
  for (const id of selection.ids) params.append('feature', id);
  return `/api/v1/parcels/${encodeURIComponent(selection.parcelID)}/evidence?${params}`;
}

function matchesResponse(data: EvidenceGeometry, selected: EvidenceSelection): boolean {
  if (data.parcel_id !== selected.parcelID || data.version !== selected.version || data.geometry_fingerprint !== selected.fingerprint ||
      data.type !== 'FeatureCollection' || !Array.isArray(data.features)) return false;
  const expectedRoles = selected.kind === 'roads' ? ['source'] : ['source', 'overlap'];
  const expected = new Set(['parcel', ...selected.ids.flatMap(id => expectedRoles.map(role => `${role}:${id}`))]);
  for (const feature of data.features) {
    const p = feature.properties;
    if (!p || p.kind !== selected.kind || p.version !== selected.version || !feature.geometry) return false;
    if (p.role !== 'parcel' && selected.layer !== undefined && p.layer_id !== selected.layer) return false;
    const key = p.role === 'parcel' ? 'parcel' : `${p.role}:${p.source_id}`;
    if (!expected.delete(key)) return false;
  }
  return expected.size === 0;
}

const changedMessage = 'Evidence versions differ. Select current evidence.';
function failureMessage(error: unknown): string {
  switch (error instanceof Error ? error.message : '') {
    case '409': return 'Evidence changed or is stale. Select current evidence.';
    case '413': return 'Evidence geometry exceeds the map display limit.';
    case '422': return 'Stored geometry is unavailable for this evidence.';
    case changedMessage: return changedMessage;
    default: return 'Evidence geometry could not be loaded. Select the result to retry.';
  }
}

// Owns the selected parcel and request lifetime. Late reads cannot restore a cleared selection.
export class EvidenceHighlight {
  private parcelID = '';
  private request = 0;
  private task?: AbortController;
  private versions: EvidenceVersions = {};
  private state: EvidenceState = { status: 'idle' };

  constructor(private publish: (state: EvidenceState) => void, private read: ReadEvidence = readMapData<EvidenceGeometry>) {}

  private set(state: EvidenceState) { this.state = state; this.publish(state); }

  clear() {
    this.request++;
    this.task?.abort();
    this.task = undefined;
    this.set({ status: 'idle' });
  }

  selectParcel(id: string) {
    if (id === this.parcelID) return;
    this.parcelID = id;
    this.clear();
  }

  setVersions(versions: EvidenceVersions) {
    this.versions = versions;
    if (this.state.status !== 'idle' && !this.compatible(this.state.selection)) {
      const selection = this.state.selection;
      this.clear();
      this.set({ status: 'error', selection, message: changedMessage });
    }
  }

  private compatible(selected: EvidenceSelection): boolean {
    const group = selected.kind === 'jurisdiction' ? 'zoning' : selected.kind;
    return this.versions[group] === undefined || this.versions[group] === selected.version;
  }

  async select(selection: EvidenceSelection): Promise<void> {
    if (selection.parcelID !== this.parcelID) return;
    this.clear();
    if (selection.ids.length > evidenceFeatureLimit) {
      this.set({ status: 'error', selection, message: 'Evidence geometry exceeds the map display limit.' });
      return;
    }
    if (!this.compatible(selection)) {
      this.set({ status: 'error', selection, message: changedMessage });
      return;
    }
    const task = new AbortController();
    this.task = task;
    const request = ++this.request;
    const owns = () => request === this.request && this.parcelID === selection.parcelID && !task.signal.aborted;
    this.set({ status: 'loading', selection });
    try {
      const data = await this.read(evidencePath(selection), task.signal);
      if (!owns()) return;
      if (!this.compatible(selection) || !matchesResponse(data, selection)) throw new Error(changedMessage);
      this.set({ status: 'ready', selection, data });
    } catch (error) {
      if (owns()) this.set({ status: 'error', selection, message: failureMessage(error) });
    }
  }
}
