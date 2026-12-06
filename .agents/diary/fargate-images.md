# Fargate images

## Out-of-scope decision

The operator accepted disabled Chromium sandbox protection for the Fargate property-record image. Keep sandbox protection enabled by default outside that explicit configuration. Do not add Lambda, AgentCore Browser, or a separate browser service.

## Skipped refactor

Keep `landman schedule` available in the shared ingestion image. EventBridge will replace server scheduling for the intended deployment, but removing the command and changing running schedules are outside image packaging.

## Scope tangent

The ingestion executable still selects local artifact storage in several paths. Container packaging does not make temporary task storage persistent. Document this deployment limit; do not change source storage or schedules as part of image packaging.
