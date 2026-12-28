import { expect, test } from './fixtures'

// Typed SQL expressions in the editor: choose the language, preview a
// computed column against the real engine, and save the step.
test('a derived column with a typed SQL expression: choose, preview, save', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

  // A new step opens in the editor, after the sample's last step (amounts are numbers by then).
  await page.getByRole('button', { name: 'Add step' }).last().click()
  await page.getByRole('button', { name: 'Advanced', exact: true }).click()
  await page.getByRole('button', { name: 'New column from expression' }).click()

  // There is one expression language, and the editor says how it treats empty values and quotes.
  await expect(page.getByText(/double quotes name a column/)).toBeVisible()
  await expect(page.getByText(/an empty value stays empty/)).toBeVisible()
  await expect(page.getByText('Expression language')).toHaveCount(0)

  // An example from the tested cookbook goes straight into the expression field.
  const expression = page.getByPlaceholder('round(quantity * unit_price, 2)')
  await page.getByLabel('Insert an example').selectOption({ label: 'Round a computed amount' })
  await expect(expression).toHaveValue('round(price * quantity, 2)')
  await expression.fill('round(amount * 1.2, 2)')
  await page.getByPlaceholder('new column name').fill('amount_with_tax')
  // The preview follows the form, with no button to press.
  await expect(page.getByRole('button', { name: 'Preview', exact: true })).toHaveCount(0)
  const save = page.getByRole('button', { name: 'Confirm step' })
  await expect(save).toBeEnabled()

  // Hold the replacement preview at the bridge so the previous success
  // cannot mask a stale-result bug on a fast backend.
  let releasePreview = () => {}
  const pendingPreview = new Promise<void>((resolve) => { releasePreview = resolve })
  await page.exposeFunction('waitForReplacementPreview', () => pendingPreview)
  await page.evaluate(() => {
    const bridge = window as unknown as {
      __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
      waitForReplacementPreview: () => Promise<void>
    }
    const invoke = bridge.__datamancerBackend
    bridge.__datamancerBackend = async (method, path, body) => {
      if (path === '/transform/preview') await bridge.waitForReplacementPreview()
      return invoke(method, path, body)
    }
  })
  try {
    await page.getByPlaceholder('new column name').fill('amount_with_tax_final')
    await expect(save).toBeDisabled()
    await expect(page.getByRole('status').filter({ hasText: 'Previewing…' })).toBeVisible()
    await expect(save).toBeDisabled()
  } finally {
    releasePreview()
  }
  await expect(save).toBeEnabled()
  await save.click()
  await expect(page.getByText('Step saved.')).toBeVisible()
  await expect(page.getByText(/^amount_with_tax_final = round\(/).first()).toBeVisible()
  // The draft is gone. The saved step still has its own editor.
  await expect(page.getByRole('region', { name: 'New step draft' })).toHaveCount(0)
  await page.getByRole('button', { name: /^Edit step 13$/ }).click()
  await expect(page.getByRole('button', { name: 'Change operation…' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Advanced', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Save step', exact: true })).toBeDisabled()

  // A disallowed function is refused with a message, not run.
  await page.getByRole('button', { name: 'Add step' }).last().click()
  await page.getByRole('button', { name: 'Advanced', exact: true }).click()
  await page.getByRole('button', { name: 'New column from expression' }).last().click()
  await page.getByPlaceholder('round(quantity * unit_price, 2)').fill('random()')
  await page.getByPlaceholder('new column name').fill('noise')
  await expect(page.getByText(/"random" is not allowed/).first()).toBeVisible()
  await expect(page.getByText('13 steps').first()).toBeVisible() // the invalid draft is not a saved step
})
