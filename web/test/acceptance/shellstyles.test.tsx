// @vitest-environment node
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "vitest";
import { build } from "vite";

const shellWeb = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const shellSrc = join(shellWeb, "src");

interface ShellRule {
  selectors: string[];
  decls: Map<string, string>;
  media: string | null;
}

function shellWalk(dir: string): string[] {
  const out: string[] = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...shellWalk(p));
    else out.push(p);
  }
  return out;
}

function shellCssFiles(): string[] {
  return shellWalk(shellSrc).filter((f) => f.endsWith(".css"));
}

function shellTextFiles(): string[] {
  const files = shellWalk(shellSrc).filter((f) => /\.(css|tsx?|html|svg|json)$/.test(f));
  files.push(join(shellWeb, "index.html"));
  return files;
}

function shellParseDecls(body: string): Map<string, string> {
  const m = new Map<string, string>();
  let depth = 0;
  let cur = "";
  const parts: string[] = [];
  for (const ch of body) {
    if (ch === "(") depth++;
    if (ch === ")") depth--;
    if (ch === ";" && depth === 0) {
      parts.push(cur);
      cur = "";
    } else cur += ch;
  }
  parts.push(cur);
  for (const p of parts) {
    const i = p.indexOf(":");
    if (i < 0) continue;
    const k = p.slice(0, i).trim().toLowerCase();
    const v = p
      .slice(i + 1)
      .replace(/!important/i, "")
      .trim();
    if (k) m.set(k, v);
  }
  return m;
}

function shellSplitSelectors(sel: string): string[] {
  return sel
    .split(",")
    .map((s) => s.trim().replace(/\s+/g, " "))
    .filter(Boolean);
}

function shellParseCss(src: string, media: string | null = null): ShellRule[] {
  const text = src.replace(/\/\*[\s\S]*?\*\//g, "");
  const rules: ShellRule[] = [];
  let i = 0;
  while (i < text.length) {
    const open = text.indexOf("{", i);
    if (open < 0) break;
    const prelude = text.slice(i, open).trim();
    let depth = 1;
    let j = open + 1;
    while (j < text.length && depth > 0) {
      if (text[j] === "{") depth++;
      else if (text[j] === "}") depth--;
      j++;
    }
    const body = text.slice(open + 1, j - 1);
    if (prelude.startsWith("@media")) {
      rules.push(...shellParseCss(body, prelude.slice(6).trim().replace(/\s+/g, " ")));
    } else {
      rules.push({ selectors: shellSplitSelectors(prelude), decls: shellParseDecls(body), media });
    }
    i = j;
  }
  return rules;
}

function shellAllRules(): ShellRule[] {
  return shellCssFiles().flatMap((f) => shellParseCss(readFileSync(f, "utf8")));
}

function shellMerge(rules: ShellRule[]): Map<string, string> {
  const m = new Map<string, string>();
  for (const r of rules) for (const [k, v] of r.decls) m.set(k, v);
  return m;
}

function shellPlain(rules: ShellRule[]): ShellRule[] {
  return rules.filter((r) => r.media === null);
}

function shellTokens(): Map<string, string> {
  const root = shellMerge(shellPlain(shellAllRules()).filter((r) => r.selectors.includes(":root")));
  return root;
}

function shellResolve(v: string | undefined, tokens: Map<string, string>): string {
  if (v === undefined) return "";
  const m = /^var\(\s*(--[\w-]+)\s*\)$/.exec(v.trim());
  if (m && m[1] && tokens.has(m[1])) return shellResolve(tokens.get(m[1]), tokens);
  return v.trim();
}

function shellHeaderLinkRules(rules: ShellRule[]): ShellRule[] {
  return shellPlain(rules).filter((r) =>
    r.selectors.some((s) => /header/i.test(s) && /\ba$/.test(s) && !s.includes("aria-current")),
  );
}

function shellHeaderCurrentRules(rules: ShellRule[]): ShellRule[] {
  return shellPlain(rules).filter((r) =>
    r.selectors.some((s) => /header/i.test(s) && /aria-current=["']?page["']?/.test(s)),
  );
}

function shellPx(v: string): number {
  const m = /^(-?[\d.]+)px$/.exec(v.trim());
  return m && m[1] ? Number(m[1]) : NaN;
}

function shellMs(v: string): number {
  const m = /^(-?[\d.]+)(ms|s)$/.exec(v.trim());
  if (!m || !m[1]) return NaN;
  return m[2] === "s" ? Number(m[1]) * 1000 : Number(m[1]);
}

test("ac1tokens", () => {
  const root = shellTokens();
  const want: Record<string, string> = {
    "--dd-color-ground": "#F2B61C",
    "--dd-color-slide-mount": "#FBFAF5",
    "--dd-color-action": "#C8321F",
    "--dd-color-on-action": "#FFFFFF",
    "--dd-color-text": "#23211E",
    "--dd-photo-aspect": "3 / 2",
    "--dd-min-target": "44px",
    "--dd-weight-body": "400",
    "--dd-weight-date": "500",
    "--dd-weight-bold": "700",
    "--dd-weight-car-name": "800",
  };
  for (const [k, v] of Object.entries(want)) {
    expect(root.get(k)?.replace(/\s+/g, " ").toLowerCase(), k).toBe(v.toLowerCase());
  }
});

test("ac2superseded", () => {
  const banned = [
    "#0A0A0C",
    "#111115",
    "#141418",
    "#F3F0EA",
    "#D9D6D0",
    "#A3A3AB",
    "#8E8E98",
    "#F0A93B",
    "#141210",
    "#26262C",
    "#1E1E24",
    "#2E2E36",
    "Archivo",
    "IBM Plex Mono",
  ];
  for (const f of shellTextFiles()) {
    const t = readFileSync(f, "utf8").toLowerCase();
    for (const b of banned) expect(t.includes(b.toLowerCase()), `${f} contains ${b}`).toBe(false);
    expect(/font-family[^;}]*\binter\b/.test(t), `${f} uses Inter`).toBe(false);
    expect(/["']inter["']/.test(t), `${f} names Inter`).toBe(false);
  }
});

test("ac3body", () => {
  const rules = shellPlain(shellAllRules()).filter((r) => r.selectors.includes("body"));
  expect(rules.length).toBeGreaterThan(0);
  const body = shellMerge(rules);
  expect(body.get("background-color")).toBe("var(--dd-color-ground)");
  expect(body.get("color")).toBe("var(--dd-color-text)");
  expect(body.get("font-weight")).toBe("var(--dd-weight-body)");
  const fam = (body.get("font-family") ?? "").split(",").map((s) => s.trim());
  expect(fam[0]?.replace(/["']/g, "")).toBe("Barlow");
  expect(fam.length).toBeGreaterThanOrEqual(2);
  expect(fam).toContain("sans-serif");
});

test("ac4fontface", () => {
  const faces = shellAllRules().filter((r) => r.selectors.includes("@font-face"));
  const barlow = faces.filter((r) => (r.decls.get("font-family") ?? "").replace(/["']/g, "") === "Barlow");
  expect(barlow.length).toBe(4);
  const weights: string[] = [];
  for (const r of barlow) {
    expect(r.decls.get("font-style")).toBe("normal");
    expect(r.decls.get("font-display")).toBe("swap");
    weights.push(r.decls.get("font-weight") ?? "");
    const src = r.decls.get("src") ?? "";
    const m = /url\(\s*["']?([^"')]+)["']?\s*\)/.exec(src);
    expect(m, src).not.toBeNull();
    const url = m?.[1] ?? "";
    expect(url.startsWith("./") || url.startsWith("../") || /^[\w-]/.test(url)).toBe(true);
    expect(/^[a-z]+:/i.test(url) || url.startsWith("/")).toBe(false);
    expect(url.endsWith(".woff2")).toBe(true);
    const file = resolve(shellSrc, url);
    expect(file.startsWith(shellSrc), file).toBe(true);
    expect(existsSync(file), file).toBe(true);
  }
  expect(weights.sort()).toEqual(["400", "500", "700", "800"]);
});

test("ac5nothirdparty", () => {
  for (const f of shellTextFiles()) {
    const t = readFileSync(f, "utf8");
    expect(/fonts\.googleapis\.com|fonts\.gstatic\.com/i.test(t), f).toBe(false);
    expect(/@import\s+(url\(\s*)?["']?https?:\/\//i.test(t), f).toBe(false);
    expect(/url\(\s*["']?https?:\/\//i.test(t), f).toBe(false);
  }
});

test("ac6build", { timeout: 240_000 }, async () => {
  const out = mkdtempSync(join(tmpdir(), "dd-shell-build-"));
  try {
    await build({
      root: shellWeb,
      configFile: join(shellWeb, "vite.config.ts"),
      logLevel: "silent",
      build: { outDir: out, emptyOutDir: true },
    });
    const assets = join(out, "assets");
    const files = readdirSync(assets);
    const fonts = files.filter((f) => f.endsWith(".woff2"));
    expect(fonts.length).toBeGreaterThanOrEqual(4);
    const cssFiles = files.filter((f) => f.endsWith(".css"));
    expect(cssFiles.length).toBeGreaterThan(0);
    let faceCount = 0;
    for (const c of cssFiles) {
      const css = readFileSync(join(assets, c), "utf8");
      for (const m of css.matchAll(/@font-face\s*\{[^}]*\}/g)) {
        const u = /url\(\s*["']?([^"')]+)["']?\s*\)/.exec(m[0]);
        expect(u, m[0]).not.toBeNull();
        const url = u?.[1] ?? "";
        expect(url.startsWith("data:")).toBe(false);
        expect(url.startsWith("/assets/") || url.startsWith("./"), url).toBe(true);
        const name = url.split("/").pop() ?? "";
        expect(fonts, url).toContain(name);
        faceCount++;
      }
    }
    expect(faceCount).toBeGreaterThanOrEqual(4);
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
});

test("ac10underline", () => {
  const all = shellAllRules();
  const tokens = shellTokens();
  const plain = shellMerge(shellHeaderLinkRules(all));
  const cur = shellMerge(shellHeaderCurrentRules(all));
  expect(cur.get("text-decoration-line")).toBe("underline");
  expect(shellPx(cur.get("text-decoration-thickness") ?? "")).toBeGreaterThanOrEqual(2);
  expect(plain.get("text-decoration-line")).toBe("none");
  const c1 = shellResolve(plain.get("color"), tokens).toLowerCase();
  const c2 = shellResolve(cur.get("color"), tokens).toLowerCase();
  expect(c1).not.toBe("");
  expect(c2).toBe(c1);
});

test("ac17focus", () => {
  const all = shellAllRules();
  const tokens = shellTokens();
  for (const r of all) {
    if (!r.selectors.some((s) => s.includes(":focus-visible"))) continue;
    const o = r.decls.get("outline");
    if (o !== undefined) expect(/^(none|0|0px)$/i.test(o.trim()) || /\bnone\b/.test(o)).toBe(false);
    const os = r.decls.get("outline-style");
    if (os !== undefined) expect(os).not.toBe("none");
    const ow = r.decls.get("outline-width");
    if (ow !== undefined) expect(shellPx(ow)).toBeGreaterThan(0);
  }
  const covering = all.filter((r) => {
    const s = r.selectors.join(" | ");
    return r.media === null && /\ba:focus-visible/.test(s) && /button:focus-visible/.test(s) && /\[tabindex\]:focus-visible/.test(s);
  });
  expect(covering.length).toBeGreaterThan(0);
  const d = shellMerge(covering);
  const outline = d.get("outline") ?? "";
  const toks = outline.match(/var\([^)]*\)|\S+/g) ?? [];
  const width = d.get("outline-width") ?? toks.find((t) => /^[\d.]+px$/.test(t)) ?? "";
  const style = d.get("outline-style") ?? toks.find((t) => /^(solid|dashed|dotted|double)$/.test(t)) ?? "";
  const colour = d.get("outline-color") ?? toks.find((t) => t.startsWith("var(") || t.startsWith("#")) ?? "";
  expect(style).toBe("solid");
  expect(shellPx(width)).toBeGreaterThanOrEqual(2);
  expect(shellResolve(colour, tokens).toLowerCase()).toBe("#23211e");
  expect(colour === "var(--dd-color-text)" || colour.toLowerCase() === "#23211e").toBe(true);
  expect(shellPx(d.get("outline-offset") ?? "")).toBeGreaterThanOrEqual(2);
});

test("ac19targets", () => {
  const all = shellAllRules();
  const tokens = shellTokens();
  const link = shellMerge(shellHeaderLinkRules(all));
  const button = shellMerge(shellPlain(all).filter((r) => r.selectors.includes("button")));
  for (const [name, d] of [
    ["header link", link],
    ["button", button],
  ] as const) {
    for (const k of ["min-height", "min-width"]) {
      const v = d.get(k);
      expect(v, `${name} ${k}`).toBeDefined();
      expect(shellResolve(v, tokens), `${name} ${k}`).toBe("44px");
    }
  }
});

test("ac21reducedmotion", () => {
  const rules = shellAllRules().filter(
    (r) => r.media !== null && /prefers-reduced-motion\s*:\s*reduce/.test(r.media),
  );
  expect(rules.length).toBeGreaterThan(0);
  const universal = rules.filter((r) => r.selectors.includes("*"));
  expect(universal.length).toBeGreaterThan(0);
  const sels = rules.flatMap((r) => r.selectors);
  expect(sels).toContain("*::before");
  expect(sels).toContain("*::after");
  const d = shellMerge(rules);
  expect(shellMs(d.get("animation-duration") ?? "")).toBeLessThanOrEqual(0.01);
  expect(shellMs(d.get("transition-duration") ?? "")).toBeLessThanOrEqual(0.01);
  expect(d.get("animation-iteration-count")).toBe("1");
  expect(d.get("scroll-behavior")).toBe("auto");
});

test("ac22weight", () => {
  const all = shellAllRules();
  const tokens = shellTokens();
  const link = shellMerge(shellHeaderLinkRules(all));
  const button = shellMerge(shellPlain(all).filter((r) => r.selectors.includes("button")));
  expect(link.get("font-weight")).toBe("var(--dd-weight-bold)");
  expect(button.get("font-weight")).toBe("var(--dd-weight-bold)");
  expect(shellResolve(link.get("font-weight"), tokens)).toBe("700");
  expect(shellResolve(button.get("font-weight"), tokens)).toBe("700");
});
