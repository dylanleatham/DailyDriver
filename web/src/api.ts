export type Car = {
  id: number;
  name: string;
  brand: string;
  year_introduced: number;
  photo_url: string;
  summary: string;
  kind: string;
  in_production: boolean;
  new_price_usd: number | null;
  photo_credit: string | null;
  photo_source: string | null;
  photo_license: string | null;
};
export type Today = { state: "waiting" | "learned" | "empty"; car: Car | null };
export type GarageCar = Car & { learned_at: string };

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  const body: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const message = (body as { error?: { message?: string } } | null)?.error
      ?.message;
    throw new Error(message ?? `Request failed (${res.status})`);
  }
  return body as T;
}

function normaliseCar(car: Car): Car {
  return {
    ...car,
    summary: car.summary ?? "",
    kind: car.kind ?? "",
    in_production: car.in_production ?? true,
    new_price_usd: car.new_price_usd ?? null,
    photo_credit: car.photo_credit ?? null,
    photo_source: car.photo_source ?? null,
    photo_license: car.photo_license ?? null,
  };
}

function normaliseToday(today: Today): Today {
  return today && today.car
    ? { ...today, car: normaliseCar(today.car) }
    : today;
}

export async function getToday(): Promise<Today> {
  return normaliseToday(await request<Today>("/api/today"));
}

export async function markLearned(carId: number): Promise<Today> {
  return normaliseToday(
    await request<Today>("/api/today/learned", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ car_id: carId }),
    }),
  );
}

export async function getGarage(): Promise<GarageCar[]> {
  const body = await request<{ cars: GarageCar[] }>("/api/garage");
  return body.cars;
}
