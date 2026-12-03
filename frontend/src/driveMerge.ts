import type { DriveSummary } from './types'

const SHORT_DISTANCE_KM = 0.5
const SHORT_DURATION_MIN = 3
const MAX_GAP_MS = 10 * 60 * 1000
const MIN_GAP_MS = -60 * 1000

export interface DriveGroup {
  key: string
  drives: DriveSummary[]
  start: DriveSummary
  end: DriveSummary
  distanceKm: number | null
  durationMin: number | null
  speedMaxKmh: number | null
  merged: boolean
}

function startTime(drive: DriveSummary): number {
  const value = new Date(drive.start_date).getTime()
  return Number.isNaN(value) ? 0 : value
}

function endTime(drive: DriveSummary): number {
  if (drive.end_date) {
    const value = new Date(drive.end_date).getTime()
    if (!Number.isNaN(value)) {
      return value
    }
  }
  return startTime(drive) + Math.max(0, drive.duration_min ?? 0) * 60 * 1000
}

export function isShortDrive(drive: DriveSummary): boolean {
  return (
    (drive.distance_km != null && drive.distance_km < SHORT_DISTANCE_KM) ||
    (drive.duration_min != null && drive.duration_min < SHORT_DURATION_MIN)
  )
}

function shouldMerge(previous: DriveSummary, next: DriveSummary): boolean {
  if (!isShortDrive(previous) && !isShortDrive(next)) {
    return false
  }
  const gap = startTime(next) - endTime(previous)
  return gap >= MIN_GAP_MS && gap <= MAX_GAP_MS
}

function sumNumber(
  drives: DriveSummary[],
  pick: (drive: DriveSummary) => number | null,
): number | null {
  let total = 0
  let hasValue = false
  for (const drive of drives) {
    const value = pick(drive)
    if (value != null && !Number.isNaN(value)) {
      total += value
      hasValue = true
    }
  }
  return hasValue ? total : null
}

function maxNumber(
  drives: DriveSummary[],
  pick: (drive: DriveSummary) => number | null,
): number | null {
  let maximum: number | null = null
  for (const drive of drives) {
    const value = pick(drive)
    if (value != null && !Number.isNaN(value)) {
      maximum = maximum == null ? value : Math.max(maximum, value)
    }
  }
  return maximum
}

function makeGroup(drives: DriveSummary[]): DriveGroup {
  const start = drives[0]
  const end = drives[drives.length - 1]
  return {
    key: `${start.id}-${end.id}`,
    drives,
    start,
    end,
    distanceKm: sumNumber(drives, (drive) => drive.distance_km),
    durationMin: sumNumber(drives, (drive) => drive.duration_min),
    speedMaxKmh: maxNumber(drives, (drive) => drive.speed_max_kmh),
    merged: drives.length > 1,
  }
}

export function groupShortDrives(input: DriveSummary[]): DriveGroup[] {
  const sorted = [...input].sort(
    (left, right) => startTime(left) - startTime(right) || left.id - right.id,
  )
  const buckets: DriveSummary[][] = []

  for (const drive of sorted) {
    const current = buckets[buckets.length - 1]
    if (current && shouldMerge(current[current.length - 1], drive)) {
      current.push(drive)
    } else {
      buckets.push([drive])
    }
  }

  return buckets.map(makeGroup).reverse()
}
