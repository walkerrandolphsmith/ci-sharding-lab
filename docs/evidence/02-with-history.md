## Run 2: planned from history

Projects: `rails`, `timing-api`, `web`. 4 shards per strategy.

| Strategy | Longest shard (wall) | Longest shard (tests) | Estimated longest |
|---|---|---|---|
| naive | 20.0s | 19.1s | 19.5s |
| timing | 13.3s | 12.0s | 12.9s |
| setup | 13.9s | 12.0s | 12.9s |

timing saved 6.7s (33%) on the longest shard against naive.

setup saved 6.1s (30%) on the longest shard against naive.

Wall time per shard, with test time from JUnit and measured setup (toolchain steps plus boot) in parentheses:

| Shard | naive files | naive wall (tests, setup) | timing files | timing wall (tests, setup) | setup files | setup wall (tests, setup) |
|---|---|---|---|---|---|---|
| 1 | 7 (rails 7) | 20.0s (19.1s, 0.6s) | 22 (rails 9, timing-api 3, web 10) | 13.3s (10.9s, 2.0s) | 19 (rails 9, web 10) | 12.5s (10.9s, 1.2s) |
| 2 | 7 (rails 5, timing-api 2) | 6.6s (5.0s, 1.2s) | 2 (rails 1, timing-api 1) | 13.2s (12.0s, 0.8s) | 5 (rails 1, timing-api 4) | 13.9s (12.0s, 1.5s) |
| 3 | 7 (timing-api 2, web 5) | 8.8s (7.3s, 1.1s) | 2 (rails 1, web 1) | 13.1s (12.0s, 0.7s) | 2 (rails 1, web 1) | 13.1s (12.0s, 0.7s) |
| 4 | 7 (web 7) | 16.5s (15.6s, 0.6s) | 2 (rails 1, web 1) | 13.1s (12.0s, 0.7s) | 2 (rails 1, web 1) | 13.1s (12.0s, 0.7s) |

<details><summary>Files per shard</summary>

- naive shard 1: rails: `spec/integration/csv_import_spec.rb`, `spec/integration/inventory_sync_spec.rb`, `spec/integration/report_export_spec.rb`, `spec/requests/health_spec.rb`, `spec/services/address_normalizer_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/email_validator_spec.rb`
- naive shard 2: rails: `spec/services/invoice_calculator_spec.rb`, `spec/services/order_state_machine_spec.rb`, `spec/services/password_policy_spec.rb`, `spec/services/rate_limiter_spec.rb`, `spec/services/shipping_quote_spec.rb`; timing-api: `internal/api`, `internal/junit`
- naive shard 3: timing-api: `internal/plan`, `internal/store`; web: `src/lib/cart.test.ts`, `src/lib/checkout-flow.test.ts`, `src/lib/currency.test.ts`, `src/lib/dates.test.ts`, `src/lib/duration.test.ts`
- naive shard 4: web: `src/lib/feature-flags.test.ts`, `src/lib/markdown.test.ts`, `src/lib/pagination.test.ts`, `src/lib/pdf-export.test.ts`, `src/lib/retry.test.ts`, `src/lib/search-index.test.ts`, `src/lib/slugify.test.ts`
- timing shard 1: rails: `spec/requests/health_spec.rb`, `spec/services/address_normalizer_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/email_validator_spec.rb`, `spec/services/invoice_calculator_spec.rb`, `spec/services/order_state_machine_spec.rb`, `spec/services/password_policy_spec.rb`, `spec/services/rate_limiter_spec.rb`, `spec/services/shipping_quote_spec.rb`; timing-api: `internal/api`, `internal/plan`, `internal/store`; web: `src/lib/cart.test.ts`, `src/lib/currency.test.ts`, `src/lib/dates.test.ts`, `src/lib/duration.test.ts`, `src/lib/feature-flags.test.ts`, `src/lib/markdown.test.ts`, `src/lib/pagination.test.ts`, `src/lib/pdf-export.test.ts`, `src/lib/retry.test.ts`, `src/lib/slugify.test.ts`
- timing shard 2: rails: `spec/integration/inventory_sync_spec.rb`; timing-api: `internal/junit`
- timing shard 3: rails: `spec/integration/csv_import_spec.rb`; web: `src/lib/checkout-flow.test.ts`
- timing shard 4: rails: `spec/integration/report_export_spec.rb`; web: `src/lib/search-index.test.ts`
- setup shard 1: rails: `spec/requests/health_spec.rb`, `spec/services/address_normalizer_spec.rb`, `spec/services/discount_rules_spec.rb`, `spec/services/email_validator_spec.rb`, `spec/services/invoice_calculator_spec.rb`, `spec/services/order_state_machine_spec.rb`, `spec/services/password_policy_spec.rb`, `spec/services/rate_limiter_spec.rb`, `spec/services/shipping_quote_spec.rb`; web: `src/lib/cart.test.ts`, `src/lib/currency.test.ts`, `src/lib/dates.test.ts`, `src/lib/duration.test.ts`, `src/lib/feature-flags.test.ts`, `src/lib/markdown.test.ts`, `src/lib/pagination.test.ts`, `src/lib/pdf-export.test.ts`, `src/lib/retry.test.ts`, `src/lib/slugify.test.ts`
- setup shard 2: rails: `spec/integration/inventory_sync_spec.rb`; timing-api: `internal/api`, `internal/junit`, `internal/plan`, `internal/store`
- setup shard 3: rails: `spec/integration/csv_import_spec.rb`; web: `src/lib/checkout-flow.test.ts`
- setup shard 4: rails: `spec/integration/report_export_spec.rb`; web: `src/lib/search-index.test.ts`

</details>

