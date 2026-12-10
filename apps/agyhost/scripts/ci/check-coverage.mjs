#!/usr/bin/env node
// Coverage gate checker for mw-agyhost.
//
// Parses a `go test -coverprofile` file and enforces:
//   - a total coverage floor
//   - optional per-package coverage floors
//
// The gates live in scripts/ci/coverage-gates.json so that both CI and local
// runs read exactly the same thresholds. Each gate carries a `target` value
// that documents the long-term goal; when `measured < target` the script
// prints the remaining gap so the TODO is never silently lost.
//
// Usage: node scripts/ci/check-coverage.mjs [coverage-profile]

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, '..', '..');

const profilePath = path.resolve(
  repoRoot,
  process.argv[2] ?? 'coverage.out',
);
const gatesPath = path.join(here, 'coverage-gates.json');

if (!fs.existsSync(profilePath)) {
  console.error(`Coverage profile not found: ${profilePath}`);
  process.exit(2);
}
if (!fs.existsSync(gatesPath)) {
  console.error(`Coverage gate config not found: ${gatesPath}`);
  process.exit(2);
}

const gates = JSON.parse(fs.readFileSync(gatesPath, 'utf8'));
const modulePath = gates.modulePath ?? 'github.com/A-L-L-A-H/mw-agyhost';

// Parse the profile: "mode: set" header then
// `<file>:<start>,<end> <numStatements> <count>` records.
const stats = new Map();
for (const line of fs.readFileSync(profilePath, 'utf8').split(/\r?\n/)) {
  if (!line || line.startsWith('mode:')) continue;
  const match = line.match(/^(.+?):\d+\.\d+,\d+\.\d+\s+(\d+)\s+(\d+)$/);
  if (!match) continue;
  const file = match[1];
  const statements = Number(match[2]);
  const count = Number(match[3]);
  const pkg = file.slice(0, file.lastIndexOf('/'));
  const key = pkg.startsWith(modulePath) ? pkg : `other:${pkg}`;
  const entry = stats.get(key) ?? { statements: 0, covered: 0 };
  entry.statements += statements;
  if (count > 0) entry.covered += statements;
  stats.set(key, entry);
}

function percent(entry) {
  if (!entry || entry.statements === 0) return 0;
  return (entry.covered / entry.statements) * 100;
}

const failures = [];
const notes = [];

function check(label, measured, floor, target) {
  const pct = measured.toFixed(1);
  if (measured + 1e-9 < floor) {
    failures.push(`${label}: measured ${pct}% < gate ${floor}%`);
  }
  if (typeof target === 'number' && measured + 1e-9 < target) {
    const gap = (target - measured).toFixed(1);
    notes.push(
      `TODO ${label}: ${pct}% measured vs ${target}% target (gap ${gap}%) - ` +
        'raise the gate as coverage improves',
    );
  }
  console.log(`${label}: ${pct}% (gate ${floor}%)`);
}

const total = { statements: 0, covered: 0 };
for (const entry of stats.values()) {
  total.statements += entry.statements;
  total.covered += entry.covered;
}

console.log(`Coverage profile: ${path.relative(repoRoot, profilePath)}`);
console.log(`Total statements: ${total.statements}`);
check('total', percent(total), gates.total, gates.target?.total);

for (const [pkg, config] of Object.entries(gates.packages ?? {})) {
  const entry = stats.get(pkg);
  if (!entry) {
    failures.push(`${pkg}: no coverage records found for this package`);
    continue;
  }
  check(pkg, percent(entry), config.gate, config.target);
}

if (notes.length) {
  console.log('');
  for (const note of notes) console.log(note);
}

if (failures.length) {
  console.error('');
  console.error('Coverage gate failed:');
  for (const failure of failures) console.error(`- ${failure}`);
  process.exit(1);
}

console.log('');
console.log(`Coverage gate PASSED (total ${percent(total).toFixed(1)}%)`);
