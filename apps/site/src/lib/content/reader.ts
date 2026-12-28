import { createReader } from '@keystatic/core/reader'
import keystaticConfig from '../../../keystatic.config'

/** Reads the files in apps/site/content. Next.js always runs from apps/site. */
export const reader = createReader(process.cwd(), keystaticConfig)
