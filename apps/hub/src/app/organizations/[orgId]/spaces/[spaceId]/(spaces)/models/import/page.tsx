import { CircleXIcon } from 'lucide-react'
import ModelImportForm from '@gruent/hub/components/organisms/ModelImportForm'
import getAccessToken from '@gruent/hub/util/getAccessToken'
import gruentClient from '@gruent/hub/lib/gruent'
import { Alert, AlertDescription, AlertTitle } from '@gruent/libs/frontend/components/core/alert'
export const metadata = {
  title: 'Import a model | Gruent',
}

const ImportModelPage = async ({ params }) => {
  const { orgId, spaceId } = await params

  const accessToken = await getAccessToken()

  if (!accessToken)
    return {
      error: 'Your session is currently inactive. Sign in again to create the channel.',
    }

  const { data: secrets, errors } = await gruentClient(accessToken).secrets.list(spaceId)

  if (errors && errors.length > 0)
    return (
      <div className="mt-4 px-8 py-2 max-w-full mb-10">
        <Alert variant="destructive" className="w-fit max-w-xl">
          <CircleXIcon />
          <AlertTitle>Could not get the secrets in this space</AlertTitle>
          <AlertDescription>{`${errors[0]}`}</AlertDescription>
        </Alert>
      </div>
    )

  if (!secrets)
    return (
      <div className="mt-4 px-8 py-2 max-w-full mb-10">
        <Alert variant="destructive" className="w-fit max-w-xl">
          <CircleXIcon />
          <AlertTitle>Could not get the secrets in this space</AlertTitle>
          <AlertDescription>{`The secrets could not be listed. Try logging out and logging back in.`}</AlertDescription>
        </Alert>
      </div>
    )

  return (
    <>
      <h1>Import Model</h1>
      <p className="text-muted-foreground text-sm">
        Paste an import object (from a model details page) to create a new model.
      </p>
      <ModelImportForm orgId={orgId} spaceId={spaceId} />
    </>
  )
}

export default ImportModelPage
