# Frontend Surgical Pass — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the three confirmed bugs found during the surgical frontend audit.

**Architecture:** All changes are localised — no new abstractions, no cascading refactors. Each fix is a tiny, self-contained edit.

**Tech Stack:** TypeScript, React, Zustand

---

## Audit Summary

After reading every file in `src/ui/src/`, only three issues were confirmed as real bugs. All other findings from static analysis were false positives (the code already handled them correctly).

| # | File | Category | Description |
|---|------|----------|-------------|
| 1 | `src/ui/src/components/Layout.tsx` | memory-leak | `document.body.style.cursor`/`userSelect` set on drag start but not reset if component unmounts while dragging |
| 2 | `src/ui/src/views/WorkspaceView.tsx` | memory-leak | Same bug — cursor/userSelect not reset on unmount during sidebar drag |
| 3 | `src/ui/tsconfig.json` | dead-code/warning | `"baseUrl"` and `"@/*"` path alias defined but never used anywhere; `baseUrl` triggers a TS 7.0 deprecation warning in VS Code |

---

## File Map

| File | Change |
|------|--------|
| `src/ui/src/components/Layout.tsx` | Modify — add cursor/userSelect reset to useEffect cleanup |
| `src/ui/src/views/WorkspaceView.tsx` | Modify — add cursor/userSelect reset to useEffect cleanup |
| `src/ui/tsconfig.json` | Modify — remove `baseUrl` and `paths` |

---

## Task 1: Fix cursor leak in Layout.tsx

**Files:**
- Modify: `src/ui/src/components/Layout.tsx`

- [ ] **Step 1: Read current cleanup block**

The effect at ~line 112 currently reads:

```typescript
useEffect(() => {
  window.addEventListener('mousemove', onMouseMove)
  window.addEventListener('mouseup', onMouseUp)
  return () => {
    window.removeEventListener('mousemove', onMouseMove)
    window.removeEventListener('mouseup', onMouseUp)
  }
}, [onMouseMove, onMouseUp])
```

- [ ] **Step 2: Add reset to cleanup**

Change the return to:

```typescript
return () => {
  window.removeEventListener('mousemove', onMouseMove)
  window.removeEventListener('mouseup', onMouseUp)
  if (dragging.current) {
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    dragging.current = null
  }
}
```

- [ ] **Step 3: Run TypeScript check**

```bash
cd src/ui && npx tsc --noEmit
```

Expected: exit 0, no errors.

- [ ] **Step 4: Commit**

```bash
git add src/ui/src/components/Layout.tsx
git commit -m "fix: reset body cursor/userSelect when Layout unmounts during drag"
```

---

## Task 2: Fix cursor leak in WorkspaceView.tsx

**Files:**
- Modify: `src/ui/src/views/WorkspaceView.tsx`

- [ ] **Step 1: Read current cleanup block**

The effect at ~line 142 currently reads:

```typescript
useEffect(() => {
  window.addEventListener('mousemove', onSidebarMouseMove)
  window.addEventListener('mouseup', onSidebarMouseUp)
  return () => {
    window.removeEventListener('mousemove', onSidebarMouseMove)
    window.removeEventListener('mouseup', onSidebarMouseUp)
  }
}, [onSidebarMouseMove, onSidebarMouseUp])
```

- [ ] **Step 2: Add reset to cleanup**

Change the return to:

```typescript
return () => {
  window.removeEventListener('mousemove', onSidebarMouseMove)
  window.removeEventListener('mouseup', onSidebarMouseUp)
  if (dragging.current) {
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    dragging.current = false
  }
}
```

- [ ] **Step 3: Run TypeScript check**

```bash
cd src/ui && npx tsc --noEmit
```

Expected: exit 0, no errors.

- [ ] **Step 4: Commit**

```bash
git add src/ui/src/views/WorkspaceView.tsx
git commit -m "fix: reset body cursor/userSelect when WorkspaceView unmounts during sidebar drag"
```

---

## Task 3: Remove unused baseUrl and paths alias from tsconfig

**Files:**
- Modify: `src/ui/tsconfig.json`

- [ ] **Step 1: Confirm alias is unused**

```bash
grep -r "from '@/" src/ui/src/
```

Expected: no output (zero matches).

- [ ] **Step 2: Remove baseUrl and paths**

Remove lines:
```json
"baseUrl": ".",
"paths": {
  "@/*": ["src/*"]
},
```

The resulting `compilerOptions` should no longer contain `baseUrl` or `paths`.

- [ ] **Step 3: Run TypeScript check**

```bash
cd src/ui && npx tsc --noEmit
```

Expected: exit 0, no errors, and the VS Code deprecation squiggle on `tsconfig.json` is gone.

- [ ] **Step 4: Run tests**

```bash
cd src/ui && npm test
```

Expected: all 7 tests pass.

- [ ] **Step 5: Commit**

```bash
git add src/ui/tsconfig.json
git commit -m "chore: remove unused baseUrl/paths alias from tsconfig (silences TS 7.0 deprecation warning)"
```
