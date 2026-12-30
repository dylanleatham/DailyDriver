import { useEffect, useState } from "react";
import { getToday, markLearned, type Today } from "./api";

export function TodayPage() {
  const [today, setToday] = useState<Today | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    getToday().then(setToday, (e: Error) => setError(e.message));
  }, []);

  function onGotIt(carId: number) {
    setBusy(true);
    setError(null);
    markLearned(carId).then(
      (t) => {
        setToday(t);
        setBusy(false);
      },
      (e: Error) => {
        setError(e.message);
        setBusy(false);
      },
    );
  }

  const alert = error ? <p role="alert">{error}</p> : null;
  if (!today) {
    return alert ?? <p>Loading…</p>;
  }
  const car = today.car;
  if (today.state === "empty" || !car) {
    return (
      <main>
        <p>No car is waiting.</p>
        <a href="/garage">Open garage</a>
        {alert}
      </main>
    );
  }
  if (today.state === "learned") {
    return (
      <main>
        <h1>{car.name}</h1>
        <img src={car.photo_url} alt={car.name} />
        <p>Learned</p>
        <a href="/garage">Open garage</a>
        {alert}
      </main>
    );
  }
  return (
    <main>
      <h1>{car.name}</h1>
      <img src={car.photo_url} alt={car.name} />
      <button type="button" disabled={busy} onClick={() => onGotIt(car.id)}>
        Got it
      </button>
      {alert}
    </main>
  );
}
