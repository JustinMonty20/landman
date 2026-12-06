# Fargate images

## Out-of-scope decision

The operator accepted disabled Chromium sandbox protection for the Fargate property-record image. Keep sandbox protection enabled by default outside that explicit configuration. Do not add Lambda, AgentCore Browser, or a separate browser service.

## Unrelated bug

The API still pins `go-jose/v4` at `v4.1.4`. The initial linked-worker scan reported `CVE-2026-116587` with a fix in `v4.1.6`. Removing API authentication imports removes this dependency from the property-record image, but it does not update the API. API exploitability and a separate dependency update remain outside this image task.

## Skipped refactor

Keep `landman schedule` available in the shared ingestion image. EventBridge will replace server scheduling for the intended deployment, but removing the command and changing running schedules are outside image packaging.

## Scope tangent

An additional host race check allowed an unintended DevNet request attempt. A fixture pause update ran before its settings row existed and affected no row; the request attempt ended in a timeout. The disposable database was removed. Correct the fixture, require an affected-row assertion, and use an internet-blocked network for all replacement checks. Do not treat this attempt as source-access evidence.

## Scope tangent

The ingestion executable still selects local artifact storage in several paths. Container packaging does not make temporary task storage persistent. Document this deployment limit; do not change source storage or schedules as part of image packaging.
