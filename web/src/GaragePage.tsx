import { useEffect, useState } from "react";
import { getGarage, type GarageCar } from "./api";

export function GaragePage() {
  const [cars, setCars] = useState<GarageCar[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getGarage().then(setCars, (e: Error) => setError(e.message));
  }, []);

  return (
    <main>
      <h1>Garage</h1>
      <a href="/">Today</a>
      {error ? <p role="alert">{error}</p> : null}
      {cars && cars.length === 0 ? <p>No cars learned yet.</p> : null}
      <ul aria-label="Learned cars">
        {(cars ?? []).map((car) => (
          <li key={car.id} data-testid="car-tile">
            <img src={car.photo_url} alt={car.name} />
            <h2>{car.name}</h2>
          </li>
        ))}
      </ul>
    </main>
  );
}
