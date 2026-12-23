// Street centre lines are both the painted paths and the walkable graph.
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
const root = fileURLToPath(new URL('../../', import.meta.url))
const read = (path) => JSON.parse(readFileSync(root + path, 'utf8'))
export const { width, height, blocks, phases, character_height } = read('art/world.json')
const { districts: catalog, redirects } = read('apps/api/catalog/districts.json')
export const sites = blocks.flat()
export const streets = [],
  lights = [],
  nodes = {},
  paths = [],
  districts = {}
const pt = ([x, y]) => ({ x: +(x / width).toFixed(6), y: +(y / height).toFixed(6) })
const add = (id, x, y) => {
  nodes[id] = [x, y]
  return id
}
function link(a, b, bend = 0, vertical = false) {
  const [x, y] = nodes[a],
    [u, v] = nodes[b]
  const count = Math.ceil(Math.hypot(u - x, v - y) / 91)
  const road = [nodes[a]]
  let last = a
  for (let i = 1; i <= count; i++) {
    const t = i / count,
      ease = t * t * (3 - 2 * t)
    const arc = Math.sin(t * Math.PI) * bend
    const id =
      i === count
        ? b
        : add(
            'p' + paths.length,
            Math.round(x + (u - x) * (vertical ? ease : t) + (vertical ? arc : 0)),
            Math.round(y + (v - y) * (vertical ? t : ease) + (vertical ? 0 : arc))
          )
    paths.push([last, id])
    road.push(nodes[id])
    last = id
  }
  streets.push(road)
}
const lanes = blocks.map((row, r) => {
  const junctions = []
  for (const [i, [id, x, y]] of row.entries()) {
    const entry = add(id + '_door', x, y + 158)
    const sign = add(id + '_lane', x, y + 264)
    const place = catalog.find((p) => p.id === (redirects[id] ?? id))
    if (!place?.neighbourhood || districts[id]) throw Error('Missing or duplicate place ' + id)
    districts[id] = {
      ...pt([x, y]),
      neighbourhood: place.neighbourhood,
      label: pt([x, y - 177]),
      entry,
      bounds: { ...pt([x - 219, y - 195]), width: 438 / width, height: 417 / height },
    }
    lights.push({ ...pt([x + 133, y + 166]), radius: 100 / width })
    link(entry, sign)
    if (!i) continue
    const [prev, px, py] = row[i - 1]
    const junction = add('j' + r + '_' + i, (px + x) / 2, (py + y) / 2 + 261 + Math.sin(i + r * 2) * 32)
    link(prev + '_lane', junction, 7)
    link(junction, sign, -8)
    junctions.push(junction)
  }
  return junctions
})
// Staggered north/south lanes run between the buildings, never through them.
for (let row = 1; row < lanes.length; row++) {
  const above = lanes[row - 1],
    below = lanes[row]
  below.forEach((j, i) => {
    const nearest = above.reduce((a, b) =>
      Math.abs(nodes[a][0] - nodes[j][0]) < Math.abs(nodes[b][0] - nodes[j][0]) ? a : b
    )
    if (Math.abs(nodes[nearest][0] - nodes[j][0]) > 420 || (i % 3 === 0 && row % 2 && i > 0)) return
    // Enter the gap before passing behind a tall building.
    const [x, y] = nodes[j]
    const bend = add('turn_' + j, x, y - 475)
    link(nearest, bend, 0, true)
    link(bend, j, i % 2 ? 13 : -13, true)
  })
}
const seen = new Set([districts.plaza.entry])
const adjacency = new Map(Object.keys(nodes).map((k) => [k, []]))
for (const [a, b] of paths) {
  adjacency.get(a).push(b)
  adjacency.get(b).push(a)
}
for (const id of seen) for (const next of adjacency.get(id)) seen.add(next)
// A facility can still be tapped even when several buildings share a single
// destination. Its paths stay connected so walkers can cross the full island.
for (const [facility, destination] of Object.entries(redirects)) {
  const host = districts[destination]
  if (!districts[facility] || !host || redirects[destination]) throw Error('Unknown facility or destination ' + facility)
  host.facilities ??= []
  host.facilities.push(districts[facility].bounds)
  delete districts[facility]
}
if (seen.size !== adjacency.size || Object.keys(districts).length !== catalog.length || catalog.some(p => !districts[p.id]))
  throw Error('Island and catalogue disagree')
export function writeMap(existing) {
  const world = {
    width,
    height,
    phases,
    characterHeight: character_height / height,
    districts,
    paths,
    lights,
    nodes: Object.fromEntries(Object.entries(nodes).map(([id, point]) => [id, pt(point)])),
    occluders: [],
  }
  if (existing) {
    for (const key of ['width', 'height', 'paths', 'nodes']) {
      if (JSON.stringify(world[key]) !== JSON.stringify(existing[key])) throw Error('Street geometry changed. Rebuild the island artwork.')
    }
  }
  const write = (path, data) => writeFileSync(root + path, JSON.stringify(data, null, 1) + '\n')
  write('apps/api/internal/world/coordinates.json', Object.fromEntries(sites.filter(([id]) => districts[id]).map(([id, x, y]) => [id, [x, y]])))
  write(
    'apps/web/features/world/places.json',
    catalog.map(({ id, name, purpose, description, neighbourhood, example, aliases, keywords }) => ({
      id,
      name,
      purpose,
      description,
      neighbourhood,
      example,
      search: [...new Set([...aliases, ...keywords])],
    }))
  )
  write('apps/web/lib/district-redirects.json', redirects)
  return world
}

// Regenerate destination metadata independently of the painted day and night plates.
if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const path = 'apps/web/public/art/manifest.json'
  const manifest = read(path)
  manifest.world.districts = writeMap(manifest.world).districts
  writeFileSync(root + path, JSON.stringify(manifest, null, 1) + '\n')
}
