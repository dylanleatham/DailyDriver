import { GaragePage } from "./GaragePage";
import { TodayPage } from "./TodayPage";

export function App() {
  const path = location.pathname.replace(/\/+$/, "") || "/";
  if (path === "/") return <TodayPage />;
  if (path === "/garage") return <GaragePage />;
  return (
    <main>
      <h1>Not found</h1>
      <a href="/">Today</a>
    </main>
  );
}
