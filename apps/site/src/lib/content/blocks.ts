import type { ContentBlock, List, RichText } from './types'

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

/** The words in some text, without its formatting. */
export const richTextToPlain = (text: RichText): string =>
  text
    .map((part) => {
      if (typeof part === 'string') return part
      if (part.type === 'lineBreak') return ' '
      return part.type === 'code' ? part.text : richTextToPlain(part.content)
    })
    .join('')

const listText = ({ items }: List): string =>
  items
    .map(({ text, list }) => richTextToPlain(text) + (list ? ` ${listText(list)}` : ''))
    .join(' ')

const blockText = (block: ContentBlock): string => {
  switch (block.type) {
    case 'heading':
      return block.text
    case 'paragraph':
    case 'callout':
      return richTextToPlain(block.text)
    case 'list':
      return listText(block)
    case 'code':
      return block.code
    case 'table':
      return [...block.columns, ...block.rows.flat().map(richTextToPlain)].join(' ')
    case 'image':
      return block.alt
    default:
      return ''
  }
}

/** The content's words without formatting, for search. */
export const toPlainText = (blocks: ContentBlock[]) => blocks.map(blockText).join(' ')

/** Minutes to read, at about 230 words a minute. */
export const getReadingMinutes = (blocks: ContentBlock[]) =>
  Math.max(1, Math.round(toPlainText(blocks).split(/\s+/).length / 230))
