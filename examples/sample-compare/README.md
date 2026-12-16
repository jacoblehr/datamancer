# Customer comparison

This fixture compares a legacy customer export with its replacement. The recipe
builds `full_name` and converts `balance_cents` on the legacy side, then compares
those fields by mapping `customer_id` to `external_id`.

Expected findings: one match, one value discrepancy, one missing customer, and
one unexpected customer.
