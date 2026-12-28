import { cn } from 'cn'
import { DatabaseIcon, KeyRoundIcon, ShapesIcon, WaypointsIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { STEP_CATEGORIES, type StepCategory } from '../stepCategories'

const Panel = ({
  icon,
  title,
  children,
}: {
  icon: ReactNode
  title: string
  children: ReactNode
}) => (
  <div className="flex h-full flex-col overflow-hidden rounded-xl border bg-card shadow-xs">
    <p className="flex items-center gap-2.5 border-b px-4 py-3 text-sm font-medium text-foreground">
      <span className="text-muted-foreground [&_svg]:size-4">{icon}</span>
      {title}
    </p>
    {children}
  </div>
)

const CONNECTION_FIELDS = [
  { label: 'Host', value: 'db.internal' },
  { label: 'Database', value: 'shop' },
  { label: 'Username', value: 'orders' },
]

/** A connection as the hub shows it: ordinary settings, and a secret by name. */
export const ConnectionPanel = () => (
  <Panel icon={<DatabaseIcon />} title="Orders database">
    <dl className="flex flex-col gap-3 p-4 text-sm">
      {CONNECTION_FIELDS.map(({ label, value }) => (
        <div key={label} className="flex items-center justify-between gap-4">
          <dt className="text-muted-foreground">{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
      <div className="flex items-center justify-between gap-4">
        <dt className="text-muted-foreground">Password</dt>
        <dd className="flex items-center gap-1.5 rounded-md bg-muted px-2 py-1">
          <KeyRoundIcon className="size-3.5" />
          orders-db-password
        </dd>
      </div>
    </dl>
  </Panel>
)

export type ModelField = { name: string; type: string; note?: string; nested?: boolean }

const ORDER_FIELDS: ModelField[] = [
  { name: 'id', type: 'text', note: 'Required' },
  { name: 'total', type: 'number', note: 'Required' },
  { name: 'customer', type: 'object' },
  { name: 'email', type: 'text', note: 'Sensitive', nested: true },
]

/** A model as a list of typed fields. */
export const ModelPanel = ({
  title = 'Order',
  fields = ORDER_FIELDS,
}: {
  title?: string
  fields?: ModelField[]
}) => (
  <Panel icon={<ShapesIcon />} title={title}>
    <ul className="flex flex-col gap-3 p-4 text-sm">
      {fields.map(({ name, type, note, nested }) => (
        <li key={name} className={cn('flex items-center gap-2.5 py-0.5', nested && 'ml-4')}>
          <span className="font-medium">{name}</span>
          <span className="text-muted-foreground">{type}</span>
          {note && (
            <span className="ml-auto rounded-md bg-muted px-2 py-0.5 text-xs text-muted-foreground">
              {note}
            </span>
          )}
        </li>
      ))}
    </ul>
  </Panel>
)

export type MiniStep = { name: string; category: StepCategory }

const ORDER_STEPS: MiniStep[] = [
  { name: 'Order paid', category: 'source' },
  { name: 'Has an email', category: 'conditional' },
  { name: 'Save order', category: 'action' },
]

/** A channel reduced to its steps, top to bottom. */
export const ChannelPanel = ({
  title = 'Save new orders',
  steps = ORDER_STEPS,
}: {
  title?: string
  steps?: MiniStep[]
}) => (
  <Panel icon={<WaypointsIcon />} title={title}>
    <ol className="flex grow flex-col justify-center p-4">
      {steps.map(({ name, category }, index) => {
        const { Icon, chip } = STEP_CATEGORIES[category]
        return (
          <li key={name}>
            {index > 0 && <span aria-hidden className="ml-[22px] block h-3.5 w-px bg-gray-400" />}
            <span className="flex items-center gap-2.5 rounded-lg border px-2 py-1.5 text-sm font-medium">
              <span className={cn('flex size-7 items-center justify-center rounded-md', chip)}>
                <Icon className="size-4" />
              </span>
              {name}
            </span>
          </li>
        )
      })}
    </ol>
  </Panel>
)
