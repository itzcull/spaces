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

## Deploy from GitHub

Create a [GitHub environment](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)
named `website`. Restrict deployments to `main`. Add these environment secrets:

| Secret | Value |
| --- | --- |
| `SITE_DOMAIN` | Public hostname without a scheme or path |
| `WORKER_NAME` | Name of the Worker that serves the site |
| `CLOUDFLARE_ACCOUNT_ID` | Account that owns the Worker |
| `CLOUDFLARE_API_TOKEN` | [API token](https://developers.cloudflare.com/workers/ci-cd/external-cicd/github-actions/) for Worker and custom domain deployment |

The [workflow](../.github/workflows/website.yml) runs when you push changes
to the site, guides or workflow on `main`. To deploy manually, select
**Actions → Deploy Spaces docs → Run workflow** on `main`.

## Deploy from your terminal

Set `SITE_DOMAIN` and `WORKER_NAME` for the target site. Run `pnpm build`
again. Supply `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN` through the
environment. Run `pnpm run deploy` to publish the build and attach the
[custom domain](https://developers.cloudflare.com/workers/configuration/routing/custom-domains/).
