import type {
  AcceptedResponse,
  BatchUploadAcceptedResponse,
  JobResponse,
  ModelInfo,
  PropertyPayload,
  ValuationResponse,
  ValuationType
} from "./types";

const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080";
const API_KEY = process.env.NEXT_PUBLIC_API_KEY;

type RequestOptions = {
  rawBody?: boolean;
};

async function request<T>(
  path: string,
  init?: RequestInit,
  options?: RequestOptions
): Promise<T> {
  const headers = new Headers(init?.headers);
  if (API_KEY) {
    headers.set("X-API-Key", API_KEY);
  }
  if (!options?.rawBody && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  let response: Response;
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      ...init,
      headers,
      cache: "no-store"
    });
  } catch {
    throw new Error(
      `Backend недоступен по адресу ${API_BASE_URL}. Проверьте backend, worker и PostgreSQL, затем откройте .run/logs/backend.log.`
    );
  }

  if (!response.ok) {
    let message = `Запрос завершился со статусом ${response.status}`;
    try {
      const data = (await response.json()) as {
        error?: { message?: string };
        detail?: string;
      };
      if (data?.error?.message) message = data.error.message;
      if (data?.detail) message = data.detail;
    } catch {
      // ignore response parsing
    }
    throw new Error(message);
  }

  return (await response.json()) as T;
}

export function getApiBaseUrl() {
  return API_BASE_URL;
}

export function evaluateByPayload(
  valuationType: ValuationType,
  property: PropertyPayload,
  modelId?: string
) {
  return request<ValuationResponse>("/api/v1/valuation/by-payload", {
    method: "POST",
    body: JSON.stringify({
      valuation_type: valuationType,
      model_id: modelId,
      property
    })
  });
}

export function evaluateByUrl(url: string, modelId?: string) {
  return request<AcceptedResponse>("/api/v1/valuation/by-url", {
    method: "POST",
    body: JSON.stringify({ url, model_id: modelId })
  });
}

export function createBatch(urls: string[], modelId?: string) {
  return request<AcceptedResponse>("/api/v1/batch", {
    method: "POST",
    body: JSON.stringify({ urls, model_id: modelId })
  });
}

export function uploadBatchCsv(file: File, modelId?: string) {
  const formData = new FormData();
  formData.append("file", file);
  if (modelId) {
    formData.append("model_id", modelId);
  }
  return request<BatchUploadAcceptedResponse>(
    "/api/v1/batch/upload",
    {
      method: "POST",
      body: formData
    },
    { rawBody: true }
  );
}

export function getJob(jobId: string) {
  return request<JobResponse>(`/api/v1/jobs/${jobId}`);
}

export function getValuation(valuationId: string) {
  return request<ValuationResponse>(`/api/v1/valuation/${valuationId}`);
}

export async function listModels() {
  const payload = await request<{ models: ModelInfo[] }>("/api/v1/models");
  return payload.models;
}
