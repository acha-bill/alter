import { api, call, type Schemas } from '@/lib/api/client'
import { ApiError } from '@/lib/api/errors'

const LONGEST_SIDE = 1600

/** Size that fits inside the limit without enlarging. */
export function fit(width: number, height: number, limit = LONGEST_SIDE) {
  const scale = Math.min(1, limit / Math.max(width, height))
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)) }
}

/** Draws the picture again as a JPEG. That makes it small, and drops hidden details such as where it was taken. */
async function prepare(file: File): Promise<Blob> {
  let picture: ImageBitmap
  try {
    picture = await createImageBitmap(file)
  } catch {
    throw new ApiError(422, 'unreadable', 'We could not open that picture. Choose a JPEG, PNG or WebP photo.')
  }
  const size = fit(picture.width, picture.height)
  const canvas = Object.assign(document.createElement('canvas'), size)
  const context = canvas.getContext('2d')!
  context.fillStyle = '#fff'
  context.fillRect(0, 0, size.width, size.height)
  context.drawImage(picture, 0, 0, size.width, size.height)
  picture.close()
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new ApiError(422, 'unreadable', 'We could not prepare that picture. Try another one.'))), 'image/jpeg', 0.86),
  )
}

/** XMLHttpRequest, because fetch cannot report how much has been sent. */
function send(url: string, headers: Record<string, string>, body: Blob, onProgress: (share: number) => void) {
  return new Promise<void>((resolve, reject) => {
    const failed = () => reject(new ApiError(0, 'upload_failed', 'The photo did not finish uploading. Check your connection and try again.'))
    const request = new XMLHttpRequest()
    request.open('PUT', url)
    // The browser sets Content-Length itself and refuses to let a page do it.
    for (const [name, value] of Object.entries(headers)) if (!/^(content-length|host)$/i.test(name)) request.setRequestHeader(name, value)
    request.upload.onprogress = (event) => event.lengthComputable && onProgress(event.loaded / event.total)
    request.onload = () => (request.status >= 200 && request.status < 300 ? resolve() : failed())
    request.onerror = request.ontimeout = failed
    request.timeout = 60_000
    request.send(body)
  })
}

export async function uploadPhoto(file: File, onProgress: (share: number) => void): Promise<Schemas['Me']> {
  const photo = await prepare(file)
  const { url, headers, key } = await call(api.POST('/v1/me/photo', { body: { content_type: 'image/jpeg', size: photo.size } }))
  await send(url, headers, photo, onProgress)
  return call(api.PUT('/v1/me/photo', { body: { key } }))
}
