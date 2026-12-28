'use client'

import { FC, createRef, useCallback } from 'react'
import Modal from '@gruent/libs/frontend/components/Modal'
import { Field, FieldLabel } from '@gruent/libs/frontend/components/core/field'
import { Input } from '@gruent/libs/frontend/components/core/input'
import { addToast } from '@gruent/libs/frontend/hooks/useToast'
import { useRouter } from 'next/navigation'
import noop from '@gruent/libs/frontend/util/noop'
import { closeModal } from '@gruent/libs/frontend/hooks/useModal'
import { handleAddSpace } from '@gruent/hub/actions/spaces'
import useAuth from '@gruent/hub/hooks/useAuth'

type Props = {
  orgId: string
}

const CreateSpaceModal: FC<Props> = ({ orgId }) => {
  const { userId } = useAuth()
  const router = useRouter()

  const formRef = createRef<HTMLFormElement>()

  const handleAccept = useCallback(async () => {
    const formData = new FormData(formRef.current as HTMLFormElement)
    const name = formData.get('name')

    if (!userId) return null
    if (!name) return

    const { error } = await handleAddSpace(orgId, name.toString())

    if (error) {
      addToast({
        title: 'Could not create a new space',
        body: `The space could not be created: ${error}`,
        level: 'error',
      })
      return
    }

    addToast({
      title: 'Successfully created a new space!',
      body: `Your new space is ready! Happy connecting.`,
      level: 'success',
    })

    formRef.current?.reset()
    closeModal()
    router.refresh()
  }, [router, formRef, userId, orgId])

  const handleClose = useCallback(() => {
    formRef.current?.reset()
    closeModal()
  }, [formRef])

  return (
    <Modal
      id="createSpace"
      title="Create a new space"
      onAccept={handleAccept}
      onClose={handleClose}
      acceptText="Create"
    >
      <div className="mb-6">
        <h2>Create a new space</h2>
        <p className="text-muted-foreground">
          <small>Use a space to organize and manage channels, connections, and data.</small>
        </p>
      </div>
      <form onSubmit={noop} ref={formRef} className="mb-4">
        <Field className="my-3 w-full">
          <FieldLabel htmlFor="name">Name</FieldLabel>
          <Input id="name" name="name" autoComplete="off" spellCheck={false} />
        </Field>
      </form>
    </Modal>
  )
}

export default CreateSpaceModal
