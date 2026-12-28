import Navbar from '@gruent/libs/frontend/components/Navbar'
import Footer from '@gruent/libs/frontend/components/Footer'

import { Bricolage_Grotesque } from 'next/font/google'

import './styles.css'
import Providers from './Providers'
import BetaSignupModal from '@gruent/libs/frontend/components/Modal/BetaSignupModal'
import MobileNavModal from '@gruent/libs/frontend/components/Modal/MobileNavModal'

// Used for titles through `--font-title` (see the shared styles.css)
const titleFont = Bricolage_Grotesque({
  subsets: ['latin'],
  axes: ['opsz'],
  variable: '--font-bricolage',
})

const RootLayout = ({ children }: { children: React.ReactNode }) => {
  return (
    <html lang="en" className={titleFont.variable}>
      <head />
      <body>
        <Providers>
          <div className="flex flex-col min-h-screen">
            <BetaSignupModal />
            <MobileNavModal />
            <Navbar />
            <div className="grow">{children}</div>
            <Footer />
          </div>
        </Providers>
      </body>
    </html>
  )
}

export default RootLayout
