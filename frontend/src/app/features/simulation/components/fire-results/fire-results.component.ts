import {
  AfterViewInit,
  Component,
  ElementRef,
  Input,
  OnChanges,
  OnDestroy,
  ViewChild,
  effect,
  inject,
  signal,
} from '@angular/core';
import { CommonModule, CurrencyPipe, DecimalPipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Chart, ChartConfiguration, registerables } from 'chart.js';

import { FireLadderStep, FireProjection, FireResponse } from '../../../../core/models';
import { ThemeService } from '../../../../core/services';

Chart.register(...registerables);

/** Round up to 1, 2, or 5 times a power of ten, so the axis top is a clean number. */
function niceCeil(value: number): number {
  if (value <= 0) return 1;
  const magnitude = 10 ** Math.floor(Math.log10(value));
  const step = [1, 2, 5, 10].find(s => s * magnitude >= value) ?? 10;
  return step * magnitude;
}

/** Chart point: the portfolio at a given age, i.e. after each full year of the plan. */
interface AgePoint {
  age: number;
  retired: boolean;
  median: number;
  pessimistic: number;
  optimistic: number;
}

/**
 * Results of a FIRE plan: the FIRE number, the monthly saving to reach it,
 * the plan's portfolio over a lifetime, and the save-more-stop-earlier ladder.
 * All amounts are in today's euros, so there is no Today's € toggle here.
 */
@Component({
  selector: 'app-fire-results',
  standalone: true,
  imports: [CommonModule, CurrencyPipe, DecimalPipe, FormsModule],
  templateUrl: './fire-results.component.html',
  styleUrl: './fire-results.component.scss',
})
export class FireResultsComponent implements AfterViewInit, OnChanges, OnDestroy {
  @Input({ required: true }) result!: FireResponse;

  @ViewChild('chartCanvas') chartCanvas?: ElementRef<HTMLCanvasElement>;

  /** Monthly amount typed into the "I can invest" box; null until the user types. */
  readonly affordableSaving = signal<number | null>(null);

  private readonly themeService = inject(ThemeService);
  private chart: Chart | null = null;

  constructor() {
    // Recreate the chart on theme changes.
    effect(() => {
      this.themeService.theme();
      if (this.chart) {
        this.chart.destroy();
        this.chart = null;
        this.createChart();
      }
    });
  }

  ngAfterViewInit(): void {
    this.createChart();
  }

  ngOnChanges(): void {
    if (this.chart) {
      this.chart.destroy();
      this.chart = null;
      this.createChart();
    }
  }

  ngOnDestroy(): void {
    this.chart?.destroy();
  }

  /** Years between today and retirement. */
  get yearsSaving(): number {
    return this.result.summary.retirementAge - this.result.inputs.currentAge;
  }

  /** True when current savings alone already fund the plan. */
  get alreadyThere(): boolean {
    return this.result.summary.monthlySaving === 0;
  }

  /**
   * Ladder steps worth showing side by side: retiring five years earlier, the
   * chosen age, and five years later, when those ages are in the plan's range.
   */
  get ladderHighlights(): FireLadderStep[] {
    const age = this.result.summary.retirementAge;
    return [age - 5, age, age + 5]
      .map(a => this.result.ladder.find(step => step.retirementAge === a))
      .filter((step): step is FireLadderStep => step !== undefined);
  }

  /** Earliest retirement age the typed monthly saving affords, or null if none does. */
  get earliestAffordableAge(): number | null {
    const saving = this.affordableSaving();
    if (saving === null) return null;
    return this.result.ladder.find(step => step.monthlySaving <= saving)?.retirementAge ?? null;
  }

  /** What the plan invests in, for the methodology note (e.g., "SPY" or "SPY 60% · GLD 40%"). */
  get assetLabel(): string {
    const portfolio = this.result.summary.portfolio;
    if (portfolio?.length) return portfolio.map(p => `${p.symbol} ${p.weight}%`).join(' · ');
    return this.result.inputs.indexSymbol ?? '';
  }

  /** Handle edits to the "I can invest" box; empty input clears the answer. */
  onAffordableSavingChange(value: number | null): void {
    this.affordableSaving.set(value === null || Number.isNaN(value) ? null : Math.max(0, value));
  }

  /**
   * One point per year of age: today's savings, then the portfolio at the end
   * of each year, so the point labelled with the retirement age is the
   * portfolio on the day you stop working.
   */
  private get agePoints(): AgePoint[] {
    const { inputs, projections } = this.result;
    const points: AgePoint[] = [
      {
        age: inputs.currentAge,
        retired: false,
        median: inputs.currentSavings,
        pessimistic: inputs.currentSavings,
        optimistic: inputs.currentSavings,
      },
    ];
    projections.forEach((p: FireProjection, i: number) => {
      if ((i + 1) % 12 !== 0) return;
      points.push({
        age: inputs.currentAge + (i + 1) / 12,
        retired: p.retired,
        median: p.portfolioValue,
        pessimistic: p.pessimisticValue,
        optimistic: p.optimisticValue,
      });
    });
    return points;
  }

  /** Get theme-aware colors, matching the growth chart. */
  private get colors(): {
    text: string;
    textMuted: string;
    grid: string;
    saving: string;
    retired: string;
    band: string;
    badMarkets: string;
    fireLine: string;
    tooltipBg: string;
  } {
    return this.themeService.isDark()
      ? {
          text: '#fafafa',
          textMuted: '#737373',
          grid: '#26262b',
          saving: '#818cf8',
          retired: '#fbbf24',
          band: 'rgba(129, 140, 248, 0.15)',
          badMarkets: '#f87171',
          fireLine: '#4ade80',
          tooltipBg: '#131316',
        }
      : {
          text: '#09090b',
          textMuted: '#a3a3a3',
          grid: '#f0f0f0',
          saving: '#4f46e5',
          retired: '#b45309',
          band: 'rgba(79, 70, 229, 0.1)',
          badMarkets: '#b91c1c',
          fireLine: '#15803d',
          tooltipBg: '#09090b',
        };
  }

  private createChart(): void {
    const ctx = this.chartCanvas?.nativeElement.getContext('2d');
    if (!ctx || !this.result?.projections.length) return;
    this.chart = new Chart(ctx, this.buildConfig());
  }

  private buildConfig(): ChartConfiguration<'line'> {
    const points = this.agePoints;
    const colors = this.colors;
    const retireAge = this.result.summary.retirementAge;
    // The question is whether the money lasts in bad markets. Good and even
    // typical markets keep compounding through retirement and would flatten
    // everything else against the axis, so the scale follows the saving
    // phase, the FIRE number, and the bad case, and higher lines run off top
    const yMax = niceCeil(
      1.5 *
        Math.max(
          this.result.summary.fireNumber,
          ...points.map(p => (p.age <= retireAge ? p.median : p.pessimistic))
        )
    );
    const mono = "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace";
    const sans = 'Inter, -apple-system, BlinkMacSystemFont, sans-serif';

    return {
      type: 'line',
      data: {
        labels: points.map(p => p.age),
        datasets: [
          {
            label: 'Range (5–95%)',
            data: points.map(p => p.optimistic),
            borderWidth: 0,
            pointRadius: 0,
            backgroundColor: colors.band,
            fill: '+1',
          },
          {
            label: 'Bad markets (5%)',
            data: points.map(p => p.pessimistic),
            borderColor: colors.badMarkets,
            backgroundColor: colors.badMarkets,
            borderWidth: 1.5,
            borderDash: [3, 3],
            pointRadius: 0,
            tension: 0.25,
            fill: false,
          },
          {
            label: 'Saving',
            // Both phases include the retirement point so the lines join
            data: points.map(p => (p.age <= retireAge ? p.median : null)),
            borderColor: colors.saving,
            backgroundColor: colors.saving,
            borderWidth: 2.5,
            pointRadius: 0,
            tension: 0.25,
          },
          {
            label: 'Retired',
            data: points.map(p => (p.age >= retireAge ? p.median : null)),
            borderColor: colors.retired,
            backgroundColor: colors.retired,
            borderWidth: 2.5,
            pointRadius: 0,
            tension: 0.25,
          },
          {
            label: 'FIRE number',
            data: points.map(() => this.result.summary.fireNumber),
            borderColor: colors.fireLine,
            backgroundColor: colors.fireLine,
            borderWidth: 1.5,
            borderDash: [6, 4],
            pointRadius: 0,
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        devicePixelRatio: Math.max(window.devicePixelRatio || 1, 2),
        interaction: { mode: 'index', intersect: false },
        plugins: {
          legend: {
            display: true,
            position: 'top',
            align: 'end',
            labels: {
              usePointStyle: true,
              pointStyle: 'circle',
              boxWidth: 8,
              boxHeight: 8,
              padding: 16,
              color: colors.text,
              font: { size: 11, weight: 500, family: sans },
            },
          },
          tooltip: {
            backgroundColor: colors.tooltipBg,
            titleColor: '#ffffff',
            bodyColor: '#d4d4d4',
            borderColor: 'rgba(255,255,255,0.06)',
            borderWidth: 1,
            titleFont: { size: 12, weight: 600, family: sans },
            bodyFont: { size: 12, family: mono },
            padding: 10,
            cornerRadius: 6,
            boxPadding: 4,
            usePointStyle: true,
            filter: item => item.parsed.y !== null,
            callbacks: {
              title: items => `Age ${items[0]?.label}`,
              label: (context): string => {
                const value = context.parsed.y ?? 0;
                const label =
                  context.dataset.label === 'Range (5–95%)'
                    ? 'Good markets (95%)'
                    : context.dataset.label;
                return ` ${label}  €${value.toLocaleString('de-DE', { maximumFractionDigits: 0 })}`;
              },
            },
          },
        },
        scales: {
          x: {
            grid: { display: false },
            border: { color: colors.grid },
            ticks: {
              maxTicksLimit: 10,
              maxRotation: 0,
              font: { size: 10, family: mono },
              color: colors.textMuted,
            },
          },
          y: {
            beginAtZero: true,
            max: yMax,
            grid: { color: colors.grid, tickLength: 0 },
            border: { display: false },
            ticks: {
              callback: (value): string =>
                `€${Number(value).toLocaleString('de-DE', { notation: 'compact' })}`,
              font: { size: 10, family: mono },
              color: colors.textMuted,
              padding: 8,
            },
          },
        },
      },
    };
  }
}
