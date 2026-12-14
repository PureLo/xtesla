import type { DriveSummary } from './types'

const SHORT_DISTANCE_KM = 0.5
const SHORT_DURATION_MIN = 3
const MAX_GAP_MS = 10 * 60 * 1000
const BRIEF_STOP_MS = 3 * 60 * 1000
const MIN_GAP_MS = -60 * 1000

export interface DriveGroup {
  key: string
  drives: DriveSummary[]
  start: DriveSummary
  end: DriveSummary
  primary: DriveSummary
  distanceKm: number | null
  durationMin: number | null
  speedMaxKmh: number | null
  merged: boolean
}

export interface DriveGroupLink {
  path: string
  query?: { group: string }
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
  const gap = startTime(next) - endTime(previous)
  if (gap < MIN_GAP_MS || gap > MAX_GAP_MS) {
    return false
  }
  if (gap <= BRIEF_STOP_MS) {
    return true
  }
  return isShortDrive(previous) || isShortDrive(next)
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

function primaryDrive(drives: DriveSummary[]): DriveSummary {
  let primary = drives[0]
  for (const drive of drives) {
    const distance = drive.distance_km ?? -1
    const primaryDistance = primary.distance_km ?? -1
    if (distance > primaryDistance) {
      primary = drive
      continue
    }
    if (
      distance === primaryDistance &&
      (drive.duration_min ?? -1) > (primary.duration_min ?? -1)
    ) {
      primary = drive
    }
  }
  return primary
}

function makeGroup(drives: DriveSummary[]): DriveGroup {
  const start = drives[0]
  const end = drives[drives.length - 1]
  return {
    key: `${start.id}-${end.id}`,
    drives,
    start,
    end,
    primary: primaryDrive(drives),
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

export function driveGroupLink(group: DriveGroup): DriveGroupLink {
  const path = `/drives/${group.primary.id}`
  if (!group.merged) {
    return { path }
  }
  return {
    path,
    query: { group: group.drives.map((drive) => drive.id).join(',') },
  }
}
