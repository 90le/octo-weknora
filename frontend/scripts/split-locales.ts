import assert from 'node:assert/strict'
import { copyFileSync, cpSync, existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { collectLocaleKeys, LOCALE_BUNDLES, writePrunedLocaleFiles } from '../src/i18n/localeKeyAudit.ts'
import { DOMAIN_BY_NAMESPACE } from '../src/i18n/locales/domains.ts'

// Convert the current checkout including all branch-local keys. Never prune
// translations or fetch replacements from a different branch during a split.
const args = process.argv.slice(2)
assert.ok(!args.length || (args.length === 1 && args[0] === '--write'), 'Usage: split-locales.ts [--write]')
const source = join(dirname(fileURLToPath(import.meta.url)), '../src/i18n/locales')
const locales = Object.keys(LOCALE_BUNDLES) as (keyof typeof LOCALE_BUNDLES)[]
const original = new Map<string, string>()
const keys = [...collectLocaleKeys(LOCALE_BUNDLES['en-US'])].sort()
for (const locale of locales) {
  assert.ok(!existsSync(join(source, locale)), 'Already split or partial layout: ' + locale)
  const entry = join(source, locale + '.ts')
  original.set(entry, readFileSync(entry, 'utf8'))
  const bundle = LOCALE_BUNDLES[locale]
  assert.deepEqual([...collectLocaleKeys(bundle)].sort(), keys, 'Key mismatch: ' + locale)
  for (const namespace of Object.keys(bundle)) {
    assert.ok(Object.hasOwn(DOMAIN_BY_NAMESPACE, namespace), 'Unmapped namespace: ' + namespace)
  }
}

const temp = mkdtempSync(join(tmpdir(), 'octo-i18n-'))
try {
  writePrunedLocaleFiles(LOCALE_BUNDLES, temp)
  for (const locale of locales) {
    const loaded = await import(pathToFileURL(join(temp, locale + '.ts')).href)
    assert.deepEqual(loaded.default, LOCALE_BUNDLES[locale], 'Split changed translations: ' + locale)
  }
  console.log('Verified', locales.length, 'locales with', keys.length, 'keys each')
  if (args.includes('--write')) {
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
