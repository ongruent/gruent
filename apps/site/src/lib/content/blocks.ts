import type { ContentBlock, ListItem } from './types'

export type ContentHeading = { id: string; text: string; level: 2 | 3 }

const slugify = (text: string) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')

/** The content's headings in order, each with an id that's unique on the page. */
export const getHeadings = (blocks: ContentBlock[]): ContentHeading[] => {
  const used = new Map<string, number>()
  return blocks.flatMap((block) => {
    if (block.type !== 'heading') return []
    const base = slugify(block.text) || 'section'
    const count = (used.get(base) ?? 0) + 1
    used.set(base, count)
    return [{ id: count === 1 ? base : `${base}-${count}`, text: block.text, level: block.level }]
  })
}

const itemText = (item: ListItem) =>
  typeof item === 'string' ? item : [item.text, ...item.items].join(' ')

const blockText = (block: ContentBlock): string => {
  switch (block.type) {
    case 'paragraph':
    case 'heading':
    case 'callout':
      return block.text
    case 'list':
      return block.items.map(itemText).join(' ')
    case 'code':
      return block.code
    case 'table':
      return [block.columns, ...block.rows].flat().join(' ')
    case 'image':
      return block.alt
    default:
      return ''
  }
}

/** The content's words without formatting, for search. */
export const toPlainText = (blocks: ContentBlock[]) =>
  blocks
    .map(blockText)
    .join(' ')
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/[`*]/g, '')

/** Minutes to read, at about 230 words a minute. */
export const getReadingMinutes = (blocks: ContentBlock[]) =>
  Math.max(1, Math.round(toPlainText(blocks).split(/\s+/).length / 230))
