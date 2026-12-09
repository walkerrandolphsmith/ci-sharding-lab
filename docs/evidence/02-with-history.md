## Run 2: planned from history

| Project | Shards | Naive longest shard | Timing longest shard | Saved |
|---|---|---|---|---|
| rails | 3 | 20.0s | 9.0s | 11.0s (55%) |
| timing-api | 2 | 5.0s | 4.7s | 0.3s (7%) |
| web | 3 | 15.8s | 9.6s | 6.2s (39%) |

Wall time per shard (test time from JUnit in parentheses):

**rails**

| Shard | naive files | naive wall | timing files | timing wall |
|---|---|---|---|---|
| 1 | 4 | 20.0s (19.0s) | 1 | 9.0s (8.0s) |
| 2 | 4 | 1.0s (0.0s) | 2 | 7.0s (6.0s) |
| 3 | 4 | 2.0s (1.0s) | 9 | 7.0s (6.0s) |

<details><summary>Files per shard</summary>

- naive shard 1: `spec/integration/csv_import_spec.rb`, `spec/integration/inventory_sync_spec.rb`, `spec/integration/report_export_spec.rb`, `spec/requests/health_spec.rb`
- naive shard 2: `spec/services/address_normalizer_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/email_validator_spec.rb`, `spec/services/invoice_calculator_spec.rb`
- naive shard 3: `spec/services/order_state_machine_spec.rb`, `spec/services/password_policy_spec.rb`, `spec/services/rate_limiter_spec.rb`, `spec/services/shipping_quote_spec.rb`
- timing shard 1: `spec/integration/inventory_sync_spec.rb`
- timing shard 2: `spec/integration/report_export_spec.rb`, `spec/requests/health_spec.rb`
- timing shard 3: `spec/integration/csv_import_spec.rb`, `spec/services/address_normalizer_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/email_validator_spec.rb`, `spec/services/invoice_calculator_spec.rb`, `spec/services/order_state_machine_spec.rb`, `spec/services/password_policy_spec.rb`, `spec/services/rate_limiter_spec.rb`, `spec/services/shipping_quote_spec.rb`

</details>

**timing-api**

| Shard | naive files | naive wall | timing files | timing wall |
|---|---|---|---|---|
| 1 | 2 | 5.0s (4.0s) | 1 | 4.7s (4.0s) |
| 2 | 2 | 1.0s (0.0s) | 3 | 1.3s (0.0s) |

<details><summary>Files per shard</summary>

- naive shard 1: `internal/api`, `internal/junit`
- naive shard 2: `internal/plan`, `internal/store`
- timing shard 1: `internal/junit`
- timing shard 2: `internal/api`, `internal/plan`, `internal/store`

</details>

**web**

| Shard | naive files | naive wall | timing files | timing wall |
|---|---|---|---|---|
| 1 | 4 | 8.1s (7.3s) | 1 | 9.6s (9.0s) |
| 2 | 4 | 1.2s (0.5s) | 1 | 7.6s (7.0s) |
| 3 | 4 | 15.8s (15.0s) | 10 | 8.0s (6.9s) |

<details><summary>Files per shard</summary>

- naive shard 1: `src/lib/cart.test.ts`, `src/lib/checkout-flow.test.ts`, `src/lib/currency.test.ts`, `src/lib/dates.test.ts`
- naive shard 2: `src/lib/duration.test.ts`, `src/lib/feature-flags.test.ts`, `src/lib/markdown.test.ts`, `src/lib/pagination.test.ts`
- naive shard 3: `src/lib/pdf-export.test.ts`, `src/lib/retry.test.ts`, `src/lib/search-index.test.ts`, `src/lib/slugify.test.ts`
- timing shard 1: `src/lib/pdf-export.test.ts`
- timing shard 2: `src/lib/checkout-flow.test.ts`
- timing shard 3: `src/lib/cart.test.ts`, `src/lib/currency.test.ts`, `src/lib/dates.test.ts`, `src/lib/duration.test.ts`, `src/lib/feature-flags.test.ts`, `src/lib/markdown.test.ts`, `src/lib/pagination.test.ts`, `src/lib/retry.test.ts`, `src/lib/search-index.test.ts`, `src/lib/slugify.test.ts`

</details>

