## Run 1: no history

| Project | Shards | Naive longest shard | Timing longest shard | Saved |
|---|---|---|---|---|
| rails | 3 | 20.1s | 10.0s | 10.1s (50%) |
| timing-api | 2 | 5.1s | 5.0s | 0.0s (0%) |
| web | 3 | 15.8s | 13.8s | 2.1s (13%) |

Wall time per shard (test time from JUnit in parentheses):

**rails**

| Shard | naive files | naive wall | timing files | timing wall |
|---|---|---|---|---|
| 1 | 4 | 20.1s (19.0s) | 4 | 6.0s (5.0s) |
| 2 | 4 | 1.0s (0.0s) | 4 | 10.0s (9.0s) |
| 3 | 4 | 2.1s (1.0s) | 4 | 7.0s (6.0s) |

<details><summary>Files per shard</summary>

- naive shard 1: `spec/integration/csv_import_spec.rb`, `spec/integration/inventory_sync_spec.rb`, `spec/integration/report_export_spec.rb`, `spec/requests/health_spec.rb`
- naive shard 2: `spec/services/address_normalizer_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/email_validator_spec.rb`, `spec/services/invoice_calculator_spec.rb`
- naive shard 3: `spec/services/order_state_machine_spec.rb`, `spec/services/password_policy_spec.rb`, `spec/services/rate_limiter_spec.rb`, `spec/services/shipping_quote_spec.rb`
- timing shard 1: `spec/integration/csv_import_spec.rb`, `spec/requests/health_spec.rb`, `spec/services/email_validator_spec.rb`, `spec/services/password_policy_spec.rb`
- timing shard 2: `spec/integration/inventory_sync_spec.rb`, `spec/services/address_normalizer_spec.rb`, `spec/services/invoice_calculator_spec.rb`, `spec/services/rate_limiter_spec.rb`
- timing shard 3: `spec/integration/report_export_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/order_state_machine_spec.rb`, `spec/services/shipping_quote_spec.rb`

</details>

**timing-api**

| Shard | naive files | naive wall | timing files | timing wall |
|---|---|---|---|---|
| 1 | 2 | 5.1s (4.0s) | 2 | 1.0s (0.0s) |
| 2 | 2 | 1.0s (0.0s) | 2 | 5.0s (4.0s) |

<details><summary>Files per shard</summary>

- naive shard 1: `internal/api`, `internal/junit`
- naive shard 2: `internal/plan`, `internal/store`
- timing shard 1: `internal/api`, `internal/plan`
- timing shard 2: `internal/junit`, `internal/store`

</details>

**web**

| Shard | naive files | naive wall | timing files | timing wall |
|---|---|---|---|---|
| 1 | 4 | 8.1s (7.3s) | 4 | 1.6s (0.8s) |
| 2 | 4 | 1.3s (0.5s) | 4 | 13.8s (13.0s) |
| 3 | 4 | 15.8s (15.1s) | 4 | 9.8s (9.0s) |

<details><summary>Files per shard</summary>

- naive shard 1: `src/lib/cart.test.ts`, `src/lib/checkout-flow.test.ts`, `src/lib/currency.test.ts`, `src/lib/dates.test.ts`
- naive shard 2: `src/lib/duration.test.ts`, `src/lib/feature-flags.test.ts`, `src/lib/markdown.test.ts`, `src/lib/pagination.test.ts`
- naive shard 3: `src/lib/pdf-export.test.ts`, `src/lib/retry.test.ts`, `src/lib/search-index.test.ts`, `src/lib/slugify.test.ts`
- timing shard 1: `src/lib/cart.test.ts`, `src/lib/dates.test.ts`, `src/lib/markdown.test.ts`, `src/lib/retry.test.ts`
- timing shard 2: `src/lib/checkout-flow.test.ts`, `src/lib/duration.test.ts`, `src/lib/pagination.test.ts`, `src/lib/search-index.test.ts`
- timing shard 3: `src/lib/currency.test.ts`, `src/lib/feature-flags.test.ts`, `src/lib/pdf-export.test.ts`, `src/lib/slugify.test.ts`

</details>

