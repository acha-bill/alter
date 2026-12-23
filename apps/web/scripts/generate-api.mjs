// Regenerates lib/api/schema.d.ts from the shared contract.
// The Docker build context is apps/web, so without the contract the committed file is used as is.
import { existsSync } from 'node:fs'
import { readFile, writeFile } from 'node:fs/promises'
import openapiTS, { astToString } from 'openapi-typescript'

const contract = new URL('../../../contracts/openapi.yaml', import.meta.url)
const output = new URL('../lib/api/schema.d.ts', import.meta.url)

if (!existsSync(contract)) {
  if (!existsSync(output)) throw new Error('No contract and no generated schema. Run npm run generate from the repository.')
  console.log('Contract not in this build context. Using the committed schema.')
} else {
  const next = `// Generated from contracts/openapi.yaml by npm run generate. Do not edit.\n${astToString(await openapiTS(contract))}`
  const previous = existsSync(output) ? await readFile(output, 'utf8') : ''
  if (next !== previous) await writeFile(output, next)
  console.log(next === previous ? 'API types are current.' : 'API types updated.')
}
