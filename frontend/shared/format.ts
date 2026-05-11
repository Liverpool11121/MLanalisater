export function formatMoney(value: number | undefined) {
  if (typeof value !== "number" || Number.isNaN(value)) return "—";
  return new Intl.NumberFormat("ru-RU", {
    style: "currency",
    currency: "RUB",
    maximumFractionDigits: 0
  }).format(value);
}

export function formatPercent(value: number | undefined) {
  if (typeof value !== "number" || Number.isNaN(value)) return "—";
  return `${value.toFixed(2)}%`;
}

export function formatDate(value: string | undefined) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("ru-RU", {
    dateStyle: "medium",
    timeStyle: "short"
  }).format(new Date(value));
}

export function humanizeMarketStatus(
  status: "below_market" | "in_market" | "above_market" | undefined
) {
  switch (status) {
    case "below_market":
      return "Ниже рынка";
    case "above_market":
      return "Выше рынка";
    case "in_market":
      return "В рынке";
    default:
      return "Без статуса";
  }
}

export function humanizeJobStatus(status: string) {
  switch (status) {
    case "queued":
      return "В очереди";
    case "processing":
      return "Обрабатывается";
    case "done":
      return "Готово";
    case "failed":
      return "Ошибка";
    default:
      return status;
  }
}

export function humanizeValuationType(value: "residential" | "commercial") {
  return value === "residential" ? "Жилая недвижимость" : "Коммерческая недвижимость";
}
