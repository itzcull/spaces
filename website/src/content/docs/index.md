---
title: Get started with Spaces
description: Install the Spaces CLI and check your first folder layout.
---

Spaces checks the files and folders in a directory against the rules you set in
`spaces.json`. The directory and its rules form a **space**.

## Install Spaces

On macOS or Linux, install [Go 1.26 or later](https://go.dev/doc/install).
Then run:

```sh
go install github.com/itzcull/spaces@latest
spaces --version
```

If your shell cannot find `spaces`, [check your installation](/install/#verify-the-installation).

## Create a space

Choose a new directory for this example.

```sh
spaces init ./example
cd example
```

Replace the contents of `spaces.json` with this declaration.
It requires a folder named `Research`.

```json
{
  "version": 1,
  "name": "example",
  "root": "workspace",
  "types": {
    "workspace": { "kind": "folder", "requires": { "Research": "notes" } },
    "notes": { "kind": "folder" }
  }
}
```

## Check the layout

Use `plan` to preview the change. Use `sync` to create the folder.

```sh
spaces config validate
spaces plan
spaces sync
spaces check
```

Use `spaces check` again after you change the files.
It reports differences without changing your files.

## Next steps

- [Learn how Spaces checks files and folders.](/model/)
- [Add rules to your declaration.](/declaration/)
- [Look up a command.](/commands/)
