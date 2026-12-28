import type { ReactNode } from 'react'
import { DocsSearchProvider } from '../../components/DocsSearch'
import { getSearchEntries } from '../../lib/docs'

const DocsLayout = async ({ children }: { children: ReactNode }) => (
  <DocsSearchProvider entries={await getSearchEntries()}>{children}</DocsSearchProvider>
)

export default DocsLayout
