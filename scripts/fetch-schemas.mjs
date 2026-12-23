import { mkdir, writeFile } from 'node:fs/promises';
import { dirname } from 'node:path';
const base = 'https://raw.githubusercontent.com/warpdotdev/open-factory-spec/main/schemas';
const files = ['factory.schema.json','worker.schema.json','runner.schema.json','automation.schema.json','webhook.schema.json','common.schema.json','import.schema.json','scorer.schema.json','benchmark.schema.json'];
await mkdir('schemas', { recursive: true });
for (const f of files) {
  const url = `${base}/${f}`;
  console.log(`fetch ${url}`);
  const res = await fetch(url);
  if (!res.ok) { console.warn(`skip ${f}: ${res.status}`); continue; }
  const text = await res.text();
  await writeFile(`schemas/${f}`, text);
}
console.log('done');
