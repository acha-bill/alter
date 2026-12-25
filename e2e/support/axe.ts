import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'

/** Fails on every serious or critical accessibility problem and names the elements. */
export async function expectAccessible(page: Page) {
  // Elements that are fading in are measured at their final contrast.
  await page.evaluate(() => Promise.allSettled(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished)))
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice']).analyze()
  // A map label that does not fit is invisible and ignores the pointer. Only the keyboard reaches it, so it is no pointer target.
  const notAPointerTarget = await page.locator('[data-label][data-state="hidden"]').evaluateAll((labels) => labels.filter((label) => getComputedStyle(label).pointerEvents === 'none').map((label) => label.getAttribute('data-label')))
  const serious = violations.filter(({ impact }) => impact === 'serious' || impact === 'critical')
    .map((rule) => rule.id === 'target-size' ? { ...rule, nodes: rule.nodes.filter(({ target }) => !notAPointerTarget.some((id) => target.join(' ').includes(`data-label="${id}"`))) } : rule)
    .filter(({ nodes }) => nodes.length > 0)
  expect(serious.map(({ id, help, nodes }) => ({ id, help, targets: nodes.map((node) => node.target.join(' ')) }))).toEqual([])
}
