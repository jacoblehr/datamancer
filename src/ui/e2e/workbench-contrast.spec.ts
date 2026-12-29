import type { Locator, TestInfo } from '@playwright/test'
import { expect, installFailedCompareFixture, test } from './fixtures'

async function contrast(locator: Locator): Promise<number> {
  return locator.evaluate(async (label) => {
    // Measure the settled state after clicks and mouse movement.
    await Promise.all(label.getAnimations().filter((animation) => animation instanceof CSSTransition).map((animation) => animation.finished))
    const rgba = (color: string) => {
      const [r, g, b, a = 1] = (color.match(/[\d.]+/g) ?? []).map(Number)
      if (r === undefined || g === undefined || b === undefined) throw new Error(`Expected RGB color: ${color}`)
      return { channels: [r, g, b], alpha: a }
    }
    const over = (foreground: ReturnType<typeof rgba>, background: ReturnType<typeof rgba>) => {
      const alpha = foreground.alpha + background.alpha * (1 - foreground.alpha)
      return {
        alpha,
        channels: alpha === 0 ? [0, 0, 0] : foreground.channels.map((channel, index) => (
          (channel * foreground.alpha + background.channels[index] * background.alpha * (1 - foreground.alpha)) / alpha
        )),
      }
    }
    const brightness = ({ channels }: ReturnType<typeof rgba>) => channels.reduce((sum, channel, index) => {
      const s = channel / 255
      return sum + (s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4) * [0.2126, 0.7152, 0.0722][index]
    }, 0)
    // Composite the text and its adjacent backdrop separately. Apply opacity
    // to the whole layer (including the fill), not merely the text color.
    let text = rgba(getComputedStyle(label).color)
    let fill = rgba('rgba(0, 0, 0, 0)')
    for (let el: Element | null = label; el; el = el.parentElement) {
      const style = getComputedStyle(el)
      const background = rgba(style.backgroundColor)
      text = over(text, background)
      fill = over(fill, background)
      text.alpha *= Number(style.opacity)
      fill.alpha *= Number(style.opacity)
    }
    // Check both endpoints of the body gradient where layers aren't opaque.
    const ratio = (token: string) => {
      const canvas = rgba(getComputedStyle(document.documentElement).getPropertyValue(token))
      const a = brightness(over(text, canvas))
      const b = brightness(over(fill, canvas))
      return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
    }
    return Math.min(ratio('--body-top'), ratio('--surface'))
  })
}

async function check(label: string, locator: Locator, info: TestInfo) {
  await expect(locator).toBeVisible()
  const ratio = await contrast(locator)
  console.log(`${info.title}: ${label} ${ratio.toFixed(2)}:1`)
  expect.soft(ratio, label).toBeGreaterThanOrEqual(4.5)
}

// Exercise the actual controls in the editor, not copies of their CSS classes.
for (const theme of ['light', 'dark'] as const) {
  test(`workbench text contrast (${theme})`, async ({ page, backend }, info) => {
    await page.addInitScript((theme) => localStorage.setItem('datamancer-theme', theme), theme)
    await page.goto('/')
    await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
    await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
    const jump = page.getByRole('group', { name: 'Jump to' })
    const input = jump.getByRole('button', { name: 'Input', exact: true })
    const result = jump.getByRole('button', { name: 'Result', exact: true })
    await expect(input).toHaveAttribute('aria-pressed', 'true')
    await check('Input (selected)', input, info)
    await check('Result (unselected)', result, info)

    await page.getByRole('button', { name: 'Run', exact: true }).click()
    const succeeded = page.locator('.badge-success').getByText('Succeeded', { exact: true })
    await check('Success badge', succeeded, info)
    await result.click()
    await expect(result).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByText(/^Rows 1-30 of 30/)).toBeVisible()
    await check('Result (selected)', result, info)
    await check('Input (unselected)', input, info)
    await page.screenshot({ path: info.outputPath('result-success.png'), animations: 'disabled' })

    const addStep = page.getByRole('button', { name: 'Add step', exact: true }).last()
    await check('Step list Add step', addStep, info)
    await addStep.click()
    await page.mouse.move(0, 0)
    const draft = page.getByRole('region', { name: 'New step draft' })
    await draft.getByRole('button', { name: 'Cleanup', exact: true }).click()
    await draft.getByRole('button', { name: 'Find and replace', exact: true }).click()
    await page.mouse.move(0, 0)
    await check('Cleanup category', draft.getByRole('button', { name: 'Cleanup', exact: true, pressed: true }), info)
    await check('Chosen operation', draft.getByRole('button', { name: 'Find and replace', exact: true, pressed: true }), info)
    await check('Select all', draft.getByRole('button', { name: 'Select all', exact: true }), info)
    await page.screenshot({ path: info.outputPath('cleanup.png'), animations: 'disabled' })

    await draft.getByRole('button', { name: 'Columns', exact: true }).click()
    await draft.getByRole('button', { name: 'Rename columns', exact: true }).click()
    await page.mouse.move(0, 0)
    const confirmStep = draft.getByRole('button', { name: 'Confirm step' })
    await expect(confirmStep).toBeDisabled()
    await check('Rename Confirm step (disabled)', confirmStep, info)
    await page.screenshot({ path: info.outputPath('rename-pending.png'), animations: 'disabled' })
    await draft.getByRole('combobox', { name: 'Column to rename 1' }).selectOption('order_id')
    await draft.getByRole('textbox', { name: 'New name 1' }).fill('order_reference')
    await expect(confirmStep).toBeEnabled()
    await check('Rename Confirm step (enabled)', confirmStep, info)
    await page.screenshot({ path: info.outputPath('rename-ready.png'), animations: 'disabled' })

    await draft.getByRole('button', { name: 'Close step draft' }).click()
    await page.getByRole('button', { name: /^1 Trim whitespace/ }).click()
    const changeOperation = page.getByRole('button', { name: 'Change operation…' })
    await check('Saved operation chip', changeOperation.locator('..').getByText('Trim whitespace', { exact: true }), info)
    await page.screenshot({ path: info.outputPath('saved-operation.png'), animations: 'disabled' })

    await installFailedCompareFixture(backend, 'before')
    await page.reload()
    const name = 'Failed check before compare (e2e)'
    await page.getByText(name, { exact: true }).click()
    await page.getByRole('button', { name, exact: true }).click()
    await page.getByRole('button', { name: 'Run', exact: true }).click()
    await check('Error badge', page.locator('.badge-error').getByText('Failed', { exact: true }), info)
    await page.screenshot({ path: info.outputPath('failed.png'), animations: 'disabled' })
  })
}

for (const theme of ['light', 'dark'] as const) {
  test(`data-change controls text contrast (${theme})`, async ({ page, backend: _backend }, info) => {
    await page.addInitScript((theme) => localStorage.setItem('datamancer-theme', theme), theme)
    await page.goto('/')
    await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
    await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
    await page.getByRole('button', { name: 'Add step', exact: true }).last().click()
    const draft = page.getByRole('region', { name: 'New step draft' })
    await draft.getByRole('button', { name: 'Columns', exact: true }).click()
    await draft.getByRole('button', { name: 'Rename columns', exact: true }).click()
    const addRename = draft.getByRole('button', { name: 'Add rename', exact: true })
    await page.mouse.move(0, 0)
    await check('Add rename', addRename, info)
    await addRename.hover()
    await check('Add rename (hover)', addRename, info)
    await expect(draft.getByText('Choose a column to rename.', { exact: true })).toBeVisible()

    await draft.getByRole('button', { name: 'Change type (blank if unconvertible)', exact: true }).click()
    await draft.getByRole('checkbox', { name: 'customer', exact: true }).check()
    await draft.getByRole('combobox', { name: 'New type' }).selectOption('integer')
    const changedOnly = draft.getByRole('button', { name: 'Changed rows only', exact: true })
    await page.mouse.move(0, 0)
    await check('Changed rows only', changedOnly, info)
    await changedOnly.hover()
    await check('Changed rows only (hover)', changedOnly, info)
    await draft.getByRole('button', { name: 'Confirm step' }).click()
    await expect(draft).toHaveCount(0)
    await page.getByRole('button', { name: 'Run', exact: true }).click()

    const badges = page.getByText(/\d+ values emptied$/)
    await expect(badges.first()).toBeVisible()
    await page.mouse.move(0, 0)
    for (let i = 0; i < await badges.count(); i++) {
      const badge = badges.nth(i)
      await check(`Values emptied badge ${i + 1}`, badge, info)
      await badge.hover()
      await check(`Values emptied badge ${i + 1} (hover)`, badge, info)
    }
    await page.screenshot({ path: info.outputPath('emptied.png'), animations: 'disabled' })
  })
}
