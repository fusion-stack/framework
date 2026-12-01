#!/usr/bin/env node
import { spawn } from 'node:child_process';
import { cp, readdir, readFile, stat, writeFile } from 'node:fs/promises';
import { basename, join, relative, resolve, sep } from 'node:path';
import * as prompts from '@clack/prompts';
import { downloadTemplate } from 'giget';
import { parseOptions, usage, type Options, type Variant } from './options.js';

/** The full stack template, split from the Fusion Stack monorepo's packages/starter-nuxt. */
const fullStackTemplate = 'gh:fusion-stack/starter-nuxt';

/** What a local copy of the template leaves out: api/ is created from the kit by its setup. */
const localTemplateSkips = new Set(['node_modules', '.nuxt', '.output', '.data']);

interface Answers {
  directory: string;
  variant: Variant;
  mcp: boolean;
  webhooks: boolean;
}

async function main(argv: string[]): Promise<number> {
  const options = parseOptions(argv);

  if (options.help) {
    console.log(usage);
    return 0;
  }

  prompts.intro('Fusion Stack');
  const answers = await answer(options, process.stdin.isTTY === true && !options.yes);

  if (answers === undefined) {
    prompts.cancel('Nothing was created.');
    return 1;
  }

  const directory = resolve(answers.directory);

  if (!(await isEmptyOrMissing(directory))) {
    prompts.log.error(`${answers.directory} already exists and is not empty. Choose another directory.`);
    return 1;
  }

  for (const command of answers.variant === 'nuxt' ? ['php', 'composer', 'npm'] : ['php', 'composer']) {
    if (!(await succeeds(command, ['--version']))) {
      prompts.log.error(`${command} was not found. Fusion Stack needs PHP 8.4+, Composer 2 and Node 22+.`);
      return 1;
    }
  }

  // The kit's installer (starter:install) takes the answers as options, so it does not ask again.
  const parts = ['--defaults', ...(answers.mcp ? ['--mcp'] : []), ...(answers.webhooks ? ['--webhooks'] : [])];

  if (answers.variant === 'api') {
    // LARAVEL_INSTALLER_DEFER_HOOKS stops create-project running the installer, which runs next.
    await run('composer', ['create-project', 'fusion-stack/starter', directory, '--no-interaction'], { LARAVEL_INSTALLER_DEFER_HOOKS: '1' });
    await run('php', ['artisan', 'starter:install', ...parts], {}, directory);
  } else {
    await copyTemplate(process.env.CREATE_FUSION_STACK_TEMPLATE ?? fullStackTemplate, directory);
    await rename(join(directory, 'package.json'), basename(directory));
    await run(join(directory, 'scripts', 'setup'), parts, {}, directory);
  }

  prompts.note(
    answers.variant === 'api'
      ? `cd ${answers.directory}\nphp artisan serve\n\nThen open http://localhost:8000/docs.`
      : `cd ${answers.directory}\nnpm run dev\n\nThen open http://localhost:3000 and sign in as\ntest@example.com with the password password.`,
    'Next steps',
  );
  prompts.outro('Your Fusion Stack app is ready. Commit everything: from here on it is your code.');

  return 0;
}

/**
 * Asks for whatever the command line left out, or uses the defaults when it cannot or should not
 * ask. Returns undefined when the user cancels.
 */
async function answer(options: Options, interactive: boolean): Promise<Answers | undefined> {
  const directory = options.directory ?? (interactive ? await prompts.text({ message: 'Where should the app go?', placeholder: 'my-app', defaultValue: 'my-app' }) : 'my-app');

  if (prompts.isCancel(directory)) {
    return undefined;
  }

  const variant = options.variant ?? (interactive
    ? await prompts.select<Variant>({
      message: 'Which kind of app?',
      options: [
        { value: 'api', label: 'API only', hint: 'a Laravel API' },
        { value: 'nuxt', label: 'API plus Nuxt', hint: 'api/, web/ and a generated client in one repository' },
      ],
    })
    : 'api');

  if (prompts.isCancel(variant)) {
    return undefined;
  }

  const mcp = options.mcp ?? (interactive ? await prompts.confirm({ message: 'Include the MCP server? AI clients such as Claude can then use the API, with the same keys and scopes.', initialValue: false }) : false);

  if (prompts.isCancel(mcp)) {
    return undefined;
  }

  const webhooks = options.webhooks ?? (interactive ? await prompts.confirm({ message: 'Include webhooks scaffolding? Creating a team then sends team.created to subscribed endpoints.', initialValue: false }) : false);

  if (prompts.isCancel(webhooks)) {
    return undefined;
  }

  return { directory, variant, mcp, webhooks };
}

/** Copies the template from GitHub, or from a local directory, such as in the monorepo. */
async function copyTemplate(source: string, directory: string): Promise<void> {
  const local = await stat(source).then((stats) => stats.isDirectory(), () => false);

  if (local) {
    await cp(source, directory, {
      recursive: true,
      filter: (path) => relative(source, path) !== 'api' && !relative(source, path).split(sep).some((part) => localTemplateSkips.has(part)),
    });
  } else {
    await downloadTemplate(source, { dir: directory });
  }
}

/** Names the app's root package after its directory. */
async function rename(packageJson: string, name: string): Promise<void> {
  const content = JSON.parse(await readFile(packageJson, 'utf8')) as Record<string, unknown>;
  await writeFile(packageJson, `${JSON.stringify({ ...content, name }, null, 2)}\n`);
}

async function isEmptyOrMissing(directory: string): Promise<boolean> {
  return readdir(directory).then((entries) => entries.length === 0, () => true);
}

/** Runs a command in the terminal, so its output and any prompts show, and throws when it fails. */
async function run(command: string, args: string[], env: Record<string, string> = {}, cwd?: string): Promise<void> {
  const code = await spawnCommand(command, args, { stdio: 'inherit', env: { ...process.env, ...env }, ...(cwd === undefined ? {} : { cwd }) });

  if (code !== 0) {
    throw new Error(`${basename(command)} ${args.join(' ')} failed. Fix the error above, then try again in an empty directory.`);
  }
}

async function succeeds(command: string, args: string[]): Promise<boolean> {
  return (await spawnCommand(command, args, { stdio: 'ignore' })) === 0;
}

function spawnCommand(command: string, args: string[], options: Parameters<typeof spawn>[2]): Promise<number> {
  return new Promise((resolvePromise) => {
    // composer and npm are .bat files on Windows, which only run through a shell.
    const child = spawn(command, args, { ...options, shell: process.platform === 'win32' });
    child.on('error', () => resolvePromise(-1));
    child.on('close', (code) => resolvePromise(code ?? -1));
  });
}

main(process.argv.slice(2)).then((code) => process.exit(code), (error: unknown) => {
  prompts.log.error(error instanceof Error ? error.message : String(error));
  process.exit(1);
});
