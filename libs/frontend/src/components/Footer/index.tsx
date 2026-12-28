import Image from 'next/image'
import Link from 'next/link'

import {
  RemixIcon,
  riBlueskyFill,
  riDiscordFill,
  riGithubFill,
  riLinkedinFill,
  riTwitterXFill,
  riYoutubeFill,
} from '@mwarnerdotme/react-remixicon'
import MailchimpNewsletterForm from './MailchimpNewsletterForm'

const Footer = async () => {
  return (
    <footer className="z-10 border-t bg-sidebar py-16">
      <div className="mx-auto max-w-6xl px-5 sm:px-8">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-10">
          <section className="flex flex-col">
            <Image
              src="/img/logos/fullmark.png"
              alt="Gruent"
              width={134}
              height={32}
              className="h-8 w-auto self-start"
              unoptimized
            />
            <div className="grow hidden md:block" />
            <ul className="flex gap-4 mt-2 md:mt-0">
              <li>
                <Link href="https://discord.gg/prAJjW426d" target="_blank" aria-label="Discord">
                  <RemixIcon icon={riDiscordFill} />
                </Link>
              </li>
              <li>
                <Link href="https://x.com/ongruent" target="_blank" aria-label="X">
                  <RemixIcon icon={riTwitterXFill} />
                </Link>
              </li>
              <li>
                <Link
                  href="https://bsky.app/profile/ongruent.bsky.social"
                  target="_blank"
                  aria-label="Bluesky"
                >
                  <RemixIcon icon={riBlueskyFill} />
                </Link>
              </li>
              <li>
                <Link href="https://github.com/ongruent/gruent" target="_blank" aria-label="GitHub">
                  <RemixIcon icon={riGithubFill} />
                </Link>
              </li>
              <li>
                <Link
                  href="https://linkedin.com/company/gruent"
                  target="_blank"
                  aria-label="LinkedIn"
                >
                  <RemixIcon icon={riLinkedinFill} />
                </Link>
              </li>
              <li>
                <Link href="https://youtube.com/@ongruent" target="_blank" aria-label="YouTube">
                  <RemixIcon icon={riYoutubeFill} />
                </Link>
              </li>
            </ul>
            <p className="mt-2 text-sm text-muted-foreground">
              &copy; {new Date().getFullYear()} IOTEA, Inc.
            </p>
          </section>
          <section>
            <h3 className="mt-4 mb-1">Resources</h3>
            <ul>
              <li>
                <Link href="/blog">Blog</Link>
              </li>
              <li>
                <Link href="/docs">Docs</Link>
              </li>
              <li>
                <Link href="/pricing">Pricing</Link>
              </li>
              <li>
                <Link href="mailto:careers@gruent.io?subject=I'd like to work at Gruent">
                  Careers
                </Link>
              </li>
              {/* <li>
                <Link href="/blog">Roadmap</Link>
              </li> */}
            </ul>
          </section>
          <section>
            <h3 className="mt-4 mb-1">Newsletter</h3>
            <MailchimpNewsletterForm />
          </section>
          {/* <section>
            <h3>Products</h3>
            <ul>
              <li>
                <Link href="/products/grid">Grid</Link>
              </li>
              <li>
                <Link href="/products/grid/on-prem">On-prem</Link>
              </li>
              <li>
                <Link href="/products/data-logger">Data Logger</Link>
              </li>
              <li>
                <Link href="/products/carrier-board">Carrier Board</Link>
              </li>
            </ul>
          </section>
          <section>
            <h3>Developers</h3>
            <ul>
              <li>
                <Link href="/developers/documentation">Documentation</Link>
              </li>
              <li>
                <Link href="/status">API Status</Link>
              </li>
            </ul>
            <h3>Company</h3>
            <ul>
              <li>
                <Link href="/careers">Careers</Link>
              </li>
              <li>
                <Link href="/about">About</Link>
              </li>
              <li>
                <Link href="/about#team">Team</Link>
              </li>
              <li>
                <Link href="/partners">Become a Partner</Link>
              </li>
            </ul>
          </section>
          <section>
            <h3>Resources</h3>
            <ul>
              <li>
                <Link href="/support">Support</Link>
              </li>
              <li>
                <Link href="/blog">Blog</Link>
              </li>
              <li>
                <Link href="/pricing">Pricing</Link>
              </li>
              <li>
                <Link href="/blog">Roadmap</Link>
              </li>
              <li>
                <Link href="/use-cases">Use Cases</Link>
              </li>
              <li>
                <Link href="/legal">Privacy & Terms</Link>
              </li>
              <li>
                <Link href="/sitemap">Sitemap</Link>
              </li>
            </ul>
          </section> */}
        </div>
      </div>
    </footer>
  )
}

export default Footer
