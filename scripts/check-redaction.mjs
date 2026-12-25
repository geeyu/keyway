#!/usr/bin/env node
/**
 * Redaction guard: scans tracked repository text files (and unpushed commit messages)
 * for local user paths, private keys, API tokens, and optional local identity rules.
 * Exits non-zero on any hit.
 *
 * Layers:
 *   PUBLIC    — Generic secret & local-path patterns safe to ship in a public repo.
 *   IDENTITY  — Optional git-ignored `.redaction-identity-rules.json` for local
 *               personal/org patterns (domains, private subnets, internal names).
 *   ALLOWLIST — Optional `allowlist` regex list inside `.redaction-identity-rules.json`.
 *
 * Usage:
 *   node scripts/check-redaction.mjs                        # tracked files + unpushed commits
 *   node scripts/check-redaction.mjs --files-only           # tracked files only (CI default)
 *   node scripts/check-redaction.mjs --files-only --include-untracked
 */
import { execSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";

const join = (parts) => parts.join("");

// Built-in PUBLIC rules (assembled via join() so this script never matches itself).
const RULES = [
  {
    name: "personal-local-path",
    pattern: new RegExp(
      join([
        "(?:\\/ho",
        "me\\/(?!alice\\/|user\\/|example\\/|keyway\\/|ubuntu\\/|runner\\/|%u\\/)[a-z_][a-z0-9_.-]*\\/",
        "|\\/Us",
        "ers\\/(?!you\\/|me\\/|user\\/|alice\\/|demo\\/|example\\/|\\.\\.\\.\\/)[a-z0-9_.-]+\\/)",
      ]),
      "i",
    ),
  },
  {
    name: "private-key-block",
    pattern: new RegExp(
      join([
        "-----BE",
        "GIN (?:RSA |EC |DSA |OPENSSH |ENCRYPTED )?PRI",
        "VATE KEY-----",
      ]),
    ),
  },
  {
    name: "real-openai-key",
    pattern: new RegExp(join(["\\bsk-", "proj-[A-Za-z0-9_-]{16,}"])),
  },
  {
    name: "real-anthropic-key",
    pattern: new RegExp(join(["\\bsk-", "ant-[A-Za-z0-9_-]{16,}"])),
  },
  {
    name: "real-github-token",
    pattern: new RegExp(
      join(["\\b(?:gh", "p_[A-Za-z0-9]{20,}|github_", "pat_[A-Za-z0-9_]{20,})"]),
    ),
  },
  {
    name: "real-aws-access-key",
    pattern: new RegExp(join(["\\bAK", "IA[0-9A-Z]{16}\\b"])),
  },
  {
    name: "real-slack-token",
    pattern: new RegExp(join(["\\bxo", "x[baprs]-[A-Za-z0-9-]{16,}"])),
  },
];

const IDENTITY_RULES_PATH = ".redaction-identity-rules.json";

function loadIdentityRules() {
  if (!existsSync(IDENTITY_RULES_PATH)) {
    return { rules: [], allowlist: [] };
  }
  try {
    const raw = JSON.parse(readFileSync(IDENTITY_RULES_PATH, "utf8"));
    const rules = Object.entries(raw)
      .filter(([name]) => name !== "allowlist" && name !== "allowlistFlags")
      .map(([name, entry]) => {
        const patterns = Array.isArray(entry.patterns) ? entry.patterns : [entry.patterns];
        const flags = entry.flags ?? "";
        return { name: `identity:${name}`, pattern: new RegExp(patterns.join("|"), flags) };
      });
    const allowlist = Array.isArray(raw.allowlist) ? raw.allowlist : [];
    const allowFlags = (raw.allowlistFlags ?? "") + "g";
    return {
      rules,
      allowlist: allowlist.map((p) => new RegExp(p, allowFlags)),
    };
  } catch (error) {
    console.error(`Warning: failed to parse ${IDENTITY_RULES_PATH}, running PUBLIC rules only: ${error.message}`);
    return { rules: [], allowlist: [] };
  }
}

const { rules: identityRules, allowlist } = loadIdentityRules();
const RULES_ALL = [...RULES, ...identityRules];

function stripAllowlist(text) {
  let out = text;
  for (const allow of allowlist) {
    out = out.replace(allow, "");
  }
  return out;
}

function scan(text, label) {
  const hits = [];
  const lines = stripAllowlist(text).split("\n");
  for (const rule of RULES_ALL) {
    for (let i = 0; i < lines.length; i += 1) {
      const line = lines[i];
      if (rule.pattern.test(line)) {
        hits.push(`${label}:${i + 1} [${rule.name}] ${line.trim().slice(0, 110)}`);
      }
    }
  }
  return hits;
}

const EXEMPT_FILES = new Set([
  "web/pnpm-lock.yaml",
  "go.sum",
  "package-lock.json",
  "npm-shrinkwrap.json",
]);

const BINARY_EXT_RE =
  /\.(png|jpe?g|webp|gif|ico|bmp|avif|woff2?|ttf|otf|eot|pdf|zip|tar|gz|bz2|xz|7z|db|sqlite|bin|exe|wasm|mp3|mp4|mov)$/i;

function isScannableFile(file) {
  if (!file || EXEMPT_FILES.has(file)) return false;
  if (BINARY_EXT_RE.test(file)) return false;
  if (!existsSync(file)) return false;
  return true;
}

function listGitFiles(includeUntracked) {
  const tracked = execSync("git ls-files", {
    encoding: "utf8",
    maxBuffer: 16 * 1024 * 1024,
  })
    .split("\n")
    .filter(Boolean);

  if (!includeUntracked) {
    return tracked;
  }

  const untracked = execSync("git ls-files --others --exclude-standard", {
    encoding: "utf8",
    maxBuffer: 16 * 1024 * 1024,
  })
    .split("\n")
    .filter(Boolean);

  return Array.from(new Set([...tracked, ...untracked]));
}

const filesOnly = process.argv.includes("--files-only");
const includeUntracked = process.argv.includes("--include-untracked");

let hits = 0;
const report = (hit) => {
  hits += 1;
  console.error(`REDACT ${hit}`);
};

const files = listGitFiles(includeUntracked).filter(isScannableFile);
for (const file of files) {
  let content;
  try {
    content = readFileSync(file, "utf8");
  } catch {
    continue;
  }
  if (content.includes("\u0000")) {
    continue;
  }
  for (const hit of scan(content, file)) {
    report(hit);
  }
}

if (!filesOnly) {
  let unpushed = "";
  try {
    unpushed = execSync("git log origin/main..HEAD --format=%B", {
      encoding: "utf8",
      maxBuffer: 8 * 1024 * 1024,
    });
  } catch {
    console.error("Note: origin/main unreachable; skipped unpushed commit message scan.");
  }
  if (unpushed.trim()) {
    for (const hit of scan(unpushed, "commit-message(unpushed)")) {
      report(hit);
    }
  }
}

if (hits > 0) {
  console.error(
    `\nRedaction guard failed: ${hits} hit(s) across ${files.length} file(s)` +
      ` (PUBLIC ${RULES.length} + IDENTITY ${identityRules.length} + ALLOWLIST ${allowlist.length}).`,
  );
  process.exit(1);
}

console.log(
  `Redaction guard passed: 0 hits across ${files.length} file(s)` +
    ` (PUBLIC ${RULES.length} + IDENTITY ${identityRules.length} + ALLOWLIST ${allowlist.length}` +
    `${filesOnly ? "; files-only" : "; files + unpushed commits"}${includeUntracked ? " + untracked" : ""}).`,
);
