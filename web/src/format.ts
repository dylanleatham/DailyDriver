import type { Car } from "./api";
import { EYEBROW_DAILY_SUFFIX, PRICE_NOT_SOLD, PRICE_UNKNOWN } from "./copy";

const eyebrowFormat = new Intl.DateTimeFormat("en-US", {
  timeZone: "America/Los_Angeles",
  weekday: "long",
  month: "long",
  day: "numeric",
});

export function eyebrowText(now: Date): string {
  return `${eyebrowFormat.format(now)} · ${EYEBROW_DAILY_SUFFIX}`;
}

export function formatPrice(car: Car): string {
  if (!car.in_production) return PRICE_NOT_SOLD;
  if (car.new_price_usd === null) return PRICE_UNKNOWN;
  return `$${Math.round(car.new_price_usd).toLocaleString("en-US")}`;
}

export function creditLine(car: Car): string | null {
  const credit = car.photo_credit;
  const source = car.photo_source;
  const license = car.photo_license;
  if (!credit && !source) return null;
  let line = "Photo: ";
  if (credit) {
    line += credit;
    if (source) line += ` · ${source}`;
  } else {
    line += source;
  }
  if (license) line += `, ${license}`;
  return line;
}
