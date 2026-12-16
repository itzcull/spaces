# How Spaces works

A **space** is a folder tree with a file named `spaces.json` at its root.
This file is your [declaration](declaration.md). It describes what belongs
in the space.

## Types and instances

A **type** defines rules for a file or folder. An **instance** is a file
or folder that uses those rules. You can use the same type in several places.

In the [example declaration](declaration.md#fields), the root requires a
folder named `Research`. Its type, `notes`, accepts files of type `note`.
Each note needs a date in its filename, a `source` field and a `Findings`
heading. If you add `"Interviews": "notes"` to the root's `requires`,
both folders use the same rules.

A [nested space](declaration.md#nested-spaces) has its own `spaces.json`.
It does not inherit the parent’s rules.

## What happens when the files differ from the declaration?

Spaces calls these differences **drift**. For example:

- If `Research` is missing, `spaces plan` shows the missing folder.
  Run `spaces sync` to create it.
- If a note lacks a `Findings` heading, `spaces check` reports the problem.
  Edit the note yourself. Sync does not change your files.

To rename a required folder and keep its contents, use a
[migration](lifecycle.md#change-a-folder-path). Spaces uses a **snapshot**
of the reviewed layout to plan moves. A private **journal** records which
moves happened in your checkout. You can only [roll back](lifecycle.md#restore-or-roll-back)
moves made in that checkout.
