import { cn } from 'cn'
import Link from 'next/link'
import type { DocSection } from '../../lib/docs/types'

/** Every article by section, with the open one marked. */
const DocsNav = ({ sections, current }: { sections: DocSection[]; current: string }) => (
  <nav aria-label="Docs" className="flex flex-col gap-7 text-sm">
    {sections.map(({ id, title, articles }) => (
      <div key={id}>
        <p className="px-3 font-semibold text-foreground">{title}</p>
        <ul className="mt-1.5 flex flex-col">
          {articles.map((article) => (
            <li key={article.slug}>
              {article.isPlanned ? (
                <span className="flex justify-between gap-3 px-3 py-1.5 text-muted-foreground">
                  {article.title}
                  <span className="shrink-0 text-xs leading-5">Planned</span>
                </span>
              ) : (
                <Link
                  href={`/docs/${article.slug}`}
                  aria-current={article.slug === current ? 'page' : undefined}
                  className={cn(
                    'block rounded-md px-3 py-1.5 text-gray-700 transition-colors hover:bg-muted hover:text-foreground',
                    article.slug === current && 'bg-muted font-medium text-foreground',
                  )}
                >
                  {article.title}
                </Link>
              )}
            </li>
          ))}
        </ul>
      </div>
    ))}
  </nav>
)

export default DocsNav
