import fs from 'node:fs';
import path from 'node:path';

const root = process.cwd();
const workflows = path.join(root, '.github', 'workflows');
const files = fs.existsSync(workflows)
  ? fs.readdirSync(workflows).filter((f) => f.endsWith('.yml') || f.endsWith('.yaml'))
  : [];
const bad = [];
for (const file of files) {
  const text = fs.readFileSync(path.join(workflows, file), 'utf8');
  for (const match of text.matchAll(/uses:\s*([^\s@]+)@([^\s]+)/g)) {
    const action = match[1];
    const ref = match[2];
    // Must be a 40-char hex SHA
    if (!/^[0-9a-f]{40}$/.test(ref)) {
      bad.push(`${file}: ${action}@${ref}`);
      continue;
    }
    // Reject obvious fake patterns: repeated 4-char blocks, too many of same char
    const blocks = ref.match(/.{4}/g);
    if (blocks && new Set(blocks).size <= 2) {
      bad.push(`${file}: ${action}@${ref} (repeated-block pattern)`);
    }
  }
}
if (bad.length) {
  console.error('Unpinned or suspicious GitHub Actions:');
  for (const line of bad) console.error(`- ${line}`);
  process.exit(1);
}
console.log(`Pinned actions OK (${files.length} workflow files)`);
