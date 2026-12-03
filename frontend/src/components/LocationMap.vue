<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { loadAMap, type AMapNamespace } from '../amap'
import { readCache, writeCache } from '../cache'
import { gcj02ToWgs84, wgs84ToGcj02 } from '../utils/geo'

const ACCENT_COLOR = '#d81f2a'
const START_COLOR = '#168a4b'
const PLACE_COLOR = '#4f7d5f'
const PLACE_MASK_COLOR = '#4f7d5f'
const API_BASE = import.meta.env.VITE_API_BASE ?? ''
const DISTRICT_CACHE_TTL = 7 * 24 * 60 * 60 * 1000
const DISTRICT_CACHE_PREFIX = 'xtesla:cache:district:v2:'

interface MapPoint {
  lat: number
  lng: number
}

interface MapPlace {
  name: string
  visits: number
  lat: number
  lng: number
}

const props = withDefaults(
  defineProps<{
    lat: number | null
    lng: number | null
    points?: MapPoint[]
    tracks?: MapPoint[][]
    places?: MapPlace[]
    height?: string
    showEndpoints?: boolean
    heading?: number | null
    trackColor?: string
  }>(),
  {
    points: () => [],
    tracks: () => [],
    places: () => [],
    height: '190px',
    showEndpoints: false,
    heading: null,
    trackColor: ACCENT_COLOR,
  },
)

const mapElement = ref<HTMLDivElement | null>(null)
const expanded = ref(false)
const engine = ref<'loading' | 'amap' | 'leaflet'>('loading')
const loadWarning = ref('')

let amap: AMapNamespace = null
let amapOverlays: AMapNamespace[] = []
let leafletMap: L.Map | null = null
let leafletOverlays: L.LayerGroup | null = null
let bodyOverflow = ''
let placeMaskVersion = 0
let leafletMaskVersion = 0

const districtBoundaryCache = new Map<string, number[][][]>()

const hasCenter = computed(() => props.lat != null && props.lng != null)
const engineLabel = computed(() => {
  if (engine.value === 'amap') {
    return '高德地图'
  }
  if (engine.value === 'leaflet') {
    return 'OSM'
  }
  return '地图加载中'
})
const engineTitle = computed(() => {
  if (engine.value === 'leaflet' && !import.meta.env.VITE_AMAP_KEY?.trim()) {
    return '未配置 VITE_AMAP_KEY，当前使用 OSM 备用地图'
  }
  return engineLabel.value
})

function sourcePoints(): MapPoint[] {
  if (props.points.length > 0) {
    return props.points
  }
  if (props.lat != null && props.lng != null) {
    return [{ lat: props.lat, lng: props.lng }]
  }
  return []
}

function markerHTML(label: string, color: string): string {
  return `<div style="display:flex;width:24px;height:24px;align-items:center;justify-content:center;border-radius:50%;background:${color};border:2px solid #fff;color:#fff;font-size:10px;font-weight:700;box-shadow:0 3px 10px rgba(0,0,0,.25)">${label}</div>`
}

function vehicleMarkerHTML(heading: number | null | undefined): string {
  const rotation =
    typeof heading === 'number' && Number.isFinite(heading) ? heading : 0
  return `<div style="display:flex;width:38px;height:38px;align-items:center;justify-content:center;transform:rotate(${rotation}deg);filter:drop-shadow(0 3px 6px rgba(18,24,38,.32));pointer-events:none;transition:transform .25s ease"><svg viewBox="0 0 32 32" width="32" height="32" aria-hidden="true"><path d="M16 2.5 27.5 29 16 23.5 4.5 29Z" fill="${ACCENT_COLOR}" stroke="#fff" stroke-width="2.2" stroke-linejoin="round"/></svg></div>`
}

function escapeHTML(value: string): string {
  return value.replace(
    /[&<>"']/g,
    (character) =>
      ({
        '&': '&amp;',
        '<': '&lt;',
        '>': '&gt;',
        '"': '&quot;',
        "'": '&#39;',
      })[character] ?? character,
  )
}

function cityMarkerHTML(place: MapPlace, transform = ''): string {
  const name = escapeHTML(place.name)
  const visits = Math.max(0, Math.round(place.visits))
  return `<div style="display:inline-flex;align-items:center;gap:5px;white-space:nowrap;pointer-events:none;${transform}"><span style="width:11px;height:11px;flex:none;border:2px solid #fff;border-radius:50%;background:${PLACE_COLOR};box-shadow:0 2px 8px rgba(18,24,38,.35)"></span><span style="display:inline-flex;align-items:center;gap:4px;padding:4px 7px;border:1px solid rgba(79,125,95,.2);border-radius:7px;color:#315641;background:rgba(255,255,255,.94);box-shadow:0 3px 10px rgba(18,24,38,.14);font-size:11px;font-weight:700;line-height:1">${name}<small style="color:#6f8f7a;font-size:8px;font-weight:700">${visits}天</small></span></div>`
}

async function initMap() {
  if (!mapElement.value || !hasCenter.value) {
    return
  }

  const key = import.meta.env.VITE_AMAP_KEY?.trim()
  if (key) {
    try {
      const AMap = await loadAMap(
        key,
        import.meta.env.VITE_AMAP_SECURITY_CODE?.trim(),
      )
      if (!mapElement.value) {
        return
      }
      initAMap(AMap)
      return
    } catch (error) {
      loadWarning.value =
        error instanceof Error ? `${error.message}，已切换 OSM` : '高德地图加载失败'
    }
  }

  initLeaflet()
}

function initAMap(AMap: AMapNamespace) {
  if (!mapElement.value || props.lat == null || props.lng == null) {
    return
  }
  const center = wgs84ToGcj02(props.lat, props.lng)
  engine.value = 'amap'
  amap = new AMap.Map(mapElement.value, {
    zoom: 15,
    center: [center.lng, center.lat],
    viewMode: '2D',
    resizeEnable: true,
  })
  amap.on('click', () => {
    void openFullscreen()
  })
  renderAMap()
}

function renderAMap() {
  if (!amap) {
    return
  }
  placeMaskVersion++
  if (amapOverlays.length > 0) {
    amap.remove(amapOverlays)
    amapOverlays = []
  }

  if (props.places.length > 0) {
    renderAMapPlaces()
    return
  }

  if (props.tracks.length > 0) {
    renderAMapTracks()
    return
  }

  const points = sourcePoints()
  if (points.length === 0) {
    return
  }
  const positions = points.map((point) => {
    const converted = wgs84ToGcj02(point.lat, point.lng)
    return [converted.lng, converted.lat]
  })

  if (positions.length > 1) {
    const AMap = window.AMap
    const line = new AMap.Polyline({
      path: positions,
      strokeColor: ACCENT_COLOR,
      strokeWeight: 5,
      strokeOpacity: 0.9,
      lineJoin: 'round',
      lineCap: 'round',
    })
    amap.add(line)
    amapOverlays.push(line)

    if (props.showEndpoints) {
      const start = new AMap.Marker({
        position: positions[0],
        anchor: 'center',
        content: markerHTML('起', START_COLOR),
      })
      const end = new AMap.Marker({
        position: positions[positions.length - 1],
        anchor: 'center',
        content: markerHTML('终', ACCENT_COLOR),
      })
      amap.add([start, end])
      amapOverlays.push(start, end)
    }
    amap.setFitView([line], false, [48, 48, 48, 48], 16)
    return
  }

  const AMap = window.AMap
  const marker = new AMap.Marker({
    position: positions[0],
    anchor: 'center',
    content: vehicleMarkerHTML(props.heading),
    zIndex: 120,
  })
  amap.add(marker)
  amapOverlays.push(marker)
  amap.setZoomAndCenter(16, positions[0])
}

function renderAMapTracks() {
  if (!amap) {
    return
  }
  const AMap = window.AMap
  const overlays: AMapNamespace[] = []

  props.tracks.forEach((track, index) => {
    if (track.length > 1) {
      const path = track.map((point) => {
        const converted = wgs84ToGcj02(point.lat, point.lng)
        return [converted.lng, converted.lat]
      })
      overlays.push(
        new AMap.Polyline({
          path,
          strokeColor: props.trackColor,
          strokeWeight: 5,
          strokeOpacity: 0.88,
          lineJoin: 'round',
          lineCap: 'round',
        }),
      )
      return
    }
    if (track.length === 1) {
      const converted = wgs84ToGcj02(track[0].lat, track[0].lng)
      overlays.push(
        new AMap.Marker({
          position: [converted.lng, converted.lat],
          anchor: 'center',
          content: markerHTML(String(index + 1), props.trackColor),
          zIndex: 100,
        }),
      )
    }
  })

  if (overlays.length === 0) {
    return
  }
  amap.add(overlays)
  amapOverlays.push(...overlays)
  amap.setFitView(overlays, false, [36, 36, 36, 36], 16)
}

function renderAMapPlaces() {
  if (!amap) {
    return
  }
  const AMap = window.AMap
  const maskVersion = placeMaskVersion
  const overlays: AMapNamespace[] = []

  for (const place of props.places) {
    const converted = wgs84ToGcj02(place.lat, place.lng)
    overlays.push(
      new AMap.Marker({
        position: [converted.lng, converted.lat],
        anchor: 'center',
        content: cityMarkerHTML(place),
        zIndex: 100 + place.visits,
      }),
    )
  }

  if (overlays.length === 0) {
    return
  }
  amap.add(overlays)
  amapOverlays.push(...overlays)
  amap.setFitView(overlays, false, [70, 70, 70, 70], 12)
  void addAMapCityMasks(AMap, maskVersion)
}

async function addAMapCityMasks(AMap: AMapNamespace, version: number) {
  await runWithConcurrency(props.places, 3, async (place) => {
    const boundaries = await cityDistrictBoundaries(place.name)
    if (version !== placeMaskVersion || !amap) {
      return
    }
    const maskOverlays: AMapNamespace[] = []
    for (const boundary of boundaries) {
      if (!Array.isArray(boundary) || boundary.length < 3) {
        continue
      }
      maskOverlays.push(
        new AMap.Polygon({
          path: boundary,
          fillColor: PLACE_MASK_COLOR,
          fillOpacity: 0.26,
          strokeColor: PLACE_MASK_COLOR,
          strokeWeight: 1.5,
          strokeOpacity: 0.9,
          zIndex: 20,
          bubble: true,
        }),
      )
    }
    if (maskOverlays.length === 0) {
      return
    }
    amap.add(maskOverlays)
    amapOverlays.push(...maskOverlays)
  })
}

async function cityDistrictBoundaries(cityName: string): Promise<number[][][]> {
  const cached = districtBoundaryCache.get(cityName)
  if (cached) {
    return cached
  }
  const cacheKey = `${DISTRICT_CACHE_PREFIX}${cityName}`
  const stored = readCache<number[][][]>(cacheKey)
  if (Array.isArray(stored)) {
    const boundaries = stored.filter(
      (ring) => Array.isArray(ring) && ring.length >= 3,
    )
    if (boundaries.length > 0) {
      districtBoundaryCache.set(cityName, boundaries)
      return boundaries
    }
  }
  let boundaries: number[][][] = []
  try {
    const response = await fetch(
      `${API_BASE}/api/geocode/district?name=${encodeURIComponent(cityName)}`,
    )
    if (response.ok) {
      const payload = (await response.json()) as {
        boundaries?: number[][][]
      }
      if (Array.isArray(payload.boundaries)) {
        boundaries = payload.boundaries.filter(
          (ring) => Array.isArray(ring) && ring.length >= 3,
        )
      }
    }
  } catch {
    // Keep city markers visible when the boundary service is unavailable.
  }
  if (boundaries.length > 0) {
    districtBoundaryCache.set(cityName, boundaries)
    writeCache(cacheKey, boundaries, DISTRICT_CACHE_TTL)
  }
  return boundaries
}

async function runWithConcurrency<T>(
  items: readonly T[],
  limit: number,
  task: (item: T) => Promise<void>,
): Promise<void> {
  let cursor = 0
  const workerCount = Math.min(limit, items.length)
  const workers = Array.from({ length: workerCount }, async () => {
    while (true) {
      const index = cursor
      cursor++
      if (index >= items.length) {
        return
      }
      await task(items[index])
    }
  })
  await Promise.all(workers)
}

function initLeaflet() {
  if (!mapElement.value || props.lat == null || props.lng == null) {
    return
  }
  engine.value = 'leaflet'
  leafletMap = L.map(mapElement.value, {
    zoomControl: false,
    attributionControl: true,
  }).setView([props.lat, props.lng], 15)
  const tileURL =
    import.meta.env.VITE_MAP_TILE_URL ||
    'https://tile.openstreetmap.org/{z}/{x}/{y}.png'
  L.tileLayer(tileURL, {
    maxZoom: 19,
    attribution: '&copy; OpenStreetMap',
  }).addTo(leafletMap)
  leafletOverlays = L.layerGroup().addTo(leafletMap)
  leafletMap.on('click', () => {
    void openFullscreen()
  })
  renderLeaflet()
}

function renderLeaflet() {
  if (!leafletMap || !leafletOverlays) {
    return
  }
  leafletMaskVersion++
  const maskVersion = leafletMaskVersion
  leafletOverlays.clearLayers()

  if (props.places.length > 0) {
    renderLeafletPlaces(maskVersion)
    return
  }

  if (props.tracks.length > 0) {
    renderLeafletTracks()
    return
  }

  const points = sourcePoints()
  if (points.length === 0) {
    return
  }

  if (points.length > 1) {
    const line = L.polyline(
      points.map((point) => [point.lat, point.lng]),
      {
        color: ACCENT_COLOR,
        weight: 4,
        opacity: 0.9,
      },
    ).addTo(leafletOverlays)

    if (props.showEndpoints) {
      const startIcon = L.divIcon({
        className: '',
        html: markerHTML('起', START_COLOR),
        iconSize: [24, 24],
        iconAnchor: [12, 12],
      })
      const endIcon = L.divIcon({
        className: '',
        html: markerHTML('终', ACCENT_COLOR),
        iconSize: [24, 24],
        iconAnchor: [12, 12],
      })
      L.marker([points[0].lat, points[0].lng], { icon: startIcon }).addTo(
        leafletOverlays,
      )
      const last = points[points.length - 1]
      L.marker([last.lat, last.lng], { icon: endIcon }).addTo(leafletOverlays)
    }

    leafletMap.fitBounds(line.getBounds(), {
      padding: [28, 28],
      maxZoom: 16,
    })
    return
  }

  leafletMap.setView([points[0].lat, points[0].lng], 16)
  const arrowIcon = L.divIcon({
    className: '',
    html: vehicleMarkerHTML(props.heading),
    iconSize: [38, 38],
    iconAnchor: [19, 19],
  })
  L.marker([points[0].lat, points[0].lng], {
    icon: arrowIcon,
    interactive: false,
  }).addTo(leafletOverlays)
}

function renderLeafletTracks() {
  if (!leafletMap || !leafletOverlays) {
    return
  }
  const map = leafletMap
  const overlays = leafletOverlays
  const bounds = L.latLngBounds([])

  props.tracks.forEach((track, index) => {
    if (track.length > 1) {
      const line = L.polyline(
        track.map((point) => [point.lat, point.lng]),
        {
          color: props.trackColor,
          weight: 4,
          opacity: 0.88,
        },
      ).addTo(overlays)
      bounds.extend(line.getBounds())
      return
    }
    if (track.length === 1) {
      const icon = L.divIcon({
        className: '',
        html: markerHTML(String(index + 1), props.trackColor),
        iconSize: [24, 24],
        iconAnchor: [12, 12],
      })
      L.marker([track[0].lat, track[0].lng], {
        icon,
        interactive: false,
      }).addTo(overlays)
      bounds.extend([track[0].lat, track[0].lng])
    }
  })

  if (bounds.isValid()) {
    map.fitBounds(bounds, {
      padding: [28, 28],
      maxZoom: 16,
    })
  }
}

function renderLeafletPlaces(maskVersion: number) {
  if (!leafletMap || !leafletOverlays) {
    return
  }
  const bounds = L.latLngBounds([])
  for (const place of props.places) {
    const icon = L.divIcon({
      className: '',
      html: cityMarkerHTML(place, 'transform:translate(-50%,-50%);'),
      iconSize: [1, 1],
      iconAnchor: [0, 0],
    })
    L.marker([place.lat, place.lng], {
      icon,
      interactive: false,
    }).addTo(leafletOverlays)
    bounds.extend([place.lat, place.lng])
  }
  if (bounds.isValid()) {
    leafletMap.fitBounds(bounds, {
      padding: [48, 48],
      maxZoom: 12,
    })
  }
  void addLeafletCityMasks(maskVersion)
}

async function addLeafletCityMasks(version: number) {
  await runWithConcurrency(props.places, 3, async (place) => {
    const boundaries = await cityDistrictBoundaries(place.name)
    if (
      version !== leafletMaskVersion ||
      !leafletMap ||
      !leafletOverlays
    ) {
      return
    }
    const maskLayers: L.Polygon[] = []
    for (const boundary of boundaries) {
      if (!Array.isArray(boundary) || boundary.length < 3) {
        continue
      }
      const path = boundary.map(([lng, lat]) => {
        const converted = gcj02ToWgs84(lat, lng)
        return [converted.lat, converted.lng] as L.LatLngTuple
      })
      maskLayers.push(
        L.polygon(path, {
          color: PLACE_MASK_COLOR,
          weight: 1.5,
          opacity: 0.9,
          fillColor: PLACE_MASK_COLOR,
          fillOpacity: 0.26,
          interactive: false,
        }),
      )
    }
    for (const layer of maskLayers) {
      layer.addTo(leafletOverlays)
    }
  })
}

function render() {
  if (engine.value === 'amap') {
    renderAMap()
  } else if (engine.value === 'leaflet') {
    renderLeaflet()
  }
}

async function openFullscreen() {
  if (expanded.value || !hasCenter.value) {
    return
  }
  expanded.value = true
  bodyOverflow = document.body.style.overflow
  document.body.style.overflow = 'hidden'
  await nextTick()
  window.setTimeout(() => {
    if (amap) {
      amap.resize()
    }
    leafletMap?.invalidateSize()
    render()
  }, 120)
}

async function closeFullscreen() {
  expanded.value = false
  document.body.style.overflow = bodyOverflow
  await nextTick()
  window.setTimeout(() => {
    if (amap) {
      amap.resize()
    }
    leafletMap?.invalidateSize()
    render()
  }, 80)
}

onMounted(() => {
  void initMap()
})

watch(
  () => [
    props.lat,
    props.lng,
    props.heading,
    props.points,
    props.tracks,
    props.places,
    props.trackColor,
  ],
  () => {
    render()
  },
  { deep: true },
)

onBeforeUnmount(() => {
  document.body.style.overflow = bodyOverflow
  if (amap) {
    amap.destroy()
    amap = null
    amapOverlays = []
  }
  if (leafletMap) {
    leafletMap.remove()
    leafletMap = null
    leafletOverlays = null
  }
})
</script>

<template>
  <div
    class="map-shell"
    :class="{ expanded }"
    :style="{ '--map-height': height }"
  >
    <div ref="mapElement" class="map-canvas"></div>
    <button
      v-if="!expanded"
      class="map-open-guard"
      type="button"
      aria-label="全屏查看地图"
      @click="openFullscreen"
    ></button>
    <span class="map-engine" :title="engineTitle">{{ engineLabel }}</span>
    <span v-if="!expanded" class="map-expand-hint">点击全屏</span>
    <button
      v-if="expanded"
      class="map-close"
      type="button"
      aria-label="关闭全屏地图"
      @click.stop="closeFullscreen"
    >
      关闭
    </button>
    <span v-if="loadWarning" class="map-warning">{{ loadWarning }}</span>
  </div>
</template>

<style scoped>
.map-shell {
  position: relative;
  z-index: 0;
  isolation: isolate;
  width: 100%;
  height: var(--map-height);
  overflow: hidden;
  border-radius: 16px;
  background: #e7ecf1;
  cursor: zoom-in;
}

.map-shell.expanded {
  position: fixed;
  inset: 0;
  z-index: 1000;
  width: 100vw;
  height: 100dvh;
  border-radius: 0;
  background: #000;
  cursor: default;
}

.map-canvas {
  width: 100%;
  height: 100%;
}

.map-open-guard {
  position: absolute;
  inset: 0;
  z-index: 450;
  width: 100%;
  height: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: zoom-in;
  touch-action: pan-y;
}

.map-engine,
.map-expand-hint,
.map-warning {
  position: absolute;
  z-index: 500;
  border-radius: 999px;
  color: #fff;
  background: rgba(17, 22, 31, 0.7);
  backdrop-filter: blur(8px);
  font-size: 10px;
  pointer-events: none;
}

.map-engine {
  top: 10px;
  left: 10px;
  padding: 4px 8px;
}

.map-expand-hint {
  right: 10px;
  bottom: 10px;
  padding: 5px 9px;
}

.map-warning {
  bottom: 10px;
  left: 50%;
  max-width: calc(100% - 120px);
  padding: 5px 9px;
  text-align: center;
  transform: translateX(-50%);
}

.map-close {
  position: absolute;
  top: calc(14px + env(safe-area-inset-top));
  right: 14px;
  z-index: 1200;
  padding: 9px 14px;
  border: 0;
  border-radius: 999px;
  color: #fff;
  background: rgba(17, 22, 31, 0.82);
  backdrop-filter: blur(12px);
  font-size: 12px;
  font-weight: 600;
}
</style>
