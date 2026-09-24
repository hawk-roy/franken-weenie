<template>
  <view class="page">
    <map
        id="dog-map"
        class="map"
        provider="amap"
        :latitude="mapCenter.lat"
        :longitude="mapCenter.lon"
        :scale="18"
        :enable-3D="false"
        :enable-overlooking="false"
        :enable-rotate="false"
        :show-compass="false"
        :skew="0"
        :rotate="0"
        :markers="markers"
        :polyline="polyline"
        show-location
    />

    <view class="location-card">
      <view class="status-row">
        <view class="status-left">
          <view class="status-dot" :class="connectionStatus" />
          <text class="status-text">{{ connectionText }}</text>
        </view>
        <text class="device-text">{{ displayDevice }}</text>
      </view>

      <view class="position-row">
        <text class="dog-icon">🐶</text>
        <view class="position-text">
          <text class="position-title">小狗当前位置</text>
          <text class="position-time">更新于 {{ displayUpdatedAt }}</text>
          <text class="position-coord">{{ coordinateText }}</text>
        </view>
      </view>

      <view class="data-grid">
        <view class="data-item">
          <text class="data-label">卫星</text>
          <text class="data-value">{{ displaySat }}</text>
        </view>
        <view class="data-item">
          <text class="data-label">速度</text>
          <text class="data-value">{{ displaySpeed }}</text>
        </view>
        <view class="data-item">
          <text class="data-label">海拔</text>
          <text class="data-value">{{ displayAltitude }}</text>
        </view>
        <view class="data-item">
          <text class="data-label">HDOP</text>
          <text class="data-value">{{ displayHdop }}</text>
        </view>
      </view>

      <button class="refresh-button" :loading="isRefreshing" @tap="refreshLocation">
        {{ isRefreshing ? '刷新中' : '刷新位置' }}
      </button>
    </view>
  </view>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { onShow, onUnload } from '@dcloudio/uni-app'

const SERVER_HOST = '18.138.225.204:8080'
const HTTP_BASE_URL = `http://${SERVER_HOST}`
const WS_URL = `ws://${SERVER_HOST}/ws`
const MAX_TRACK_POINTS = 100
const DEFAULT_MAP_CENTER = {
  lat: 30.430886,
  lon: 103.981152,
}

type GnssLocation = {
  lat: number
  lon: number
  rawLat: number
  rawLon: number
  updatedAt: string
  device: string
  sat: number | null
  speed: number | null
  altitude: number | null
  hdop: number | null
}

type ServerGpsData = {
  time_utc: string
  device: string
  msg: string
  gps_valid: boolean
  lat: number | null
  lon: number | null
  sat: number | null
  speed: number | null
  altitude: number | null
  hdop: number | null
  valid: boolean
  source: string
}

type LatestResponse = {
  status: string
  received: ServerGpsData
}

type TrackPoint = {
  latitude: number
  longitude: number
}

const location = ref<GnssLocation | null>(null)
const trackPoints = ref<TrackPoint[]>([])

const connectionStatus = ref<'connecting' | 'connected' | 'disconnected'>('disconnected')
const isRefreshing = ref(false)

let socketTask: UniNamespace.SocketTask | null = null
let reconnectTimer: ReturnType<typeof setTimeout> | null = null
let manualClose = false

const mapCenter = computed(() => {
  if (!location.value) {
    return DEFAULT_MAP_CENTER
  }

  return {
    lat: location.value.lat,
    lon: location.value.lon,
  }
})

const markers = computed(() => {
  if (!location.value) {
    return []
  }

  return [{
    id: 1,
    latitude: location.value.lat,
    longitude: location.value.lon,
    title: '小狗当前位置',
    iconPath: '/static/paw_location_icon_transparent.svg',
    width: 20,
    height: 36,
    rotate: 0,
    anchor: {
      x: 0.5,
      y: 0.96,
    },
  }]
})

const connectionText = computed(() => {
  if (connectionStatus.value === 'connected') {
    return '实时连接已建立'
  }

  if (connectionStatus.value === 'connecting') {
    return '正在连接服务器'
  }

  return '连接已断开'
})

const coordinateText = computed(() => {
  if (!location.value) {
    return '等待真实定位'
  }

  return `${location.value.rawLat.toFixed(6)}, ${location.value.rawLon.toFixed(6)}`
})

const displayDevice = computed(() => {
  return location.value?.device || '等待设备'
})

const displayUpdatedAt = computed(() => {
  return location.value?.updatedAt || '等待数据'
})

const displaySat = computed(() => {
  return displayValue(location.value?.sat)
})

const displaySpeed = computed(() => {
  const speed = location.value?.speed
  return speed === undefined || speed === null ? '--' : `${speed.toFixed(2)} km/h`
})

const displayAltitude = computed(() => {
  const altitude = location.value?.altitude
  return altitude === undefined || altitude === null ? '--' : `${altitude.toFixed(1)} m`
})

const displayHdop = computed(() => {
  return displayValue(location.value?.hdop)
})

const polyline = computed(() => {
  if (trackPoints.value.length < 2) {
    return []
  }

  return [{
    points: trackPoints.value,
    color: '#1677ff',
    width: 2,
    dottedLine: true,
  }]
})

function refreshLocation() {
  fetchLatestGps(true)
}

function connectGpsSocket() {
  if (socketTask || connectionStatus.value === 'connecting') {
    return
  }

  manualClose = false
  clearReconnectTimer()
  connectionStatus.value = 'connecting'

  socketTask = uni.connectSocket({
    url: WS_URL,
    success() {},
    fail() {
      socketTask = null
      connectionStatus.value = 'disconnected'
      scheduleReconnect()
    },
  })

  socketTask.onOpen(() => {
    connectionStatus.value = 'connected'
  })

  socketTask.onMessage((event) => {
    if (typeof event.data !== 'string') {
      return
    }

    try {
      applyGpsData(JSON.parse(event.data) as ServerGpsData)
    } catch (error) {
      console.warn('解析 GPS 推送失败', error)
    }
  })

  socketTask.onError(() => {
    connectionStatus.value = 'disconnected'
  })

  socketTask.onClose(() => {
    socketTask = null
    connectionStatus.value = 'disconnected'

    if (!manualClose) {
      scheduleReconnect()
    }
  })
}

function disconnectGpsSocket() {
  manualClose = true
  clearReconnectTimer()

  if (socketTask) {
    socketTask.close({})
    socketTask = null
  }
}

function scheduleReconnect() {
  if (reconnectTimer) {
    return
  }

  reconnectTimer = setTimeout(() => {
    reconnectTimer = null
    connectGpsSocket()
  }, 3000)
}

function clearReconnectTimer() {
  if (reconnectTimer) {
    clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
}

function fetchLatestGps(showResult: boolean) {
  if (isRefreshing.value) {
    return
  }

  isRefreshing.value = true

  uni.request({
    url: `${HTTP_BASE_URL}/latest`,
    method: 'GET',
    success(res) {
      if (res.statusCode === 200 && res.data && typeof res.data === 'object') {
        const payload = res.data as LatestResponse
        applyGpsData(payload.received)

        if (showResult) {
          uni.showToast({
            title: '位置已刷新',
            icon: 'success',
          })
        }
        return
      }

      if (showResult) {
        uni.showToast({
          title: '暂无定位数据',
          icon: 'none',
        })
      }
    },
    fail() {
      if (showResult) {
        uni.showToast({
          title: '服务器连接失败',
          icon: 'none',
        })
      }
    },
    complete() {
      isRefreshing.value = false
    },
  })
}

function applyGpsData(data?: ServerGpsData) {
  if (!data || !data.valid || data.lat === null || data.lon === null) {
    return
  }

  const rawLat = Number(data.lat)
  const rawLon = Number(data.lon)

  if (!Number.isFinite(rawLat) || !Number.isFinite(rawLon)) {
    return
  }

  const mapLocation = wgs84ToGcj02(rawLat, rawLon)

  location.value = {
    lat: mapLocation.lat,
    lon: mapLocation.lon,
    rawLat,
    rawLon,
    updatedAt: formatServerTime(data.time_utc),
    device: data.device || 'unknown',
    sat: data.sat,
    speed: data.speed,
    altitude: data.altitude,
    hdop: data.hdop,
  }

  trackPoints.value = [
    ...trackPoints.value.slice(-(MAX_TRACK_POINTS - 1)),
    {
      latitude: mapLocation.lat,
      longitude: mapLocation.lon,
    },
  ]
}

function displayValue(value: number | null | undefined) {
  return value === null || value === undefined ? '--' : String(value)
}

function formatServerTime(value: string) {
  const date = new Date(value)

  if (Number.isNaN(date.getTime())) {
    return '刚刚'
  }

  return date.toLocaleTimeString('zh-CN', {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

function wgs84ToGcj02(lat: number, lon: number) {
  if (isOutsideChina(lat, lon)) {
    return { lat, lon }
  }

  const pi = Math.PI
  const a = 6378245.0
  const ee = 0.00669342162296594323
  let dLat = transformLat(lon - 105.0, lat - 35.0)
  let dLon = transformLon(lon - 105.0, lat - 35.0)
  const radLat = lat / 180.0 * pi
  let magic = Math.sin(radLat)
  magic = 1 - ee * magic * magic
  const sqrtMagic = Math.sqrt(magic)
  dLat = (dLat * 180.0) / ((a * (1 - ee)) / (magic * sqrtMagic) * pi)
  dLon = (dLon * 180.0) / (a / sqrtMagic * Math.cos(radLat) * pi)

  return {
    lat: lat + dLat,
    lon: lon + dLon,
  }
}

function isOutsideChina(lat: number, lon: number) {
  return lon < 72.004 || lon > 137.8347 || lat < 0.8293 || lat > 55.8271
}

function transformLat(x: number, y: number) {
  const pi = Math.PI
  let ret = -100.0 + 2.0 * x + 3.0 * y + 0.2 * y * y + 0.1 * x * y + 0.2 * Math.sqrt(Math.abs(x))
  ret += (20.0 * Math.sin(6.0 * x * pi) + 20.0 * Math.sin(2.0 * x * pi)) * 2.0 / 3.0
  ret += (20.0 * Math.sin(y * pi) + 40.0 * Math.sin(y / 3.0 * pi)) * 2.0 / 3.0
  ret += (160.0 * Math.sin(y / 12.0 * pi) + 320 * Math.sin(y * pi / 30.0)) * 2.0 / 3.0
  return ret
}

function transformLon(x: number, y: number) {
  const pi = Math.PI
  let ret = 300.0 + x + 2.0 * y + 0.1 * x * x + 0.1 * x * y + 0.1 * Math.sqrt(Math.abs(x))
  ret += (20.0 * Math.sin(6.0 * x * pi) + 20.0 * Math.sin(2.0 * x * pi)) * 2.0 / 3.0
  ret += (20.0 * Math.sin(x * pi) + 40.0 * Math.sin(x / 3.0 * pi)) * 2.0 / 3.0
  ret += (150.0 * Math.sin(x / 12.0 * pi) + 300.0 * Math.sin(x / 30.0 * pi)) * 2.0 / 3.0
  return ret
}

onShow(() => {
  fetchLatestGps(false)
  connectGpsSocket()
})

onUnload(() => {
  disconnectGpsSocket()
})
</script>

<style scoped>
.page {
  position: relative;
  width: 100vw;
  height: 100vh;
  background: #f3f4f6;
  overflow: hidden;
}

.map {
  width: 100%;
  height: 100%;
}

.location-card {
  position: absolute;
  left: 24rpx;
  right: 24rpx;
  bottom: 48rpx;
  padding: 28rpx;
  border-radius: 16rpx;
  background: rgba(255, 255, 255, 0.96);
  box-shadow: 0 16rpx 48rpx rgba(15, 23, 42, 0.18);
}

.status-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.status-left {
  display: flex;
  align-items: center;
  min-width: 0;
}

.status-dot {
  width: 16rpx;
  height: 16rpx;
  border-radius: 50%;
  background: #9ca3af;
}

.status-dot.connected {
  background: #16a34a;
}

.status-dot.connecting {
  background: #f59e0b;
}

.status-dot.disconnected {
  background: #ef4444;
}

.status-text {
  margin-left: 12rpx;
  font-size: 24rpx;
  color: #374151;
}

.device-text {
  margin-left: 16rpx;
  font-size: 22rpx;
  color: #6b7280;
}

.position-row {
  display: flex;
  align-items: center;
  margin-top: 28rpx;
}

.dog-icon {
  width: 76rpx;
  height: 76rpx;
  line-height: 76rpx;
  text-align: center;
  border-radius: 50%;
  background: #fff7ed;
  font-size: 42rpx;
}

.position-text {
  margin-left: 20rpx;
  min-width: 0;
}

.position-title {
  display: block;
  font-size: 30rpx;
  font-weight: 600;
  color: #111827;
}

.position-time {
  display: block;
  margin-top: 6rpx;
  font-size: 24rpx;
  color: #6b7280;
}

.position-coord {
  display: block;
  margin-top: 6rpx;
  font-size: 22rpx;
  color: #4b5563;
}

.data-grid {
  display: flex;
  gap: 12rpx;
  margin-top: 24rpx;
}

.data-item {
  flex: 1;
  min-width: 0;
  padding: 14rpx 10rpx;
  border-radius: 8rpx;
  background: #f8fafc;
}

.data-label,
.data-value {
  display: block;
  text-align: center;
}

.data-label {
  font-size: 20rpx;
  color: #6b7280;
}

.data-value {
  margin-top: 6rpx;
  font-size: 22rpx;
  font-weight: 600;
  color: #111827;
}

.refresh-button {
  margin-top: 24rpx;
  height: 84rpx;
  line-height: 84rpx;
  border-radius: 999rpx;
  background: #1677ff;
  color: #ffffff;
  font-size: 30rpx;
  font-weight: 600;
}

.refresh-button::after {
  border: none;
}
</style>
