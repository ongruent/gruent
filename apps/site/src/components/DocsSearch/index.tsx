'use client'

import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@gruent/libs/frontend/components/core/command'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@gruent/libs/frontend/components/core/dialog'
import { cn } from 'cn'
import { SearchIcon } from 'lucide-react'
import { useRouter } from 'next/navigation'
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
  useSyncExternalStore,
} from 'react'
import type { SearchEntry } from '../../lib/docs'

const OpenSearchContext = createContext<() => void>(() => {})

/** Every word has to appear somewhere. Titles count most, then headings, then the text. */
const score = (entry: SearchEntry, search: string) => {
  const words = search.toLowerCase().split(/\s+/).filter(Boolean)
  const fields = [
    { text: entry.title, weight: 1 },
    { text: `${entry.section} ${entry.summary} ${entry.headings}`, weight: 0.5 },
    { text: entry.text, weight: 0.1 },
  ].map(({ text, weight }) => ({ text: text.toLowerCase(), weight }))

  const weights = words.map((word) => fields.find(({ text }) => text.includes(word))?.weight ?? 0)
  if (weights.includes(0)) return 0
  return weights.reduce((sum, weight) => sum + weight, 0) / Math.max(words.length, 1)
}

/** Holds the search box for every docs page, so its button can be in more than one place. */
export const DocsSearchProvider = ({
  entries,
  children,
}: {
  entries: SearchEntry[]
  children: ReactNode
}) => {
  const [isOpen, setIsOpen] = useState(false)
  const router = useRouter()

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== 'k' || !(event.metaKey || event.ctrlKey)) return
      event.preventDefault()
      setIsOpen((open) => !open)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  const openArticle = (slug: string) => {
    setIsOpen(false)
    router.push(`/docs/${slug}`)
  }

  return (
    <OpenSearchContext.Provider value={() => setIsOpen(true)}>
      {children}
      <Dialog open={isOpen} onOpenChange={setIsOpen}>
        <DialogContent
          className="top-[15%] translate-y-0 overflow-hidden p-0"
          showCloseButton={false}
        >
          <DialogHeader className="sr-only">
            <DialogTitle>Search the docs</DialogTitle>
            <DialogDescription>
              Type to find an article, then press Enter to open it.
            </DialogDescription>
          </DialogHeader>
          <Command
            className="[&_[data-slot=command-input-wrapper]]:h-12"
            filter={(slug, search) => {
              const entry = entries.find((e) => e.slug === slug)
              return entry ? score(entry, search) : 0
            }}
          >
            <CommandInput placeholder="Search the docs" />
            <CommandList className="max-h-[min(24rem,60vh)] p-2">
              <CommandEmpty>Nothing found. Try a different word.</CommandEmpty>
              {entries.map(({ slug, title, section, summary }) => (
                <CommandItem
                  key={slug}
                  value={slug}
                  onSelect={() => openArticle(slug)}
                  className="cursor-pointer flex-col items-start gap-0.5 px-3 py-2.5"
                >
                  <span className="flex w-full justify-between gap-4">
                    <span className="font-medium">{title}</span>
                    <span className="shrink-0 text-xs leading-5 text-muted-foreground">
                      {section}
                    </span>
                  </span>
                  <span className="text-muted-foreground">{summary}</span>
                </CommandItem>
              ))}
            </CommandList>
          </Command>
        </DialogContent>
      </Dialog>
    </OpenSearchContext.Provider>
  )
}

const noSubscription = () => () => {}

export const DocsSearchButton = ({ className }: { className?: string }) => {
  const openSearch = useContext(OpenSearchContext)
  const isMac = useSyncExternalStore(
    noSubscription,
    () => /Mac|iPhone|iPad/.test(navigator.userAgent),
    () => true,
  )

  return (
    <button
      type="button"
      onClick={openSearch}
      className={cn(
        'flex h-10 w-full cursor-pointer items-center gap-2.5 rounded-lg border border-input bg-card px-3 text-sm text-muted-foreground shadow-xs outline-none transition-colors hover:border-gray-400 focus-visible:ring-[3px] focus-visible:ring-ring',
        className,
      )}
    >
      <SearchIcon className="size-4" />
      Search the docs
      <kbd className="ml-auto hidden font-sans text-xs md:block">{isMac ? '⌘K' : 'Ctrl K'}</kbd>
    </button>
  )
}
