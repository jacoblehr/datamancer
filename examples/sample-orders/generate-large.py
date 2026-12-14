#!/usr/bin/env python3
"""Stream a synthetic, deliberately messy monthly-orders CSV."""

import argparse
import csv
from pathlib import Path

HEADER = ("order_id", "order_date", "customer", "email", "region", "sku", "qty", "amount", "status")
PRODUCTS = (("SKU-100", 950), ("SKU-101", 1400), ("SKU-102", 2200),
            ("SKU-200", 3500), ("SKU-201", 1999), ("SKU-300", 12000))
REGIONS = ("N", "north", "NORTH", "S", "south", "E", "east", "W", "west ")
LABELS = ('Café, synthetic', 'Example "Retail"', 'Synthetic Office', 'Demo Supplies')


def make_order(i):
    customer_id = (i * 37) % 50_000
    name = f"{LABELS[customer_id % len(LABELS)]} {customer_id:05d}"
    email = f"ORDERS+{customer_id:05d}@EXAMPLE.TEST"
    if i % 25 == 0:
        email = f"orders{customer_id:05d}.invalid"  # no @
    if i % 7 == 0:
        name, email = f"  {name} ", f" {email}  "

    day = 1 + (i * 13) % 28
    date = (f"2025-01-{day:02d}", f"Jan {day}, 2025", f"2025/01/{day:02d}")[i % 3]
    sku, unit_cents = PRODUCTS[i % len(PRODUCTS)]
    qty = 1 + i % 30
    dollars, cents = divmod(unit_cents * qty, 100)
    amount = (f"${dollars:,}.{cents:02d}", f"$ {dollars:,}.{cents:02d}",
              f"{dollars:,}.{cents:02d} USD")[i % 3]
    status = "test" if i % 50 == 0 else ("shipped" if i % 5 == 0 else "paid")
    return (f"ORD-{i:09d}", date, name, email, REGIONS[i % len(REGIONS)], sku, qty, amount, status)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="new CSV path (must not exist)")
    parser.add_argument("--rows", type=int, default=1_000_000, help="data rows, excluding the header (default: 1000000)")
    args = parser.parse_args()
    if args.rows < 1:
        parser.error("--rows must be positive")

    try:
        with args.output.open("x", encoding="utf-8", newline="") as stream:
            writer = csv.writer(stream, lineterminator="\n")
            writer.writerow(HEADER)
            for i in range(1, args.rows + 1):
                # Every 100th row repeats the preceding order.
                writer.writerow(make_order(i - 1 if i % 100 == 0 else i))
    except OSError as err:
        parser.exit(1, f"{parser.prog}: {err}\n")
    print(f"Wrote {args.rows:,} data rows to {args.output}")


if __name__ == "__main__":
    main()
