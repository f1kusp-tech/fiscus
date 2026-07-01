import { copyFileSync, existsSync } from 'node:fs'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const env = resolve(root, '.env')
const example = resolve(root, '.env.example')

if (!existsSync(example)) {
  console.error('.env.example not found')
  process.exit(1)
}

if (existsSync(env)) {
  console.log('.env already exists — skipped')
} else {
  copyFileSync(example, env)
  console.log('Created .env from .env.example')
}
