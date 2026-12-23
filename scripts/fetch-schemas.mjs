import { mkdir, writeFile } from 'node:fs/promises';
const base = 'https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas';
// Every schema listed here must exist upstream — a failed fetch is a hard
// error so a fresh checkout never ends up with a silently missing schema.
// (benchmark.schema.json is not published upstream and is intentionally not
// fetched; the Go embed treats it as optional.)
const files = ['factory.schema.json','worker.schema.json','runner.schema.json','automation.schema.json','webhook.schema.json','common.schema.json','import.schema.json','scorer.schema.json'];
await mkdir('schemas', { recursive: true });
for (const f of files) {
  const url = `${base}/${f}`;
  console.log(`fetch ${url}`);
  const res = await fetch(url);
  if (!res.ok) {
    console.error(`FAILED ${f}: HTTP ${res.status}`);
    process.exit(1);
  }
  const text = await res.text();
  await writeFile(`schemas/${f}`, text);
}
console.log('done');
