// Fails when a relative link or an anchor of the documentation leads nowhere.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'

const root = join(import.meta.dirname, '..')
const files = ['.', 'docs'].flatMap((directory) =>
  readdirSync(join(root, directory)).filter((name) => name.endsWith('.md')).map((name) => join(root, directory, name)))
const text = (file) => readFileSync(file, 'utf8').replace(/^```[\s\S]*?^```/gm, '')
// The anchors that GitHub gives to titles.
const anchors = (file) => [...text(file).matchAll(/^#+ (.+)$/gm)].map(([, title]) =>
  title.toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').replace(/ /g, '-'))

for (const file of files) {
  for (const [, link] of text(file).matchAll(/(?:\]\(|src=")([^)"\s]+)/g)) {
    if (/^[a-z]+:/.test(link)) continue
    const [path, anchor] = link.split('#')
    const target = path ? resolve(dirname(file), path) : file
    if (!existsSync(target) || (anchor && !anchors(target).includes(anchor))) {
      console.error(`${file}: broken link ${link}`)
      process.exitCode = 1
    }
  }
}
