import { Mesh, MeshGeometry, Shader, UniformGroup, type Texture } from 'pixi.js'
import type { WorldArt } from '../core/art'
import type { Textures } from './textures'

const vertex = /* glsl */ `
in vec2 aPosition;
out vec2 vWorld;
uniform mat3 uProjectionMatrix;
uniform mat3 uWorldTransformMatrix;
uniform mat3 uTransformMatrix;
void main() {
  vWorld = aPosition;
  gl_Position = vec4((uProjectionMatrix * uWorldTransformMatrix * uTransformMatrix * vec3(aPosition, 1.0)).xy, 0.0, 1.0);
}`

// Two slow layers of swell. Where their crests meet there is a thin bright line.
const fragment = /* glsl */ `
precision highp float;
in vec2 vWorld;
out vec4 finalColor;
uniform sampler2D uMask;
uniform vec2 uSize;
uniform float uTime;
uniform float uNight;
uniform vec3 uTint;
uniform vec3 uDeep;
uniform vec3 uMiddle;
uniform vec3 uBright;
float hash(vec2 p) { p = fract(p * vec2(123.34, 456.21)); p += dot(p, p + 45.32); return fract(p.x * p.y); }
float noise(vec2 p) {
  vec2 i = floor(p), f = fract(p);
  f = f * f * (3.0 - 2.0 * f);
  return mix(mix(hash(i), hash(i + vec2(1.0, 0.0)), f.x), mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), f.x), f.y);
}
void main() {
  vec2 uv = vWorld / uSize;
  vec2 inside = step(vec2(0.0), uv) * step(uv, vec2(1.0));
  float painted = inside.x * inside.y;
  float water = mix(1.0, texture(uMask, clamp(uv, 0.0, 1.0)).r, painted);
  if (water < 0.02) { finalColor = vec4(0.0); return; }
  vec2 p = vWorld * vec2(0.011, 0.026);
  float swell = noise(p * 0.7 + vec2(uTime * 0.10, uTime * 0.05));
  float a = noise(p + vec2(uTime * 0.16, -uTime * 0.07) + swell * 1.6);
  float b = noise(p * 1.7 - vec2(uTime * 0.12, uTime * 0.09) + swell);
  float line = 1.0 - smoothstep(0.0, 0.055, abs(a - b));
  float patches = smoothstep(0.42, 0.78, swell);
  float light = line * patches * mix(0.30, 0.20, uNight) * water;
  // The picture fades out at its border, so the sea is painted from there on in the same colours.
  vec2 edge = min(uv, 1.0 - uv) * uSize;
  float open = (1.0 - smoothstep(20.0, 230.0, min(edge.x, edge.y) + (swell - 0.5) * 120.0)) * water;
  float broad = noise(vWorld * vec2(0.0026, 0.0058) + vec2(uTime * 0.012, 0.0));
  float fine = noise(vWorld * vec2(0.021, 0.062) + vec2(uTime * 0.09, -uTime * 0.05) + swell * 2.0);
  float streak = noise(vWorld * vec2(0.008, 0.045) + vec2(-uTime * 0.06, uTime * 0.03) + broad * 2.0);
  float tone = broad * 0.45 + fine * 0.25 + streak * 0.55 - 0.12;
  vec3 sea = tone < 0.5 ? mix(uDeep, uMiddle, smoothstep(0.1, 0.5, tone)) : mix(uMiddle, uBright, smoothstep(0.5, 0.95, tone));
  sea *= uTint;
  vec3 glint = mix(vec3(0.93, 1.0, 0.97), vec3(0.62, 0.83, 0.90), uNight);
  float alpha = open + light * (1.0 - open);
  finalColor = vec4(sea * open * (1.0 - light) + glint * light, alpha);
}`

export type Water = { mesh: Mesh<MeshGeometry, Shader>; update: (time: number, night: number, tint: number) => void; destroy: () => void }

/** Dark, middle and light colour of the open sea, each channel from 0 to 1. */
export type Sea = [number[], number[], number[]]

/** The sea around the island and moving light on all water, drawn in one pass over the map. */
export function createWater(art: WorldArt, mask: Texture, day: Sea, night: Sea): Water {
  const reach = Math.max(art.width, art.height) * 1.5
  const corners = new Float32Array([-reach, -reach, art.width + reach, -reach, art.width + reach, art.height + reach, -reach, art.height + reach])
  const geometry = new MeshGeometry({ positions: corners, uvs: new Float32Array(8), indices: new Uint32Array([0, 1, 2, 0, 2, 3]) })
  const uniforms = new UniformGroup({
    uSize: { value: new Float32Array([art.width, art.height]), type: 'vec2<f32>' },
    uTime: { value: 0, type: 'f32' },
    uNight: { value: 0, type: 'f32' },
    uTint: { value: new Float32Array([1, 1, 1]), type: 'vec3<f32>' },
    uDeep: { value: new Float32Array(3), type: 'vec3<f32>' },
    uMiddle: { value: new Float32Array(3), type: 'vec3<f32>' },
    uBright: { value: new Float32Array(3), type: 'vec3<f32>' },
  })
  const tones = [uniforms.uniforms.uDeep, uniforms.uniforms.uMiddle, uniforms.uniforms.uBright]
  const shader = Shader.from({ gl: { vertex, fragment }, resources: { uMask: mask.source, water: uniforms } })
  const mesh = new Mesh({ geometry, shader })
  return {
    mesh,
    update(time, mix, tint) {
      uniforms.uniforms.uTime = time
      uniforms.uniforms.uNight = mix
      tones.forEach((tone, i) => {
        for (let c = 0; c < 3; c++) tone[c] = day[i]![c]! + (night[i]![c]! - day[i]![c]!) * mix
      })
      for (let c = 0; c < 3; c++) uniforms.uniforms.uTint[c] = ((tint >> (16 - c * 8)) & 255) / 255
    },
    destroy() {
      mesh.destroy()
      geometry.destroy(true)
      shader.destroy()
    },
  }
}

const MASK_WIDTH = 414

/** Reads the smallest picture of a plate. */
async function pixels(src: string, art: WorldArt): Promise<ImageData | null> {
  const response = await fetch(src)
  if (!response.ok) return null
  const picture = await createImageBitmap(await response.blob())
  const canvas = document.createElement('canvas')
  canvas.width = MASK_WIDTH
  canvas.height = Math.round((MASK_WIDTH * art.height) / art.width)
  const context = canvas.getContext('2d', { willReadFrequently: true })
  context?.drawImage(picture, 0, 0, canvas.width, canvas.height)
  picture.close()
  return context?.getImageData(0, 0, canvas.width, canvas.height) ?? null
}

/** The three sea colours, taken from open water near the border of the picture. */
function seaColours(image: ImageData, water: Uint8ClampedArray, fallback: string): Sea {
  const found: [number, number, number][] = []
  const { width, height, data } = image
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const border = Math.min(x, y, width - 1 - x, height - 1 - y)
      const i = (y * width + x) * 4
      if (border > 7 && border < 24 && water[i]! > 200) found.push([data[i]!, data[i + 1]!, data[i + 2]!])
    }
  }
  if (found.length < 50) {
    const value = Number.parseInt(fallback.slice(1), 16)
    const flat = [(value >> 16) & 255, (value >> 8) & 255, value & 255].map((c) => c / 255)
    return [flat.map((c) => c * 0.88), flat, flat.map((c) => Math.min(1, c * 1.12))]
  }
  found.sort((a, b) => a[0] + a[1] + a[2] - b[0] - b[1] - b[2])
  const average = (from: number, to: number) => {
    const part = found.slice(Math.floor(found.length * from), Math.ceil(found.length * to))
    return [0, 1, 2].map((c) => part.reduce((sum, colour) => sum + colour[c]!, 0) / part.length / 255)
  }
  return [average(0.03, 0.2), average(0.4, 0.6), average(0.8, 0.96)]
}

/** Finds the water in the smallest map pictures by its colour, so new art needs no extra file. */
export async function readWater(art: WorldArt, textures: Textures): Promise<{ mask: Texture; day: Sea; night: Sea } | null> {
  try {
    const [day, dark] = await Promise.all([pixels(art.day.sizes[0]!.src, art), art.night ? pixels(art.night.sizes[0]!.src, art) : null])
    if (!day || textures.closed) return null
    const mask = new ImageData(day.width, day.height)
    for (let i = 0; i < day.data.length; i += 4) {
      const red = day.data[i]!
      const green = day.data[i + 1]!
      const blue = day.data[i + 2]!
      // Sea and ponds are teal: far less red, with green and blue close together.
      const teal = Math.min(green, blue) - red
      const even = 1 - Math.min(1, Math.max(0, (Math.abs(green - blue) - 22) / 24))
      mask.data[i] = mask.data[i + 1] = mask.data[i + 2] = Math.min(1, Math.max(0, (teal - 45) / 45)) * even * 255
      mask.data[i + 3] = 255
    }
    const colours = seaColours(day, mask.data, art.day.water)
    return {
      mask: textures.draw(day.width, day.height, (context) => context.putImageData(mask, 0, 0)),
      day: colours,
      night: dark && art.night ? seaColours(dark, mask.data, art.night.water) : colours,
    }
  } catch {
    return null
  }
}
