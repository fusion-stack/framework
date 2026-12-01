# Build your first API

This tutorial takes you from an empty machine to an API for orders with a Nuxt frontend. It assumes no knowledge of Fusion Stack, and only a little of PHP and the command line. Each step shows the commands to run and what you should see, so you can tell it worked before moving on, and ends with what to do when it did not.

The tutorial uses Laravel (PHP). With Laravel for Rust, start from the [Rust quickstart](../getting-started/laravel-rust); the concepts, the API it serves and the Nuxt app are the same.

You will build **shop**: a Laravel API where teams place orders, and a Nuxt app that shows them. Along the way you meet the ideas Fusion Stack is built on. Each is explained the first time it comes up, and in the [glossary](../glossary).

## The steps

1. [Install the prerequisites](./1-prerequisites): PHP, Composer and Node.
2. [Create the project](./2-create-the-project): the API and the Nuxt app, running.
3. [Your first resource](./3-your-first-resource): orders you can create, list and fetch.
4. [Filtering, sorting and includes](./4-filtering-sorting-and-includes): only the queries you allow.
5. [Authentication and scopes](./5-authentication-and-scopes): keys, tokens and what each may do.
6. [A custom action](./6-a-custom-action): emailing an invoice, modelled as a resource.
7. [Generate the SDK and build a Nuxt page](./7-sdk-and-nuxt): a typed client, and an orders page that uses it.
8. [Your first breaking change](./8-your-first-breaking-change): rename a field without breaking a client.
9. [Deploy](./9-deploy): a production build, rehearsed, then online.

::: tip Tested on every change
The commands and code on these pages are run, in order, on a fresh machine whenever Fusion Stack changes, and the output must match what each page shows. If a step does not work for you, it is a bug: please [open an issue](https://github.com/fusion-stack/framework/issues).
:::
