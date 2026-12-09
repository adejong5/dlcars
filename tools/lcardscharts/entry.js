// Duotronic LCARS's side of the bundle: what LCARdS's chart card does around its
// option builders (lcards-chart.js and chart-series-fetcher.js), with the
// readings handed over by the server instead of fetched from Home Assistant.
// Everything that decides how a chart looks is LCARdS's own code; keep this
// file to the card's glue, in the card's words.

import { setVars, readVar, element } from './shims.js';
import { echarts } from '@lcards/charts/echarts/modules/base.js';
import '@lcards/charts/echarts/modules/svg.js';
import '@lcards/charts/echarts/modules/pie.js';
import '@lcards/charts/echarts/modules/gauge.js';
import '@lcards/charts/echarts/modules/radar.js';
import '@lcards/charts/echarts/modules/treemap.js';
import '@lcards/charts/echarts/modules/calendar.js';
import '@lcards/charts/echarts/modules/sankey.js';
import '@lcards/charts/echarts/modules/sunburst.js';
import '@lcards/charts/echarts/modules/themeRiver.js';
import '@lcards/charts/echarts/modules/polarBar.js';
import '@lcards/charts/echarts/modules/candlestick.js';
import '@lcards/charts/echarts/modules/boxplot.js';
import { buildChartOptions } from '@lcards/charts/chart-options-builder.js';
import { normalizeChartSources, normalizeStateBands } from '@lcards/charts/chart-sources.js';
import { windowPoints } from '@lcards/charts/chart-series-fetcher.js';
import { computeSpan } from '@lcards/charts/chart-span.js';
import { chartStyleDefaults } from '@lcards/charts/chart-types.js';
import { historyStatesToPoints, toNumericValue } from '@lcards/core/data-sources/ha-history-utils.js';
import { resolveColor } from '@lcards/core/themes/resolve-color.js';
import { createTimelineColorer } from '@lcards/utils/ha-state-color.js';
import { deepMerge } from '@lcards/utils/deepMerge.js';

/**
 * A chart to draw, from the server.
 * @typedef {Object} Request
 * @property {Record<string, any>} config - an lcards-chart card config
 * @property {Record<string, {state: string, attributes: Record<string, any>}>} states - the entities' current states
 * @property {Array<any[]|null>} rows - per source: history rows ({s, a, lu}) or statistics rows; null when unread
 * @property {Array<any[]|null>} band_rows - per state band: history rows
 * @property {number} now - ms since the epoch
 * @property {number} width - px
 * @property {number} height - px
 * @property {string} time_zone - Home Assistant's
 * @property {string} language
 * @property {Record<string, string>} vars - CSS variables, for colours
 * @property {Record<string, any>} tokens - LCARdS theme tokens the chart's defaults read
 */

/**
 * Draw a chart to an SVG document.
 * @param {string} json - a Request
 * @returns {string}
 */
globalThis.dlcarsChart = function (json) {
  /** @type {Request} */
  const req = JSON.parse(json);
  setVars(req.vars);
  const { config, now } = req;
  const hass = fakeHass(req);

  // lcards-chart.js _startLoading(): the series and the window
  const series = normalizeChartSources(config);
  const bands = normalizeStateBands(config);
  const span = computeSpan({ graph_span: config.graph_span, span: config.span }, now, { timeZone: req.time_zone });

  // chart-series-fetcher.js: rows to points, then windowPoints()
  const points = series.map((s, i) => toPoints(s, req.rows?.[i], span, now));
  const bandPoints = bands.map((b, i) => toPoints(b, req.band_rows?.[i], span, now));

  // lcards-chart.js _buildChartOptions(): theme defaults under the card's style
  const userStyle = config.style || {};
  const style = deepMerge(chartStyleDefaults((path) => req.tokens?.[path], userStyle), userStyle);
  const option = buildChartOptions({
    config,
    style,
    series: series.map((s) => ({ ...s, ...seriesDisplay(s, req.states) })),
    points,
    span,
    size: [req.width, req.height],
    hass,
    element,
    timeline: timelineContext(req),
    bands,
    bandPoints,
    reducedMotion: true
  });
  option.animation = false;

  const chart = echarts.init(null, null, { renderer: 'svg', ssr: true, width: req.width, height: req.height });
  try {
    chart.setOption(option);
    return chart.renderToSVGString();
  } finally {
    chart.dispose();
  }
};

/** A series' rows as points in its window (chart-series-fetcher.js). */
function toPoints(series, rows, span, now) {
  if (!Array.isArray(rows)) return undefined;
  let raw;
  if (series.kind === 'statistics') {
    // _startStatistics()
    const { type } = series.statistics;
    raw = rows
      .map((row) => {
        const t = typeof row.start === 'number' ? row.start : new Date(row.start).getTime();
        const v = series.fetchMinMax
          ? (Number.isFinite(row.min) && Number.isFinite(row.max) ? [row.min, row.max] : null)
          : toNumericValue(row[type]);
        return { t, v };
      })
      .filter((p) => Number.isFinite(p.t) && p.v !== null);
  } else {
    raw = historyStatesToPoints(rows, series);
  }
  return windowPoints(series, raw, span, now);
}

/** A series' legend name and unit (lcards-chart.js _seriesDisplay()). */
function seriesDisplay(series, states) {
  const entity = series.entity ? states?.[series.entity] : null;
  const name = series.name ?? entity?.attributes?.friendly_name ?? series.entity;
  const unit = series.unit ?? (series.attribute ? undefined : entity?.attributes?.unit_of_measurement);
  return { name, unit };
}

/** The timeline's states, colours and words (lcards-chart.js _timelineContext()). */
function timelineContext(req) {
  const stateObjFor = (id) => {
    const st = req.states?.[id];
    return st ? { entity_id: id, ...st } : null;
  };
  return {
    stateObjFor,
    colorer: createTimelineColorer(readVar),
    resolve: (value) => resolveColor(value, { concrete: true, element }),
    formatState: (stateObj, state) => req.words?.[stateObj?.entity_id]?.[state] ?? state
  };
}

/** The parts of Home Assistant's hass object the chart code reads. */
function fakeHass(req) {
  return {
    states: Object.fromEntries(Object.entries(req.states || {}).map(([id, st]) => [id, { entity_id: id, ...st }])),
    locale: { language: req.language || 'en', number_format: 'language', time_format: 'language' },
    language: req.language || 'en',
    config: { time_zone: req.time_zone, unit_system: {} }
  };
}
