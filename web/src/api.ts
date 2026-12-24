export type Car = {
  id: number;
  name: string;
  brand: string;
  year_introduced: number;
  photo_url: string;
};
export type Today = { state: "waiting" | "learned" | "empty"; car: Car | null };
export type GarageCar = Car & { learned_at: string };

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  let body: unknown = null;
  try {
    body = await res.json();
  } catch {
    body = null;
  }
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

export async function getGarage(): Promise<GarageCar[]> {
  const body = await request<{ cars: GarageCar[] }>("/api/garage");
  return body.cars;
}
