import {
  ShapesIcon,
  SquareCodeIcon,
  WebhookIcon,
  WorkflowIcon,
  ZapIcon,
  type LucideIcon,
} from 'lucide-react'

export type StepCategory = 'source' | 'processing' | 'conditional' | 'action' | 'custom'

/** The hub's step categories, with the same icons and colors as its channel editor. */
export const STEP_CATEGORIES: Record<
  StepCategory,
  { label: string; Icon: LucideIcon; chip: string; bar: string }
> = {
  source: {
    label: 'Source',
    Icon: WebhookIcon,
    chip: 'bg-green-100 text-green-800',
    bar: 'bg-green-500',
  },
  processing: {
    label: 'Processing',
    Icon: ShapesIcon,
    chip: 'bg-blue-100 text-blue-700',
    bar: 'bg-blue-500',
  },
  conditional: {
    label: 'Conditional',
    Icon: WorkflowIcon,
    chip: 'bg-orange-100 text-orange-800',
    bar: 'bg-orange-500',
  },
  action: {
    label: 'Action',
    Icon: ZapIcon,
    chip: 'bg-red-100 text-red-700',
    bar: 'bg-red-500',
  },
  custom: {
    label: 'Custom',
    Icon: SquareCodeIcon,
    chip: 'bg-violet-100 text-violet-700',
    bar: 'bg-violet-500',
  },
}
