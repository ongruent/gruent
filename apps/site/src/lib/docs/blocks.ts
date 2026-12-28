import type { DocBlock } from './types'

export type DocHeading = { id: string; text: string; level: 2 | 3 }

const slugify = (text: string) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')

/** The article's headings in order, each with an id that's unique on the page. */
export const getHeadings = (blocks: DocBlock[]): DocHeading[] => {
  const used = new Map<string, number>()
  return blocks.flatMap((block) => {
    if (block.type !== 'heading') return []
    const base = slugify(block.text) || 'section'
    const count = (used.get(base) ?? 0) + 1
    used.set(base, count)
    return [{ id: count === 1 ? base : `${base}-${count}`, text: block.text, level: block.level }]
  })
}

const blockText = (block: DocBlock): string => {
  switch (block.type) {
    case 'paragraph':
    case 'heading':
    case 'callout':
      return block.text
    case 'list':
      return block.items.join(' ')
    case 'code':
      return block.code
    case 'table':
      return [block.columns, ...block.rows].flat().join(' ')
    default:
      return ''
  }
}

/** The article's words without formatting, for search. */
export const toPlainText = (blocks: DocBlock[]) =>
  blocks
    .map(blockText)
    .join(' ')
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/[`*]/g, '')
