'use client'

import { openModal } from '@gruent/libs/frontend/hooks/useModal'
import { APP_URL, GITHUB_URL } from '@gruent/libs/frontend/util/siteLinks'
import { MenuIcon } from 'lucide-react'
import Image from 'next/image'
import Link from 'next/link'
import { FC } from 'react'
import { Button } from '../core/button'

const Navbar: FC = () => {
  return (
    <div className="absolute top-0 left-0 z-30 w-full border-b bg-background">
      <div className="mx-auto flex h-16 max-w-6xl items-center px-5 sm:px-8">
        <Link href="/" className="shrink-0">
          <Image
            src="/img/logos/fullmark.png"
            alt="Gruent"
            width={134}
            height={32}
            className="h-8 w-auto"
            unoptimized
          />
        </Link>
        <nav aria-label="Main" className="ml-10 hidden grow items-center justify-between md:flex">
          <ul className="flex gap-7 text-sm text-muted-foreground">
            <li>
              <Link href="/docs" className="transition-colors hover:text-foreground">
                Docs
              </Link>
            </li>
            <li>
              <Link href="/pricing" className="transition-colors hover:text-foreground">
                Pricing
              </Link>
            </li>
            <li>
              <Link href="/blog" className="transition-colors hover:text-foreground">
                Blog
              </Link>
            </li>
          </ul>
          <div className="flex items-center gap-2">
            <Button variant="ghost" asChild>
              <a href={GITHUB_URL}>GitHub</a>
            </Button>
            <Button asChild>
              <a href={APP_URL}>Create an account</a>
            </Button>
          </div>
        </nav>
        <div className="grow md:hidden" />
        <Button
          size="icon"
          variant="outline"
          aria-label="Open navigation menu"
          className="md:hidden"
          onClick={() => openModal('mobileNav')}
        >
          <MenuIcon />
        </Button>
      </div>
    </div>
  )
}

export default Navbar
