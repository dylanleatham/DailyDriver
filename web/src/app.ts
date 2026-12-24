/** The part of a DOM element the app writes to, so tests need no browser. */
export interface Target {
  textContent: string | null;
}

/** The text the app shows for the app called name. */
export function greeting(name: string): string {
  return `${name} is running.`;
}

/** Renders the app into target. */
export function render(target: Target, name: string): void {
  target.textContent = greeting(name);
}
