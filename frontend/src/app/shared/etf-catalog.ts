/**
 * Display metadata for every supported ETF — the single frontend list, used
 * by the return dropdowns, the portfolio allocator, and the results legend.
 * Must mirror `DefaultSupportedIndexes` in the backend's `indexservice.go`.
 */
export interface EtfCatalogEntry {
  /** Yahoo Finance ticker, as the API expects it (e.g., "SPY", "CSPX.L"). */
  symbol: string;

  /** Full display name (e.g., "S&P 500"). */
  name: string;

  /** Compact name for tight layouts like the portfolio allocator. */
  shortName: string;

  /** Short descriptor shown next to the name (issuer, asset class, or theme). */
  hint: string;

  /** Color used for charts, legends, and allocation bars. */
  color: string;
}

export const ETF_CATALOG: EtfCatalogEntry[] = [
  // US-listed
  { symbol: 'SPY', name: 'S&P 500', shortName: 'S&P 500', hint: 'SPDR', color: '#4361ee' },
  { symbol: 'QQQ', name: 'NASDAQ 100', shortName: 'NASDAQ 100', hint: 'Invesco', color: '#7c3aed' },
  { symbol: 'EFA', name: 'MSCI EAFE', shortName: 'MSCI EAFE', hint: 'iShares', color: '#0891b2' },
  {
    symbol: 'VTI',
    name: 'US Total Market',
    shortName: 'US Total Market',
    hint: 'Vanguard',
    color: '#059669',
  },
  {
    symbol: 'IEMG',
    name: 'Emerging Markets',
    shortName: 'Emerging Markets',
    hint: 'iShares',
    color: '#dc2626',
  },
  { symbol: 'GLD', name: 'Gold', shortName: 'Gold', hint: 'SPDR', color: '#d97706' },
  {
    symbol: 'TLT',
    name: 'US Bonds 20yr+',
    shortName: 'US Bonds 20yr+',
    hint: 'iShares',
    color: '#64748b',
  },
  // Europe-listed UCITS
  {
    symbol: 'CSPX.L',
    name: 'S&P 500 UCITS',
    shortName: 'S&P 500 UCITS',
    hint: 'UCITS',
    color: '#2563eb',
  },
  {
    symbol: 'VWCE.DE',
    name: 'FTSE All-World UCITS',
    shortName: 'FTSE All-World',
    hint: 'UCITS',
    color: '#6366f1',
  },
  // Shariah
  {
    symbol: 'ISDU.L',
    name: 'MSCI USA Islamic',
    shortName: 'MSCI USA Islamic',
    hint: 'Shariah',
    color: '#0d9488',
  },
  {
    symbol: 'IGDA.L',
    name: 'Global Developed Islamic',
    shortName: 'Global Dev. Islamic',
    hint: 'Shariah',
    color: '#b45309',
  },
];

/** Color for an ETF symbol, with a neutral fallback for unknown symbols. */
export function etfColor(symbol: string): string {
  return ETF_CATALOG.find(etf => etf.symbol === symbol)?.color ?? '#64748b';
}
