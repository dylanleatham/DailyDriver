import { useEffect, useRef, useState } from "react";
import { getToday, markLearned, type Today } from "./api";
import { EMPTY_CATALOG, GOT_IT_ERROR, LEARNED_TITLE, LOADING } from "./copy";
import { creditLine, eyebrowText, formatPrice } from "./format";

export function TodayPage() {
  const [today, setToday] = useState<Today | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [justLearned, setJustLearned] = useState(false);
  const garageLink = useRef<HTMLAnchorElement>(null);

  useEffect(() => {
    getToday().then(setToday, (e: Error) => setError(e.message));
  }, []);

  useEffect(() => {
    if (justLearned) garageLink.current?.focus();
  }, [justLearned]);

  function onGotIt(carId: number) {
    setBusy(true);
    setError(null);
    markLearned(carId).then(
      (t) => {
        setToday(t);
        setBusy(false);
        setJustLearned(t.state === "learned");
      },
      () => {
        setError(GOT_IT_ERROR);
        setBusy(false);
      },
    );
  }

  const car = today?.car ?? null;
  const showCar = today !== null && today.state !== "empty" && car !== null;
  const empty = today !== null && !showCar;
  const learned = showCar && today.state === "learned";
  const credit = car ? creditLine(car) : null;

  return (
    <main className="today">
      <article className="slide-mount" data-slide="main">
        {showCar ? <p data-field="eyebrow">{eyebrowText(new Date())}</p> : null}
        <div className="photo-window" data-field="photo-window">
          {today === null ? (
            LOADING
          ) : showCar ? (
            <img src={car.photo_url} alt={car.name} />
          ) : null}
        </div>
        {showCar ? (
          <>
            <h1>{car.name}</h1>
            <dl>
              <dt>Brand</dt>
              <dd data-field="brand">{car.brand}</dd>
              <dt>Introduced</dt>
              <dd data-field="year">{car.year_introduced}</dd>
              <dt>Type</dt>
              <dd data-field="kind">{car.kind}</dd>
              <dt>Price</dt>
              <dd data-field="price">{formatPrice(car)}</dd>
            </dl>
            {car.summary ? <p data-field="summary">{car.summary}</p> : null}
            {credit ? <p data-field="credit">{credit}</p> : null}
          </>
        ) : null}
        {empty ? <p>{EMPTY_CATALOG}</p> : null}
        <div role="status" aria-live="polite" data-field="learned">
          {learned ? <p>{LEARNED_TITLE}</p> : null}
        </div>
        {error ? <p role="alert">{error}</p> : null}
        {showCar && !learned ? (
          <button type="button" disabled={busy} onClick={() => onGotIt(car.id)}>
            Got it
          </button>
        ) : null}
        {empty || learned ? (
          <a href="/garage" ref={garageLink}>
            Open garage
          </a>
        ) : null}
      </article>
    </main>
  );
}
