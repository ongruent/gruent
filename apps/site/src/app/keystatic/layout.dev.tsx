import type { ReactNode } from 'react'

/**
 * Hides the site's own navbar and footer, which are next to the editor in the root layout. Covering
 * them would also cover the editor's menus. The .dev files are left out of production builds.
 */
const HIDE_SITE = 'div:has(> div > [data-editor]) > :not(:has([data-editor])) { display: none }'

const EditorLayout = ({ children }: { children: ReactNode }) => (
  <div data-editor>
    <style>{HIDE_SITE}</style>
    {children}
  </div>
)

export default EditorLayout
