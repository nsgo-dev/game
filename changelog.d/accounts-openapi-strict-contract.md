### Fixed

- `pkg/online/accounts`: complete the OpenAPI 3.1 contract (`openapi.yaml` and `website/public/schemas/accounts-openapi.v1.yaml`) with strict `additionalProperties: false` response schemas, all `GET /admin/v1/accounts` search parameters, `AdminAccount` suspension fields, operator bearer/session security schemes and `401`/`403` error payloads, response headers, and full request/response/header drift tests (#2670).
