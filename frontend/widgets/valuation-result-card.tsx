import {
  formatDate,
  formatMoney,
  formatPercent,
  humanizeMarketStatus,
  humanizeValuationType
} from "../shared/format";
import type { ValuationResponse } from "../shared/types";

type Props = {
  result: ValuationResponse;
};

export function ValuationResultCard({ result }: Props) {
  return (
    <section className="result-card">
      <div className="result-head">
        <div>
          <h2 className="result-title">Результат оценки</h2>
          <p className="result-subtitle">
            Метод {result.valuation_method} · модель {result.model_name} · версия{" "}
            {result.model_version}
          </p>
        </div>
        <div className="badge">{humanizeMarketStatus(result.market_status)}</div>
      </div>

      <div className="metrics-grid">
        <div className="metric">
          <span className="metric-label">P10</span>
          <span className="metric-value">{formatMoney(result.p10)}</span>
        </div>
        <div className="metric">
          <span className="metric-label">P50</span>
          <span className="metric-value">{formatMoney(result.p50)}</span>
        </div>
        <div className="metric">
          <span className="metric-label">P90</span>
          <span className="metric-value">{formatMoney(result.p90)}</span>
        </div>
      </div>

      <div className="meta-grid">
        <div className="status-card">
          <strong>Надёжность</strong>
          <div>{formatPercent(result.confidence_score * 100)}</div>
        </div>
        <div className="status-card">
          <strong>Отклонение от цены объявления</strong>
          <div>
            {formatMoney(result.price_diff_abs)} · {formatPercent(result.price_diff_pct)}
          </div>
        </div>
        <div className="status-card">
          <strong>Сегмент</strong>
          <div>{humanizeValuationType(result.valuation_type)}</div>
        </div>
        <div className="status-card">
          <strong>Создано</strong>
          <div>{formatDate(result.created_at)}</div>
        </div>
      </div>

      <div className="meta-grid">
        <div className="status-card">
          <strong>Источники данных</strong>
          <div>{result.data_source_summary}</div>
        </div>
        <div className="status-card">
          <strong>Версия схемы признаков</strong>
          <div>{result.feature_schema_version}</div>
        </div>
      </div>

      <div className="status-card" style={{ marginBottom: 18 }}>
        <strong>Краткое резюме</strong>
        <div style={{ marginTop: 8 }}>{result.summary}</div>
      </div>

      <div className="factors-grid">
        {result.factors.map((factor) => (
          <article key={`${factor.name}-${factor.direction}`} className="factor-card">
            <strong>{factor.name}</strong>
            <div className="factor-meta">
              Направление: {factor.direction} · Сила: {factor.strength.toFixed(2)}
            </div>
            <div style={{ marginTop: 10 }}>{factor.description}</div>
          </article>
        ))}
      </div>

      {result.comparables.length ? (
        <div className="comparables-section">
          <h3 className="section-title">Подобранные аналоги</h3>
          <div className="table-wrap">
            <table className="comparables-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Источник</th>
                  <th>Район</th>
                  <th>Площадь</th>
                  <th>Комнаты</th>
                  <th>Этаж</th>
                  <th>Цена</th>
                  <th>Скорр. цена</th>
                  <th>Similarity</th>
                </tr>
              </thead>
              <tbody>
                {result.comparables.map((item) => (
                  <tr key={item.listing_id}>
                    <td>{item.listing_id}</td>
                    <td>{item.source_name}</td>
                    <td>{item.district ?? "—"}</td>
                    <td>{item.area_total ?? "—"}</td>
                    <td>{item.rooms ?? "—"}</td>
                    <td>{item.floor ?? "—"}</td>
                    <td>{formatMoney(item.listing_price)}</td>
                    <td>{formatMoney(item.adjusted_price)}</td>
                    <td>{item.similarity_score.toFixed(2)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="comparables-notes">
            {result.comparables.map((item) => (
              <div key={`${item.listing_id}-reason`} className="status-card">
                <strong>{item.listing_id}</strong>
                <div>{item.match_reason}</div>
              </div>
            ))}
          </div>
        </div>
      ) : null}
    </section>
  );
}
