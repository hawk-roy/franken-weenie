# Franken Weenie GPS Server

<a id="english-version"></a>

**English** | [中文](#chinese-version)

## English Version

This is the server-side module of the Franken Weenie project. It receives GPS data uploaded by the ESP32 device and provides the latest location data to the WeChat Mini Program frontend.

The current version has completed the basic data path from device upload to frontend display:

1. The GPS module receives satellite positioning data.
2. The ESP32 reads the GPS data through the serial port.
3. The ESP32 uploads the parsed location data to the cloud server through HTTP.
4. The Go service receives, validates, and stores the latest location data.
5. The Mini Program frontend fetches the latest location through HTTP and can also receive real-time updates through WebSocket.

## Current Milestone

The server currently supports:

- Receiving GPS data uploaded by the ESP32 through `GET /gps`.
- Validating latitude and longitude ranges to determine whether the data is valid GNSS data.
- Storing the latest GPS record for frontend queries.
- Supporting WebSocket connections and broadcasting real-time location updates to connected frontend clients.
- Sending the latest GPS record immediately when a new WebSocket client connects, if data already exists.
- Providing a health check endpoint to confirm whether the cloud server process is still running.
- Basic unit tests covering GPS receiving, latest data querying, health checks, and initial WebSocket push behavior.

## Service Structure

Main files:

- `main.go`: Main server program, including HTTP endpoints, WebSocket push logic, data parsing, and in-memory caching.
- `main_test.go`: Server-side test cases.
- `go.mod`: Go module definition.

The service currently listens on:

```text
:8080
```

## Data Flow

### Device to Server

The ESP32 uploads GPS data to:

```text
GET /gps
```

Example:

```text
http://SERVER_IP:8080/gps?device=esp32s3&gps_valid=true&lat=30.432466&lon=103.980935&sat=9&speed=6.39&altitude=415.7&hdop=1.26
```

After receiving the request, the server:

1. Reads the query parameters.
2. Parses fields such as `lat`, `lon`, `sat`, `speed`, `altitude`, and `hdop`.
3. Uses `gps_valid=true` and the latitude/longitude ranges to determine whether the data is valid.
4. Builds a normalized JSON data structure.
5. Stores the data as the latest GPS record in memory.
6. Broadcasts it to all connected WebSocket clients.
7. Returns the received result to the ESP32.

### Server to Mini Program

The Mini Program frontend can get location data in two ways.

The first way is to actively request the latest location:

```text
GET /latest
```

Example:

```text
http://SERVER_IP:8080/latest
```

The second way is to establish a real-time WebSocket connection:

```text
GET /ws
```

Example:

```text
ws://SERVER_IP:8080/ws
```

After the WebSocket connection is established, the server pushes the latest data to the frontend whenever new GPS data is uploaded. This allows the frontend to update the dog's position on the map without repeatedly polling the server.

## API Reference

### `GET /health`

Health check endpoint.

Successful response:

```text
OK
```

### `GET /gps`

Receives GPS data uploaded by the device.

Supported query parameters:

| Parameter | Type | Description |
| --- | --- | --- |
| `device` | string | Device name, for example `esp32s3`. Defaults to `unknown` when empty. |
| `gps_valid` | bool | Whether the GPS module considers the current location valid. |
| `lat` | float | Latitude, ranging from `-90` to `90`. |
| `lon` | float | Longitude, ranging from `-180` to `180`. |
| `sat` | int | Current satellite count. |
| `speed` | float | Speed. The unit is determined by the device upload logic. The current frontend displays it as `km/h`. |
| `altitude` | float | Altitude in meters. |
| `hdop` | float | Horizontal dilution of precision. |
| `msg` | string | Optional message field. |

Successful response example:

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

Field notes:

- `gps_valid`: The GPS valid state reported by the device.
- `valid`: The server-side validation result.
- `source`: The source of the current valid data. Valid GNSS data is marked as `gnss`; invalid or unknown data is marked as `unknown`.
- `time_utc`: UTC time generated when the server receives the data.
- `client_ip`: Remote address of the uploading device.

### `GET /latest`

Returns the latest GPS record stored in server memory.

If the server has not received any GPS data since startup, this endpoint returns `404`.

### `GET /ws`

WebSocket endpoint for real-time updates.

After the connection is established:

- If the server already has latest GPS data, it pushes that data immediately.
- Each new GPS upload is broadcast to all online WebSocket clients.
- The current service supports WebSocket `close` and `ping` frame handling.

## Running on the Cloud Server

The Go service is currently deployed on the cloud server. The actual startup command is:

```bash
cd ~/gps-go-server
go run main.go
```

After successful startup, the logs should look similar to:

```text
GPS Go server running on port 8080...
Health check: http://SERVER_IP:8080/health
GPS test: http://SERVER_IP:8080/gps?device=browser&gps_valid=true&lat=1.3521&lon=103.8198&sat=8&speed=0.5&altitude=10.0&hdop=0.8
Latest GPS: http://SERVER_IP:8080/latest
GPS WebSocket: ws://SERVER_IP:8080/ws
```

After startup, the service listens on port `8080` of the cloud server. Both the ESP32 and the Mini Program frontend access the server through this port.

## Running Locally

To verify the server code in a local development environment, enter the repository's `server` directory and run:

```bash
go run .
```

## Tests

Run the following command in the `server` directory:

```bash
go test ./...
```

Current tests cover:

- After valid GPS data is uploaded, `/latest` returns the same record.
- Coordinates outside the valid range are marked as invalid.
- `/latest` returns `404` when no GPS data has been received.
- `/health` returns `OK`.
- A WebSocket client receives the latest GPS data after connection.

## Mini Program Mobile Debugging Notes

During the current Mini Program development stage, the frontend uses:

```text
http://SERVER_IP:8080
ws://SERVER_IP:8080/ws
```

This raw IP, non-HTTPS, and non-WSS setup can work in WeChat DevTools, but it may be blocked by WeChat Mini Program network security rules when previewing on a mobile device.

Temporary debugging steps:

1. Make sure WeChat DevTools on the computer remains logged in with WeChat normally.
2. If the frontend code has been updated, run `Tools -> Clear Cache -> Clear All` in WeChat DevTools to clear old cached data.
3. After clearing the cache, run `Tools -> Compile` to rebuild the Mini Program.
4. If the project is opened by re-importing it, choose the test account on the right side of the `AppID` field.
5. Click Preview in WeChat DevTools and scan the QR code with WeChat on the phone.
6. After the Mini Program opens on the phone, tap the top-right menu.
7. Enable debug mode.
8. Re-enter the Mini Program.

Production-ready setup:

1. Bind a real domain name to the server.
2. Configure an HTTPS certificate.
3. Use a reverse proxy to forward HTTPS/WSS traffic to this service on port `8080`.
4. Configure legal domains in the WeChat Mini Program admin console:
   - Request legal domain: `https://YOUR_DOMAIN`
   - Socket legal domain: `wss://YOUR_DOMAIN`
5. Update the Mini Program to use:

```text
https://YOUR_DOMAIN/latest
wss://YOUR_DOMAIN/ws
```

## Current Limitations and Next Steps

The current server implementation is still closer to a prototype validation stage. Possible improvements include:

- The latest location is stored only in memory, so historical data is lost after a service restart.
- There is no device authentication yet, so any client that can access the endpoint can upload data.
- GPS data is currently uploaded through HTTP GET. It can later be changed to POST JSON for a cleaner data structure.
- The current WebSocket implementation is manually written. A mature WebSocket library can reduce maintenance cost later.
- For production deployment, HTTPS/WSS, domain configuration, persistent logs, and process supervision should be added.

## Quick Verification Commands

Health check:

```bash
curl http://SERVER_IP:8080/health
```

Upload a simulated GPS record:

```bash
curl "http://SERVER_IP:8080/gps?device=browser&gps_valid=true&lat=30.432466&lon=103.980935&sat=9&speed=6.39&altitude=415.7&hdop=1.26"
```

Query the latest GPS data:

```bash
curl http://SERVER_IP:8080/latest
```

---

<a id="chinese-version"></a>

[English](#english-version) | **中文**

## 中文版本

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
