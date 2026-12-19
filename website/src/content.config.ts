import { readFile, readdir } from 'node:fs/promises';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { docsLoader } from '@astrojs/starlight/loaders';
import { docsSchema } from '@astrojs/starlight/schema';
import { defineCollection } from 'astro:content';
import type { Loader } from 'astro/loaders';

const spacesDocs: Loader = {
  name: 'spaces-docs',
  async load(context) {
    await docsLoader().load(context);
    const directory = fileURLToPath(new URL('../docs', context.config.root));

    async function loadPage(path: string) {
      const filename = basename(path);
      const source = await readFile(path, 'utf8');
      const heading = /^# (.+)\r?\n/.exec(source);
      if (!heading) throw new Error(`Expected a title in docs/${filename}`);

      const id = basename(path, '.md');
      const data = await context.parseData({ id, data: { title: heading[1] } });
      const body = source.slice(heading[0].length);
      const rendered = await context.renderMarkdown(body, { fileURL: pathToFileURL(path) });
      context.store.set({ id, data, body, rendered, filePath: `../docs/${filename}` });
    }

    for (const filename of await readdir(directory)) {
      if (filename.endsWith('.md')) await loadPage(join(directory, filename));
    }

    context.watcher?.add(directory);
    context.watcher?.on('all', (event, path) => {
      if (dirname(path) !== directory || !path.endsWith('.md')) return;
      if (event === 'unlink') context.store.delete(basename(path, '.md'));
      if (event === 'change' || event === 'add') return loadPage(path);
    });
  },
};

export const collections = {
  docs: defineCollection({ loader: spacesDocs, schema: docsSchema() }),
};
