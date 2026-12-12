import assert from 'node:assert/strict'
import { copyFileSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import ts from 'typescript'

import { collectLocaleKeys, LOCALE_BUNDLES } from '../src/i18n/localeKeyAudit.ts'
import { writeLocaleBarrelModule } from '../src/i18n/localeSerialize.ts'
import { DOMAIN_BY_NAMESPACE, LOCALE_DOMAINS, type LocaleDomain } from '../src/i18n/locales/domains.ts'

// Convert the current checkout including all branch-local keys. Never prune
// translations or fetch replacements from a different branch during a split.
const args = process.argv.slice(2)
assert.ok(!args.length || (args.length === 1 && args[0] === '--write'), 'Usage: split-locales.ts [--write]')
const source = join(dirname(fileURLToPath(import.meta.url)), '../src/i18n/locales')
const locales = Object.keys(LOCALE_BUNDLES) as (keyof typeof LOCALE_BUNDLES)[]
const original = new Map<string, string>()
const split = locales.filter(locale => existsSync(join(source, locale)))
assert.ok(!split.length || split.length === locales.length, 'Partial locale conversion')
const keys = [...collectLocaleKeys(LOCALE_BUNDLES['en-US'])].sort()
for (const locale of locales) {
  const entry = join(source, locale + '.ts')
  original.set(entry, readFileSync(entry, 'utf8'))
  const bundle = LOCALE_BUNDLES[locale]
  assert.deepEqual([...collectLocaleKeys(bundle)].sort(), keys, 'Key mismatch: ' + locale)
  for (const namespace of Object.keys(bundle)) {
    assert.ok(Object.hasOwn(DOMAIN_BY_NAMESPACE, namespace), 'Unmapped namespace: ' + namespace)
  }
}

// Preserve each namespace exactly, including comments and multiline strings.
// Refuse source we cannot partition safely instead of normalizing it through JSON.
function splitSource(locale: string, root: string) {
  const entry = join(source, locale + '.ts')
  const text = original.get(entry)!
  const file = ts.createSourceFile(entry, text, ts.ScriptTarget.Latest)
  const [statement] = file.statements
  assert.ok(file.statements.length === 1 && ts.isExportAssignment(statement) &&
    ts.isObjectLiteralExpression(statement.expression), 'Expected one locale literal: ' + entry)
  const groups = new Map<LocaleDomain, string[]>()
  const seen = new Set<string>()
  const raw = statement.expression.properties.map(prop => {
    assert.ok(ts.isPropertyAssignment(prop) &&
      (ts.isIdentifier(prop.name) || ts.isStringLiteral(prop.name)), 'Unsupported namespace: ' + entry)
    const key = prop.name.text
    assert.ok(!seen.has(key), 'Duplicate namespace: ' + key)
    seen.add(key)
    const domain = DOMAIN_BY_NAMESPACE[key]
    const chunk = prop.getFullText(file)
    if (!groups.has(domain)) groups.set(domain, [])
    groups.get(domain)!.push(chunk)
    return chunk
  })
  const prefix = 'export default {' + raw.join(',')
  assert.ok(text.startsWith(prefix) && /^,?\s*}\s*;?\s*$/.test(text.slice(prefix.length)),
    'Unexpected syntax or comments outside locale namespaces: ' + entry)
  mkdirSync(join(root, locale))
  for (const domain of LOCALE_DOMAINS) {
    const content = (groups.get(domain) ?? []).join(',')
    writeFileSync(join(root, locale, domain + '.ts'), 'export default {' + content + '\n}\n', 'utf8')
  }
  writeLocaleBarrelModule(join(root, locale + '.ts'), locale, LOCALE_DOMAINS)
}

async function verifyDomains(locale: keyof typeof LOCALE_BUNDLES, root: string) {
  const merged: Record<string, unknown> = {}
  for (const domain of LOCALE_DOMAINS) {
    const mod = await import(pathToFileURL(join(root, locale, domain + '.ts')).href)
    for (const key of Object.keys(mod.default)) {
      assert.equal(DOMAIN_BY_NAMESPACE[key], domain, 'Wrong module: ' + locale + '.' + key)
      assert.ok(!Object.hasOwn(merged, key), 'Duplicate namespace: ' + locale + '.' + key)
      merged[key] = mod.default[key]
    }
  }
  assert.deepEqual(merged, LOCALE_BUNDLES[locale], 'Domain contents differ: ' + locale)
  const barrel = await import(pathToFileURL(join(root, locale + '.ts')).href)
  assert.deepEqual(barrel.default, merged, 'Entry omits a domain: ' + locale)
}

const temp = mkdtempSync(join(tmpdir(), 'octo-i18n-'))
try {
  for (const locale of locales) {
    if (!split.length) splitSource(locale, temp)
    await verifyDomains(locale, split.length ? source : temp)
  }
  console.log('Verified', locales.length, 'locales with', keys.length, 'keys each')
  if (split.length) {
    console.log('Already split. No files changed.')
  } else if (args.includes('--write')) {
    for (const [entry, contents] of original) {
      assert.equal(readFileSync(entry, 'utf8'), contents, 'Source changed during split: ' + entry)
    }
    for (const locale of locales) {
      cpSync(join(temp, locale), join(source, locale), { recursive: true, force: false, errorOnExist: true })
      copyFileSync(join(temp, locale + '.ts'), join(source, locale + '.ts'))
    }
  } else {
    console.log('Dry run. Pass --write to replace flat locale files with barrels and modules.')
  }
} finally {
  rmSync(temp, { recursive: true, force: true })
}
