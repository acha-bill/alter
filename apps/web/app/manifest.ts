import type { MetadataRoute } from 'next'

export default function manifest(): MetadataRoute.Manifest {
  return {
    id: '/world',
    name: 'Say Hi For Me',
    short_name: 'Say Hi For Me',
    description: 'Send your agent out to find your people.',
    start_url: '/world',
    scope: '/',
    display: 'standalone',
    background_color: '#f8efdc',
    theme_color: '#f8efdc',
    categories: ['social', 'lifestyle'],
    icons: [
      { src: '/art/icons/192.png', sizes: '192x192', type: 'image/png' },
      { src: '/art/icons/512.png', sizes: '512x512', type: 'image/png' },
      { src: '/art/icons/maskable.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
    ],
  }
}
