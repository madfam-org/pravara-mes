/**
 * Guards the MADFAM ecosystem banner rules on this landing:
 *   - UI-6 (2026-12-06): the banner never renders inside an app;
 *   - CS-3 (2026-12-06, RFC 0079): never as the ticker of every product;
 *   - L-11 (2026-12-06, RFC 0079 R0): one worded offer, Cotiza Business
 *     (`cotiza__business`), on the landing `/` only, worded as a separate
 *     product, until its review date (CS-14).
 *
 * The guard fails when:
 *   - the ticker (EcosystemBanner / EcosystemBannerClient) is mounted anywhere;
 *   - the offer is mounted anywhere but marketing-landing.tsx, or that landing
 *     is rendered by any route but `/` (default-deny: a route added later
 *     carries nothing);
 *   - the pinned placement (id, offer, decision record, review date, link)
 *     changes, or its wording prints a price or claims an integration;
 *   - the review date has passed: an expired placement comes off (CS-14).
 */
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { render, screen } from "@testing-library/react";
import { createElement } from "react";
import { describe, expect, it } from "vitest";

import { EcosystemOffer } from "@/components/landing/ecosystem-offer";
import offer from "@/lib/ecosystem-offer.json";

const ROOT = path.resolve(__dirname, "..", "..");
const APP = path.join(ROOT, "app");
const SOURCE_DIRS = ["app", "components", "hooks", "lib"];

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full) : [full];
  });
}

const rel = (file: string) => path.relative(ROOT, file).split(path.sep).join("/");
const read = (file: string) => readFileSync(file, "utf8");
const sources = () =>
  SOURCE_DIRS.flatMap((dir) => walk(path.join(ROOT, dir)))
    .filter((file) => /\.(tsx|ts|jsx|js)$/.test(file))
    .filter((file) => !file.includes(`${path.sep}__tests__${path.sep}`));

/** The URL path of a route file under app/; route groups `(name)` are not part of it. */
function routeOf(file: string): string {
  const segments = path
    .relative(APP, path.dirname(file))
    .split(path.sep)
    .filter((segment) => segment && !/^\(.*\)$/.test(segment));
  return `/${segments.join("/")}`;
}

// The only routes that may render the offer: the landing, per owner ruling
// L-11. Changing this list is a product decision (an owner ruling).
const PINNED_OFFER_ROUTES: readonly string[] = ["/"];

const PINNED_PLACEMENT = {
  placementId: "rfc0079-l11-pravara-cotiza-business",
  offer: "cotiza__business",
  decisionRecord:
    "madfam-org/internal-devops:decisions/2026-12-06-offer-relations-r0-owner-rulings.md",
  reviewBy: "2027-03-06",
  linkHost: "cotiza.studio",
  utmSource: "mes.madfam.io",
} as const;

// A price, in any form the estate prints one: a currency sign or code, a figure
// (only «3D» is allowed), a period, or «free».
const PRICE =
  /[$€£]|\b(MXN|USD|EUR|IVA)\b|\d+(?!D\b)|\bal mes\b|\bpor mes\b|\bmensual\b|\bgratis\b|\/\s*(mes|año)\b/i;
// Words that would claim the two products are connected. The Cotiza → Pravara
// order intake is built but switched off, so none may appear.
const INTEGRATION =
  /integra|conect|sincroniz|automátic|directo a pravara|en pravara|con pravara|desde pravara/i;

describe("ecosystem offer surfaces (L-11)", () => {
  it("reads the app tree (a guard that read nothing must not pass)", () => {
    const files = sources().map(rel);
    expect(files).toContain("app/layout.tsx");
    expect(files).toContain("app/page.tsx");
    expect(files).toContain("components/landing/marketing-landing.tsx");
  });

  it("never mounts the ticker", () => {
    const tickerFile = (file: string) =>
      rel(file) === "components/EcosystemBannerClient.tsx" ||
      rel(file).startsWith("components/ecosystem-banner-vendor/");
    const mounting = sources()
      .filter((file) => !tickerFile(file))
      .filter((file) => /\bEcosystemBanner(Client)?\b/.test(read(file)))
      .map(rel);
    expect(mounting).toEqual([]);
  });

  it("mounts the offer once, in the landing composition, after Pravara's own ask", () => {
    const importers = sources()
      .filter((file) => /from ["']\.\/ecosystem-offer["']|from ["']@\/components\/landing\/ecosystem-offer["']/.test(read(file)))
      .map(rel);
    expect(importers).toEqual(["components/landing/marketing-landing.tsx"]);

    const landing = read(path.join(ROOT, "components", "landing", "marketing-landing.tsx"));
    expect(landing.match(/<EcosystemOffer\b/g)).toHaveLength(1);
    expect(landing.indexOf("<CtaSection")).toBeLessThan(landing.indexOf("<EcosystemOffer"));
    expect(landing.indexOf("<EcosystemOffer")).toBeLessThan(landing.indexOf("<LandingFooter"));
  });

  it("renders on the pinned routes and on no other route (default-deny)", () => {
    const routesRendering = sources()
      .filter((file) => rel(file).startsWith("app/"))
      .filter((file) => /\bMarketingLanding\b|<EcosystemOffer\b/.test(read(file)))
      .map((file) => {
        expect(path.basename(file)).toMatch(/^page\.(tsx|ts|jsx|js)$/);
        return routeOf(file);
      })
      .sort();
    expect(routesRendering).toEqual(PINNED_OFFER_ROUTES);

    const otherUsers = sources()
      .filter((file) => !rel(file).startsWith("app/"))
      .filter((file) => !rel(file).endsWith("marketing-landing.tsx"))
      .filter((file) => /<MarketingLanding\b/.test(read(file)))
      .map(rel);
    expect(otherUsers).toEqual([]);
  });
});

describe("ecosystem offer placement (RFC 0079 L-11)", () => {
  it("pins the ruled placement id, offer, decision record, review date and paths", () => {
    expect(offer.placementId).toBe(PINNED_PLACEMENT.placementId);
    expect(offer.offer).toBe(PINNED_PLACEMENT.offer);
    expect(offer.decisionRecord).toBe(PINNED_PLACEMENT.decisionRecord);
    expect(offer.reviewBy).toBe(PINNED_PLACEMENT.reviewBy);
    expect(offer.paths).toEqual(PINNED_OFFER_ROUTES);
  });

  it("links to the offer with the placement id as utm_content", () => {
    const url = new URL(offer.href);
    expect(url.protocol).toBe("https:");
    expect(url.hostname).toBe(PINNED_PLACEMENT.linkHost);
    expect(url.searchParams.get("utm_content")).toBe(PINNED_PLACEMENT.placementId);
    expect(url.searchParams.get("utm_source")).toBe(PINNED_PLACEMENT.utmSource);
    expect(url.searchParams.get("utm_medium")).toBe("ecosystem");
    expect(url.searchParams.get("utm_campaign")).toBe("banner");
  });

  it("is worded in Spanish, prints no price and claims no integration", () => {
    expect(offer.lang).toBe("es-MX");
    for (const text of Object.values(offer.wording)) {
      expect(text).not.toMatch(PRICE);
      expect(text).not.toMatch(INTEGRATION);
    }
    expect(offer.wording.text).toMatch(/se contrata por separado/);
  });

  it("renders the wording and one link that opens the offer in a new tab", () => {
    render(createElement(EcosystemOffer));
    const region = screen.getByRole("complementary", { name: offer.wording.regionLabel });
    expect(region.getAttribute("data-placement-id")).toBe(offer.placementId);
    expect(region.textContent).toContain(`${offer.wording.name} ${offer.wording.text}`);
    const links = region.querySelectorAll("a");
    expect(links).toHaveLength(1);
    expect(links[0].getAttribute("href")).toBe(offer.href);
    expect(links[0].getAttribute("target")).toBe("_blank");
    expect(links[0].getAttribute("rel")).toBe("noopener");
    expect(links[0].textContent).toContain(offer.wording.linkLabel);
  });

  it("is still inside its review date (CS-14: an expired placement comes off)", () => {
    const today = new Date().toISOString().slice(0, 10);
    if (today > offer.reviewBy) {
      throw new Error(
        `Placement ${offer.placementId} passed its review date ${offer.reviewBy} (CS-14). ` +
          "Take the offer off (remove <EcosystemOffer /> and empty the paths in lib/ecosystem-offer.json and this test) " +
          "or record a new owner ruling with a new review date.",
      );
    }
    expect(offer.reviewBy).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});
