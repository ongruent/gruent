import { cn } from 'cn'
import type { ReactNode } from 'react'

export const Section = ({ children, className }: { children: ReactNode; className?: string }) => (
  <section className={cn('py-20 sm:py-28', className)}>
    <div className="mx-auto max-w-6xl px-5 sm:px-8">{children}</div>
  </section>
)

export const SectionHeading = ({ children }: { children: ReactNode }) => (
  <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">
    {children}
  </h2>
)
