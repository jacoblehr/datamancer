#!/usr/bin/env python3
"""Phase 22 Step 0: can a model generate a usable recipe from an issue scan?

For each sample project, asks each configured provider to write a full
workflow.v1 recipe given ONLY what the assistant would be allowed to send by
default: the file's profile (no cell values), the step catalog and expression
language, the deterministic draft from `refinery-backend generate`, and a
one-line goal. A reply that fails `validate` gets ONE retry with the errors.
The accepted recipe is then run through `preview` on the real file.

It reports, per sample and provider:
  valid      passes `validate` (after at most one retry)
  preview    `preview` exits 0 on the sample file
  recall     share of the hand-written recipe's (op, column) pairs the draft covers
  extra      steps whose (op, column) is not in the hand-written recipe
and the same for the deterministic baseline, so a model has to beat "no model".

Uses only the repository's synthetic sample data. Each CLI call spends a little
subscription quota. Usage: scripts/step0-generate-eval.py [claude] [codex] [baseline]
"""
import json
import os
import re
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SAMPLES = [
    ("contacts", "examples/sample-contacts/contacts-2025-q1.csv", "examples/sample-contacts/contacts.recipe.yaml",
     "Clean this contact list so names and emails are usable."),
    ("orders", "examples/sample-orders/orders-2025-01.csv", "examples/sample-orders/monthly-orders.recipe.yaml",
     "Clean this monthly orders export so it is ready for reporting."),
    ("inventory", "examples/sample-inventory/stock-2025-05.csv", "examples/sample-inventory/reorder.recipe.yaml",
     "Clean this stock export and keep only items that need reordering."),
    ("reconciliation", "examples/sample-reconciliation/statement-2025-01.csv", "examples/sample-reconciliation/reconciliation.recipe.yaml",
     "Clean this bank statement so it can be matched against a ledger."),
]
TIMEOUT = 420


def run(cmd, **kw):
    return subprocess.run(cmd, capture_output=True, text=True, cwd=ROOT, **kw)


def pairs(recipe_text):
    """(op, column) pairs of a recipe's steps; multi-column steps expand."""
    out = set()
    steps = re.split(r"\n\s*-\s+(?=id:|\{)", recipe_text)
    for block in steps[1:]:
        op = re.search(r"\bop:\s*([a-z_]+)", block)
        if not op:
            continue
        cols = re.findall(r"\bcolumn:\s*([^\s,}]+)", block)
        cols += [c.strip(" '\"") for m in re.findall(r"\bcolumns:\s*\[([^\]]*)\]", block) for c in m.split(",") if c.strip()]
        for c in cols or [""]:
            out.add((op.group(1), c.strip("'\"")))
    return out


def ask(provider, prompt):
    with tempfile.TemporaryDirectory() as scratch:
        if provider == "claude":
            cmd = ["claude", "-p", "--tools", "", "--permission-mode", "dontAsk", "--no-session-persistence", "--output-format", "text"]
            res = subprocess.run(cmd, input=prompt, capture_output=True, text=True, cwd=scratch, timeout=TIMEOUT)
            return res.stdout
        out = os.path.join(scratch, "reply.txt")
        cmd = ["codex", "exec", "--sandbox", "read-only", "--ephemeral", "--skip-git-repo-check", "--color", "never", "-o", out, "-"]
        subprocess.run(cmd, input=prompt, capture_output=True, text=True, cwd=scratch, timeout=TIMEOUT)
        return open(out).read() if os.path.exists(out) else ""


def extract_yaml(reply):
    text = reply.strip()
    fence = re.search(r"```(?:ya?ml)?\n(.*?)```", text, re.S)
    if fence:
        return fence.group(1).strip() + "\n"
    start = text.find("version:")
    return (text[start:] if start >= 0 else text) + "\n"


def validate(rb, path):
    res = run([rb, "validate", "--recipe", path, "--json"])
    try:
        return json.loads(res.stdout)
    except json.JSONDecodeError:
        return {"valid": False, "errors": [{"message": (res.stderr or "no output")[:200]}], "warnings": []}


def preview(rb, recipe_path, input_path):
    res = run([rb, "preview", "--recipe", recipe_path, "--input", input_path, "--limit", "1"])
    try:
        data = json.loads(res.stdout)
    except json.JSONDecodeError:
        return False, "unparseable preview output"
    return res.returncode == 0 and data.get("ok", False), data.get("error", "")


def score(rb, name, recipe_text, input_path, hand_pairs, workdir):
    path = os.path.join(workdir, f"{name}.yaml")
    open(path, "w").write(recipe_text)
    report = validate(rb, path)
    row = {"valid": report["valid"], "preview": False, "recall": None, "extra": None, "note": ""}
    if not report["valid"]:
        row["note"] = "; ".join(e["message"] for e in report["errors"][:2])
        return row
    row["preview"], row["note"] = preview(rb, path, input_path)
    got = pairs(recipe_text)
    row["recall"] = round(len(hand_pairs & got) / len(hand_pairs), 2) if hand_pairs else None
    row["extra"] = len(got - hand_pairs)
    return row


def main():
    providers = sys.argv[1:] or ["baseline", "claude", "codex"]
    work = tempfile.mkdtemp(prefix="refinery-gen-eval-")
    rb = os.path.join(work, "rb")
    subprocess.run(["go", "build", "-o", rb, "./src/backend"], cwd=ROOT, check=True)
    catalog = run([rb, "steps", "--json"]).stdout
    results = []
    for sample, input_rel, hand_rel, goal in SAMPLES:
        input_path = os.path.join(ROOT, input_rel)
        hand = pairs(open(os.path.join(ROOT, hand_rel)).read())
        profile = run([rb, "inspect", "--input", input_path]).stdout
        baseline = run([rb, "generate", "--input", input_path]).stdout
        prompt = f"""You write data-cleaning recipes for Refinery (format workflow.v1, YAML).
Reply with ONLY the complete recipe YAML, no prose and no code fences.

Rules: use only operations from the catalog. For any derived or filter_rows step write lang: sql and a SQL
expression using only the functions the catalog lists (text in single quotes, = tests equality). Declare an
input with id main; every step needs a unique id and type: transform.
Do not invent columns: use only the columns in the profile.

Goal: {goal}

Profile of the input file (no cell values):
{profile}

Step catalog and expression language:
{catalog}

A deterministic starting draft built from the same scan (improve it for the goal; keep what is right):
{baseline}"""
        for provider in providers:
            row = {"sample": sample, "provider": provider, "retried": False}
            if provider == "baseline":
                row.update(score(rb, f"{sample}-baseline", baseline, input_path, hand, work))
            else:
                try:
                    recipe = extract_yaml(ask(provider, prompt))
                    open(os.path.join(work, "tmp.yaml"), "w").write(recipe)
                    report = validate(rb, os.path.join(work, "tmp.yaml"))
                    if not report["valid"]:
                        errors = "\n".join(f"- {e.get('step', 'recipe')}: {e['message']}" for e in report["errors"][:8])
                        retry = prompt + f"\n\nYour previous reply was:\n{recipe}\nIt failed validation:\n{errors}\nReply with the corrected recipe YAML only."
                        recipe = extract_yaml(ask(provider, retry))
                        row["retried"] = True
                    row.update(score(rb, f"{sample}-{provider}", recipe, input_path, hand, work))
                except subprocess.TimeoutExpired:
                    row.update({"valid": False, "preview": False, "recall": None, "extra": None, "note": "timeout"})
            results.append(row)
            print(json.dumps(row), flush=True)
            if row.get("note"):
                print("   note:", row["note"][:300], flush=True)
    print("\n%-15s %-9s %-6s %-8s %-7s %-6s %s" % ("sample", "provider", "valid", "preview", "recall", "extra", "retried/note"))
    for r in results:
        print("%-15s %-9s %-6s %-8s %-7s %-6s %s" % (r["sample"], r["provider"], r["valid"], r["preview"], r["recall"], r["extra"], ("retry; " if r["retried"] else "") + r["note"][:70]))
    print("\nartifacts:", work)


if __name__ == "__main__":
    main()
