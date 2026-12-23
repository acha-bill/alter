// Compose the same town in sunlight and lamplight. The only inputs are the
// registered sprite atlases, the street plan and the application's catalogue.
import { Resvg } from '@resvg/resvg-js'
import sharp from 'sharp'
import { fileURLToPath } from 'node:url'
import { mkdirSync, writeFileSync } from 'node:fs'
import { width as W, height as H, streets, sites, writeMap } from './streets.mjs'
sharp.cache(false)
const root = fileURLToPath(new URL('../../', import.meta.url))
const out = root + 'apps/web/public/art/world/'
mkdirSync(out, { recursive: true })
const world = writeMap()
const raw = { width: W, height: H, channels: 3 }
let seed = 173
const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647
const choose = (items) => items[Math.floor(rnd() * items.length)]
const clamp = (n) => Math.max(0, Math.min(1, n))
const coastline = [
  [842, 940],
  [960, 715],
  [1405, 540],
  [1620, 406],
  [2020, 369],
  [2420, 477],
  [2880, 278],
  [3460, 324],
  [4010, 470],
  [4270, 712],
  [4580, 840],
  [4675, 1200],
  [4590, 1410],
  [4790, 1700],
  [5270, 1740],
  [5550, 1960],
  [5530, 2350],
  [5420, 2520],
  [5605, 2780],
  [5510, 3250],
  [5650, 3550],
  [5540, 3820],
  [5600, 4270],
  [5390, 4600],
  [4930, 4820],
  [4800, 5240],
  [4970, 5610],
  [4690, 5570],
  [4490, 5520],
  [4240, 5640],
  [3940, 5785],
  [3790, 5830],
  [3550, 5640],
  [3250, 5575],
  [3080, 5780],
  [3040, 6070],
  [2870, 6150],
  [2775, 6180],
  [2430, 6310],
  [1930, 6220],
  [1520, 6130],
  [1160, 5850],
  [910, 5400],
  [840, 4980],
  [520, 4820],
  [300, 4350],
  [365, 4040],
  [208, 3660],
  [308, 3310],
  [185, 2920],
  [303, 2600],
  [265, 2230],
  [410, 1980],
  [659, 1840],
  [625, 1480],
  [850, 1220],
]
function coast() {
  const pts = []
  for (let i = 0; i < coastline.length; i++) {
    const [x, y] = coastline[i],
      [u, v] = coastline[(i + 1) % coastline.length]
    const [a, b] = coastline[(i + 2) % coastline.length]
    for (let j = 0; j < 30; j++) {
      const t = j / 30,
        s = 1 - t
      const f = (c, d, e) =>
        Math.round(
          ((c + d) / 2) * s * s + 2 * t * s * d + ((d + e) / 2) * t * t + 5 * Math.sin(i * 30 + j) + (rnd() - 0.5) * 10
        )
      pts.push([f(x, u, a), f(y, v, b)])
    }
  }
  return 'M' + pts.join('L') + 'Z'
}
const shore = coast()
const roads = streets.map((line) => 'M' + line.join('L')).join('')
const svg = (body) =>
  Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" width="' + W + '" height="' + H + '">' + body + '</svg>')
// Draw shallow water, breaking surf, a strip of sand and inland slopes.
const coastBands = [
  [392, '#219da8'],
  [276, '#2bb5b6'],
  [188, '#41c5c3'],
  [119, '#6ed8ca'],
  [64, '#8ee3d2'],
  [38, '#caf3e4'],
  [19, '#edfff0'],
  [8, '#dca462'],
]
const roadsSvg = [
  [112, '#879e4f'],
  [103, '#a08c55'],
  [99, '#f8e6b4'],
  [86, '#c6a46f'],
  [80, '#eed4a0'],
]
  .map(([size, colour]) => `<use href="#roads" stroke="${colour}" stroke-width="${size}"/>`)
  .join('')
// The waterfront path doubles as a pedestrian boardwalk across the two inlets.
const promenade = streets
  .filter((line) => line.some(([x, y]) => x > 3000 && y > 5910))
  .map((line) => 'M' + line.join('L'))
  .join('')
const base = svg(`<defs>
<linearGradient id="meadow" x1="0" y1="0" x2="0.17" y2="1"><stop stop-color="#518d59"/><stop offset=".3" stop-color="#90bb58"/><stop offset=".77" stop-color="#b4cf69"/><stop offset=".91" stop-color="#bdda73"/><stop offset="1" stop-color="#f2d688"/></linearGradient>
<path id="land" d="${shore}"/><path id="roads" d="${roads}"/>
</defs>
<rect width="100%" height="100%" fill="#148a9f"/>
<g stroke-linejoin="round">
${coastBands.map(([size, c]) => `<use href="#land" stroke="${c}" stroke-width="${size}"/>`).join('')}
<use href="#land" fill="#f2cd87"/><clipPath id="inland"><use href="#land"/></clipPath>
<g clip-path="url(#inland)">
<use href="#land" fill="url(#meadow)" stroke="#e5b575" stroke-width="156"/>
<use href="#land" fill="none" stroke="#ffdf99" stroke-width="133"/>
<path d="M2850 6160Q2790 5660 3450 5550T4820 5420L5140 6080V6500H2850Z" fill="#f7db91"/>
</g></g>
<g stroke-linejoin="round" stroke-linecap="round" fill="none">${roadsSvg}
<use href="#roads" stroke="#fff3ce" stroke-opacity=".42" stroke-width="72" stroke-linecap="butt" stroke-dasharray="3 31"/>
</g>
<g fill="none" stroke-linecap="round" stroke-linejoin="round">
  <path d="${promenade}" stroke="#805536" stroke-width="120"/>
  <path d="${promenade}" stroke="#e9b579" stroke-width="104"/>
  <path d="${promenade}" stroke="#986646" stroke-width="104" stroke-dasharray="3 23" stroke-linecap="butt"/>
</g>`)
// Use SVG 1.1 links for compatibility with the rasterizer.
const paint = (input) =>
  new Resvg(
    input.toString().replace('<svg ', '<svg xmlns:xlink="http://www.w3.org/1999/xlink" ').replaceAll(' href=', ' xlink:href=')
  ).render().pixels
const rgba = { ...raw, channels: 4 }
const day = await sharp(paint(base), { raw: rgba }).removeAlpha().raw().toBuffer()
const water = (x, y) => day[(y * W + x) * 3 + 2] > day[(y * W + x) * 3 + 1] * 0.91 && day[(y * W + x) * 3] < 154
const detail = []
const ellipse = (x, y, w, h, c, opacity = 1) =>
  detail.push(`<ellipse cx="${x | 0}" cy="${y | 0}" rx="${w | 0}" ry="${h | 0}" fill="${c}" opacity="${opacity}"/>`)
const forest = []
const put = (i, x, y, size) => forest.push({ i, x: Math.round(x), y: Math.round(y), size: Math.round(size) })
// Textured greens, dune flowers, ripples and distinct gardens at each address.
for (let n = 0; n < 44000; n++) {
  const x = ~~(rnd() * W),
    y = ~~(rnd() * H),
    k = (y * W + x) * 3
  if (water(x, y)) {
    if (rnd() < 0.41) ellipse(x, y, 4 + rnd() * 25, 1 + rnd() * 3, '#d1fff4', 0.36)
  } else if (day[k] < day[k + 1]) {
    if (rnd() < 0.12) {
      const c = choose(['#fff8ce', '#ffbc39', '#f99d81'])
      for (let i = 0; i < 6; i++) ellipse(x + rnd() * 31, y + rnd() * 16, 2 + rnd() * 3, 2 + rnd() * 2, c, 0.83)
    } else ellipse(x, y, 2 + rnd() * 13, 1 + rnd() * 6, choose(['#618642', '#fcf497']), 0.27)
  } else if (rnd() < 0.4) ellipse(x, y, 2 + rnd() * 9, 1 + rnd() * 4, '#aa8047', 0.14)
}
for (const [id, x, y] of sites) {
  if (!['harbour', 'pier', 'beach'].includes(id))
    for (const [w, h, col] of [
      [201, 81, '#a48e55'],
      [198, 76, '#ffe7bc'],
      [184, 63, '#efd39a'],
    ])
      ellipse(x, y + 112, w, h, col)
  if (!['harbour', 'pier', 'beach'].includes(id)) put(7, x + 149, y + 195, 110)
  if (!['harbour', 'pier', 'beach'].includes(id)) put(6, x - 155, y + 157, 106)
}
// Leave the streets and entrance aprons clear. Plant in clusters, thinning
// the trees downtown and changing species towards the sea and mountains.
const trees = []
for (let n = 0; n < 8400; n++) {
  const x = ~~(rnd() * (W - 160) + 80),
    y = ~~(rnd() * (H - 240) + 180),
    k = (y * W + x) * 3
  if ((y > 5800 && x > 3000) || water(x, y) || (day[k] > 217 && day[k + 1] < 225 && day[k + 2] > 145)) continue
  const edge = day[k] > 215 && day[k + 1] > 176
  if (!edge && day[k] > day[k + 1]) continue
  const wild = y < 820 || y > 6060 || x < 480 || x > 5340 || ((x < 1100 || x > 4680) && (y > 4600 || y < 1950))
  const s = Math.round((wild ? 110 : 61) + rnd() * (wild ? 126 : 96))
  if (sites.some(([, u, v]) => Math.abs(x - u) < 175 + s * 0.28 && y > v - 117 && y < v + 190 + s * 0.6)) continue
  if (trees.some(([u, v, w]) => (x - u) ** 2 + ((y - v) * 1.3) ** 2 < ((s + w) * (wild ? 0.27 : 0.4)) ** 2)) continue
  if (
    [
      [-1, 0],
      [1, 0],
      [0, -1],
    ].some(([dx, dy]) => {
      const p = ((y + Math.round(dy * s * 0.45)) * W + x + Math.round(dx * s * 0.28)) * 3
      return day[p] === 238 || day[p] === 248
    })
  )
    continue
  trees.push([x, y, s])
  const tree =
    edge && y < 5350
      ? choose([5, 5, 5, 0, 11])
      : y < 1820
      ? choose([0, 0, 1, 5, 11])
      : y > 4860
      ? choose([1, 4, 4, 4, 5, 6, 11])
      : choose([0, 1, 1, 1, 2, 3, 3, 6, 11, 11])
  put(tree, x, y, s)
}
for (const [x, y, s, i] of [
  [1700, 715, 381, 9],
  [2110, 654, 495, 10],
  [2540, 636, 330, 9],
  [2870, 617, 452, 10],
  [3260, 682, 584, 10],
  [3700, 748, 476, 9],
  [4090, 821, 386, 9],
])
  put(i, x, y, s)
for (const [x, y, s] of [
  [375, 1390, 181],
  [930, 5950, 176],
  [5220, 5320, 180],
  [5030, 1210, 186],
  [4010, 6480, 155],
  [560, 5350, 110],
])
  put(8, x, y, s)
const names = [
  'plaza cafe restaurant bakery mall market library museum gallery cinema theatre studio',
  'gym arena basketball tennis pool track park garden trail waterfall campground picnic',
  'beach harbour pier surf lighthouse boardwalk university coworking district conference startup workshop',
  'pavilion rooftop pub nightclub bowling arcade community supermarket dogpark greenhouse worship volunteer',
  'spa yoga bookshop games amusement aquarium home residential hotel station airport travel',
]
  .join(' ')
  .split(' ')
for (const [id, x, y] of sites) {
  const idx = names.indexOf(id)
  if (idx < 0) throw Error('Missing landmark ' + id)
  put(idx + 12, x, y + 139, ['plaza', 'district', 'arena', 'amusement', 'waterfall', 'park'].includes(id) ? 454 : 404)
}
for (const { x, y, size, i } of forest) {
  if ([36, 37, 38].includes(i)) continue
  ellipse(x + size * 0.06, y - size * 0.08, size * 0.49, size * 0.127, '#35452d', 0.19)
  ellipse(x + size * 0.04, y - size * 0.077, size * 0.39, size * 0.1, '#23402d', 0.24)
}
const coloured = await sharp(day, { raw })
  .composite([{ input: paint(svg(detail.join(''))), raw: rgba, premultiplied: true }])
  .removeAlpha()
  .raw()
  .toBuffer({ resolveWithObject: true })
const town =
  coloured.info.channels === 3
    ? coloured.data
    : await sharp(coloured.data, { raw: { ...raw, channels: 4 } })
        .removeAlpha()
        .raw()
        .toBuffer()
const sheets = await Promise.all(
  [5, 0, 1, 2, 3, 4].map((i) =>
    sharp(root + 'art/originals/island-' + i + '.webp')
      .ensureAlpha()
      .raw()
      .toBuffer()
  )
)
// Keep the main connected silhouette. A few hand-painted details from the
// next cell may extend past its gutter, especially flags and roof finials.
function isolate(buf, n) {
  const seen = new Uint8Array(n * n)
  let keep = []
  for (let p = 0; p < n * n; p++) {
    if (seen[p] || buf[p * 4 + 3] < 96) continue
    const area = [p]
    seen[p] = 1
    for (const q of area)
      for (const k of [q - 1, q + 1, q - n, q + n]) {
        if (k >= 0 && k < n * n && !seen[k] && buf[k * 4 + 3] > 95 && Math.abs((k % n) - (q % n)) <= 1) {
          seen[k] = 1
          area.push(k)
        }
      }
    if (area.length > keep.length) keep = area
  }
  for (const p of keep) seen[p] = 2
  for (let p = 0; p < n * n; p++) if (seen[p] === 1) buf[p * 4 + 3] = 0
}
const cache = new Map()
for (const { i, x, y, size } of forest.sort((a, b) => a.y - b.y)) {
  const side = i < 12 ? Math.round(size / 9) * 9 : size
  const key = i + '-' + side
  if (!cache.has(key)) {
    const b = await sharp(sheets[Math.floor(i / 12)], { raw: { width: 1448, height: 1086, channels: 4 } })
      .extract({ left: (i % 4) * 362, top: Math.floor((i % 12) / 4) * 362, width: 362, height: 362 })
      .resize(side, side)
      .raw()
      .toBuffer()
    isolate(b, side)
    cache.set(key, b)
  }
  const b = cache.get(key)
  for (let v = 0; v < side; v++)
    for (let u = 0; u < side; u++) {
      const j = (v * side + u) * 4
      if (b[j + 3] < 60) continue
      const t = ((y - side + v) * W + x + u - (side >> 1)) * 3
      if (t < 0 || t >= town.length) continue
      const a = clamp((b[j + 3] - 60) / 184) * clamp(Math.min(u, v, side - u, side - v) / (side * 0.017))
      for (let c = 0; c < 3; c++) town[t + c] = Math.round(town[t + c] * (1 - a) + b[j + c] * a)
    }
}
const lights = Buffer.alloc(W * H)
for (const [, x, y] of sites) {
  for (const [cx, cy, radius] of [
    [x + 176, y + 101, 105],
    [x, y + 15, 260],
    [x - 135, y + 123, 74],
  ]) {
    for (let dy = -radius; dy <= radius; dy++)
      for (let dx = -radius; dx <= radius; dx++) {
        const k = (cy + dy) * W + cx + dx
        lights[k] = Math.max(lights[k], Math.round(255 * clamp(1 - (dx * dx + dy * dy) / (radius * radius)) ** 3))
      }
  }
}
const dark = Buffer.alloc(town.length)
for (let y = 0; y < H; y++)
  for (let x = 0; x < W; x++) {
    const p = y * W + x,
      k = p * 3
    const edge = clamp(Math.min(x, y, W - 1 - x, H - 1 - y) / 88)
    const wave = Math.sin(y * 0.16 + Math.sin(x * 0.042) + Math.sin(x * 0.013 + y * 0.08))
    const shade =
      (rnd() - 0.5) * 12 +
      (water(x, y) ? wave * 5 : Math.sin(x * 0.031 + Math.sin(y * 0.021)) * 4 + Math.sin(x * 0.009 + y * 0.022) * 4)
    const [r, g, b] = [20, 138, 159].map(
      (sea, c) => (town[k + c] = Math.min(255, Math.max(0, Math.round(sea + (town[k + c] + shade - sea) * edge))))
    )
    const glow = lights[p] / 255
    const lit = clamp((r - 166) / 69) * clamp((g - 86) / 80) * clamp((r - b) / 87) * Math.sqrt(glow)
    dark[k] = Math.min(255, r * 0.31 + glow * 75 + lit * 204 + 4)
    dark[k + 1] = Math.min(255, g * 0.42 + glow * 48 + lit * 125 + 4)
    dark[k + 2] = Math.min(255, b * 0.61 + glow * 14 + lit * 45 + 18)
  }
async function plate(buffer, suffix) {
  const sizes = [],
    items = [],
    size = 828
  for (const width of [828, 1656, 2484]) {
    const name = 'world' + suffix + '-' + width + '.webp'
    const result = await sharp(buffer, { raw })
      .resize(width)
      .webp({ quality: 85 })
      .toFile(out + name)
    sizes.push({ width, height: result.height, src: '/art/world/' + name })
  }
  const water = '#' + buffer.subarray(0, 3).toString('hex')
  for (let row = 0; row < H / size; row++)
    for (let column = 0; column < W / size; column++) {
      const x = column * size,
        y = row * size,
        name = 'tile' + suffix + '-' + column + '-' + row + '.webp'
      await sharp(buffer, { raw })
        .extract({ left: x, top: y, width: size, height: size })
        .webp({ quality: 85 })
        .toFile(out + name)
      items.push({ src: '/art/world/' + name, column, row, x, y, width: size, height: size })
    }
  return { sizes, tiles: { size, columns: W / size, rows: H / size, items }, water }
}
const dayMap = await plate(town, ''),
  night = await plate(dark, '-night')
writeFileSync(process.argv[2], JSON.stringify({ ...world, ...dayMap, night }))
