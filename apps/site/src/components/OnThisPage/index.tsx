'use client'

import { cn } from 'cn'
import { useEffect, useState } from 'react'
import type { ContentHeading } from '../../lib/content/blocks'

/** The headings of an article, with the one being read marked. */
const OnThisPage = ({ headings }: { headings: ContentHeading[] }) => {
  const [activeId, setActiveId] = useState(headings[0]?.id)

  useEffect(() => {
    const update = () => {
      // At the end of the page the last headings can't reach the top, so mark the last one
      const isAtEnd = window.innerHeight + window.scrollY >= document.body.scrollHeight - 2
      const passed = headings.filter(({ id }) => {
        const top = document.getElementById(id)?.getBoundingClientRect().top
        return top !== undefined && top < 120
      })
      const current = isAtEnd ? headings.length - 1 : Math.max(passed.length - 1, 0)
      setActiveId(headings[current]?.id)
    }
    update()
    window.addEventListener('scroll', update, { passive: true })
    return () => window.removeEventListener('scroll', update)
  }, [headings])

  return (
    <nav aria-label="On this page" className="text-sm">
      <p className="font-semibold text-foreground">On this page</p>
      <ul className="mt-2 flex flex-col">
        {headings.map(({ id, text, level }) => (
          <li key={id}>
            <a
              href={`#${id}`}
              aria-current={id === activeId ? 'location' : undefined}
              className={cn(
                'block py-1 text-muted-foreground transition-colors hover:text-foreground',
                level === 3 && 'pl-3',
                id === activeId && 'font-medium text-foreground',
              )}
            >
              {text}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}

export default OnThisPage
