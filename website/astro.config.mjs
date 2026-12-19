import { unified } from '@astrojs/markdown-remark';
import starlight from '@astrojs/starlight';
import { defineConfig } from 'astro/config';
import { visit } from 'unist-util-visit';

const repository = 'https://github.com/itzcull/spaces';

function repositoryLinks() {
  return (tree) => {
    visit(tree, ['link', 'definition'], (node) => {
      if (node.url.startsWith('../')) {
        node.url = `${repository}/blob/main/${node.url.slice(3)}`;
      } else {
        node.url = node.url.replace(/^(?:\.\/)?([\w-]+)\.md(?=#|$)/, '/$1/');
      }
    });
  };
}

export default defineConfig({
  site: process.env.SITE_DOMAIN ? `https://${process.env.SITE_DOMAIN}` : undefined,
  markdown: { processor: unified({ remarkPlugins: [repositoryLinks] }) },
  integrations: [
    starlight({
      title: 'Spaces',
      social: [{ icon: 'github', label: 'GitHub', href: repository }],
      sidebar: [
        { label: 'Start here', items: ['', 'install', 'model'] },
        { label: 'Guides', items: ['declaration', 'ownership', 'lifecycle'] },
        'commands',
      ],
    }),
  ],
});
