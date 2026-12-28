import type { Node } from '@markdoc/markdoc'
import { richTextToPlain } from './blocks'
import type { ContentBlock, Inline, List, RichText } from './types'

const LINK = /^(\/(?!\/)|#|https?:\/\/|mailto:)/

const unsupported = (node: Node) => new Error(`The site can’t show “${node.tag ?? node.type}” here`)

const toInline = (node: Node): RichText => {
  const content = () => node.children.flatMap(toInline)
  switch (node.type) {
    case 'inline':
      return content()
    case 'text':
      return [node.attributes.content]
    case 'code':
      return [{ type: 'code', text: node.attributes.content }]
    case 'strong':
      return [{ type: 'bold', content: content() }]
    case 'em':
      return [{ type: 'italic', content: content() }]
    case 'link': {
      const { href } = node.attributes
      if (!LINK.test(href)) throw new Error(`“${href}” isn’t a link the site supports`)
      return [{ type: 'link', href, content: content() }]
    }
    case 'softbreak':
      return [' ']
    case 'hardbreak':
      return [{ type: 'lineBreak' }]
    default:
      throw unsupported(node)
  }
}

/** The text of a node that may or may not wrap it in paragraphs. Each paragraph starts on a new line. */
const toText = (nodes: Node[]): RichText =>
  nodes.flatMap((node, index): Inline[] => {
    if (node.type !== 'paragraph') return toInline(node)
    const text = node.children.flatMap(toInline)
    return index === 0 ? text : [{ type: 'lineBreak' }, ...text]
  })

const toList = (node: Node): List => ({
  ordered: node.attributes.ordered,
  items: node.children.map((item) => {
    const last = item.children[item.children.length - 1]
    return last?.type === 'list'
      ? { text: toText(item.children.slice(0, -1)), list: toList(last) }
      : { text: toText(item.children) }
  }),
})

const toTable = (table: Node): ContentBlock => {
  const rows = (type: string) =>
    table.children
      .filter((part) => part.type === type)
      .flatMap((part) => part.children)
      .map((row) => row.children.map((cell) => toText(cell.children)))
  return {
    type: 'table',
    columns: (rows('thead')[0] ?? []).map(richTextToPlain),
    rows: rows('tbody'),
  }
}

const toTag = (node: Node): ContentBlock => {
  switch (node.tag) {
    case 'table':
      return toTable(node.children[0])
    case 'callout':
      return { type: 'callout', text: toText(node.children) }
    case 'exampleChannel':
      return { type: 'exampleChannel', channelId: node.attributes.channelId }
    case 'panel':
      return { type: 'panel', panel: node.attributes.panel }
    default:
      throw unsupported(node)
  }
}

const toBlocks = (node: Node): ContentBlock[] => {
  switch (node.type) {
    case 'paragraph': {
      const parts = node.children.flatMap((child) =>
        child.type === 'inline' ? child.children : [child],
      )
      if (parts.length === 1 && parts[0].type === 'image') {
        const { src, alt } = parts[0].attributes
        return [{ type: 'image', src, alt: alt ?? '' }]
      }
      const text = parts.flatMap(toInline)
      return richTextToPlain(text).trim() ? [{ type: 'paragraph', text }] : []
    }
    case 'heading': {
      const { level } = node.attributes
      if (level !== 2 && level !== 3) throw new Error('Headings can only be level 2 or 3')
      return [{ type: 'heading', level, text: richTextToPlain(toText(node.children)) }]
    }
    case 'list':
      return [{ type: 'list', ...toList(node) }]
    case 'fence': {
      const { title, content } = node.attributes
      return [{ type: 'code', title: title || undefined, code: content.replace(/\n$/, '') }]
    }
    case 'hr':
      return [{ type: 'divider' }]
    case 'table':
      return [toTable(node)]
    case 'tag':
      return [toTag(node)]
    default:
      throw unsupported(node)
  }
}

/**
 * Turns content saved by the editor into blocks. Anything the site can't show is an error, so it
 * stops the build instead of going missing from the page.
 */
export const fromMarkdoc = (document: Node, file: string): ContentBlock[] => {
  try {
    return document.children.flatMap(toBlocks)
  } catch (error) {
    throw new Error(`content/${file}: ${error instanceof Error ? error.message : error}`)
  }
}
