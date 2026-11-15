import { decodeSimulationParams, encodeSimulationParams } from './share-url.helper';
import { SimulationFormData } from './components/simulation-form/simulation-form.component';

/** Base form state shared by the cases below. */
const base: SimulationFormData = {
  mode: 'years',
  initialInvestment: 1000,
  monthlyContribution: 500,
  contributionGrowthRate: 0,
  contributionGrowthAmount: 0,
  years: 10,
  indexSymbol: 'SPY',
};

describe('share-url helper', () => {
  it('round-trips a years simulation', () => {
    expect(decodeSimulationParams(encodeSimulationParams(base))).toEqual(base);
  });

  it('accepts the full 1–50 year range the backend allows', () => {
    const params = (years: number): URLSearchParams => encodeSimulationParams({ ...base, years });

    expect(decodeSimulationParams(params(50))?.years).toBe(50);
    expect(decodeSimulationParams(params(51))).toBeNull();
    expect(decodeSimulationParams(params(0))).toBeNull();
  });

  it('writes rates without trailing zeros', () => {
    const params = encodeSimulationParams({
      ...base,
      indexSymbol: undefined,
      annualReturnRate: 7,
      contributionGrowthRate: 2.5,
    });

    expect(params.get('rate')).toBe('7');
    expect(params.get('growth')).toBe('2.5');
  });

  it('round-trips a FIRE plan', () => {
    const data: SimulationFormData = {
      ...base,
      mode: 'fire',
      years: undefined,
      monthlySpending: 2200,
      currentAge: 30,
      retirementAge: 50,
      endAge: 90,
      successRate: 95,
    };

    expect(decodeSimulationParams(encodeSimulationParams(data))).toEqual(data);
  });

  it('rejects a FIRE plan whose ages are out of order', () => {
    const params = (retirementAge: number, endAge: number): URLSearchParams =>
      encodeSimulationParams({
        ...base,
        mode: 'fire',
        monthlySpending: 2200,
        currentAge: 30,
        retirementAge,
        endAge,
        successRate: 95,
      });

    expect(decodeSimulationParams(params(30, 90))).toBeNull();
    expect(decodeSimulationParams(params(50, 50))).toBeNull();
  });

  it('round-trips a portfolio', () => {
    const data: SimulationFormData = {
      ...base,
      indexSymbol: undefined,
      portfolio: [
        { symbol: 'SPY', weight: 60 },
        { symbol: 'GLD', weight: 40 },
      ],
    };

    expect(encodeSimulationParams(data).get('pf')).toBe('SPY:60,GLD:40');
    expect(decodeSimulationParams(encodeSimulationParams(data))).toEqual(data);
  });
});
