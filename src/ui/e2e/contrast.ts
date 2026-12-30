import type { Locator } from '@playwright/test'

/** The settled WCAG contrast ratio of an element's text against what is painted behind it. */
export async function contrast(locator: Locator): Promise<number> {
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
