import type { ArtManifest, Picture, Point } from '@/lib/art'

export type Rect = { x: number; y: number; width: number; height: number }
export type Tile = Rect & { src: string }
export type Plate = { sizes: Picture[]; tiles: Tile[]; water: string }
export type Occluder = Rect & { src: string; night?: string; sortY: number }
export type Light = Point & { radius: number }
export type Phase = { night: number; tint: string; character: string }
export type PhaseName = 'night' | 'dawn' | 'day' | 'dusk'
export type District = Point & { id: string; neighbourhood?: string; label: Point; entry: string; bounds: Rect; facilities?: Rect[] }

/** The map with every position in world pixels. Anything missing from the manifest is simply absent. */
export type WorldArt = {
  width: number
  height: number
  day: Plate
  night?: Plate
  districts: District[]
  nodes: Record<string, Point>
  paths: [string, string][]
  occluders: Occluder[]
  lights: Light[]
  phases: Record<PhaseName, Phase>
  characterHeight: number
}

const PHASES: Record<PhaseName, Phase> = {
  day: { night: 0, tint: '#ffffff', character: '#ffffff' },
  dawn: { night: 0.3, tint: '#ffe3d6', character: '#fff0e6' },
  dusk: { night: 0.55, tint: '#ffd2b8', character: '#f3d9cf' },
  night: { night: 1, tint: '#ffffff', character: '#a9b6d6' },
}

type Loose = Record<string, unknown>
const isRecord = (value: unknown): value is Loose => typeof value === 'object' && value !== null && !Array.isArray(value)
const record = (value: unknown): Loose => (isRecord(value) ? value : {})
const records = (value: unknown): Loose[] => (Array.isArray(value) ? value.filter(isRecord) : [])
const number = (value: unknown, fallback = 0) => (typeof value === 'number' && Number.isFinite(value) ? value : fallback)
const text = (value: unknown) => (typeof value === 'string' && value ? value : undefined)

function plate(source: Loose, water: string): Plate {
  const sizes = records(source.sizes)
    .map((size) => ({ src: text(size.src) ?? '', width: number(size.width), height: number(size.height) }))
    .filter((size) => size.src && size.width > 0)
    .sort((a, b) => a.width - b.width)
  const tiles = records(record(source.tiles).items)
    .map((tile) => ({ src: text(tile.src) ?? '', x: number(tile.x), y: number(tile.y), width: number(tile.width), height: number(tile.height) }))
    .filter((tile) => tile.src && tile.width > 0)
  return { sizes, tiles, water: text(source.water) ?? water }
}

/** Null when there is no usable map picture. */
export function parseWorldArt(manifest: ArtManifest | undefined): WorldArt | null {
  const world = record(manifest?.world)
  const width = number(world.width)
  const height = number(world.height)
  const day = plate(world, '#3db0a8')
  if (width <= 0 || height <= 0 || !day.sizes.length) return null

  const point = (value: Loose): Point => ({ x: number(value.x) * width, y: number(value.y) * height })
  const rect = (value: Loose): Rect => ({ ...point(value), width: number(value.width) * width, height: number(value.height) * height })
  const nodes = Object.fromEntries(Object.entries(record(world.nodes)).filter(([, node]) => isRecord(node)).map(([id, node]) => [id, point(record(node))]))
  const nightPlate = isRecord(world.night) ? plate(world.night, '#022d3a') : undefined
  const phases = record(world.phases)

  return {
    width,
    height,
    day,
    night: nightPlate?.sizes.length ? nightPlate : undefined,
    districts: Object.entries(record(world.districts)).filter(([, value]) => isRecord(value)).map(([id, value]) => {
      const source = record(value)
      const at = point(source)
      const entry = text(source.entry)
      return {
        id,
        ...at,
        neighbourhood: text(source.neighbourhood),
        label: isRecord(source.label) ? point(source.label) : at,
        entry: entry && nodes[entry] ? entry : nearest(nodes, at),
        facilities: records(source.facilities).map(rect),
        bounds: isRecord(source.bounds) ? rect(source.bounds) : { x: at.x - width * 0.06, y: at.y - height * 0.06, width: width * 0.12, height: height * 0.12 },
      }
    }),
    nodes,
    paths: (Array.isArray(world.paths) ? world.paths : []).filter((pair): pair is [string, string] => Array.isArray(pair) && Boolean(nodes[String(pair[0])] && nodes[String(pair[1])])),
    occluders: records(world.occluders).filter((item) => text(item.src)).map((item) => {
      const box = rect(item)
      return { ...box, src: text(item.src)!, night: text(item.night), sortY: number(item.sortY, number(item.y) + number(item.height)) * height }
    }),
    lights: records(world.lights).map((light) => ({ ...point(light), radius: number(light.radius) * width })),
    phases: Object.fromEntries(
      (Object.keys(PHASES) as PhaseName[]).map((name) => {
        const source = record(phases[name])
        return [name, { night: number(source.night, PHASES[name].night), tint: text(source.tint) ?? PHASES[name].tint, character: text(source.character) ?? PHASES[name].character }]
      }),
    ) as Record<PhaseName, Phase>,
    characterHeight: number(world.characterHeight, 0.068) * height,
  }
}

function nearest(nodes: Record<string, Point>, at: Point): string {
  let best = ''
  let distance = Infinity
  for (const [id, node] of Object.entries(nodes)) {
    const d = Math.hypot(node.x - at.x, node.y - at.y)
    if (d < distance) [best, distance] = [id, d]
  }
  return best
}
