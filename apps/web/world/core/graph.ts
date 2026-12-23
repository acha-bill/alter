import type { Point } from '@/lib/art'

export type Graph = { nodes: Record<string, Point>; edges: Record<string, { to: string; length: number }[]> }

const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)

export function buildGraph(nodes: Record<string, Point>, paths: readonly (readonly [string, string])[]): Graph {
  const edges: Graph['edges'] = Object.fromEntries(Object.keys(nodes).map((id) => [id, []]))
  for (const [a, b] of paths) {
    const from = nodes[a]
    const to = nodes[b]
    if (!from || !to || a === b) continue
    const length = distance(from, to)
    edges[a]!.push({ to: b, length })
    edges[b]!.push({ to: a, length })
  }
  return { nodes, edges }
}

export function nearestNode(graph: Graph, at: Point): string | null {
  let best: string | null = null
  let shortest = Infinity
  for (const [id, node] of Object.entries(graph.nodes)) {
    const d = distance(node, at)
    if (d < shortest) [best, shortest] = [id, d]
  }
  return best
}

/** Shortest way along the paths, both ends included. Null when the places are not connected. */
export function findPath(graph: Graph, from: string, to: string): string[] | null {
  const goal = graph.nodes[to]
  if (!graph.nodes[from] || !goal) return null
  const cost = new Map([[from, 0]])
  const previous = new Map<string, string>()
  // Keep the frontier ordered by estimated arrival distance. With hundreds
  // of junctions this avoids rescoring every open path on each step.
  const open = [{ id: from, travelled: 0, estimate: 0 }]
  while (open.length) {
    const { id: current, travelled } = open.pop()!
    if (travelled !== cost.get(current)) continue
    if (current === to) {
      const path = [to]
      for (let id = previous.get(to); id !== undefined; id = previous.get(id)) path.unshift(id)
      return path
    }
    for (const edge of graph.edges[current] ?? []) {
      const next = travelled + edge.length
      if (next >= (cost.get(edge.to) ?? Infinity)) continue
      cost.set(edge.to, next)
      previous.set(edge.to, current)
      const estimate = next + distance(graph.nodes[edge.to]!, goal)
      let low = 0
      let high = open.length
      while (low < high) {
        const mid = (low + high) >>> 1
        if (open[mid]!.estimate > estimate) low = mid + 1
        else high = mid
      }
      open.splice(low, 0, { id: edge.to, travelled: next, estimate })
    }
  }
  return null
}

/** Rounds corners (Chaikin) while staying inside the line, so walkers never cut across grass. */
export function smooth(points: readonly Point[], rounds = 2): Point[] {
  let line = [...points]
  for (let round = 0; round < rounds && line.length > 2; round++) {
    const next: Point[] = [line[0]!]
    for (let i = 0; i < line.length - 1; i++) {
      const a = line[i]!
      const b = line[i + 1]!
      if (i > 0) next.push({ x: a.x * 0.75 + b.x * 0.25, y: a.y * 0.75 + b.y * 0.25 })
      if (i < line.length - 2) next.push({ x: a.x * 0.25 + b.x * 0.75, y: a.y * 0.25 + b.y * 0.75 })
    }
    next.push(line.at(-1)!)
    line = next
  }
  return line
}

export type Route = { points: Point[]; at: number[]; length: number }

export function toRoute(points: readonly Point[]): Route {
  const at = [0]
  for (let i = 1; i < points.length; i++) at.push(at[i - 1]! + distance(points[i - 1]!, points[i]!))
  return { points: [...points], at, length: at.at(-1) ?? 0 }
}

/** Position and direction after walking `travelled` along the route. */
export function along(route: Route, travelled: number): Point & { dx: number; dy: number } {
  const last = route.points.length - 1
  let i = 1
  while (i < last && route.at[i]! < travelled) i++
  const a = route.points[i - 1] ?? route.points[0]!
  const b = route.points[i] ?? a
  const span = (route.at[i] ?? 0) - (route.at[i - 1] ?? 0)
  const t = span > 0 ? Math.min(1, Math.max(0, (travelled - route.at[i - 1]!) / span)) : 1
  return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t, dx: b.x - a.x, dy: b.y - a.y }
}
