import { test } from 'node:test';
import strict from 'node:assert/strict';
const assert = {
  equal: (actual: unknown, expected: unknown): void => strict.equal(actual, expected),
  deepEqual: (actual: unknown, expected: unknown): void => strict.deepEqual(actual, expected),
  ok: (value: unknown): void => strict.ok(value)
};
import { EvidenceHighlight, evidencePath, sameEvidence, type EvidenceGeometry, type EvidenceSelection, type EvidenceState } from './evidenceHighlight';

const first: EvidenceSelection = { kind: 'zoning', layer: 190, parcelID: 'parcel-a', version: 'version-a', fingerprint: 'shape-a', ids: ['1'], description: 'District A' };
function geometry(selection: EvidenceSelection): EvidenceGeometry {
  const roles = selection.kind === 'roads' ? ['source'] : ['source', 'overlap'];
  return { type: 'FeatureCollection', parcel_id: selection.parcelID, version: selection.version, geometry_fingerprint: selection.fingerprint,
    features: [...selection.ids.flatMap(id => roles.map(role => ({ type: 'Feature' as const, geometry: { type: 'Polygon' as const, coordinates: [[[0, 0], [1, 0], [0, 1], [0, 0]]] }, properties: { role, kind: selection.kind, version: selection.version, source_id: id, layer_id: selection.layer } }))),
      { type: 'Feature', geometry: { type: 'Polygon', coordinates: [[[0, 0], [1, 0], [0, 1], [0, 0]]] }, properties: { role: 'parcel', kind: selection.kind, version: selection.version } }]
  };
}
function status(state: EvidenceState) { return state.status; }
function readySelection(state: EvidenceState) { strict.equal(state.status, 'ready'); return state.selection; }
function errorMessage(state: EvidenceState) { strict.equal(state.status, 'error'); return state.message; }
function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

test('highlight uses exact source identities and versions, not a point query', () => {
  const selected: EvidenceSelection = { ...first, kind: 'roads', layer: undefined, ids: ['7', '9'] };
  const url = new URL(evidencePath(selected), 'http://fixture.test');
  assert.equal(url.pathname, '/api/v1/parcels/parcel-a/evidence');
  assert.deepEqual([...url.searchParams.keys()], ['kind', 'version', 'geometry', 'feature', 'feature']);
  assert.deepEqual(url.searchParams.getAll('feature'), ['7', '9']);
  assert.equal(url.searchParams.get('version'), first.version);
  assert.equal(url.searchParams.get('geometry'), first.fingerprint);
  assert.ok(sameEvidence(selected, { ...selected, ids: ['9', '7'] }));
  assert.ok(!sameEvidence(selected, { ...selected, version: 'other' }));
});

test('late results and failures cannot restore a cleared selection or another parcel', async () => {
  const requests: { signal: AbortSignal; task: ReturnType<typeof deferred<EvidenceGeometry>> }[] = [];
  let state: EvidenceState = { status: 'idle' };
  const highlight = new EvidenceHighlight(value => state = value, (_path, signal) => {
    const task = deferred<EvidenceGeometry>(); requests.push({ signal, task }); return task.promise;
  });
  highlight.selectParcel(first.parcelID);
  const a = highlight.select(first);
  const second: EvidenceSelection = { ...first, parcelID: 'parcel-b', ids: ['2'] };
  highlight.selectParcel(second.parcelID);
  const b = highlight.select(second);
  requests[1].task.resolve(geometry(second)); await b;
  requests[0].task.resolve(geometry(first)); await a;
  assert.equal(requests[0].signal.aborted, true);
  assert.equal(status(state), 'ready');
  assert.equal(readySelection(state).parcelID, 'parcel-b');
  const c = highlight.select(second);
  highlight.clear();
  requests[2].task.reject(new Error('503')); await c;
  assert.equal(state.status, 'idle');
  const d = highlight.select(second);
  const e = highlight.select({ ...second, ids: ['3'] });
  requests[3].task.resolve(geometry(second)); await d;
  assert.equal(state.status, 'loading');
  highlight.clear();
  requests[4].task.resolve(geometry({ ...second, ids: ['3'] })); await e;
  assert.equal(state.status, 'idle');
});

test('source changes clear ready and pending highlights; hiding overlays preserves selection', async () => {
  let state: EvidenceState = { status: 'idle' };
  const pending = deferred<EvidenceGeometry>();
  const highlight = new EvidenceHighlight(value => state = value, () => pending.promise);
  highlight.selectParcel(first.parcelID);
  highlight.setVersions({ zoning: first.version });
  const reading = highlight.select(first);
  pending.resolve(geometry(first)); await reading;
  assert.equal(state.status, 'ready');
  highlight.setVersions({});
  assert.equal(state.status, 'ready');
  highlight.setVersions({ roads: 'unrelated-version' });
  assert.equal(state.status, 'ready');
  highlight.setVersions({ zoning: 'replacement' });
  assert.equal(state.status, 'error');
  await highlight.select(first);
  assert.equal(state.status, 'error');
  highlight.setVersions({ zoning: undefined });
  await highlight.select(first);
  assert.equal(state.status, 'ready');
  highlight.selectParcel('another');
  assert.equal(state.status, 'idle');

  const late = deferred<EvidenceGeometry>();
  const pendingHighlight = new EvidenceHighlight(value => state = value, () => late.promise);
  pendingHighlight.selectParcel(first.parcelID);
  const work = pendingHighlight.select(first);
  pendingHighlight.setVersions({ zoning: null });
  late.resolve(geometry(first)); await work;
  assert.equal(state.status, 'error');
});

test('wrong parcel, version, fingerprint, contributors, or roles cannot be displayed', async () => {
  for (const change of [
    (value: EvidenceGeometry) => { value.parcel_id = 'other'; },
    (value: EvidenceGeometry) => { value.version = 'other'; },
    (value: EvidenceGeometry) => { value.geometry_fingerprint = 'other'; },
    (value: EvidenceGeometry) => { value.features[0].properties!.source_id = 'other'; },
    (value: EvidenceGeometry) => { value.features[0].properties!.layer_id = 173; },
    (value: EvidenceGeometry) => { value.features[0].properties!.version = 'other'; },
    (value: EvidenceGeometry) => { value.features.pop(); },
    (value: EvidenceGeometry) => { value.features.push(value.features[0]); }
  ]) {
    let state: EvidenceState = { status: 'idle' };
    const invalid = geometry(first); change(invalid);
    const highlight = new EvidenceHighlight(value => state = value, async () => invalid);
    highlight.selectParcel(first.parcelID); await highlight.select(first);
    assert.equal(state.status, 'error');
  }
});

test('oversized selections show a display limit without making a request', async () => {
  let state: EvidenceState = { status: 'idle' };
  let requests = 0;
  const highlight = new EvidenceHighlight(value => state = value, async () => { requests++; return geometry(first); });
  highlight.selectParcel(first.parcelID);
  await highlight.select({ ...first, ids: Array.from({ length: 65 }, (_, i) => String(i + 1)) });
  assert.equal(state.status, 'error');
  assert.ok(errorMessage(state).includes('display limit'));
  assert.equal(requests, 0);
});

test('missing geometry, stale evidence, display limits, and failed reads explain the failure', async () => {
  for (const [code, message] of [['422', 'Stored geometry is unavailable'], ['409', 'Evidence changed or is stale'], ['413', 'display limit'], ['503', 'could not be loaded']]) {
    let state: EvidenceState = { status: 'idle' };
    const highlight = new EvidenceHighlight(value => state = value, async () => { throw new Error(code); });
    highlight.selectParcel(first.parcelID); await highlight.select(first);
    assert.equal(state.status, 'error');
    assert.ok(errorMessage(state).includes(message));
    highlight.clear(); assert.equal(state.status, 'idle');
  }
});
