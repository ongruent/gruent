'use client'

import { Button } from '@gruent/libs/frontend/components/core/button'
import { CheckIcon, CopyIcon } from 'lucide-react'
import { useEffect, useState } from 'react'

const CopyButton = ({ text }: { text: string }) => {
  const [isCopied, setIsCopied] = useState(false)

  useEffect(() => {
    if (!isCopied) return
    const timer = setTimeout(() => setIsCopied(false), 2000)
    return () => clearTimeout(timer)
  }, [isCopied])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setIsCopied(true)
    } catch {
      // Without clipboard access, the text can still be selected
    }
  }

  return (
    <Button size="sm" variant="ghost" onClick={copy}>
      {isCopied ? <CheckIcon /> : <CopyIcon />}
      <span aria-live="polite">{isCopied ? 'Copied' : 'Copy'}</span>
    </Button>
  )
}

export default CopyButton
