import { collection, config, fields, singleton } from '@keystatic/core'
import { block, wrapper } from '@keystatic/core/content-components'
import { CHANNELS } from './src/components/ExampleChannel/channels'

const PANELS = [
  { label: 'Connection', value: 'connection' },
  { label: 'Model', value: 'model' },
  { label: 'Channel', value: 'channel' },
] as const

/**
 * The content editor. Anything turned on here also has to be handled in src/lib/content/fromMarkdoc.ts,
 * which turns the saved files into the blocks that the site shows.
 */
const contentField = (images: string) =>
  fields.markdoc({
    label: 'Content',
    options: {
      heading: [2, 3],
      blockquote: false,
      strikethrough: false,
      codeBlock: {
        schema: { title: fields.text({ label: 'Title', description: 'Such as Terminal' }) },
      },
      image: { directory: `public/${images}`, publicPath: `/${images}/` },
    },
    components: {
      callout: wrapper({
        label: 'Callout',
        description: 'A highlighted note',
        schema: {},
      }),
      exampleChannel: block({
        label: 'Example channel',
        description: 'One of the interactive channels from the front page',
        schema: {
          channelId: fields.select({
            label: 'Channel',
            options: CHANNELS.map(({ id, name }) => ({ label: name, value: id })),
            defaultValue: CHANNELS[0].id,
          }),
        },
        ContentView: ({ value }) => CHANNELS.find(({ id }) => id === value.channelId)?.name,
      }),
      panel: block({
        label: 'Hub panel',
        description: 'A small picture of something in the hub',
        schema: {
          panel: fields.select({
            label: 'Panel',
            options: PANELS,
            defaultValue: 'connection',
          }),
        },
        ContentView: ({ value }) => PANELS.find((panel) => panel.value === value.panel)?.label,
      }),
    },
  })

const titleField = fields.slug({
  name: { label: 'Title', validation: { isRequired: true } },
  slug: { label: 'Slug', description: 'The last part of the page’s URL' },
})

const summaryField = fields.text({
  label: 'Summary',
  description: 'Shown in lists, search results and link previews',
  multiline: true,
  validation: { isRequired: true },
})

export default config({
  // Edits the files in this checkout. Nothing is published until they're committed and deployed.
  storage: { kind: 'local' },
  ui: {
    brand: { name: 'Gruent' },
    navigation: { Blog: ['posts'], Docs: ['docs', 'docsMenu'] },
  },
  collections: {
    posts: collection({
      label: 'Posts',
      path: 'content/blog/*',
      slugField: 'title',
      format: { contentField: 'content' },
      entryLayout: 'content',
      columns: ['publishedAt', 'isDraft'],
      previewUrl: '/blog/{slug}',
      schema: {
        title: titleField,
        summary: summaryField,
        publishedAt: fields.date({
          label: 'Published on',
          defaultValue: { kind: 'today' },
          validation: { isRequired: true },
        }),
        isDraft: fields.checkbox({
          label: 'Draft',
          description:
            'Hides the post from the live site. The file is still public once it’s pushed to GitHub.',
          defaultValue: true,
        }),
        author: fields.text({ label: 'Author', validation: { isRequired: true } }),
        category: fields.text({
          label: 'Category',
          description: 'What kind of post it is, such as Guide',
          validation: { isRequired: true },
        }),
        cover: fields.image({
          label: 'Cover',
          directory: 'public/img/blog',
          publicPath: '/img/blog/',
        }),
        coverAlt: fields.text({
          label: 'Cover description',
          description: 'For people who can’t see the cover',
        }),
        content: contentField('img/blog'),
      },
    }),
    docs: collection({
      label: 'Articles',
      path: 'content/docs/*',
      slugField: 'title',
      format: { contentField: 'content' },
      entryLayout: 'content',
      columns: ['isPlanned'],
      previewUrl: '/docs/{slug}',
      schema: {
        title: titleField,
        summary: summaryField,
        isPlanned: fields.checkbox({
          label: 'Coming soon',
          description: 'Lists the article on the live site without letting readers open it',
        }),
        content: contentField('img/docs'),
      },
    }),
  },
  singletons: {
    docsMenu: singleton({
      label: 'Menu',
      path: 'content/docs-menu',
      previewUrl: '/docs',
      schema: {
        sections: fields.array(
          fields.object({
            title: fields.text({ label: 'Title', validation: { isRequired: true } }),
            description: fields.text({ label: 'Description', validation: { isRequired: true } }),
            articles: fields.array(
              fields.relationship({
                label: 'Article',
                collection: 'docs',
                validation: { isRequired: true },
              }),
              { label: 'Articles', itemLabel: (props) => props.value ?? 'Choose an article' },
            ),
          }),
          {
            label: 'Sections',
            description: 'Articles stay off the live site until they’re added to a section',
            itemLabel: (props) => props.fields.title.value || 'New section',
          },
        ),
      },
    }),
  },
})
