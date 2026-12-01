import { parseArgs } from 'node:util';

export type Variant = 'api' | 'nuxt';

/** What the command line answered. Anything left undefined is asked, or defaulted with --yes. */
export interface Options {
  directory: string | undefined;
  variant: Variant | undefined;
  mcp: boolean | undefined;
  webhooks: boolean | undefined;
  yes: boolean;
  help: boolean;
}

export const usage = `Usage: npm create @fusion-stack@latest [directory] -- [options]

  --api              Only the Laravel API
  --nuxt             The Laravel API in api/, a Nuxt app in web/ and the typed client
                     generated from the API in packages/client/
  --[no-]mcp         Include the MCP server, so AI clients can use the API. Default: no
  --[no-]webhooks    Include webhooks scaffolding. Default: no
  -y, --yes          Use the defaults for anything not given, without asking: an API-only
                     app in my-app
  -h, --help         Show this help`;

export function parseOptions(argv: string[]): Options {
  const { values, positionals } = parseArgs({
    args: argv,
    allowPositionals: true,
    allowNegative: true,
    options: {
      api: { type: 'boolean' },
      nuxt: { type: 'boolean' },
      mcp: { type: 'boolean' },
      webhooks: { type: 'boolean' },
      yes: { type: 'boolean', short: 'y', default: false },
      help: { type: 'boolean', short: 'h', default: false },
    },
  });

  if (positionals.length > 1) {
    throw new Error(`Give one directory, not ${positionals.length}: ${positionals.join(' ')}`);
  }

  if (values.api && values.nuxt) {
    throw new Error('Choose one of --api and --nuxt.');
  }

  return {
    directory: positionals[0],
    variant: values.api ? 'api' : values.nuxt ? 'nuxt' : undefined,
    mcp: values.mcp,
    webhooks: values.webhooks,
    yes: values.yes,
    help: values.help,
  };
}
