# Spaces documentation

Run the following commands from `website/` with Node.js 26 and the
[pnpm version in package.json](package.json).

```sh
pnpm install --frozen-lockfile
pnpm dev
```

Edit the [home page](src/content/docs/index.md) or the [guides](../docs/).
The site uses the first heading in each guide as the page title.
Keep relative Markdown links in the guides so they also work on GitHub.

## Check a deployment without uploading

```sh
export SITE_DOMAIN=docs.example.org
export WORKER_NAME=example-docs
pnpm check
pnpm build
pnpm run deploy --dry-run
```

Use a hostname without a scheme or path. The build uses it for canonical
URLs and the sitemap. [Wrangler](wrangler.jsonc) serves only `dist/`.

## Deploy

Set `SITE_DOMAIN` and `WORKER_NAME` for the target site. Run `pnpm build`
again. Supply `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN` through the
environment. Run `pnpm run deploy` to publish the build and attach the
[custom domain](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/).
