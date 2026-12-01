// Generated from spec/error-codes.json by `npm run spec:sync`. Do not edit.

/** The error codes Fusion Stack itself sends. An API can add its own, so `ApiError.code` stays a string. */
export type FusionStackErrorCode =
  | 'bad_request'
  | 'unauthenticated'
  | 'forbidden'
  | 'insufficient_scope'
  | 'not_found'
  | 'method_not_allowed'
  | 'conflict'
  | 'validation_failed'
  | 'rate_limited'
  | 'invalid_api_version'
  | 'api_version_retired'
  | 'api_version_brownout'
  | 'endpoint_unavailable_for_version'
  | 'invalid_include'
  | 'invalid_fieldset'
  | 'invalid_filter'
  | 'invalid_sort'
  | 'invalid_page'
  | 'invalid_idempotency_key'
  | 'idempotency_key_mismatch'
  | 'idempotency_in_progress'
  | 'http_error'
  | 'server_error'
  | 'service_unavailable';
