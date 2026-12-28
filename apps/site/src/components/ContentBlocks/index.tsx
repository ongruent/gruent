import Link from 'next/link'
import type { ReactNode } from 'react'
import { getHeadings } from '../../lib/content/blocks'
import type { ContentBlock } from '../../lib/content/types'
import CopyButton from '../CopyButton'
import ExampleChannel from '../ExampleChannel'
import { ChannelPanel, ConnectionPanel, ModelPanel } from '../ProductPanels'

const PANELS = { connection: ConnectionPanel, model: ModelPanel, channel: ChannelPanel }

const INLINE = /(`[^`]+`|\*\*.+?\*\*|\[[^\]]+\]\([^)]+\)|\*[^*]+\*)/

/** Renders `code`, **bold**, *italics* and [links](/docs/channels). Other link types, such as javascript:, stay text. */
const inline = (text: string): ReactNode[] =>
  text.split(INLINE).map((part, index) => {
    const key = `${index}-${part}`
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2)
      return (
        <code key={key} className="rounded bg-muted px-1.5 py-0.5 font-mono text-[0.875em]">
          {part.slice(1, -1)}
        </code>
      )
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4)
      return (
        <strong key={key} className="font-semibold text-foreground">
          {inline(part.slice(2, -2))}
        </strong>
      )
    if (part.startsWith('*') && part.endsWith('*') && part.length > 2)
      return <em key={key}>{inline(part.slice(1, -1))}</em>
    const link = part.match(/^\[([^\]]+)\]\((\/[^/][^)]*|#[^)]*|https:\/\/[^)]+)\)$/)
    if (link)
      return (
        <Link
          key={key}
          href={link[2]}
          className="font-medium text-foreground underline decoration-gray-400 underline-offset-4 hover:decoration-foreground"
        >
          {link[1]}
        </Link>
      )
    return part
  })

const Block = ({ block, headingId }: { block: ContentBlock; headingId?: string }) => {
  switch (block.type) {
    case 'paragraph':
      return <p className="mt-4 text-pretty">{inline(block.text)}</p>
    case 'heading': {
      const Heading = block.level === 2 ? 'h2' : 'h3'
      return (
        <Heading
          id={headingId}
          className={
            block.level === 2
              ? 'mt-12 scroll-mt-8 text-2xl font-bold tracking-tight'
              : 'mt-8 scroll-mt-8 text-lg font-bold'
          }
        >
          {block.text}
        </Heading>
      )
    }
    case 'list': {
      const List = block.ordered ? 'ol' : 'ul'
      return (
        <List
          className={`mt-4 flex flex-col gap-2 pl-6 text-gray-700 marker:text-muted-foreground ${block.ordered ? 'list-decimal' : 'list-disc'}`}
        >
          {block.items.map((item) => {
            const { text, items } = typeof item === 'string' ? { text: item, items: [] } : item
            return (
              <li key={text} className="pl-1 text-pretty">
                {inline(text)}
                {items.length > 0 && (
                  <ul className="mt-1.5 mb-2 flex list-disc flex-col gap-1.5 pl-5">
                    {items.map((nested) => (
                      <li key={nested}>{inline(nested)}</li>
                    ))}
                  </ul>
                )}
              </li>
            )
          })}
        </List>
      )
    }
    case 'code':
      return (
        <figure className="mt-5 overflow-hidden rounded-xl border bg-card">
          <figcaption className="flex h-11 items-center justify-between border-b pr-1.5 pl-4 text-sm text-muted-foreground">
            {block.title ?? 'Code'}
            <CopyButton text={block.code} />
          </figcaption>
          {/* tabIndex lets the keyboard scroll long lines, here and in wide tables */}
          <pre tabIndex={0} className="overflow-x-auto p-4 font-mono text-sm leading-relaxed">
            {block.code}
          </pre>
        </figure>
      )
    case 'callout':
      return (
        <p className="mt-6 rounded-xl bg-muted px-5 py-4 text-pretty text-foreground">
          {inline(block.text)}
        </p>
      )
    case 'table':
      return (
        <div tabIndex={0} className="mt-6 overflow-x-auto">
          <table className="w-full text-left">
            <thead>
              <tr className="border-b border-gray-300">
                {block.columns.map((column) => (
                  <th key={column} className="py-2.5 pr-6 font-medium last:pr-0">
                    {column}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {block.rows.map((row) => (
                <tr key={row.join()} className="border-b align-top text-gray-700">
                  {row.map((cell, index) => (
                    <td key={block.columns[index]} className="py-3 pr-6 last:pr-0">
                      {inline(cell)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )
    case 'image':
      return block.src ? (
        // Opens the full image, since diagrams can be hard to read at this width
        <a href={block.src} target="_blank" rel="noreferrer" className="mt-8 mb-4 block">
          {/* The content system doesn't have to know the image's size, which next/image needs */}
          <img
            src={block.src}
            alt={block.alt}
            loading="lazy"
            className="w-full rounded-xl border"
          />
        </a>
      ) : (
        <div className="mt-8 mb-4 flex min-h-48 flex-col items-center justify-center gap-1 rounded-xl border border-dashed border-gray-400 p-6 text-center">
          <p className="font-medium text-foreground">Image not added yet</p>
          <p className="text-sm text-pretty text-muted-foreground">{block.alt}</p>
        </div>
      )
    case 'exampleChannel':
      return (
        <div className="mt-8 mb-4">
          <ExampleChannel channelId={block.channelId} />
        </div>
      )
    case 'panel': {
      const Panel = PANELS[block.panel]
      return (
        <div className="mt-8 max-w-sm">
          <Panel />
        </div>
      )
    }
    default:
      // The content system may have blocks this version of the site doesn't know
      return null
  }
}

/** Renders an article's blocks. */
const ContentBlocks = ({ blocks }: { blocks: ContentBlock[] }) => {
  const headings = getHeadings(blocks)
  let nextHeading = 0

  return blocks.map((block, index) => (
    <Block
      // Blocks are static and never reordered
      key={index}
      block={block}
      headingId={block.type === 'heading' ? headings[nextHeading++]?.id : undefined}
    />
  ))
}

export default ContentBlocks
