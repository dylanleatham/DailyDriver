export type Car = {
  id: number;
  name: string;
  brand: string;
  year_introduced: number;
  photo_url: string;
};
export type Today = { state: "waiting" | "learned" | "empty"; car: Car | null };
export type GarageCar = Car & { learned_at: string; extra: boolean };
export type Garage = { total_cars: number; cars: GarageCar[] };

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

export function getToday(): Promise<Today> {
  return request<Today>("/api/today");
}

export function markLearned(carId: number): Promise<Today> {
  return request<Today>("/api/today/learned", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ car_id: carId }),
  });
}

export async function getGarage(): Promise<Garage> {
  const body = await request<{ total_cars?: unknown; cars: GarageCar[] }>(
    "/api/garage",
  );
  const cars = body.cars.map((c) => ({
    ...c,
    extra: typeof c.extra === "boolean" ? c.extra : false,
  }));
  const total = body.total_cars;
  return {
    total_cars: typeof total === "number" ? total : cars.length,
    cars,
  };
}
