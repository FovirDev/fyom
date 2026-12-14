// Resolves how the NFO outline (short synopsis) and plot (full text)
// combine on the detail page.
//
// - Only outline: it becomes the body (fallback so outline-only
//   libraries still show a synopsis).
// - Only overview: body is the overview, no lead.
// - Both, outline is the overview itself or its prefix: no lead
//   (scrapers commonly duplicate the opening sentences).
// - Both, independent short synopsis: lead shows above the body.

export interface OverviewDisplay {
  lead: string;
  body: string;
}

export function resolveOverviewDisplay(
  overview?: string | null,
  outline?: string | null
): OverviewDisplay {
  const plot = overview?.trim() ?? '';
  const short = outline?.trim() ?? '';

  if (!plot) return { lead: '', body: short };
  if (!short || short === plot || plot.startsWith(short)) {
    return { lead: '', body: plot };
  }
  return { lead: short, body: plot };
}
