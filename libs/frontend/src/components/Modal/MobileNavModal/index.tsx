'use client'

import { Button } from '@gruent/libs/frontend/components/core/button'
import Modal from '@gruent/libs/frontend/components/Modal'
import { closeModal } from '@gruent/libs/frontend/hooks/useModal'
import { APP_URL, GITHUB_URL } from '@gruent/libs/frontend/util/siteLinks'
import Image from 'next/image'
import Link from 'next/link'

const LINKS = [
  { href: '/', label: 'Home' },
  { href: '/docs', label: 'Docs' },
  { href: '/pricing', label: 'Pricing' },
  { href: '/blog', label: 'Blog' },
]

const MobileNavModal = () => {
  return (
    <Modal id="mobileNav" title="Navigation" showAccept={false}>
      <Image
        src="/img/logos/fullmark.png"
        alt="Gruent"
        width={134}
        height={32}
        className="h-8 w-auto self-start mb-6"
        unoptimized
      />
      <ul className="flex flex-col text-lg">
        {LINKS.map(({ href, label }) => (
          <li key={href}>
            <Link href={href} onClick={closeModal} className="block py-2">
              {label}
            </Link>
          </li>
        ))}
      </ul>
      <div className="mt-6 flex flex-col gap-3">
        <Button size="lg" asChild>
          <a href={APP_URL}>Create an account</a>
        </Button>
        <Button size="lg" variant="outline" asChild>
          <a href={GITHUB_URL}>GitHub</a>
        </Button>
      </div>
    </Modal>
  )
}

export default MobileNavModal
