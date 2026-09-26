# Franken Weenie GPS Server

这是 Franken Weenie 项目的服务器端模块，负责接收 ESP32 上传的 GPS 数据，并把最新定位数据提供给小程序前端。

当前版本已经完成了从“设备上传”到“前端展示”的基础数据通路：

1. GPS 模块获取卫星定位数据。
2. ESP32 通过串口读取 GPS 数据。
3. ESP32 将解析后的定位信息通过 HTTP 上传到云服务器。
4. Go 服务接收、校验并保存最新一条定位数据。
5. 小程序前端通过 HTTP 获取最新定位，也可以通过 WebSocket 接收实时推送。

## 当前里程碑

服务器端已经具备以下能力：

- 接收 ESP32 通过 `GET /gps` 上传的定位数据。
- 校验经纬度范围，判断当前数据是否为有效 GNSS 定位。
- 保存最新一条 GPS 数据，供前端随时查询。
- 支持 WebSocket 连接，向已连接的前端实时广播新定位。
- 新 WebSocket 客户端连接后，如果服务器已经有最新定位，会立即推送一次当前数据。
- 提供健康检查接口，方便确认云服务器程序是否仍在运行。
- 已补充基础单元测试，覆盖 GPS 接收、最新数据查询、健康检查和 WebSocket 首次推送。

## 服务结构

主要文件：

- `main.go`：服务器主程序，包含 HTTP 接口、WebSocket 推送、数据解析和内存缓存逻辑。
- `main_test.go`：服务器端测试用例。
- `go.mod`：Go 模块定义。

当前服务监听端口：

```text
:8080
```

## 数据流

### 设备到服务器

ESP32 上传 GPS 数据到：

```text
GET /gps
```

示例：

```text
http://SERVER_IP:8080/gps?device=esp32s3&gps_valid=true&lat=30.432466&lon=103.980935&sat=9&speed=6.39&altitude=415.7&hdop=1.26
```

服务器收到请求后会完成这些处理：

1. 读取查询参数。
2. 解析 `lat`、`lon`、`sat`、`speed`、`altitude`、`hdop` 等字段。
3. 根据 `gps_valid=true` 和经纬度范围判断数据是否有效。
4. 生成统一的 JSON 数据结构。
5. 保存为服务器内存中的最新 GPS 数据。
6. 广播给当前所有 WebSocket 客户端。
7. 向 ESP32 返回本次接收结果。

### 服务器到小程序

小程序前端有两种方式获取定位数据。

第一种是主动查询最新定位：

```text
GET /latest
```

示例：

```text
http://SERVER_IP:8080/latest
```

第二种是建立 WebSocket 实时连接：

```text
GET /ws
```

示例：

```text
ws://SERVER_IP:8080/ws
```

WebSocket 连接建立后，服务器会在收到新的 GPS 上传时，把最新数据推送给前端。前端不用反复轮询，就可以实时更新地图上的小狗位置。

## 接口说明

### `GET /health`

健康检查接口。

成功响应：

```text
OK
```

### `GET /gps`

接收设备上传的 GPS 数据。

支持的查询参数：

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `device` | string | 设备名称，例如 `esp32s3`。为空时使用 `unknown`。 |
| `gps_valid` | bool | GPS 模块是否认为当前定位有效。 |
| `lat` | float | 纬度，范围为 `-90` 到 `90`。 |
| `lon` | float | 经度，范围为 `-180` 到 `180`。 |
| `sat` | int | 当前卫星数量。 |
| `speed` | float | 速度，单位由设备端上传逻辑决定，当前前端按 `km/h` 展示。 |
| `altitude` | float | 海拔，单位为米。 |
| `hdop` | float | 水平精度因子。 |
| `msg` | string | 可选消息字段。 |

成功响应示例：

```json
{
  "status": "ok",
  "received": {
    "time_utc": "2026-09-13T04:15:55Z",
    "client_ip": "127.0.0.1:12345",
    "path": "/gps",
    "device": "esp32s3",
    "msg": "",
    "gps_valid": true,
    "lat": 30.432466,
    "lon": 103.980935,
    "sat": 9,
    "speed": 6.39,
    "altitude": 415.7,
    "hdop": 1.26,
    "valid": true,
    "source": "gnss"
  }
}
```

字段说明：

- `gps_valid`：设备端上报的 GPS 有效状态。
- `valid`：服务器端综合判断后的有效状态。
- `source`：当前有效数据来源。有效 GNSS 定位为 `gnss`，无效或未知数据为 `unknown`。
- `time_utc`：服务器接收数据时生成的 UTC 时间。
- `client_ip`：上传设备的远端地址。

### `GET /latest`

返回服务器内存中保存的最新一条 GPS 数据。

如果服务器启动后还没有收到过 GPS 数据，会返回 `404`。

### `GET /ws`

WebSocket 实时推送接口。

连接成功后：

- 如果服务器已有最新 GPS 数据，会立即推送一次。
- 后续每次设备上传新的 GPS 数据，服务器都会广播给所有在线 WebSocket 客户端。
- 当前服务支持 WebSocket `close` 和 `ping` 帧处理。

## 云服务器运行

当前 Go 服务部署在云服务器中，实际启动方式是：

```bash
cd ~/gps-go-server
go run main.go
```

启动成功后会看到类似日志：

```text
GPS Go server running on port 8080...
Health check: http://SERVER_IP:8080/health
GPS test: http://SERVER_IP:8080/gps?device=browser&gps_valid=true&lat=1.3521&lon=103.8198&sat=8&speed=0.5&altitude=10.0&hdop=0.8
Latest GPS: http://SERVER_IP:8080/latest
GPS WebSocket: ws://SERVER_IP:8080/ws
```

服务启动后会监听云服务器的 `8080` 端口。ESP32 和小程序前端都通过这个端口访问服务器。

## 本地运行

如果在本地开发环境验证服务器代码，可以进入仓库中的 `server` 目录运行：

```bash
go run .
```

## 测试

在 `server` 目录下运行：

```bash
go test ./...
```

当前测试覆盖：

- 有效 GPS 数据上传后，`/latest` 能返回同一条数据。
- 经纬度超出范围时，服务器会将数据标记为无效。
- 没有任何 GPS 数据时，`/latest` 返回 `404`。
- `/health` 返回 `OK`。
- WebSocket 客户端连接后能收到最新 GPS 数据。

## 小程序移动端调试注意事项

当前小程序开发阶段使用的是：

```text
http://SERVER_IP:8080
ws://SERVER_IP:8080/ws
```

这种裸 IP、非 HTTPS、非 WSS 的方式在微信开发者工具里可以调试，但在手机移动端预览时可能会被微信小程序的网络安全规则拦截。

临时调试方式：

1. 确保电脑端微信开发者工具保持微信正常登录。
2. 如果前端代码有更新，先在微信开发者工具中执行 `工具 -> 清除缓存 -> 全部清除`，清掉旧缓存数据。
3. 清除缓存后，再执行 `工具 -> 编译`，完成重新编译。
4. 如果是通过重新导入项目的方式打开小程序项目，`AppID` 需要选择右侧的测试号。
5. 在微信开发者工具中点击预览，用手机微信扫码打开小程序。
6. 手机上打开小程序后，点击右上角菜单。
7. 打开调试模式。
8. 重新进入小程序。

正式可用方式：

1. 给服务器绑定正式域名。
2. 配置 HTTPS 证书。
3. 使用反向代理把 HTTPS/WSS 请求转发到本服务的 `8080` 端口。
4. 在微信小程序后台配置合法域名：
   - `request` 合法域名：`https://YOUR_DOMAIN`
   - `socket` 合法域名：`wss://YOUR_DOMAIN`
5. 小程序中改用：

```text
https://YOUR_DOMAIN/latest
wss://YOUR_DOMAIN/ws
```

## 当前限制和后续方向

当前服务器实现仍然偏向原型验证阶段，后续可以继续增强：

- 最新定位只保存在内存中，服务重启后会丢失历史数据。
- 暂时没有设备鉴权，任何能访问接口的客户端都可以上传数据。
- 当前使用 HTTP GET 上传数据，后续可以改为 POST JSON，让数据结构更清晰。
- 当前 WebSocket 实现为手写协议处理，后续可以考虑使用成熟库降低维护成本。
- 正式部署时应增加 HTTPS/WSS、域名配置、日志持久化和进程守护。

## 快速验证命令

健康检查：

```bash
curl http://SERVER_IP:8080/health
```

模拟上传一条 GPS 数据：

```bash
curl "http://SERVER_IP:8080/gps?device=browser&gps_valid=true&lat=30.432466&lon=103.980935&sat=9&speed=6.39&altitude=415.7&hdop=1.26"
```

查询最新 GPS 数据：

```bash
curl http://SERVER_IP:8080/latest
```
