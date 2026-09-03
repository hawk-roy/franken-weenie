<template>
  <view class="page">
    <map
        id="dog-map"
        class="map"
        provider="amap"
        :latitude="location.lat"
        :longitude="location.lon"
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
      <view class="position-row">
        <text class="dog-icon">🐶</text>
        <view class="position-text">
          <text class="position-title">小狗当前位置</text>
          <text class="position-time">更新于 {{ location.updatedAt }}</text>
        </view>
      </view>

      <button class="refresh-button" @tap="refreshLocation">
        刷新位置
      </button>
    </view>
  </view>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'

type GnssLocation = {
  lat: number
  lon: number
  updatedAt: string
}

const location = ref<GnssLocation>({
  lat: 30.430886,
  lon: 103.981152,
  updatedAt: '刚刚',
})


const trackPoints = ref([
  {
    latitude: 30.430886,
    longitude: 103.981152,
  }
])

const markers = computed(() => [
  {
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
  },
])

const polyline = computed(() => [
  {
    points: trackPoints.value,
    color: '#1677ff',
    width: 2,
    dottedLine: true,
  },
])

function refreshLocation() {
  uni.showToast({
    title: '位置已刷新',
    icon: 'success',
  })
}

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
  border-radius: 32rpx;
  background: rgba(255, 255, 255, 0.96);
  box-shadow: 0 16rpx 48rpx rgba(15, 23, 42, 0.18);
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
