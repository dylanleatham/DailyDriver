import { useEffect, useState } from "react";
import { getGarage, type Garage } from "./api";
import "./garage/garage.css";
import { COPY, countLine, formatLearnedDate } from "./garage/wall";

export function GaragePage() {
  const [garage, setGarage] = useState<Garage | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let live = true;
    getGarage().then(
      (g) => live && setGarage(g),
      () => live && setFailed(true),
    );
    return () => {
      live = false;
    };
  }, [attempt]);

  const retry = () => {
    setFailed(false);
    setAttempt((n) => n + 1);
  };

  let body;
  if (failed) {
    body = (
      <div role="alert">
        <p>{COPY.error}</p>
        <button type="button" onClick={retry}>
          {COPY.retry}
        </button>
      </div>
    );
  } else if (!garage) {
    body = <p role="status">{COPY.loading}</p>;
  } else {
    body = (
      <>
        <p className="garage-count">
          {countLine(garage.total_cars, garage.cars)}
        </p>
        <h1>{COPY.heading}</h1>
        {garage.cars.length === 0 ? (
          <>
            <p>{COPY.empty}</p>
            <a href="/">{COPY.emptyLink}</a>
          </>
        ) : (
          <ul aria-label="Learned cars" className="garage-wall">
            {garage.cars.map((car) => (
              <li key={car.id} data-testid="car-tile">
                <a
                  className="garage-tile"
                  href={`/cars/${car.id}`}
                  data-car-id={car.id}
                >
                  <div
                    className="garage-mount"
                    style={{ aspectRatio: "3 / 2" }}
                  >
                    <img
                      src={car.photo_url}
                      alt={car.name}
                      loading="lazy"
                      decoding="async"
                      style={{
                        objectFit: "contain",
                        width: "100%",
                        height: "100%",
                      }}
                    />
                  </div>
                  <h2>{car.name}</h2>
                  <p className="garage-brand">{car.brand}</p>
                  <p className="garage-year">{car.year_introduced}</p>
                  <p className="garage-learned">
                    Learned {formatLearnedDate(car.learned_at)}
                  </p>
                  {car.extra ? (
                    <span className="garage-extra">{COPY.extra}</span>
                  ) : null}
                </a>
              </li>
            ))}
          </ul>
        )}
      </>
    );
  }

  return (
    <main>
      <a href="/">Today</a>
      {body}
    </main>
  );
}
