"use client";

import { useState } from "react";
import { formatMoney, humanizeMarketStatus } from "../shared/format";
import type { ValuationResponse } from "../shared/types";

type Props = {
  result: ValuationResponse;
};

function badgeClass(status: string | undefined): string {
  switch (status) {
    case "below_market":
      return "mpc-badge mpc-badge--below";
    case "in_market":
      return "mpc-badge mpc-badge--market";
    case "above_market":
      return "mpc-badge mpc-badge--above";
    default:
      return "mpc-badge mpc-badge--unknown";
  }
}

function labelClass(position: string, active: boolean): string {
  return `mpc-label${active ? " mpc-label--active" : ""}`;
}

export function ValuationResultCard({ result }: Props) {
  const [showDetails, setShowDetails] = useState(false);
  const status = result.market_status;

  return (
    <section className="market-price-card">
      {/* Header */}
      <div className="mpc-header">
        <h2 className="mpc-title">Рыночная цена</h2>
        <span className={badgeClass(status)}>
          {status ? humanizeMarketStatus(status) : "Оценка"}
        </span>
      </div>

      {/* Main price */}
      <p className="mpc-price-main">
        {formatMoney(result.p50)}
      </p>

      {/* Range */}
      <p className="mpc-price-range">
        Интервал:{" "}
        <strong>{formatMoney(result.p10)}</strong>
        {" — "}
        <strong>{formatMoney(result.p90)}</strong>
      </p>

      {/* Market status bar */}
      <div className="mpc-bar">
        <div
          className={`mpc-bar__seg mpc-bar__seg--below${status === "below_market" ? " mpc-bar__seg--market" : ""}`}
        />
        <div
          className={`mpc-bar__seg${status === "in_market" ? " mpc-bar__seg--market" : status && status !== "below_market" && status !== "above_market" ? " mpc-bar__seg--market" : ""}`}
          style={status === "in_market" ? {} : status ? {} : { background: "var(--brand)" }}
        />
        <div
          className={`mpc-bar__seg mpc-bar__seg--above${status === "above_market" ? " mpc-bar__seg--market" : ""}`}
        />
      </div>
      <div className="mpc-labels">
        <span className={labelClass("below", status === "below_market")}>
          Заниженная
        </span>
        <span className={labelClass("market", status === "in_market" || !status)}>
          Рыночная
        </span>
        <span className={labelClass("above", status === "above_market")}>
          Высокая
        </span>
      </div>

      {/* Divider */}
      <div className="mpc-divider" />

      {/* Meta info */}
      <div className="mpc-meta">
        <div className="mpc-meta-item">
          <span className="mpc-meta-label">Надёжность</span>
          <span className="mpc-meta-value">
            {Math.round((result.confidence_score ?? 0) * 100)}%
          </span>
        </div>
        <div className="mpc-meta-item">
          <span className="mpc-meta-label">Аналогов</span>
          <span className="mpc-meta-value">
            {result.comparables?.length ?? 0}
          </span>
        </div>
        <div className="mpc-meta-item">
          <span className="mpc-meta-label">Модель</span>
          <span className="mpc-meta-value">
            {result.model_name}
          </span>
        </div>
        <div className="mpc-meta-item">
          <span className="mpc-meta-label">Версия</span>
          <span className="mpc-meta-value">
            {result.model_version}
          </span>
        </div>
      </div>

      {/* Summary */}
      <p className="mpc-summary">{result.summary}</p>

      {/* Details toggle */}
      <button
        className="button button-secondary"
        type="button"
        onClick={() => setShowDetails(!showDetails)}
        style={{ marginTop: 20, fontSize: 13 }}
      >
        {showDetails ? "Скрыть детали" : "Показать аналоги и факторы"}
      </button>

      {/* Expandable details */}
      {showDetails ? (
        <div style={{ marginTop: 20 }}>
          {result.factors?.length ? (
            <div className="factors-grid" style={{ marginBottom: 20 }}>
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
          ) : null}

          {result.comparables?.length ? (
            <>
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
                      <th>Похожесть</th>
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

              <div className="comparables-notes" style={{ marginTop: 14 }}>
                {result.comparables.map((item) => (
                  <div key={`${item.listing_id}-reason`} className="status-card">
                    <strong>{item.listing_id}</strong>
                    <div>{item.match_reason}</div>
                  </div>
                ))}
              </div>
            </>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
