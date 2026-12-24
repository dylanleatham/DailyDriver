// The entry point index.html loads: renders the app into <main id="app">,
// named after the page's title.
import { render } from "./app.js";

const root = document.getElementById("app");
if (root !== null) {
  render(root, document.title);
}
