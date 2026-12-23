import type { Metadata } from 'next'
import { notFound } from 'next/navigation'
import { publicConfig } from '@/lib/config'
import { KitchenSink } from './kitchen-sink'

export const metadata: Metadata = { title: 'Kitchen sink', robots: { index: false } }

/** Every shared component in every state. Exists only outside production. */
export default function Page() {
  if (publicConfig(process.env).environment === 'production') notFound()
  return <KitchenSink />
}
