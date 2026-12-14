/**
 * resolveOverviewDisplay: outline (short synopsis) vs overview (full
 * plot) combination for the detail page overview section.
 */
import { describe, it, expect } from 'vitest';
import { resolveOverviewDisplay } from '@/lib/overviewDisplay';

describe('resolveOverviewDisplay', () => {
  it('falls back to outline when overview is missing', () => {
    expect(resolveOverviewDisplay(undefined, 'Short synopsis.')).toEqual({
      lead: '',
      body: 'Short synopsis.',
    });
    expect(resolveOverviewDisplay('', 'Short synopsis.')).toEqual({
      lead: '',
      body: 'Short synopsis.',
    });
  });

  it('uses overview alone when outline is missing', () => {
    expect(resolveOverviewDisplay('Full plot.', undefined)).toEqual({
      lead: '',
      body: 'Full plot.',
    });
  });

  it('suppresses the lead when outline equals the overview', () => {
    expect(resolveOverviewDisplay('Same text.', 'Same text.')).toEqual({
      lead: '',
      body: 'Same text.',
    });
  });

  it('suppresses the lead when outline is a prefix of the overview', () => {
    const plot = 'A hero rises. A long journey follows. The end.';
    expect(resolveOverviewDisplay(plot, 'A hero rises.')).toEqual({
      lead: '',
      body: plot,
    });
  });

  it('shows an independent outline as lead above the overview', () => {
    expect(resolveOverviewDisplay('Full plot text.', 'One-line hook.')).toEqual({
      lead: 'One-line hook.',
      body: 'Full plot text.',
    });
  });

  it('trims whitespace and tolerates null/undefined', () => {
    expect(resolveOverviewDisplay(null, null)).toEqual({ lead: '', body: '' });
    expect(resolveOverviewDisplay(undefined, undefined)).toEqual({ lead: '', body: '' });
    expect(resolveOverviewDisplay('  Plot.  ', '  Hook.  ')).toEqual({
      lead: 'Hook.',
      body: 'Plot.',
    });
    expect(resolveOverviewDisplay('   ', 'Hook.')).toEqual({ lead: '', body: 'Hook.' });
  });
});
