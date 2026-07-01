import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { resolve } from 'node:path'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))

function findCompose() {
  const candidates = [
    ['docker', 'compose'],
    ['docker-compose'],
  ]
  for (const cmd of candidates) {
    const check = spawnSync(cmd[0], [...cmd.slice(1), 'version'], {
      stdio: 'ignore',
      shell: process.platform === 'win32',
    })
    if (check.status === 0) {
      return cmd
    }
  }
  console.error(
    'Docker Compose not found.\n' +
      'Install Docker Desktop (Windows/macOS) or docker-compose-plugin (Linux).',
  )
  process.exit(1)
}

const compose = findCompose()
const args = process.argv.slice(2)

const result = spawnSync(compose[0], [...compose.slice(1), ...args], {
  cwd: root,
  stdio: 'inherit',
  shell: process.platform === 'win32',
})

process.exit(result.status ?? 1)
