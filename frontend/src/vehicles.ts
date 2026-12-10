import { api } from './api'
import type { Vehicle } from './types'

const PRIMARY_VEHICLE_TTL_MS = 30_000
const LAST_PRIMARY_VEHICLE_KEY = 'xtesla:cache:primary-vehicle-id:v1'

let cachedVehicles: Vehicle[] | null = null
let cachedAt = 0
let inFlight: Promise<Vehicle[]> | null = null

function readLastPrimaryVehicleID(): number | null {
  try {
    const value = Number(window.localStorage.getItem(LAST_PRIMARY_VEHICLE_KEY))
    return Number.isInteger(value) && value > 0 ? value : null
  } catch {
    return null
  }
}

function writeLastPrimaryVehicleID(vehicles: Vehicle[]) {
  try {
    const id = vehicles[0]?.id
    if (id) {
      window.localStorage.setItem(LAST_PRIMARY_VEHICLE_KEY, String(id))
    } else {
      window.localStorage.removeItem(LAST_PRIMARY_VEHICLE_KEY)
    }
  } catch {
    // The identifier is only a cache hint; storage may be unavailable.
  }
}

function vehicleStub(id: number): Vehicle {
  return {
    id,
    name: '',
    model: '',
    marketing_name: '',
    trim_badging: '',
    vin_suffix: '',
  }
}

export async function loadVehicles(force = false): Promise<Vehicle[]> {
  if (!force && cachedVehicles && Date.now() - cachedAt < PRIMARY_VEHICLE_TTL_MS) {
    return cachedVehicles
  }
  if (!force && inFlight) {
    return inFlight
  }

  const request = api
    .vehicles()
    .then((vehicles) => {
      cachedVehicles = vehicles
      cachedAt = Date.now()
      writeLastPrimaryVehicleID(vehicles)
      return vehicles
    })
    .finally(() => {
      if (inFlight === request) {
        inFlight = null
      }
    })

  if (!force) {
    inFlight = request
  }
  return request
}

export async function loadPrimaryVehicle(force = false): Promise<Vehicle | null> {
  if (
    !force &&
    !(cachedVehicles && Date.now() - cachedAt < PRIMARY_VEHICLE_TTL_MS)
  ) {
    const cachedID = readLastPrimaryVehicleID()
    if (cachedID) {
      void loadVehicles().catch(() => undefined)
      return vehicleStub(cachedID)
    }
  }
  const vehicles = await loadVehicles(force)
  return vehicles[0] ?? null
}
