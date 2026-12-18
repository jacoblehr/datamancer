#!/usr/bin/env python3
"""Run a deterministic migration fixture through a built Datamancer CLI (Linux)."""

import argparse
import csv
import json
from pathlib import Path
import resource
import subprocess
import tempfile
from time import perf_counter

RECIPE = """version: workflow.v1
name: Synthetic migration rehearsal
inputs:
  - id: main
    name: Legacy
  - id: replacement
    name: Replacement
steps:
  - id: verify
    op: compare
    params:
      input: replacement
      keys: [{expected: customer_id, actual: external_id}]
      fields: [{expected: balance, actual: opening_balance, absolute: 0.05}]
"""


def write_fixture(root, size):
    for side in ('legacy', 'replacement'):
        with (root / f'{side}.csv').open('w', newline='') as source:
            writer = csv.writer(source)
            writer.writerow(('customer_id', 'balance') if side == 'legacy' else ('external_id', 'opening_balance'))
            for n in range(size):
                if side == 'replacement' and n in (3, 5):
                    continue
                amount = {1: '11.00', 2: '10.04'}.get(n, '10.00') if side == 'replacement' else '10.00'
                writer.writerow((f'C{n:07}', amount))
            if side == 'replacement':
                writer.writerows([('EXTRA', '10.00'), ('', '10.00'), ('DUPLICATE', '10.00'), ('DUPLICATE', '10.00')])


def run(binary, root, advisory=False):
    name = 'advisory' if advisory else 'gated'
    recipe = root / f'{name}.yaml'
    recipe.write_text(RECIPE + ('      fail_on: []\n' if advisory else ''))
    cmd = [str(binary), 'run', '--recipe', str(recipe), '--input', str(root / 'legacy.csv'),
           '--input', 'replacement=' + str(root / 'replacement.csv'), '--data-dir', str(root / name),
           '--out', str(root / f'{name}.csv'), '--report', str(root / f'{name}.html'), '--json']
    started = perf_counter()
    done = subprocess.run(cmd, capture_output=True, text=True)
    seconds = perf_counter() - started
    peak_rss = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss
    expected = 0 if advisory else 3
    if done.returncode != expected:
        raise RuntimeError(f'{name}: wanted exit {expected}, got {done.returncode}\n{done.stderr}\n{done.stdout}')
    try:
        summary = json.loads(done.stdout)
    except json.JSONDecodeError as error:
        raise RuntimeError(f'{name}: CLI did not return its JSON summary: {done.stdout}') from error
    disk = sum(path.stat().st_size for path in (root / name).rglob('*') if path.is_file())
    print(f'{name}: {seconds:.2f} s · max child RSS so far {peak_rss / 1024:.1f} MiB · retained state {disk / 1024**2:.1f} MiB')
    return summary


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--rows', type=int, default=100_000)
    args = parser.parse_args()
    if args.rows < 6:
        parser.error('--rows must be at least 6')
    with tempfile.TemporaryDirectory(prefix='datamancer-compare-') as tmp:
        root = Path(tmp)
        write_fixture(root, args.rows)
        summary = run(args.binary.resolve(), root)
        if (root / 'gated.csv').exists() or not (root / 'gated.html').stat().st_size:
            raise RuntimeError('Rejection must preserve the report, not publish the ordinary output')
        categories = {item['category']: item['count'] for item in summary['checkFailure']['triggers']}
        if categories != {'value_discrepancy': 1, 'missing': 2, 'unexpected': 1, 'duplicate_key': 2}:
            raise RuntimeError(f'Unexpected gate counts: {categories}')
        run(args.binary.resolve(), root, advisory=True)
        with (root / 'advisory.csv').open(newline='') as result:
            rows = list(csv.DictReader(result))
        discrepancies = {row['customer_id']: row['field_result'] for row in rows if row['category'] == 'value_discrepancy'}
        if discrepancies != {'C0000001': 'different', 'C0000002': 'tolerated'}:
            raise RuntimeError(f'Unexpected typed differences: {discrepancies}')
        print(f'Correctness checks passed ({args.rows:,} legacy records).')


if __name__ == '__main__':
    main()
