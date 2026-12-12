import { createServer, type IncomingMessage } from 'node:http'
import type { AddressInfo } from 'node:net'
import { expect, test } from './fixtures'

const refined = `version: workflow.v1
name: refined
inputs:
  - id: main
steps:
  - {id: upper-region, type: transform, name: Upper region, op: uppercase, column: region}
`

// Refining a draft with a model, end to end: set up a provider, review exactly
// what will be sent, send it, and add a step the model proposed. The "model" is
// a local OpenAI-compatible server, so nothing leaves the machine.
test('refine with AI: set up, review the prompt, send, add', async ({ page, backend }) => {
  void backend
  const bodies: string[] = []
  const model = createServer((req: IncomingMessage, res) => {
    let body = ''
    req.on('data', (chunk) => { body += chunk })
    req.on('end', () => {
      bodies.push(body)
      res.setHeader('Content-Type', 'application/json')
      res.end(JSON.stringify({ choices: [{ message: { content: refined } }] }))
    })
  })
  await new Promise<void>((resolve) => model.listen(0, '127.0.0.1', resolve))
  const port = (model.address() as AddressInfo).port
  try {
    await page.goto('/')
    await page.getByRole('button', { name: 'Open sample' }).first().click()
    await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
    await page.getByRole('button', { name: 'Draft from scan' }).click()
    const draft = page.getByRole('dialog', { name: 'Draft from scan' })

    // Off until set up: no goal box, nothing to send.
    await expect(draft.getByRole('button', { name: 'Review what will be sent' })).toHaveCount(0)
    await draft.getByRole('button', { name: 'Set up…' }).click()
    const settings = page.getByRole('dialog', { name: 'AI assistant' })
    await settings.getByLabel('Provider').selectOption('openai')
    await settings.getByLabel(/^Model/).fill('test-model')
    await settings.getByLabel(/^Server address/).fill(`http://127.0.0.1:${port}/v1`)
    await settings.getByRole('button', { name: 'Save' }).click()
    await expect(settings.getByText('Saved.')).toBeVisible()
    await settings.getByRole('button', { name: 'Test connection' }).click()
    await expect(settings.getByText(/^Connected to openai/)).toBeVisible()
    await settings.getByRole('button', { name: 'Close' }).click()
    expect(bodies).toHaveLength(1) // the connection test: one fixed message, no dataset data
    expect(bodies[0]).not.toContain('Profile of the input file')

    // Review first: nothing is sent until "Send and refine".
    await draft.getByLabel(/What is this data for/).fill('Normalise regions for reporting')
    await draft.getByRole('button', { name: 'Review what will be sent' }).click()
    const sending = draft.getByLabel('What will be sent')
    await expect(sending.getByText(/This server is on this computer/)).toBeVisible()
    await expect(sending.getByText(/No cell values/)).toBeVisible()
    await sending.getByText('Show the exact text').click()
    const shown = (await sending.locator('pre').textContent()) ?? ''
    expect(shown).toContain('Goal: Normalise regions for reporting')
    expect(shown).not.toMatch(/@example\./) // no cell values in what the user is shown
    expect(bodies).toHaveLength(1)
    await page.screenshot({ path: 'test-results/assist-1-review.png' })

    await sending.getByRole('button', { name: 'Send and refine' }).click()
    await expect(draft.getByText(/^Refined by openai/)).toBeVisible({ timeout: 30_000 })
    expect(bodies).toHaveLength(2)
    const sent = JSON.parse(bodies[1]) as { messages: { content: string }[] }
    expect(sent.messages.map((m) => m.content).join('\n')).toContain(shown.trim().split('\n')[0].slice(0, 20))
    expect(bodies[1]).not.toMatch(/@example\./) // and none were sent

    // The model's step is listed, previewed, and added like any other.
    await expect(draft.getByText('Upper region')).toBeVisible()
    await draft.getByRole('button', { name: 'Preview selected' }).click()
    await draft.getByRole('button', { name: /^Add selected/ }).click()
    await expect(page.getByText('Added 1 step')).toBeVisible()
    await page.screenshot({ path: 'test-results/assist-2-added.png' })
  } finally {
    model.close()
  }
})
