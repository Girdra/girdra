// Checks the interface texts: no visible text outside src/locales, no unknown, unused or incomplete message.
// See docs/translations.md. A line with an `i18n-ignore` comment is skipped by the hard-coded text check.
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import ts from 'typescript5'
import { parse } from 'vue/compiler-sfc'

const ELEMENT = 1
const TEXT = 2
const INTERPOLATION = 5
const ATTRIBUTE = 6
const DIRECTIVE = 7

/** Names that stay the same in every language. */
const NAMES = new Set(
  [
    'Girdra, GitHub, GitHub Actions, GitHub App, Google, OIDC, MCP, API, PKCE, HTTPS, STARTTLS, S3, VAPID',
    'Issues, Pull request, Pull request review, Push, Workflow run, Workflow job, Check run, Metadata, Checks',
    'Contents, Pull requests, Ctrl, Alt, Tab, Enter, Escape, Home, End, Backspace, Delete, Space',
  ]
    .join(', ')
    .split(', '),
)
const VISIBLE_ATTRIBUTE =
  /^(aria-label|aria-description|aria-valuetext|alt|title|placeholder|label|description|hint|text|summary|confirm-label|empty-text)$/
const letters = /\p{L}{2}/u

/** Text for a person: words with a capital or an accent, not an identifier, a class list or a selector. */
function looksLikeText(value) {
  const text = value.trim()
  if (!letters.test(text) || NAMES.has(text)) return false
  if (/[À-ÖØ-öø-ÿŒœ’“”«»…]/.test(text)) return true
  if (/^[A-Z][a-z]+$/.test(text)) return true
  // Words separated by one space: each word is matched once, so that no input makes the engine backtrack.
  return /^[A-Z][\w'-]*[,.:]? \S+(?: \S+)* ?$/.test(text) && !/[[\]=<>]/.test(text)
}

/** A word next to a value: `${count} items`. Selectors, addresses and class names have other signs. */
const isFragment = (text) =>
  /(^|[ …])\p{L}{2,}[ …:]/u.test(` ${text} `) && / /.test(text) && !/[-/[\]=<>#_{}]|px/.test(text)

const lineOf = (source, offset) => source.slice(0, offset).split('\n').length

const calleeName = (node) => (ts.isCallExpression(node) ? node.expression.getText() : '')

/** Literals that no reader of the interface sees: identifiers, technical errors, logs, comparisons, types. */
function isTechnical(node) {
  const parent = node.parent
  if (ts.isImportDeclaration(parent) || ts.isExportDeclaration(parent)) return true
  if (ts.isLiteralTypeNode(parent) || ts.isExternalModuleReference(parent)) return true
  if (ts.isPropertyAssignment(parent) && parent.name === node) return true
  if (ts.isElementAccessExpression(parent) || ts.isCaseClause(parent)) return true
  if (ts.isBinaryExpression(parent) && /^[!=]==?$/.test(parent.operatorToken.getText())) return true
  if (ts.isNewExpression(parent) && /Error|Exception/.test(parent.expression.getText())) return true
  return /^(console\.|t$|.*\.(setRequestHeader|get|set|has|matchMedia)$|pick$|createContext)/.test(
    calleeName(parent),
  )
}

/** Reads `t('key', { name })` calls and text literals in a piece of TypeScript. */
function readCode(code, report, visible = false) {
  const file = ts.createSourceFile('code.ts', code, ts.ScriptTarget.Latest, true)
  const isText = (value) =>
    looksLikeText(value) ||
    (visible && letters.test(value) && !NAMES.has(value) && !isExample(value))
  const visit = (node) => {
    if (ts.isCallExpression(node) && node.expression.getText() === 't') {
      const [key, params] = node.arguments
      if (key && ts.isStringLiteralLike(key)) {
        const names =
          params && ts.isObjectLiteralExpression(params)
            ? params.properties.map((entry) => entry.name?.getText().replace(/^'|'$/g, ''))
            : []
        report.message(
          key.text,
          params && !ts.isObjectLiteralExpression(params) ? null : names,
          node,
        )
      } else report.dynamicKey(node)
    }
    if (ts.isStringLiteralLike(node) && !isTechnical(node) && isText(node.text))
      report.text(node.text, node)
    if (ts.isTemplateExpression(node) && !isTechnical(node)) {
      const text = [node.head.text, ...node.templateSpans.map((span) => span.literal.text)].join(
        '…',
      )
      if (isFragment(text) || looksLikeText(text.replace(/^…+|…+$/g, '').replaceAll('…', ' X ')))
        report.text(text, node)
    }
    ts.forEachChild(node, visit)
  }
  visit(file)
}

function readTemplate(node, source, report) {
  const readExpression = (location, visible) => {
    const start = location.start.offset
    // Parentheses turn an object or a list of parameters into an expression of its own.
    readCode(`(${source.slice(start, location.end.offset)})`, report.at(start - 1), visible)
  }
  if (node.tag === 'MessageText') {
    const key = node.props.find((prop) => prop.type === ATTRIBUTE && prop.name === 'message')
    const slots = node.children.flatMap((child) =>
      (child.props ?? [])
        .filter((prop) => prop.type === DIRECTIVE && prop.name === 'slot')
        .map((prop) => prop.arg?.content),
    )
    const reporter = report.at(node.loc.start.offset)
    if (key) reporter.message(key.value.content, slots)
    else reporter.dynamicKey()
  }
  for (const prop of node.props ?? []) {
    if (prop.type === ATTRIBUTE && prop.value) {
      const { content } = prop.value
      const visible =
        VISIBLE_ATTRIBUTE.test(prop.name) && !NAMES.has(content) && letters.test(content)
      if (visible && !isExample(content)) report.at(prop.loc.start.offset).text(content)
    } else if (prop.type === DIRECTIVE && prop.exp) {
      if (prop.name === 'slot') continue
      if (prop.name !== 'for')
        readExpression(prop.exp.loc, VISIBLE_ATTRIBUTE.test(prop.arg?.content ?? ''))
      else if (prop.forParseResult) readExpression(prop.forParseResult.source.loc)
    }
  }
  for (const child of node.children ?? []) {
    if (child.type === TEXT) {
      const content = child.content.trim()
      if (letters.test(content) && !NAMES.has(content))
        report.at(child.loc.start.offset).text(content)
    } else if (child.type === INTERPOLATION) readExpression(child.content.loc, true)
    else if (child.type === ELEMENT) readTemplate(child, source, report)
  }
}

/** Technical examples of a value to type: an address, a domain, an identifier. */
const isExample = (content) =>
  /^\S*(:\/\/|@|\.example|-east-|\+)\S*$/.test(content) ||
  /^\w+ <\S+@\S+>$/.test(content) ||
  /^[a-z.]+(\n[a-z.]+)*$/.test(content)

/** Reads one source file: the messages it uses and the visible texts it contains. */
export function readSource(path, source) {
  const uses = []
  const problems = []
  const lines = source.split('\n')
  const reportAt = (base) => ({
    at: reportAt,
    text(value, node) {
      const line = lineOf(source, base + (node?.getStart() ?? 0))
      const ignored = [lines[line - 1], lines[line - 2]].some((entry) =>
        entry?.includes('i18n-ignore'),
      )
      if (!ignored)
        problems.push(`${path}:${line} hard-coded text: ${JSON.stringify(value.trim())}`)
    },
    message(key, params, node) {
      uses.push({ key, params, where: `${path}:${lineOf(source, base + (node?.getStart() ?? 0))}` })
    },
    dynamicKey(node) {
      const where = `${path}:${lineOf(source, base + (node?.getStart() ?? 0))}`
      problems.push(`${where} t() needs a literal key, so that unused messages can be found`)
    },
  })
  if (path.endsWith('.vue')) {
    const { descriptor } = parse(source)
    for (const block of [descriptor.script, descriptor.scriptSetup])
      if (block) readCode(block.content, reportAt(block.loc.start.offset))
    if (descriptor.template) readTemplate(descriptor.template.ast, source, reportAt(0))
  } else readCode(source, reportAt(0))
  return { uses, problems }
}

export const placeholders = (message) =>
  [...new Set([...message.matchAll(/\{(\w+)\}/g)].map((match) => match[1]))].sort()

/** Compares the messages used by the sources with the ones of the reference language. */
export function checkUses(uses, messages) {
  const problems = []
  for (const { key, params, where } of uses) {
    // `count` also selects the plural form: a message may leave it out of its text.
    if (!(key in messages)) problems.push(`${where} unknown message: ${key}`)
    else if (params) {
      const expected = placeholders(messages[key]).join(', ')
      const given = params
        .filter(
          (name) =>
            name !== 'count' || /\{count\}/.test(messages[key]) || !messages[key].includes(' | '),
        )
        .sort()
        .join(', ')
      if (expected !== given)
        problems.push(`${where} ${key} expects { ${expected} } but receives { ${given} }`)
    }
  }
  const used = new Set(uses.map(({ key }) => key))
  for (const key of Object.keys(messages))
    if (!used.has(key)) problems.push(`en.json: unused message: ${key}`)
  return problems
}

/** Messages that a language lacks (displayed in English), has in excess or gives other variables. */
export function compareLanguages(reference, messages) {
  const problems = []
  for (const key of Object.keys(messages)) {
    if (!(key in reference)) problems.push(`unknown message: ${key}`)
    else if (placeholders(messages[key]).join() !== placeholders(reference[key]).join())
      problems.push(`${key} does not have the variables of the English message`)
  }
  return { missing: Object.keys(reference).filter((key) => !(key in messages)), problems }
}

const sourceFiles = (directory) =>
  readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) return sourceFiles(path)
    return /\.(vue|ts)$/.test(entry.name) && !/\.test\.ts$|\.d\.ts$/.test(entry.name) ? [path] : []
  })

// The component board and src/test are never shipped; src/i18n holds the names of the languages.
const WITHOUT_MESSAGES = /^src\/(views\/DesignSystemView\.vue|test\/|i18n\/)/

function main() {
  const root = fileURLToPath(new URL('..', import.meta.url))
  const locales = join(root, 'src/locales')
  const readMessages = (name) => JSON.parse(readFileSync(join(locales, name), 'utf8'))
  const english = readMessages('en.json')
  const uses = []
  const problems = []
  for (const file of sourceFiles(join(root, 'src'))) {
    const path = relative(root, file)
    const result = readSource(path, readFileSync(file, 'utf8'))
    uses.push(...result.uses)
    if (!WITHOUT_MESSAGES.test(path)) problems.push(...result.problems)
  }
  problems.push(...checkUses(uses, english))
  for (const name of readdirSync(locales).filter((entry) => entry !== 'en.json')) {
    const result = compareLanguages(english, readMessages(name))
    problems.push(...result.problems.map((problem) => `${name}: ${problem}`))
    // A missing message is not an error: it is displayed in English until somebody translates it.
    if (result.missing.length)
      console.log(
        `${name}: ${result.missing.length} missing messages\n  ${result.missing.join('\n  ')}`,
      )
  }
  for (const problem of problems) console.error(problem)
  if (problems.length) process.exitCode = 1
  else console.log(`${Object.keys(english).length} messages checked.`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main()
