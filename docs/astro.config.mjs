// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import theme from '@afakt/starlight-theme'
import react from '@astrojs/react'
import starlight from '@astrojs/starlight'
import { defineConfig } from 'astro/config'

export default defineConfig({
  integrations: [
    react(),
    starlight({
      title: 'awerk',
      customCss: ['./src/brand.css'],
      plugins: [theme],
      sidebar: [
        { label: 'Manual', items: [{ autogenerate: { directory: 'manual' } }] },
        { label: 'Knowledge base', items: [{ autogenerate: { directory: 'knowledge' } }] },
      ],
    }),
  ],
  vite: { ssr: { noExternal: ['@afakt/ui', '@afakt/tokens'] } },
})
