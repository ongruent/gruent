export const numericValue = (value: string | number | undefined) => Number(value ?? 0)

export const formatCount = (value: string | number | undefined) =>
  new Intl.NumberFormat('en-US', { maximumFractionDigits: 1 }).format(numericValue(value))

export const formatMilliseconds = (value: number | undefined) => {
  const milliseconds = value ?? 0
  if (milliseconds >= 1000) return `${formatCount(milliseconds / 1000)} s`
  if (milliseconds >= 100) return `${Math.round(milliseconds)} ms`
  return `${formatCount(milliseconds)} ms`
}

export const formatDuration = (duration: string | undefined) => {
  const parsedSeconds = Number.parseFloat(duration ?? '0')
  if (!Number.isFinite(parsedSeconds)) return duration ?? '—'
  if (parsedSeconds < 60) return `${formatCount(parsedSeconds)}s`
  const seconds = Math.round(parsedSeconds)
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) {
    const remainder = Math.round(seconds % 60)
    return remainder ? `${minutes}m ${remainder}s` : `${minutes}m`
  }
  const hours = Math.floor(minutes / 60)
  const remainder = minutes % 60
  return remainder ? `${hours}h ${remainder}m` : `${hours}h`
}

export const formatCurve = (curve: string | undefined) => {
  switch (curve) {
    case 'LIFECYCLE_CURVE_SQUARE':
      return 'Square'
    case 'LIFECYCLE_CURVE_LINEAR':
      return 'Linear'
    case 'LIFECYCLE_CURVE_EASE_IN':
      return 'Ease in'
    case 'LIFECYCLE_CURVE_EASE_OUT':
      return 'Ease out'
    default:
      return 'Unknown'
  }
}
