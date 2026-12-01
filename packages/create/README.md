<p align="center">
  <a href="https://fusion-stack.dev">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/fusion-stack/framework/main/docs/public/logo-dark.svg">
      <img src="https://raw.githubusercontent.com/fusion-stack/framework/main/docs/public/logo-light.svg" alt="Fusion Stack" width="56" height="56">
    </picture>
  </a>
</p>

<h1 align="center">@fusion-stack/create</h1>

<p align="center">Create a Fusion Stack app with one command.</p>

<p align="center">
  <a href="https://fusion-stack.dev">Documentation</a> ·
  <a href="https://github.com/fusion-stack/framework">GitHub</a> ·
  <a href="https://github.com/fusion-stack/framework/blob/main/LICENSE">MIT license</a>
</p>

Creates a [Fusion Stack](https://fusion-stack.dev) app.

```sh
npm create @fusion-stack@latest
```

It asks three questions:

- **Which kind of app?** API only, the [starter kit](https://github.com/fusion-stack/starter), or API plus Nuxt, the [full stack starter](https://github.com/fusion-stack/starter-nuxt): the Laravel API in `api/`, a Nuxt app in `web/` and the typed client generated from the API in `packages/client/`.
- **Include the MCP server?** AI clients such as Claude can then use the API, with the same keys and scopes. Default: no.
- **Include webhooks scaffolding?** Creating a team then sends `team.created` to subscribed endpoints. Default: no.

You need PHP 8.4+, Composer 2 and Node 22+.

## Without the questions

Give the answers as options, after `--` so npm passes them on:

```sh
npm create @fusion-stack@latest my-app -- --nuxt --mcp --no-webhooks
npm create @fusion-stack@latest my-api -- --yes   # the defaults: API only, no MCP, no webhooks
```

| Option | |
| --- | --- |
| `--api`, `--nuxt` | The kind of app |
| `--[no-]mcp` | Include the MCP server |
| `--[no-]webhooks` | Include webhooks scaffolding |
| `-y`, `--yes` | Use the defaults for anything not given, without asking |

Without a terminal, such as in CI, it uses the defaults for anything not given.

## License

MIT.
