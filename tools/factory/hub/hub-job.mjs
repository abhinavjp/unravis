#!/usr/bin/env node
// Runner Hub client: lanes | submit | wait. Credentials come from ~/.fjsecrets/cloud_hub.env (CLOUD_HUB_URL, CLOUD_HUB_TOKEN)
// and are never printed. Needs Node 18+ and git. No dependencies.
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { pathToFileURL } from "node:url";

const BANNED = new Set(["battle-sonnet", "master-opus", "feedback-haiku"]); // owner ban 2026-11-03
const UA = "ClaudeCodeHubClient/1.0"; // Cloudflare rejects the default UA
const FINAL = new Set(["done", "failed", "timeout", "killed"]);

function creds() {
  const file = process.env.HUB_ENV || path.join(os.homedir(), ".fjsecrets", "cloud_hub.env");
  const env = {};
  let content;
  try { content = fs.readFileSync(file, "utf8"); }
  catch (e) { if (e.code === "ENOENT") throw new Error("credentials file not found: " + file); throw e; }
  for (const line of content.split(/\r?\n/)) {
    const m = /^\s*([A-Z_]+)\s*=\s*(.*?)\s*$/.exec(line);
    if (m) env[m[1]] = m[2].replace(/^["']|["']$/g, "");
  }
  if (!env.CLOUD_HUB_URL || !env.CLOUD_HUB_TOKEN) throw new Error("CLOUD_HUB_URL / CLOUD_HUB_TOKEN missing in " + file);
  return { url: env.CLOUD_HUB_URL.replace(/\/+$/, ""), token: env.CLOUD_HUB_TOKEN };
}

async function call(method, route, opts = {}) {
  for (let attempt = 1; ; attempt++) {
    try { return await callOnce(method, route, opts); }
    catch (e) { if (attempt >= 4 || !/ -> 5(02|03|04)/.test(e.message)) throw e; await new Promise((r) => setTimeout(r, 3000 * attempt)); }
  }
}

async function callOnce(method, route, { body, json = true, raw = false } = {}) {
  const c = creds();
  const headers = { Authorization: "Bearer " + c.token, "User-Agent": UA };
  if (body !== undefined) headers["Content-Type"] = Buffer.isBuffer(body) ? "application/octet-stream" : "application/json";
  const res = await fetch(c.url + route, { method, headers, body: body === undefined ? undefined : (Buffer.isBuffer(body) ? body : JSON.stringify(body)) });
  if (raw) return { status: res.status, buf: Buffer.from(await res.arrayBuffer()) };
  const text = await res.text();
  let data = text;
  if (json) { try { data = JSON.parse(text); } catch { /* keep text */ } }
  if (!res.ok) {
    const detail = (typeof data === "string" ? data : JSON.stringify(data)).split(c.token).join("[redacted]");
    throw new Error(`${method} ${route} -> ${res.status} ${detail.slice(0, 300)}`);
  }
  return data;
}

function arg(name, def) {
  const i = process.argv.indexOf("--" + name);
  return i > 0 ? process.argv[i + 1] : def;
}

const git = (cwd, ...a) => execFileSync("git", a, { windowsHide: true, cwd, stdio: ["ignore", "pipe", "pipe"], maxBuffer: 1 << 28 }).toString();

async function lanes() {
  const d = await call("GET", "/api/lanes");
  const list = Array.isArray(d) ? d : d.lanes;
  for (const l of list) {
    if (!l.enabled) continue;
    const p = l.probe && typeof l.probe === "object" ? (l.probe.ok ? "ok" : "fail") : "unprobed";
    console.log([BANNED.has(l.id) ? "BANNED" : "      ", p.padEnd(8), l.id.padEnd(34), l.runner, l.model].join("  "));
  }
}

// Slim single-commit repo of only the named tracked paths (the hub rejects full-history bundles with 413).
function slimBundle(repoDir, paths) {
  const files = git(repoDir, "ls-files", "-z", "--", ...paths).split("\0").filter(Boolean);
  if (!files.length) throw new Error("no tracked files match --paths");
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "hubjob-"));
  try {
    const work = path.join(tmp, "repo");
    fs.mkdirSync(work);
    for (const f of files) {
      const dest = path.join(work, f);
      fs.mkdirSync(path.dirname(dest), { recursive: true });
      fs.copyFileSync(path.join(repoDir, f), dest);
    }
    git(work, "init", "-q", "-b", "main");
    git(work, "-c", "user.name=hub", "-c", "user.email=hub@example.invalid", "add", "-A");
    git(work, "-c", "user.name=hub", "-c", "user.email=hub@example.invalid", "commit", "-q", "-m", "snapshot");
    const bundle = path.join(tmp, "repo.bundle");
    git(work, "bundle", "create", bundle, "HEAD");
    return { bundle, files: files.length, tmp };
  } catch (e) {
    fs.rmSync(tmp, { recursive: true, force: true });
    throw e;
  }
}

async function submit() {
  const lane = arg("lane");
  const promptFile = arg("prompt-file");
  const repoDir = path.resolve(arg("repo-dir", process.cwd()));
  const paths = (arg("paths", "") || "").split(",").map((s) => s.trim()).filter(Boolean);
  const timeout = Number(arg("timeout", "2400"));
  const out = path.resolve(arg("out", path.join(os.tmpdir(), "hub-jobs")));
  if (!lane || !promptFile) throw new Error("usage: submit --lane <id> --prompt-file <file> [--repo-dir D --paths a,b --timeout 2400 --out DIR --owner NAME]");
  if (BANNED.has(lane) && !(process.env.HUB_ALLOW_LANE||"").split(",").includes(lane)) throw new Error("lane is banned by the owner: " + lane + " (one-off override: HUB_ALLOW_LANE=" + lane + ", owner-approved in chat only)");
  const prompt = fs.readFileSync(promptFile, "utf8");
  let repo = "";
  if (paths.length) {
    const b = slimBundle(repoDir, paths);
    try {
      const up = await call("POST", "/api/uploads", { body: fs.readFileSync(b.bundle) });
      repo = "upload:" + (up.id ?? up.upload_id ?? up);
      console.log(`uploaded ${b.files} files (${fs.statSync(b.bundle).size} bytes)`);
    } finally {
      // The copied files and bundle go even when the upload fails.
      fs.rmSync(b.tmp, { recursive: true, force: true });
    }
  }
  const job = await call("POST", "/api/jobs", { body: { lane, prompt, repo, timeout, owner: arg("owner", "claude-code") } });
  fs.mkdirSync(out, { recursive: true });
  console.log("job " + job.id + " submitted on " + lane);
  console.log("next: node " + process.argv[1] + " wait " + job.id + " --out " + out);
}

async function wait() {
  const id = process.argv[3];
  // The id names the saved files, so it may not hold a path separator.
  if (typeof id !== "string" || !/^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$/.test(id)) throw new Error("usage: wait <id> [--out DIR --every SECONDS --max SECONDS]");
  const out = path.resolve(arg("out", path.join(os.tmpdir(), "hub-jobs")));
  const everySeconds = Number(arg("every", "20"));
  const maxSeconds = Number(arg("max", "3700"));
  // A pause that is not a positive number would poll the hub without a pause, and a limit that is not
  // a number would never stop. --max 0 still polls once, as before.
  if (!(everySeconds > 0 && Number.isFinite(everySeconds)) || !(maxSeconds >= 0 && Number.isFinite(maxSeconds))) {
    throw new Error("--every must be a positive number of seconds and --max a number of seconds from 0");
  }
  const every = everySeconds * 1000;
  const limit = Date.now() + maxSeconds * 1000;
  let job;
  for (;;) {
    job = await call("GET", "/api/jobs/" + id);
    if (FINAL.has(job.status)) break;
    if (Date.now() > limit) { console.log("still " + job.status + " after max wait; rerun wait"); return; }
    await new Promise((r) => setTimeout(r, every));
  }
  fs.mkdirSync(out, { recursive: true });
  const base = path.join(out, "job-" + id);
  console.log("status " + job.status);
  if (job.status === "done") {
    const message = `${base}.commit-message.txt`;
    fs.writeFileSync(message, `Apply hub job ${id}\n\nHub-Job: ${id}\n`);
    console.log("saved " + message);
  }
  for (const [name, route] of [["result.json", "result"], ["patch.diff", "patch"], ["stderr.txt", "stderr"]]) {
    try {
      const r = await call("GET", `/api/jobs/${id}/${route}`, { json: false });
      fs.writeFileSync(`${base}.${name}`, typeof r === "string" ? r : JSON.stringify(r));
      console.log("saved " + `${base}.${name}`);
    } catch (e) { console.log(route + ": " + e.message.slice(0, 120)); }
  }
}

export async function main() {
const cmd = process.argv[2];
try {
  if (cmd === "lanes") await lanes();
  else if (cmd === "submit") await submit();
  else if (cmd === "wait") await wait();
  else console.log("usage: hub-job.mjs lanes | submit ... | wait <id> [--out DIR --every SECONDS --max SECONDS]");
} catch (e) { console.error("error: " + e.message); process.exitCode = 1; }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) await main();
