import type { ChannelConfig } from '@gruent/libs/legacy/engine/channels/index'

/** A saved draft of a channel. The latest version is the current draft. */
export type ChannelVersion = {
  version: number
  createdAt: string
  createdBy: string
  createdByName: string | null
  /** When the version was last published, or null if it was only ever a draft. */
  publishedAt: string | null
}

export type ChannelVersionWithConfig = ChannelVersion & { config: ChannelConfig }
