'use client'

import { FC, useCallback, useRef } from 'react'
import Modal from '@gruent/libs/frontend/components/Modal'
import { Checkbox } from '@gruent/libs/frontend/components/core/checkbox'
import {
  Field,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from '@gruent/libs/frontend/components/core/field'
import { Input } from '@gruent/libs/frontend/components/core/input'
import { useMutation } from '@tanstack/react-query'
import { addToast } from '@gruent/libs/frontend/hooks/useToast'
import { closeModal } from '@gruent/libs/frontend/hooks/useModal'
import gruentClient from '@gruent/hub/lib/gruent'
import { useRouter } from 'next/navigation'
import { PermissionSet } from '@prisma/client'
import { defaultOrgPermissions } from '@gruent/libs/http/permissions'
import useAuth from '@gruent/hub/hooks/useAuth'

type Props = {
  orgId: string
  spaceId?: string
  showModal: boolean
  initialPermissionSet?: PermissionSet
  onClose?: () => void
}

type UpdatePermissionSetInput = Pick<PermissionSet, 'id' | 'name' | 'permissions'>

const UpdateOrgPermissionSetModal: FC<Props> = ({
  orgId,
  spaceId,
  showModal,
  initialPermissionSet,
  onClose,
}) => {
  const { accessToken } = useAuth()
  const router = useRouter()

  const formRef = useRef<HTMLFormElement>(null)

  const updatePermissionSetMutation = useMutation({
    mutationKey: ['updatePermissionSetMutation', initialPermissionSet?.id],
    mutationFn: async (permissionSetInput: UpdatePermissionSetInput) => {
      if (!accessToken) return

      const { id, name, permissions } = permissionSetInput

      const { errors } = await gruentClient(accessToken).permissions.update(
        orgId,
        id,
        name,
        permissions,
        spaceId,
      )

      if (errors && errors.length > 0) {
        addToast({
          title: 'Could not update permission set',
          body: errors[0],
          level: 'error',
        })
        return false
      }

      addToast({
        title: 'Successfully updated the permission set',
        body: `"${name}" has been successfully been updated. These changes should be reflected immediately.`,
        level: 'success',
      })

      formRef.current?.reset()
      closeModal()
      router.refresh()
      return true
    },
  })

  const handleClose = useCallback(() => {
    formRef.current?.reset()
    closeModal()
    if (onClose) onClose()
  }, [formRef, onClose])

  const handleSubmit = useCallback(() => {
    if (!formRef.current) return
    if (!initialPermissionSet) return

    const formData = new FormData(formRef.current)
    const name = formData.get('name') as string
    const permissions = structuredClone(defaultOrgPermissions)

    formData.forEach((action, namespace) => {
      // Check if the key is a namespace that we can use
      if (permissions[namespace] === undefined || permissions[namespace][action] === undefined)
        return

      // Update the permission map if the checkbox is checked
      permissions[namespace][action] = true
    })

    let permissionList: string[] = []
    for (const namespace of Object.keys(permissions)) {
      for (const action of Object.keys(permissions[namespace])) {
        if (permissions[namespace][action])
          permissionList = [...permissionList, `${namespace}:${action}`]
      }
    }

    if (!name) {
      addToast({
        title: 'Permission set name is required',
        body: 'Please add a name for your permission set and try again.',
        level: 'warning',
      })
      return
    }

    const updatePermissionSetInput: UpdatePermissionSetInput = {
      id: initialPermissionSet.id,
      name,
      permissions: permissionList,
    }

    updatePermissionSetMutation.mutate(updatePermissionSetInput)
  }, [formRef, updatePermissionSetMutation, initialPermissionSet])

  const renderInitialPermissions = useCallback(() => {
    if (!initialPermissionSet) return
    const initialPermissionsList = [...initialPermissionSet.permissions]
    const initialPermissions = structuredClone(defaultOrgPermissions)

    for (const permission of initialPermissionsList) {
      const [namespace, action] = permission.split(':')
      if (initialPermissions[namespace]) {
        initialPermissions[namespace][action] = true
      }
    }

    return Object.keys(initialPermissions).map((namespace) => {
      return (
        <div key={namespace}>
          <h3 className="mb-1 font-semibold">{namespace}</h3>
          <div className="px-6 py-4 mb-4 border border-gray-200 dark:border-gray-700 rounded-xs">
            <FieldSet className="my-3">
              <FieldLegend variant="label">Select permissions</FieldLegend>
              <FieldGroup data-slot="checkbox-group" className="flex-row flex-wrap gap-3">
                {Object.keys(initialPermissions[namespace]).map((action) => (
                  <Field key={action} orientation="horizontal" className="w-fit">
                    <Checkbox
                      id={`${namespace}-${action}`}
                      name={namespace}
                      value={action}
                      defaultChecked={initialPermissions[namespace][action] === true}
                    />
                    <FieldLabel htmlFor={`${namespace}-${action}`} className="font-normal">
                      {action}
                    </FieldLabel>
                  </Field>
                ))}
              </FieldGroup>
            </FieldSet>
          </div>
        </div>
      )
    })
  }, [initialPermissionSet])

  if (!showModal) return

  return (
    <Modal
      id="updateOrgPermissionSet"
      title="Update organization permission set"
      onAccept={handleSubmit}
      onClose={handleClose}
      acceptText="Update"
    >
      <h2>Update organization permission set</h2>
      <p className="text-muted-foreground">
        <small>Edit the details for an organization permission set.</small>
      </p>
      <div className="relative">
        <form ref={formRef} onSubmit={(e) => e.preventDefault()} className="mb-4">
          <Field className="mt-4 mb-2">
            <FieldLabel htmlFor="name">Name</FieldLabel>
            <Input
              id="name"
              name="name"
              placeholder="Name of the permission set"
              defaultValue={initialPermissionSet?.name ?? ''}
              autoComplete="off"
              spellCheck={false}
            />
          </Field>
          {renderInitialPermissions()}
        </form>
      </div>
    </Modal>
  )
}

export default UpdateOrgPermissionSetModal
