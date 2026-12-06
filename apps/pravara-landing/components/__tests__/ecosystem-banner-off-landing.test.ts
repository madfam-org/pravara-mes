/**
 * Guards the MADFAM ecosystem banner rules of 2026-12-06 on this landing:
 *   - the standing rule (UI-6): the banner never renders inside an app;
 *   - owner ruling CS-3 (RFC 0079): the full ticker comes off every landing page
 *     too, until a single-offer placement is ruled for this product.
 *
 * So no route file and no layout mounts the banner. The component files may
 * stay; mounting one again is a product decision that needs the owner's ruling
 * on that placement, and this test changes with it.
 */
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

const ROOT = path.resolve(__dirname, "..", "..");
const APP = path.join(ROOT, "app");
const COMPONENTS = path.join(ROOT, "components");

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full) : [full];
  });
}

const rel = (file: string) => path.relative(ROOT, file).split(path.sep).join("/");
const sources = (dir: string) => walk(dir).filter((file) => /\.(tsx|ts|jsx|js)$/.test(file));
const MOUNTS_BANNER = /\bEcosystemBanner(Client)?\b/;
// The mount component and the vendored package: they may stay, unmounted.
const isBannerFile = (file: string) =>
  rel(file) === "components/EcosystemBannerClient.tsx" ||
  rel(file).startsWith("components/ecosystem-banner-vendor/");

describe("ecosystem banner stays off the landing (CS-3, 2026-12-06)", () => {
  it("reads the app tree (a guard that read nothing must not pass)", () => {
    const files = sources(APP).map(rel);
    expect(files).toContain("app/layout.tsx");
    expect(files).toContain("app/page.tsx");
  });

  it("is mounted by no route file and no layout", () => {
    const mounting = sources(APP)
      .filter((file) => MOUNTS_BANNER.test(readFileSync(file, "utf8")))
      .map(rel);
    expect(mounting).toEqual([]);
  });

  it("is mounted by no other component either", () => {
    const mounting = sources(COMPONENTS)
      .filter((file) => !isBannerFile(file))
      .filter((file) => !file.includes(`${path.sep}__tests__${path.sep}`))
      .filter((file) => MOUNTS_BANNER.test(readFileSync(file, "utf8")))
      .map(rel);
    expect(mounting).toEqual([]);
  });
});
