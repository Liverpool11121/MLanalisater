export type ValuationType = "residential" | "commercial";
export type JobStatus = "queued" | "processing" | "done" | "failed";
export type MarketStatus = "below_market" | "in_market" | "above_market";
export type SourceName = "manual" | "avito" | "cian" | "batch" | "sberbank_ast";

export type Factor = {
  name: string;
  direction: "positive" | "negative" | "neutral";
  strength: number;
  description: string;
};

export type Comparable = {
  listing_id: string;
  source_name: SourceName;
  source_url?: string;
  district?: string;
  area_total?: number;
  rooms?: number;
  floor?: number;
  condition?: string;
  listing_price?: number;
  adjusted_price: number;
  similarity_score: number;
  match_reason: string;
};

export type PropertyPayload = {
  property_type?: string;
  commercial_subtype?: string;
  address?: string;
  district?: string;
  latitude?: number;
  longitude?: number;
  area_total?: number;
  area_living?: number;
  area_kitchen?: number;
  rooms?: number;
  floor?: number;
  floors_total?: number;
  year_built?: number;
  condition?: string;
  has_balcony?: boolean;
  has_elevator?: boolean;
  has_parking?: boolean;
  has_separate_entrance?: boolean;
  line_type?: string;
  usage_type?: string;
  listing_price?: number;
};

export type ValuationResponse = {
  valuation_id: string;
  valuation_type: ValuationType;
  valuation_method: string;
  model_id?: string;
  model_name: string;
  model_version: string;
  feature_schema_version: string;
  p10: number;
  p50: number;
  p90: number;
  confidence_score: number;
  market_status?: MarketStatus;
  price_diff_abs?: number;
  price_diff_pct?: number;
  factors: Factor[];
  summary: string;
  comparables: Comparable[];
  data_source_summary: string;
  created_at: string;
};

export type ModelInfo = {
  id: string;
  display_name: string;
  valuation_types: ValuationType[];
  model_name: string;
  model_version: string;
  feature_schema_version: string;
  description?: string;
  metrics?: Record<string, unknown>;
  is_default: boolean;
};

export type JobResponse = {
  job_id: string;
  source_name: SourceName;
  model_id?: string;
  status: JobStatus;
  valuation_id?: string;
  result_valuation_ids?: string[];
  items_total: number;
  items_processed: number;
  items_succeeded: number;
  items_failed: number;
  error_message?: string;
  created_at: string;
  updated_at: string;
};

export type AcceptedResponse = {
  job_id: string;
  status: "accepted";
};

export type BatchUploadAcceptedResponse = AcceptedResponse & {
  items_total: number;
};
