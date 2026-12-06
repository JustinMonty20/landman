#!/usr/bin/env bash
# Scan local images. Download scanner data, but do not publish image data.
set -Eeuo pipefail
cd "$(dirname "$0")/../.."
evidence="$PWD/artifacts/verify/fargate-images"
mkdir -p "$evidence"
docker=${DOCKER:-docker}
scanner='aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36'
scan=("$docker" run --rm -v "$evidence:/evidence" -v landman-fargate-trivy-cache:/root/.cache/trivy "$scanner")
"${scan[@]}" --version > "$evidence/scanner-version.txt"
for image in ingestion property-records; do
  "$docker" image inspect "landman-$image:fargate-local" > "$evidence/$image-scanned-image.json"
  "$docker" save -o "$evidence/$image-final.tar" "landman-$image:fargate-local"
  "${scan[@]}" image --input "/evidence/$image-final.tar" --scanners vuln,secret --format json --output "/evidence/$image-final-scan.json"
  "${scan[@]}" image --input "/evidence/$image-final.tar" --format cyclonedx --output "/evidence/$image-sbom.json"
done
"$docker" run --rm -v "$PWD:/repo:ro" -v "$evidence:/evidence" "$scanner" fs --scanners secret --skip-dirs /repo/artifacts --format json --output /evidence/source-secret-scan.json /repo
python3 - "$evidence" <<'PY'
import collections
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
failed = False
summary = {}
for name in ('ingestion-final-scan', 'property-records-final-scan', 'source-secret-scan'):
    data = json.loads((root / (name + '.json')).read_text())
    vulnerabilities = [v for r in data.get('Results', []) for v in r.get('Vulnerabilities', [])]
    secrets = [s for r in data.get('Results', []) for s in r.get('Secrets', [])]
    counts = collections.Counter(v['Severity'] for v in vulnerabilities)
    summary[name] = {'vulnerabilities': dict(counts), 'secrets': len(secrets)}
    failed |= bool(secrets or counts['HIGH'] or counts['CRITICAL'])
(root / 'scan-summary.json').write_text(json.dumps(summary, indent=2) + '\n')
print(json.dumps(summary, indent=2))
sys.exit(1 if failed else 0)
PY
