import { expect, test } from './fixtures'

test('run history pages from the last run shown and polls only the active run', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

  // One more page than the 50-run first page, so paging is exercised.
  const total = 52
  const runs = Array.from({ length: total }, (_, index) => ({
    id: `history-${total - index}`,
    workflowId: 'sample',
    status: index === 0 ? 'pending' : 'succeeded',
    phase: 'publish',
    inputFiles: {},
    metrics: { rowsIn: total - index, rowsOut: index === 1 ? 0 : total - index, duration: 0 },
    // Historical counts follow each run's executed steps, not today's workflow.
    stepMetrics: index === 1 || index === 2 ? [
      { stepId: 'cmp', name: 'Compare', op: 'compare', rowsIn: 51, rowsOut: 0 },
      ...(index === 2 ? [{ stepId: 'sort', name: 'Sort', op: 'sort', rowsIn: 50, rowsOut: 50 }] : []),
    ] : undefined,
    startedAt: new Date(Date.UTC(2026, 0, total - index)).toISOString(),
  }))
  const requests: string[] = []
  await page.exposeFunction('recordRunRequest', (path: string) => { requests.push(path) })
  await page.evaluate((runs) => {
    const bridge = window as unknown as {
      __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
      recordRunRequest: (path: string) => Promise<void>
    }
    const invoke = bridge.__datamancerBackend
    const activeRun = runs[0]
    bridge.__datamancerBackend = async (method, path, body) => {
      const { pathname, searchParams } = new URL(path, window.location.origin)
      if (method === 'GET' && /^\/workflows\/[^/]+\/runs$/.test(pathname) && !searchParams.has('status')) {
        await bridge.recordRunRequest(path)
        const before = searchParams.get('before')
        if (before !== null) runs.unshift({ ...activeRun, id: 'history-new' })
        const start = before === null ? Number(searchParams.get('offset')) : runs.findIndex((run) => run.id === before) + 1
        const limit = Number(searchParams.get('limit')) || runs.length
        return { ok: true, value: runs.slice(start, start + limit) }
      }
      if (method === 'GET' && pathname === `/runs/${activeRun.id}`) {
        await bridge.recordRunRequest(path)
        activeRun.status = 'succeeded'
        return { ok: true, value: activeRun }
      }
      return invoke(method, path, body)
    }
  }, runs)

  await page.getByRole('button', { name: 'Runs', exact: true }).click()
  const history = page.getByRole('region', { name: 'History', exact: true })
  await expect(history.getByRole('listitem')).toHaveCount(50)
  await expect(history.getByText('52 rows in → 52 out')).toBeVisible()
  await expect(history.getByText('51 rows in → 0 findings written')).toBeVisible()
  await expect(history.getByText('50 rows in → 50 out')).toBeVisible()
  await expect(history.getByRole('img', { name: /oldest to newest/ })).toHaveCount(0)
  // The oldest loaded run has nothing to compare with until older runs load.
  const oldestLoaded = history.getByRole('listitem').nth(49)
  await oldestLoaded.getByRole('button', { name: 'More run actions' }).click()
  await expect(oldestLoaded.getByRole('menuitem', { name: 'Compare with previous' })).toHaveCount(0)
  await oldestLoaded.getByRole('button', { name: 'More run actions' }).click()
  await history.getByRole('button', { name: /^Show older runs/ }).click()
  await expect(history.getByRole('listitem')).toHaveCount(52)
  await oldestLoaded.getByRole('button', { name: 'More run actions' }).click()
  await expect(oldestLoaded.getByRole('menuitem', { name: 'Compare with previous' })).toHaveCount(1)
  await expect(history.getByText('1 rows in → 1 out', { exact: true })).toBeVisible()
  await expect(history.getByRole('button', { name: /^Show older runs/ })).toHaveCount(0)
  expect(requests).toContain('/runs/history-52')
  const pageQueries = requests.filter((path) => path.startsWith('/workflows/')).map((path) => path.split('?')[1])
  expect(new Set(pageQueries)).toEqual(new Set(['limit=51', 'limit=51&before=history-3']))
})
