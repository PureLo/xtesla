# xtesla

TeslaMate 移动端只读看板骨架。数据直接来自 TeslaMate 使用的 PostgreSQL，不经过 Grafana，也不会修改 TeslaMate 本体。页面使用密码登录，可通过 localhost、局域网 IP 或反向代理域名访问。

## 技术栈

- 后端：Go 1.25+、`net/http`、`pgx`
- 前端：Vue 3、Vite、TypeScript、ECharts、Leaflet
- 部署：宿主机预编译前后端，`docker.1ms.run/library/alpine:latest` 运行镜像，单容器
- 默认端口：`8088`

运行镜像只包含静态 Go 二进制、前端构建产物、CA 证书和 `Asia/Shanghai` 时区文件，不包含 Go 工具链或 Node.js。`Dockerfile` 是可选的全量构建文件，Compose 默认使用只打包预编译产物的 `Dockerfile.runtime`。

## 功能

- 密码登录，HttpOnly 签名 Cookie 保持登录 30 天；表单字段兼容浏览器密码管理器
- 不再限制访问 Host，可通过局域网 IP、localhost 或反向代理域名访问
- 车辆当前状态：电量、续航、总里程、温度、胎压、位置
- 车辆在线 / 休眠 / 离线 / 行驶 / 充电状态
- 行程记录默认展示当天，并支持当天、7天、本月和自定义日期区间筛选，单次最多显示20条
- 行程列表按展示层合并短行程：相邻间隔不超过 10 分钟，且任一段距离小于 0.5km 或时长小于 3 分钟；原始行程入口保留
- 行程页固定展示地图，绘制当天、7天、本月或自定义日期区间筛选范围内的全部轨迹
- 最近行程直接跳转详情，起终点地址直接标注
- 行程详情：地图轨迹、速度与电量曲线
- 城市足迹地图：手机端单屏展示，用绿色图层蒙版覆盖到访城市行政区域，并标记城市与到访天数
- 当前位置使用箭头标记，并按行驶方向自动旋转
- 顶部刷新按钮会清除浏览器页面缓存（城市边界缓存除外）并整页重载
- 驾驶日历：年度、月度、每日汇总在一屏展示，标记行驶、充电、驻车对应的续航增减里程；选中日期后底部展示当天行程
- 手机端优先布局，支持添加到主屏幕

## 目录

```text
.
├── backend/                         Go API
├── frontend/                        Vue 移动端
├── db/readonly.sql                  只读数据库角色初始化
├── Dockerfile
├── docker-compose.mobile-web.yml
├── .env.example
└── Makefile
```

## 前置条件

宿主机上已有运行中的 TeslaMate Compose 栈，至少包含：

- `teslamate-database-1`，位于 `teslamate_default` 网络
- PostgreSQL 数据库名 `teslamate`

本项目容器会加入外部网络 `teslamate_default`，并通过服务名 `database` 连接数据库。

## 快速启动

### 1. 创建配置

```bash
cp .env.example .env
```

修改 `.env`：

```dotenv
WEB_PORT=8088
DATABASE_USER=teslamate_ro
DATABASE_PASS=只读账号密码
WEB_PASSWORD=登录密码
SESSION_SECRET=至少32位随机字符串
COOKIE_SECURE=false
```

`WEB_PASSWORD` 是页面登录密码。`SESSION_SECRET` 用于签名登录 Cookie，必须至少 32 个字符，且不要与数据库密码或登录密码相同。`COOKIE_SECURE` 在 HTTPS 部署时设为 `true`；通过局域网 HTTP 访问时可以保持 `false`，因为 Secure 标记只在 HTTPS 请求上生效。

### 2. 创建只读数据库账号

在当前项目根目录执行：

```bash
docker exec -i teslamate-database-1 \
  psql -U teslamate -d teslamate \
  -v ro_password='与 DATABASE_PASS 相同的密码' \
  < db/readonly.sql
```

脚本会创建或更新 `teslamate_ro`，并授予以下表的 `SELECT` 权限：

- `cars`
- `car_settings`
- `positions`
- `drives`
- `states`
- `charging_processes`
- `charges`
- `addresses`
- `geofences`

不会授予写权限。

### 3. 构建并启动

```bash
make up
docker compose -f docker-compose.mobile-web.yml ps
docker compose -f docker-compose.mobile-web.yml logs -f --tail=100
```

`make up` 会先在宿主机执行前端构建和 Go 编译，再构建 Alpine 运行镜像：

```bash
cd frontend && npm ci && npm run build
cd backend && CGO_ENABLED=0 go build -o ../build/xtesla ./cmd/server
docker compose -f docker-compose.mobile-web.yml up -d --build
```

宿主机需要安装 Node.js 18+ 和 Go 1.25+。

### 4. 访问地址

可通过以下方式访问：

```text
http://localhost:8088
http://127.0.0.1:8088
http://<宿主机局域网IP>:8088
https://tesla.example.com
```

`tesla.example.com` 需要通过 Tailscale Serve（或等效的本机反向代理）转发到 `http://localhost:8088`。例如：

```bash
tailscale serve --bg http://localhost:8088
```

具体参数以本机 Tailscale 版本为准。手机需加入同一 Tailnet，之后可直接打开 `https://tesla.example.com`（替换为你的实际域名）。局域网访问需要宿主机防火墙放行 `WEB_PORT`；若页面打不开，先检查 `docker compose ... ps` 中容器是否健康。

## 本地开发

前端：

```bash
cd frontend
npm install
npm run dev
```

Vite 默认在 `5173` 启动，并将 `/api` 代理到 `http://localhost:8080`。

后端：

```bash
cd backend
DATABASE_HOST=<数据库可达地址> \
DATABASE_NAME=teslamate \
DATABASE_USER=teslamate_ro \
DATABASE_PASS=<密码> \
WEB_DIST=../frontend/dist \
go run ./cmd/server
```

开发时可使用 `http://localhost:5173`、`http://127.0.0.1:5173` 或 `http://localhost:8080`。

由于现有 PostgreSQL 没有把 `5432` 映射到宿主机，本地后端开发可暂时使用数据库容器网络 IP，或先在 `teslamate-database-1` 所在网络中运行后端容器。

## 校验

```bash
make test
make build
docker compose -f docker-compose.mobile-web.yml config
```

`docker compose config` 需要先存在 `.env`。

## 配置高德地图

1. 登录[高德开放平台控制台](https://console.amap.com/dev/key/app)。
2. 进入「应用管理」，创建应用后点击「添加 Key」。
3. 「服务平台」必须选择「Web 端（JS API）」。
4. 创建成功后，复制 `Key` 和安全密钥（`securityJsCode`）。
5. 在项目根目录 `.env` 中填写：

```dotenv
VITE_AMAP_KEY=你的Web端Key
VITE_AMAP_SECURITY_CODE=你的安全密钥
```

6. 重新构建并启动：

```bash
make up
```

高德 Key 在 Vite 构建时写入前端，不是容器运行时变量，因此修改后必须重新构建。刷新页面后，地图左上角应显示「高德地图」。

如果 Key 设置了域名白名单，需要加入 `localhost` 和你的反向代理域名；仅本机调试也可以暂时移除白名单。出现 `INVALID_USER_DOMAIN` 时，优先检查该项。安全密钥会进入前端构建产物，不建议把当前明文注入方案直接用于公开互联网部署。

### 配置高德地址反查

地图使用的「Web 端（JS API）」Key 不能调用逆地理编码服务，需要在高德控制台额外创建一个「Web 服务」Key：

1. 进入「应用管理」，在同一应用中点击「添加 Key」。
2. 「服务平台」选择「Web 服务」。
3. 在 `.env` 中填写：

```dotenv
AMAP_WEB_SERVICE_KEY=你的Web服务Key
```

4. 重启容器：

```bash
make up
```

后端通过 `/api/geocode/reverse` 代理请求，Key 不会进入前端构建产物。后端和前端都按坐标在内存中缓存地址，TTL 为 24 小时；服务或浏览器页面重启后缓存清空。未配置 Key、额度不足或请求失败时自动显示经纬度。

## API

```text
GET  /api/health
POST /api/auth/login
POST /api/auth/logout
GET  /api/auth/session

GET  /api/vehicles
GET  /api/vehicles/{id}/status
GET  /api/vehicles/{id}/drives?limit=20&offset=0
GET  /api/vehicles/{id}/stats?months=6
GET  /api/vehicles/{id}/calendar?year=2026&month=12
GET  /api/vehicles/{id}/tracks?start=2026-12-01&end=2026-12-03
GET  /api/vehicles/{id}/footprints
GET  /api/drives/{id}
GET  /api/geocode/reverse?lat=30.5045&lng=104.0871
GET  /api/geocode/district?name=成都市
```

除 `/api/health` 和 `/api/auth/*` 外，所有接口都需要有效登录 Cookie。

## 数据说明

- TeslaMate 数据库中的时间按 UTC 存储，API 输出 RFC3339 UTC 时间，浏览器按手机本地时区显示。
- 车辆休眠时 TeslaMate 不会持续上报，页面展示「最后更新」并标记数据是否过期。
- 现有数据库没有车门、车窗和锁车状态；这些字段需要后续接入 Tesla Fleet API 或 Telemetry。
- TeslaMate 的地址来自其反向地理编码结果，存储在 `addresses` 表。
- 应用不会修改或删除 TeslaMate 的短距离、短时长行程；只在行程列表和当天行程中折叠展示，日历与汇总统计仍基于原始 `drives` 记录。
- 短行程合并规则：相邻行程间隔不超过 10 分钟，且任一段距离 `<0.5km` 或时长 `<3min`；合并卡片保留每段原始行程详情入口。
- 行程起终点缺失地址时，前端会请求后端的高德反向地理编码；未配置 `AMAP_WEB_SERVICE_KEY` 或反查失败时显示经纬度。
- 配置 `VITE_AMAP_KEY` 和 `VITE_AMAP_SECURITY_CODE` 后使用高德地图 Web JS API，地图坐标会从 WGS84 转换为 GCJ-02；未配置或高德加载失败时自动回退 OpenStreetMap。具体步骤见「配置高德地图」。
- OSM 瓦片地址可通过 `VITE_MAP_TILE_URL` 替换。
- 单次行程最多返回约 400 个抽稀轨迹点，避免手机加载数万条定位记录。
- 轨迹范围接口最多取最近 80 段行程，每段最多约 64 个抽稀轨迹点；超出时返回 `truncated` 标记。
- 城市足迹结果在后端缓存 5 分钟；请求带 `refresh=1` 时会重新汇总。
- 城市足迹同时缓存在浏览器本地 24 小时，进入页面时先显示缓存并在后台更新；顶部刷新会清除足迹本地缓存。
- 高德城市边界在后端和浏览器各缓存 7 天，返回前会抽稀边界点，减少手机端传输和绘制耗时。
- 后端的城市边界请求会合并同一城市的并发请求，避免重复消耗高德额度。
- 顶部刷新按钮会清空 `localStorage`（保留 `xtesla:cache:district:*`）、`sessionStorage`、Cache Storage 和已注册的 Service Worker，然后整页重载。
- 到访省市基于 TeslaMate 已解析的行程起终点地址统计，并从地址层级中提取地级城市；城市地图位置取该城市已解析地址坐标的平均值，没有地址的行程不会计入省市列表。
- 城市的到访次数按自然日合并：同一天内多段行程经过同一城市只计为一天。

## 安全边界

- 应用不再校验访问 Host；暴露到公网前必须依赖密码登录和网络层访问控制。
- 登录密码只保存在服务端环境变量中，前端不保存密码；会话使用 HttpOnly、SameSite=Lax 的 HMAC 签名 Cookie。
- 连续 5 次密码错误后，同一来源 IP 会被限制 10 分钟。
- 不要把端口直接暴露到公网。需要远程访问时应只通过 Tailscale 等受控网络。
- 数据库只暴露给 Docker 内部网络，`5432` 不映射到宿主机。
- 前端不包含数据库凭据，所有查询由 Go 后端完成。
- 默认运行镜像基于 `docker.1ms.run/library/alpine:latest`，不包含 Go 工具链和 Node.js，只包含静态二进制、前端文件、CA 证书和时区文件。
- 要启用真正的离线 PWA，需要 HTTPS；局域网 HTTP 阶段只提供响应式网页和主屏幕快捷方式。
