import fs from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const rootDir = path.resolve(__dirname, '..')
const distDir = path.join(rootDir, 'dist')
const ssrDir = path.join(rootDir, 'dist-ssr')
const htmlPath = path.join(distDir, 'index.html')
const ssrEntryPath = path.join(ssrDir, 'entry-server.js')

const template = await fs.readFile(htmlPath, 'utf8')
const { render } = await import(pathToFileURL(ssrEntryPath).href)
const appHtml = render()

const rootMarker = '<div id="root"></div>'
if (!template.includes(rootMarker)) {
  throw new Error(`Expected ${rootMarker} placeholder in ${htmlPath}`)
}

const prerendered = template.replace(rootMarker, `<div id="root">${appHtml}</div>`)

// Sanity-check that plain SSR HTML tables and schema are present in the built output.
const requiredSnippets = [
  '<table',
  'id="specs"',
  'id="compare"',
  'id="faq"',
  'application/ld+json',
  'SoftwareApplication',
  'FAQPage',
]

for (const snippet of requiredSnippets) {
  if (!prerendered.includes(snippet)) {
    throw new Error(`Prerender verification failed: missing "${snippet}" in ${htmlPath}`)
  }
}

const jsonLdMatch = prerendered.match(
  /<script type="application\/ld\+json">([\s\S]*?)<\/script>/,
)
if (!jsonLdMatch) {
  throw new Error(`Prerender verification failed: missing JSON-LD script in ${htmlPath}`)
}
const parsedSchema = JSON.parse(jsonLdMatch[1])
const graphTypes = (parsedSchema['@graph'] ?? []).map((node) => node['@type'])
if (!graphTypes.includes('SoftwareApplication') || !graphTypes.includes('FAQPage')) {
  throw new Error(`Prerender verification failed: unexpected JSON-LD @graph types: ${graphTypes.join(', ')}`)
}

await fs.writeFile(htmlPath, prerendered, 'utf8')
await fs.rm(ssrDir, { recursive: true, force: true })

console.log(`Prerendered ${htmlPath} (${prerendered.length} bytes)`)
