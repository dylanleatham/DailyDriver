import type { GarageCar } from "../api";

export const COPY = {
  heading: "Your garage",
  empty: "Your first car is waiting on Today.",
  emptyLink: "Go to Today",
  loading: "Loading your garage…",
  error: "Your garage didn't load.",
  retry: "Try again",
  extra: "Extra",
};

const dateFormat = new Intl.DateTimeFormat("en-US", {
  timeZone: "America/Los_Angeles",
  year: "numeric",
  month: "long",
  day: "numeric",
});

export function formatLearnedDate(iso: string): string {
  return dateFormat.format(new Date(iso));
}

export function countLine(total: number, cars: GarageCar[]): string {
  if (cars.length === 0) return `0 of ${total} cars`;
  const earliest = cars.reduce((min, c) =>
    Date.parse(c.learned_at) < Date.parse(min.learned_at) ? c : min,
  );
  return `${cars.length} of ${total} cars · since ${formatLearnedDate(earliest.learned_at)}`;
}
