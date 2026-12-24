// Snapshot only the small admin previews so a standalone Railway build needs no member files.
import { copyFileSync, readFileSync, writeFileSync } from 'node:fs'
const read = (path) => JSON.parse(readFileSync(path, 'utf8'))
const manifest = read('../web/public/art/manifest.json')
const districts = Object.fromEntries(
  Object.entries(manifest.world.districts).map(([id, { x, y }]) => [id, [x, y]]),
)
const avatars = {}
for (const { id, name, palettes, accessories } of read('../api/catalog/avatars.json').avatars) {
  const base = manifest.avatars[id].portrait.src
  copyFileSync('../web/public' + base, 'public/art/' + id + '.webp')
  const accents = {}
  for (const palette of palettes) {
    const src = manifest.avatars[id].accents[palette.id].portrait.src
    if (src !== base) copyFileSync('../web/public' + src, 'public/art/' + palette.id + '.webp')
    accents[palette.id] = { name: palette.name, color: palette.primary, image: src === base ? id : palette.id }
  }
  avatars[id] = { name, accents, accessories: Object.fromEntries(accessories.map((item) => [item.id, item.name])) }
}
copyFileSync('../web/public/art/icons/favicon.png', 'public/art/favicon.png')
copyFileSync('../web/public/art/world/world-828.webp', 'public/art/world.webp')
copyFileSync('../web/app/fonts/atkinson-hyperlegible-next-latin-wght-normal.woff2', 'public/art/atkinson.woff2')
copyFileSync('../web/app/fonts/LICENSE-atkinson-hyperlegible-next.txt', 'public/art/LICENSE-atkinson.txt')
writeFileSync('src/art.json', JSON.stringify({ districts, avatars }, null, 2) + '\n')
