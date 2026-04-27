import { formatDate, humanizeJobStatus } from "../shared/format";
import type { JobResponse } from "../shared/types";

type Props = {
  job: JobResponse;
  onOpenValuation?: (valuationId: string) => void;
};

const statusClassMap: Record<JobResponse["status"], string> = {
  queued: "status-queued",
  processing: "status-processing",
  done: "status-done",
  failed: "status-failed"
};

export function JobStatusCard({ job, onOpenValuation }: Props) {
  return (
    <section className="status-card">
      <div className="status-line">
        <strong>Статус задания</strong>
        <span className={`status-pill ${statusClassMap[job.status]}`}>
          {humanizeJobStatus(job.status)}
        </span>
      </div>

      <div className="meta-grid">
        <div>
          <strong>ID задания</strong>
          <div>{job.job_id}</div>
        </div>
        <div>
          <strong>Источник</strong>
          <div>{job.source_name}</div>
        </div>
        <div>
          <strong>Создано</strong>
          <div>{formatDate(job.created_at)}</div>
        </div>
        <div>
          <strong>Обновлено</strong>
          <div>{formatDate(job.updated_at)}</div>
        </div>
      </div>

      <div className="meta-grid" style={{ marginTop: 14 }}>
        <div>
          <strong>Всего элементов</strong>
          <div>{job.items_total}</div>
        </div>
        <div>
          <strong>Обработано</strong>
          <div>{job.items_processed}</div>
        </div>
        <div>
          <strong>Успешно</strong>
          <div>{job.items_succeeded}</div>
        </div>
        <div>
          <strong>С ошибкой</strong>
          <div>{job.items_failed}</div>
        </div>
      </div>

      {job.result_valuation_ids?.length ? (
        <div className="status-links">
          {job.result_valuation_ids.map((valuationId) => (
            <button
              key={valuationId}
              className="button button-secondary"
              type="button"
              onClick={() => onOpenValuation?.(valuationId)}
            >
              Открыть {valuationId}
            </button>
          ))}
        </div>
      ) : null}

      {job.error_message ? (
        <div className="error-box" style={{ marginTop: 14 }}>
          {job.error_message}
        </div>
      ) : null}
    </section>
  );
}
