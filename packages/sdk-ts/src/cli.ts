#!/usr/bin/env node
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { parseArgs } from 'node:util';
import { generate, type OpenApiDocument } from './generator.js';

const usage = `Usage: npx @fusion-stack/client generate <spec> [--out <dir>] [--version <version>]

  <spec>       An OpenAPI document from \`php artisan api:openapi\`: a file path or a URL.
  --out        The directory to write index.ts to. Default: ./api
  --version    The Api-Version to send. Default: the document's info.version, which is
               the version the spec describes.`;

async function main(argv: string[]): Promise<number> {
  const { values, positionals } = parseArgs({
    args: argv,
    allowPositionals: true,
    options: { out: { type: 'string', default: 'api' }, version: { type: 'string' }, help: { type: 'boolean', short: 'h' } },
  });

  if (values.help || positionals[0] !== 'generate' || positionals[1] === undefined) {
    console.log(usage);
    return values.help ? 0 : 1;
  }

  const spec = positionals[1];
  const text = /^https?:\/\//.test(spec) ? await (await fetch(spec, { headers: { Accept: 'application/json' } })).text() : await readFile(spec, 'utf8');
  const document = JSON.parse(text) as OpenApiDocument;

  if (typeof document.openapi !== 'string' || !document.openapi.startsWith('3.')) {
    console.error(`${spec} is not an OpenAPI 3 document.`);
    return 1;
  }

  if (values.version !== undefined && document.info?.version !== undefined && values.version !== document.info.version) {
    console.warn(`Warning: the types describe ${document.info.version}, but requests will send Api-Version ${values.version}. Generate from that version's spec instead: php artisan api:openapi --api-version=${values.version}`);
  }

  const file = join(values.out, 'index.ts');
  await mkdir(values.out, { recursive: true });
  await writeFile(file, generate(document, values.version === undefined ? {} : { version: values.version }));
  console.log(`Wrote ${file}`);

  return 0;
}

main(process.argv.slice(2)).then((code) => process.exit(code), (error: unknown) => {
  console.error(error instanceof Error ? error.message : error);
  process.exit(1);
});
