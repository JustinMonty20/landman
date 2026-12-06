# Fargate images

## Out-of-scope decision

The operator accepted disabled Chromium sandbox protection for the Fargate property-record image. Keep sandbox protection enabled by default outside that explicit configuration. Do not add Lambda, AgentCore Browser, or a separate browser service.

## Scope tangent

The ingestion executable still selects local artifact storage in several paths. Container packaging does not make temporary task storage persistent. Document this deployment limit; do not change source storage or schedules as part of image packaging.
