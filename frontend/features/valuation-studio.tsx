"use client";

import { startTransition, useEffect, useMemo, useState } from "react";

import {
  evaluateByPayload,
  evaluateByUrl,
  getApiBaseUrl,
  getJob,
  getValuation,
  listModels,
  uploadBatchCsv
} from "../shared/api";
import type {
  JobResponse,
  ModelInfo,
  PropertyPayload,
  ValuationResponse,
  ValuationType
} from "../shared/types";
import { JobStatusCard } from "../widgets/job-status-card";
import { ValuationResultCard } from "../widgets/valuation-result-card";

type Mode = "manual" | "url" | "batch";

type ManualFormState = {
  propertyType: string;
  commercialSubtype: string;
  district: string;
  areaTotal: string;
  rooms: string;
  floor: string;
  floorsTotal: string;
  condition: string;
  listingPrice: string;
};

const initialFormState: ManualFormState = {
  propertyType: "apartment",
  commercialSubtype: "office",
  district: "Primorsky",
  areaTotal: "42.5",
  rooms: "2",
  floor: "7",
  floorsTotal: "16",
  condition: "renovated",
  listingPrice: "8450000"
};

export function ValuationStudio() {
  const [mode, setMode] = useState<Mode>("manual");
  const [valuationType, setValuationType] = useState<ValuationType>("residential");
  const [manualForm, setManualForm] = useState<ManualFormState>(initialFormState);
  const [urlValue, setUrlValue] = useState("");
  const [batchFile, setBatchFile] = useState<File | null>(null);
  const [models, setModels] = useState<ModelInfo[]>([]);
  const [selectedModelId, setSelectedModelId] = useState("comparables_v1");
  const [job, setJob] = useState<JobResponse | null>(null);
  const [results, setResults] = useState<ValuationResponse[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [isPending, setIsPending] = useState(false);

  const apiBaseUrl = useMemo(() => getApiBaseUrl(), []);
  const availableModels = useMemo(
    () => models.filter((model) => model.valuation_types.includes(valuationType)),
    [models, valuationType]
  );
  const selectedModel = availableModels.find((model) => model.id === selectedModelId);

  useEffect(() => {
    listModels()
      .then((nextModels) => {
        startTransition(() => {
          setModels(nextModels);
          const defaultModel = nextModels.find((model) => model.is_default) ?? nextModels[0];
          if (defaultModel) {
            setSelectedModelId(defaultModel.id);
          }
        });
      })
      .catch(() => startTransition(() => setModels([])));
  }, []);

  useEffect(() => {
    if (!job || job.status === "done" || job.status === "failed") {
      return;
    }

    const timer = window.setInterval(async () => {
      try {
        const nextJob = await getJob(job.job_id);
        startTransition(() => setJob(nextJob));

        if (nextJob.status === "done") {
          const nextResults = await loadJobResults(nextJob);
          startTransition(() => {
            setResults(nextResults);
            setError(null);
          });
        }

        if (nextJob.status === "failed") {
          startTransition(() => {
            setError(nextJob.error_message ?? "Фоновая обработка завершилась с ошибкой.");
          });
        }
      } catch (pollError) {
        startTransition(() => {
          setError(
            pollError instanceof Error
              ? pollError.message
              : "Не удалось получить статус задания."
          );
        });
      }
    }, 700);

    return () => window.clearInterval(timer);
  }, [job]);

  useEffect(() => {
    setManualForm((current) => ({
      ...current,
      propertyType: valuationType === "residential" ? "apartment" : "commercial_unit"
    }));
  }, [valuationType]);

  useEffect(() => {
    if (!availableModels.length) {
      return;
    }
    if (!availableModels.some((model) => model.id === selectedModelId)) {
      const defaultModel = availableModels.find((model) => model.is_default) ?? availableModels[0];
      setSelectedModelId(defaultModel.id);
    }
  }, [availableModels, selectedModelId]);

  function updateField<K extends keyof ManualFormState>(
    key: K,
    value: ManualFormState[K]
  ) {
    setManualForm((current) => ({ ...current, [key]: value }));
  }

  function resetTransientState() {
    setError(null);
    setResults([]);
    setJob(null);
  }

  function buildManualPayload(): PropertyPayload {
    const payload: PropertyPayload = {
      property_type: manualForm.propertyType || undefined,
      district: manualForm.district || undefined,
      area_total: numberOrUndefined(manualForm.areaTotal),
      floor: integerOrUndefined(manualForm.floor),
      floors_total: integerOrUndefined(manualForm.floorsTotal),
      condition: manualForm.condition || undefined,
      listing_price: numberOrUndefined(manualForm.listingPrice)
    };

    if (valuationType === "residential") {
      payload.rooms = integerOrUndefined(manualForm.rooms);
    } else {
      payload.commercial_subtype = manualForm.commercialSubtype || undefined;
    }

    return payload;
  }

  async function submitManual() {
    try {
      setIsPending(true);
      resetTransientState();
      const valuation = await evaluateByPayload(valuationType, buildManualPayload(), selectedModelId);
      startTransition(() => setResults([valuation]));
    } catch (submitError) {
      startTransition(() => {
        setError(
          submitError instanceof Error
            ? submitError.message
            : "Не удалось выполнить оценку."
        );
      });
    } finally {
      setIsPending(false);
    }
  }

  async function submitUrl() {
    try {
      setIsPending(true);
      resetTransientState();
      const accepted = await evaluateByUrl(urlValue.trim(), selectedModelId);
      const initialJob = await getJob(accepted.job_id);
      startTransition(() => setJob(initialJob));
    } catch (submitError) {
      startTransition(() => {
        setError(
          submitError instanceof Error
            ? submitError.message
            : "Не удалось отправить ссылку на обработку."
        );
      });
    } finally {
      setIsPending(false);
    }
  }

  async function submitBatch() {
    try {
      if (!batchFile) {
        throw new Error("Выберите CSV-файл с колонкой url.");
      }

      setIsPending(true);
      resetTransientState();
      const accepted = await uploadBatchCsv(batchFile, selectedModelId);
      const initialJob = await getJob(accepted.job_id);
      startTransition(() => setJob(initialJob));
    } catch (submitError) {
      startTransition(() => {
        setError(
          submitError instanceof Error
            ? submitError.message
            : "Не удалось отправить batch-файл."
        );
      });
    } finally {
      setIsPending(false);
    }
  }

  async function openValuation(valuationId: string) {
    try {
      const valuation = await getValuation(valuationId);
      startTransition(() => setResults([valuation]));
    } catch (loadError) {
      startTransition(() => {
        setError(
          loadError instanceof Error
            ? loadError.message
            : "Не удалось открыть результат оценки."
        );
      });
    }
  }

  return (
    <div className="page-shell">
      <section className="hero">
        <div className="hero-kicker">Strict MVP</div>
        <div className="hero-grid">
          <div>
            <h1 className="hero-title">
              Сервис оценки недвижимости на локальной базе аналогов
            </h1>
            <p className="hero-copy">
              Go backend отвечает за публичный API, PostgreSQL, jobs и orchestration.
              Python ml-service считает цену методом comparables_engine_v1: подбирает
              аналоги, строит интервал p10/p50/p90 и объясняет ключевые факторы.
            </p>
          </div>
          <div className="hero-meta">
            <div className="meta-card">
              <p className="meta-label">Публичный API</p>
              <p className="meta-value">{apiBaseUrl}</p>
            </div>
            <div className="meta-card">
              <p className="meta-label">Источники</p>
              <p className="meta-value">Avito, Cian, Sberbank-AST, manual payload, seed dataset</p>
            </div>
            <div className="meta-card">
              <p className="meta-label">Текущий engine</p>
              <p className="meta-value">comparables_engine_v1 без ручного обучения</p>
            </div>
          </div>
        </div>
      </section>

      <section className="studio">
        <div className="panel">
          <h2 className="panel-title">Запуск оценки</h2>
          <p className="panel-copy">
            Выберите сценарий, заполните данные и отправьте запрос в backend. Для
            async-сценариев прогресс показывается справа.
          </p>

          <div className="toggle-row">
            <button
              className={`toggle ${mode === "manual" ? "toggle-active" : ""}`}
              type="button"
              onClick={() => {
                setMode("manual");
                resetTransientState();
              }}
            >
              Ручной ввод
            </button>
            <button
              className={`toggle ${mode === "url" ? "toggle-active" : ""}`}
              type="button"
              onClick={() => {
                setMode("url");
                resetTransientState();
              }}
            >
              Оценка по ссылке
            </button>
            <button
              className={`toggle ${mode === "batch" ? "toggle-active" : ""}`}
              type="button"
              onClick={() => {
                setMode("batch");
                resetTransientState();
              }}
            >
              Batch CSV
            </button>
          </div>

          <div className="toggle-row">
            <button
              className={`toggle ${valuationType === "residential" ? "toggle-active" : ""}`}
              type="button"
              onClick={() => setValuationType("residential")}
            >
              Жилая недвижимость
            </button>
            <button
              className={`toggle ${valuationType === "commercial" ? "toggle-active" : ""}`}
              type="button"
              onClick={() => setValuationType("commercial")}
            >
              Коммерческая недвижимость
            </button>
          </div>

          <label className="field field-wide" style={{ marginBottom: 18 }}>
            <span className="label">ML model</span>
            <select
              className="select"
              value={selectedModelId}
              onChange={(event) => setSelectedModelId(event.target.value)}
            >
              {(availableModels.length
                ? availableModels
                : [
                    {
                      id: "comparables_v1",
                      display_name: "Comparables Engine v1",
                      valuation_types: ["residential", "commercial"] as ValuationType[],
                      model_name: "comparables_engine_v1",
                      model_version: "",
                      feature_schema_version: "",
                      is_default: true
                    }
                  ]
              ).map((model) => (
                <option key={model.id} value={model.id}>
                  {model.display_name}
                </option>
              ))}
            </select>
            {selectedModel ? (
              <span className="hint">
                {selectedModel.model_name} - {selectedModel.feature_schema_version}
                {typeof selectedModel.metrics?.mape === "number"
                  ? ` - MAPE ${Math.round(Number(selectedModel.metrics.mape) * 100)}%`
                  : ""}
              </span>
            ) : null}
          </label>

          {mode === "manual" ? (
            <>
              <div className="form-grid">
                <label className="field">
                  <span className="label">Тип объекта</span>
                  <select
                    className="select"
                    value={manualForm.propertyType}
                    onChange={(event) => updateField("propertyType", event.target.value)}
                  >
                    {valuationType === "residential" ? (
                      <>
                        <option value="apartment">Квартира</option>
                        <option value="studio">Студия</option>
                        <option value="apartment_plus">Квартира улучшенной планировки</option>
                      </>
                    ) : (
                      <>
                        <option value="commercial_unit">Коммерческое помещение</option>
                        <option value="office">Офис</option>
                        <option value="retail">Street retail</option>
                      </>
                    )}
                  </select>
                </label>

                {valuationType === "commercial" ? (
                  <label className="field">
                    <span className="label">Подтип</span>
                    <select
                      className="select"
                      value={manualForm.commercialSubtype}
                      onChange={(event) =>
                        updateField("commercialSubtype", event.target.value)
                      }
                    >
                      <option value="office">Офис</option>
                      <option value="retail">Торговое помещение</option>
                      <option value="free_use">Свободное назначение</option>
                    </select>
                  </label>
                ) : (
                  <label className="field">
                    <span className="label">Комнаты</span>
                    <input
                      className="input"
                      inputMode="numeric"
                      value={manualForm.rooms}
                      onChange={(event) => updateField("rooms", event.target.value)}
                    />
                  </label>
                )}

                <label className="field">
                  <span className="label">Район</span>
                  <input
                    className="input"
                    value={manualForm.district}
                    onChange={(event) => updateField("district", event.target.value)}
                    placeholder="Primorsky"
                  />
                </label>

                <label className="field">
                  <span className="label">Площадь, м²</span>
                  <input
                    className="input"
                    inputMode="decimal"
                    value={manualForm.areaTotal}
                    onChange={(event) => updateField("areaTotal", event.target.value)}
                  />
                </label>

                <label className="field">
                  <span className="label">Этаж</span>
                  <input
                    className="input"
                    inputMode="numeric"
                    value={manualForm.floor}
                    onChange={(event) => updateField("floor", event.target.value)}
                  />
                </label>

                <label className="field">
                  <span className="label">Этажность</span>
                  <input
                    className="input"
                    inputMode="numeric"
                    value={manualForm.floorsTotal}
                    onChange={(event) => updateField("floorsTotal", event.target.value)}
                  />
                </label>

                <label className="field">
                  <span className="label">Состояние</span>
                  <select
                    className="select"
                    value={manualForm.condition}
                    onChange={(event) => updateField("condition", event.target.value)}
                  >
                    <option value="renovated">После ремонта</option>
                    <option value="good">Хорошее</option>
                    <option value="fitted_out">С отделкой</option>
                    <option value="shell_and_core">Под чистовую отделку</option>
                  </select>
                </label>

                <label className="field">
                  <span className="label">Цена объявления, ₽</span>
                  <input
                    className="input"
                    inputMode="decimal"
                    value={manualForm.listingPrice}
                    onChange={(event) => updateField("listingPrice", event.target.value)}
                  />
                </label>
              </div>

              <div className="actions">
                <button
                  className="button button-primary"
                  type="button"
                  onClick={submitManual}
                  disabled={isPending}
                >
                  {isPending ? "Считаем..." : "Оценить объект"}
                </button>
                <span className="hint">
                  Результат возвращается сразу и уже включает аналоги из seed dataset.
                </span>
              </div>
            </>
          ) : null}

          {mode === "url" ? (
            <>
              <div className="form-grid">
                <label className="field field-wide">
                  <span className="label">URL объявления</span>
                  <input
                    className="input"
                    value={urlValue}
                    onChange={(event) => setUrlValue(event.target.value)}
                    placeholder="https://www.avito.ru/... или https://www.cian.ru/... или https://utp.sberbank-ast.ru/..."
                  />
                </label>
              </div>

              <div className="actions">
                <button
                  className="button button-primary"
                  type="button"
                  onClick={submitUrl}
                  disabled={isPending}
                >
                  {isPending ? "Создаём job..." : "Запустить async-обработку"}
                </button>
                <span className="hint">
                  URL flow использует HTML-only парсеры Avito, Cian и Sberbank-AST, затем ищет аналоги
                  в PostgreSQL.
                </span>
              </div>
            </>
          ) : null}

          {mode === "batch" ? (
            <>
              <div className="form-grid">
                <label className="field field-wide">
                  <span className="label">CSV-файл</span>
                  <input
                    className="input"
                    type="file"
                    accept=".csv,text/csv"
                    onChange={(event) => setBatchFile(event.target.files?.[0] ?? null)}
                  />
                </label>
              </div>

              <div className="status-card" style={{ marginBottom: 18 }}>
                <strong>Формат файла</strong>
                <div style={{ marginTop: 8 }}>
                  Поддерживается CSV с колонкой <code>url</code>. Каждая строка должна
                  содержать ссылку на одно объявление Avito, Cian или Sberbank-AST.
                </div>
                {batchFile ? (
                  <div style={{ marginTop: 8 }}>Выбран файл: {batchFile.name}</div>
                ) : null}
              </div>

              <div className="actions">
                <button
                  className="button button-primary"
                  type="button"
                  onClick={submitBatch}
                  disabled={isPending}
                >
                  {isPending ? "Отправляем batch..." : "Загрузить batch CSV"}
                </button>
                <span className="hint">
                  Batch создаёт одно асинхронное задание и сохраняет список valuation
                  results.
                </span>
              </div>
            </>
          ) : null}

          {error ? <div className="error-box">{error}</div> : null}
        </div>

        <div className="panel">
          <h2 className="panel-title">Статус и результат</h2>
          <p className="panel-copy">
            Для URL и batch-сценариев здесь отображается progress задания. После
            завершения справа показываются готовые оценки.
          </p>

          <div className="status-stack">
            {job ? <JobStatusCard job={job} onOpenValuation={openValuation} /> : null}

            {results.length ? (
              <div className="results-stack">
                {results.map((result) => (
                  <ValuationResultCard key={result.valuation_id} result={result} />
                ))}
              </div>
            ) : (
              <div className="empty-state">
                <h3>Результат пока не получен</h3>
                <p>
                  Отправьте ручной payload, ссылку на объявление или batch CSV. После
                  этого здесь появятся интервал цены, рыночный статус, факторы и
                  выбранные аналоги.
                </p>
              </div>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}

async function loadJobResults(job: JobResponse) {
  const ids = job.result_valuation_ids?.length
    ? job.result_valuation_ids
    : job.valuation_id
      ? [job.valuation_id]
      : [];
  return Promise.all(ids.map((id) => getValuation(id)));
}

function numberOrUndefined(value: string) {
  if (!value.trim()) return undefined;
  const normalized = Number(value.replace(",", "."));
  return Number.isFinite(normalized) ? normalized : undefined;
}

function integerOrUndefined(value: string) {
  const parsed = numberOrUndefined(value);
  return typeof parsed === "number" ? Math.trunc(parsed) : undefined;
}
