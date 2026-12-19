// The MADFAM scene tier (@madfam/scene-tier, solarpunk-foundry
// packages/scene-tier): one device check for every 3D view (owner,
// 2026-12-18). Pravara's 3D views are tools, so they use its capability half.
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { PRAVARA_TIER_KEY, readToolCapability, toolStillMessage } from '../scene-tier'

const UI = resolve(__dirname, '..', '..')
const VENDOR = join(UI, 'lib', 'scene-tier-vendor')

interface Source {
  readonly package: string
  readonly commit: string
  readonly dirty: boolean
  readonly files: Readonly<Record<string, string>>
}

const read = (path: string) => readFileSync(join(UI, path), 'utf8')
const withoutComments = (text: string) => text.replace(/\/\*[\s\S]*?\*\/|\/\/.*$/gm, '')

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) {
      return ['node_modules', '.next', '__tests__'].includes(name) || path === VENDOR ? [] : files(path)
    }
    return /\.(ts|tsx|js|jsx|mjs|cjs)$/.test(name) && !/\.test\.tsx?$/.test(name) ? [path] : []
  })
}

const gpu = { getParameter: () => 'test GPU', getExtension: () => null }
function stubContext(context: (kind: string, options?: { failIfMajorPerformanceCaveat?: boolean }) => unknown) {
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(
    context as unknown as HTMLCanvasElement['getContext'],
  )
}

describe('the MADFAM scene tier, vendored', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it("is the foundry's @madfam/scene-tier, every file unedited", () => {
    const source = JSON.parse(readFileSync(join(VENDOR, 'SOURCE.json'), 'utf8')) as Source
    expect(source.package).toBe('@madfam/scene-tier')
    expect(source.dirty).toBe(false)
    expect(source.commit).toMatch(/^[0-9a-f]{40}$/)
    for (const [name, sha] of Object.entries(source.files)) {
      const actual = createHash('sha256').update(new Uint8Array(readFileSync(join(VENDOR, name)))).digest('hex')
      expect(actual, name).toBe(sha)
    }
    const shipped = readdirSync(VENDOR).filter((name) => name !== 'SOURCE.json')
    expect(shipped.sort()).toEqual(Object.keys(source.files).sort())
    expect(PRAVARA_TIER_KEY).toBe('pravara.scene_tier.v1')
  })

  it('says plainly when the device cannot draw the 3D view', () => {
    stubContext(() => null)
    expect(readToolCapability()).toMatchObject({ tier: 'still', reason: 'no-webgl2' })
    expect(toolStillMessage('no-webgl2')).toMatch(/WebGL2 is not available/)
    // A context only without the performance caveat is a software renderer.
    vi.restoreAllMocks()
    stubContext((kind, options) => (kind === 'webgl2' && options?.failIfMajorPerformanceCaveat !== true ? gpu : null))
    expect(readToolCapability()).toMatchObject({ tier: 'still', reason: 'software-renderer' })
    expect(toolStillMessage('software-renderer')).toMatch(/software renderer/)
  })

  it('draws on a GPU, and reduced motion never hides the view', () => {
    stubContext((kind) => (kind === 'webgl2' ? gpu : null))
    const drawn = readToolCapability()
    expect(drawn.tier).not.toBe('still')
    expect(drawn.reason).toBeNull()
    const original = window.matchMedia
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      writable: true,
      value: (query: string) => ({ matches: query.includes('reduced-motion'), addEventListener() {}, removeEventListener() {} }),
    })
    try {
      expect(readToolCapability()).toEqual({ tier: drawn.tier, reason: null, reducedMotion: true })
    } finally {
      Object.defineProperty(window, 'matchMedia', { configurable: true, writable: true, value: original })
    }
  })

  it('is what every Pravara 3D view asks', () => {
    for (const view of [
      'components/factory-floor/FactoryFloor3D.tsx',
      'components/gcode/GCodeVisualization.tsx',
      'components/visualization/MultiToolVisualization.tsx',
    ]) {
      const text = withoutComments(read(view))
      expect(text, view).toContain('useToolCapability()')
      expect(text, view).toMatch(/<ViewerUnavailable reason=\{capability\.reason\}/)
      expect(text, view).toMatch(/dpr=\{capability\.tier === ['"]lite['"] \? 1 :/)
      expect(text, view).toContain('enableDamping={!')
      expect(text, view).toMatch(/!reducedMotion/)
    }
  })

  it('is the only device check any Pravara 3D view makes', () => {
    // A view asks `lib/scene-tier.ts`; nobody else probes WebGL, benchmarks the
    // GPU, reads the pointer, deviceMemory or hardwareConcurrency to pick a
    // quality, or gates 3D on Save-Data by hand. Exemptions carry their reason,
    // and one that no longer matches is itself a failure.
    const EXEMPT: Readonly<Record<string, string>> = {}
    const adHoc =
      /getContext\(\s*['"](?:webgl|experimental-webgl)|matchMedia\(\s*['"]\(pointer:\s*coarse\)|connection\??\.saveData|deviceMemory|hardwareConcurrency|useDetectGPU|detect-gpu/
    const matches = files(UI)
      .filter((path) => adHoc.test(withoutComments(readFileSync(path, 'utf8'))))
      .map((path) => relative(UI, path))
    expect(matches.filter((path) => EXEMPT[path] === undefined)).toEqual([])
    for (const path of Object.keys(EXEMPT)) expect(matches, `stale exemption: ${path}`).toContain(path)
  })
})
