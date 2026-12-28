/** Text with formatting. Plain strings are shown exactly as they are. */
export type RichText = Inline[]

export type Inline =
  | string
  | { type: 'code'; text: string }
  | { type: 'bold' | 'italic'; content: RichText }
  | { type: 'link'; href: string; content: RichText }
  | { type: 'lineBreak' }

export type List = { ordered?: boolean; items: ListItem[] }

/** An item can have its own list under it. */
export type ListItem = { text: RichText; list?: List }

/** One piece of an article or a post. */
export type ContentBlock =
  | { type: 'paragraph'; text: RichText }
  | { type: 'heading'; level: 2 | 3; text: string }
  | ({ type: 'list' } & List)
  | { type: 'code'; title?: string; code: string }
  | { type: 'divider' }
  | { type: 'callout'; text: RichText }
  | { type: 'table'; columns: string[]; rows: RichText[][] }
  /** Without a `src`, a frame with the `alt` text holds the image's place */
  | { type: 'image'; src?: string; alt: string }
  /** One of the interactive channels from the front page */
  | { type: 'exampleChannel'; channelId: string }
  /** A small picture of something in the hub */
  | { type: 'panel'; panel: 'connection' | 'model' | 'channel' }
