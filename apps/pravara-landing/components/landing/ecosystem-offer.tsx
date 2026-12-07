import { ArrowUpRight } from "lucide-react";

import offer from "@/lib/ecosystem-offer.json";

// The one ecosystem offer this landing carries: a single worded cross-sell,
// not the ticker (RFC 0079 placement L-11, owner ruling 2026-12-06; rollout
// open item 4).
//
// It sits after Pravara's own ask (the demo request) and before the footer,
// so the host product speaks first. It prints no price and claims no
// integration: Cotiza → Pravara order intake is switched off, so the copy
// says it is a separate product. The link carries the placement id as
// `utm_content` and opens Cotiza's pricing in a new tab; `rel="noopener"`
// without `noreferrer` follows the estate's own-site link policy (keep the
// Referer between MADFAM sites, drop the opener).
//
// Mounted only by marketing-landing.tsx, which only `/` renders. The guard in
// components/__tests__/ecosystem-offer-surfaces.test.ts holds both.

export function EcosystemOffer() {
  return (
    <aside
      aria-label={offer.wording.regionLabel}
      data-testid="ecosystem-offer"
      data-placement-id={offer.placementId}
      className="bg-background py-10"
    >
      <div className="mx-auto flex max-w-6xl flex-col gap-5 px-4 sm:px-6 md:flex-row md:items-center md:justify-between md:gap-12 lg:px-8">
        <p className="max-w-3xl text-pretty text-base leading-relaxed text-muted-foreground">
          <span className="font-semibold text-foreground">
            {offer.wording.name}
          </span>{" "}
          {offer.wording.text}
        </p>
        <a
          href={offer.href}
          target="_blank"
          rel="noopener"
          className="group inline-flex h-11 shrink-0 items-center gap-2 self-start rounded-lg border border-border bg-card px-5 text-sm font-medium text-foreground transition-colors duration-150 ease-out hover:bg-accent md:self-auto"
        >
          {offer.wording.linkLabel}
          <ArrowUpRight
            aria-hidden="true"
            className="h-4 w-4 text-muted-foreground transition-transform duration-150 ease-out group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-foreground"
          />
          <span className="sr-only"> {offer.wording.newTabNote}</span>
        </a>
      </div>
    </aside>
  );
}
