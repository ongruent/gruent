/** One level of nesting: an item can have its own points under it. */
export type ListItem = string | { text: string; items: string[] }

/**
 * One piece of an article or a post. Blocks are plain JSON, so any content system can store them as
 * they are. Text supports `code`, **bold**, *italics* and [links](/docs/channels).
 */
export type ContentBlock =
  | { type: 'paragraph'; text: string }
  | { type: 'heading'; level: 2 | 3; text: string }
  | { type: 'list'; ordered?: boolean; items: ListItem[] }
  | { type: 'code'; title?: string; code: string }
  | { type: 'callout'; text: string }
  | { type: 'table'; columns: string[]; rows: string[][] }
  /** Without a `src`, a frame with the `alt` text holds the image's place */
  | { type: 'image'; src?: string; alt: string }
  /** One of the interactive channels from the front page */
  | { type: 'exampleChannel'; channelId: string }
  /** A small picture of something in the hub */
  | { type: 'panel'; panel: 'connection' | 'model' | 'channel' }
