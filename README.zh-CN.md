# xtesla

[English](README.md) | 简体中文

TeslaMate 移动端只读看板。数据直接来自 TeslaMate 使用的 PostgreSQL，不经过 Grafana，也不会修改 TeslaMate 本体。页面无需登录，仅允许通过 localhost 或 Tailscale 网络访问。

## 产品截图

以下截图全部使用合成演示数据，车辆名称、VIN 后缀、行程、地址和统计均为虚构内容。地图底图来自 OpenStreetMap，仅用于视觉展示。

| 车辆 | 行程 |
| :---: | :---: |
| ![车辆页面](docs/screenshots/overview.png) | ![行程记录](docs/screenshots/drives.png) |
| **驾驶统计** | **城市足迹** |
| ![驾驶统计](docs/screenshots/stats.png) | ![城市足迹](docs/screenshots/footprints.png) |

## 部署架构

从零部署时包含两套 Compose 栈，共享同一个 PostgreSQL 和 Docker 网络：

```text
Tesla 车辆
    │
    ▼
TeslaMate ──────► PostgreSQL ◄────── xtesla
    │                 ▲
    ├──► Grafana      │
    └──► Mosquitto    │
                      │
           只读账号 teslamate_ro
```

默认端口：

| 服务 | 默认地址 | 说明 |
| --- | --- | --- |
| TeslaMate | `http://localhost:4000` | 初始化令牌和查看原始行程 |
| Grafana | `http://localhost:3000` | TeslaMate 仪表盘 |
| xtesla | `http://localhost:8088` | 手机端只读看板 |
| PostgreSQL | 不映射到宿主机 | 仅容器网络内访问 |

TeslaMate 和 Grafana 默认只绑定 `127.0.0.1`。xtesla 会拒绝局域网 IP 和公网域名的 Host，只允许 localhost、`*.ts.net` 和 Tailscale IP。

## 技术栈

- 后端：Go 1.25+、`net/http`、`pgx`
- 前端：Vue 3、Vite、TypeScript、ECharts、Leaflet
- 部署：Docker Compose；xtesla 支持完整 Docker 构建或宿主机预编译
- 默认端口：`8088`

## 功能

- 访问限制：仅允许 localhost、Tailscale MagicDNS（`*.ts.net`）和 Tailscale IP 地址
- 车辆当前状态：电量、续航、总里程、温度、胎压、位置、空调/电池预热/除霜/风扇状态、哨兵开启/关闭状态，以及基于车辆定位采样生成的近 7 天剩余续航曲线
- 车辆驻车 / 行驶 / 充电与在线 / 休眠 / 离线状态
- 行程、充电、哨兵页统一默认近 7 天，并支持今天、7 天、30 天和自定义日期区间筛选；三页使用同一套四指标统计卡片
- 行程记录每页加载 20 条，可继续加载；同时显示筛选范围内的行程数、里程、时长和活跃天数
- 行程列表按展示层合并相邻行程：间隔不超过 3 分钟，或间隔不超过 10 分钟且任一段距离小于 0.5km 或时长小于 3 分钟；原始行程入口保留
- 行程页固定展示地图，绘制当前筛选范围内的轨迹
- 最近行程直接跳转详情，起终点地址直接标注
- 行程详情：地图轨迹、行驶里程、实际损耗里程、实际消耗电量、平均能耗、速度与电量曲线
- 充电记录：展示筛选范围内的充电次数、快充/慢充分别累计的充电量、充电时长、活跃天数；列表包含充电量、时长、起止电量，详情包含功率与电量曲线、充电位置、平均功率、电网电量和费用
- 充电地图：按当前筛选范围汇总所有有位置的充电地点，标记内数字为充电次数，支持全屏查看；最多展示 200 个地点
- 底部导航收敛为车辆、行程、充电、统计四个一级入口；哨兵从车辆页进入，足迹从统计页页头进入
- 城市足迹地图：从统计页进入的手机端单屏视图，用绿色图层蒙版覆盖到访城市行政区域，并标记城市与到访天数
- 哨兵记录（从车辆页进入）：读取微信版 TeslaMate 的本机 SQLite `sentry_logs`，展示触发次数、活跃天数、涉及地点、最近触发时间、所选范围趋势和触发时间段列表；只读挂载，不上传地址
- 当前位置使用箭头标记，并按行驶方向自动旋转
- 顶部刷新按钮会清除浏览器页面缓存（城市边界缓存除外）并整页重载
- 驾驶日历：年度、月度、每日汇总在一屏展示，标记行驶、充电、驻车对应的续航增减里程；统计概览、月度卡片与每日明细展示耗电量（kWh）和平均能耗，选中日期后底部展示当天行程
- 日历当天有充电记录时可直接进入当天充电明细
- 手机端优先布局，支持添加到主屏幕

## 目录

```text
.
├── backend/                            Go API
├── frontend/                           Vue 移动端
├── db/readonly.sql                     只读数据库角色初始化
├── docs/screenshots/                   使用合成演示数据的产品截图
├── scripts/check-sensitive.sh          提交前敏感数据扫描
├── .githooks/pre-commit                启用后的 Git 提交检查
├── AGENTS.md                           项目与敏感数据规则
├── Dockerfile                          全量多阶段构建
├── Dockerfile.runtime                  预编译产物运行镜像
├── Dockerfile.runtime.dockerignore     预编译运行镜像的构建上下文规则
├── docker-compose.teslamate.yml        TeslaMate + PostgreSQL + Grafana + MQTT
├── docker-compose.build.yml            xtesla 的 Docker 内构建覆盖文件
├── docker-compose.yml                  使用宿主机预编译产物启动 xtesla
├── import/                             TeslaMate 手动导入目录，已被 Git 忽略
├── README.md                           英文文档
├── README.zh-CN.md                     简体中文文档
├── .env.example                        两套栈共用的环境变量示例
└── Makefile
```

三份 Compose 文件的作用：

- `docker-compose.teslamate.yml`：创建 TeslaMate、PostgreSQL、Grafana 和 Mosquitto，并创建 `teslamate_default` 网络。
- `docker-compose.yml`：基础文件，唯一持有 Compose 项目名和共享服务定义，使用宿主机预编译的 `frontend/dist` 和 `build/xtesla`。
- `docker-compose.build.yml`：覆盖文件，必须与基础文件合并使用，只覆盖镜像构建方式，在镜像内完成前端和 Go 构建，适合首次部署。

Docker 内构建必须同时指定两个文件，不要单独使用 `-f docker-compose.build.yml` 启动。

## 快速开始：从零部署 TeslaMate + xtesla

以下步骤适用于一台全新的 64 位 Linux 主机。已有 TeslaMate 的机器请直接看「已有 TeslaMate 的部署方式」。

### 1. 前置条件

- Docker Engine 和 Docker Compose v2
- 至少 2 GB 内存，建议 10 GB 以上可用磁盘
- 可以拉取 Docker Hub 镜像，并有外网访问 `tesla.com`
- `git`、`openssl`
- 可选：Node.js 18+、Go 1.25+，仅在使用宿主机预编译方式时需要
- 手机访问：安装 [Tailscale](https://tailscale.com/download)，并让手机与宿主机加入同一个 Tailnet；需要启用 MagicDNS 才能使用 `*.ts.net` 域名

检查版本：

```bash
docker version
docker compose version
openssl version
```

### 2. 获取项目并创建配置

```bash
git clone https://github.com/PureLo/xtesla.git
cd xtesla
mkdir -p import
cp .env.example .env
chmod 600 .env
```

生成几个互不相同的随机密码和加密密钥：

```bash
openssl rand -hex 32   # TeslaMate ENCRYPTION_KEY
openssl rand -hex 24   # PostgreSQL 管理员密码
openssl rand -hex 24   # 只读账号密码
openssl rand -hex 24   # Grafana 管理员密码
```

编辑 `.env`，至少替换下面所有占位值：

```dotenv
TESLAMATE_BIND_ADDR=127.0.0.1
TESLAMATE_PORT=4000
GRAFANA_PORT=3000
TESLAMATE_TZ=Asia/Shanghai
TESLAMATE_DB_USER=teslamate
TESLAMATE_DB_NAME=teslamate
TESLAMATE_DB_PASS=<PostgreSQL 管理员密码>
TESLAMATE_ENCRYPTION_KEY=<openssl rand -hex 32 的输出>
TESLAMATE_GRAFANA_PASSWORD=<Grafana 管理员密码>

WEB_PORT=8088
APP_TIMEZONE=Asia/Shanghai
DATABASE_HOST=database
DATABASE_PORT=5432
DATABASE_NAME=teslamate
DATABASE_USER=teslamate_ro
DATABASE_PASS=<只读账号密码>
```

注意：

- `TESLAMATE_DB_PASS` 是 TeslaMate 使用的数据库管理员密码。
- `DATABASE_PASS` 是 xtesla 使用的只读账号密码，两者应不同。
- `TESLAMATE_ENCRYPTION_KEY` 用于加密 Tesla API Token。首次启动后不要更换，否则已有 Token 无法解密。
- `TESLAMATE_TZ` 控制 TeslaMate 容器时区，`APP_TIMEZONE` 控制 xtesla 的统计日期边界；两者通常都设为 `Asia/Shanghai`。
- `.env` 已被 `.gitignore` 忽略，不要提交到仓库。
- 密码建议使用十六进制或字母数字组合；如果使用单引号、`$` 等特殊字符，需要额外注意 shell 转义。

### 3. 启动 TeslaMate

```bash
docker compose -f docker-compose.teslamate.yml up -d
docker compose -f docker-compose.teslamate.yml ps
docker compose -f docker-compose.teslamate.yml logs -f --tail=100 teslamate
```

本 Compose 默认使用 `postgres:18-trixie`，与当前部署结构保持一致，并挂载项目下的 `./import` 目录。等待 `teslamate-database-1` 变为 healthy、TeslaMate 完成数据库迁移后，访问：

```text
http://localhost:4000
http://localhost:3000
```

如果主机是远程服务器，可以在本地电脑建立 SSH 隧道后再打开页面：

```bash
ssh -L 4000:127.0.0.1:4000 -L 3000:127.0.0.1:3000 user@your-server
```

TeslaMate 默认不会自动生成 Tesla Token，需要先使用官方推荐工具生成：

- [Tesla Auth（macOS/Linux/Windows）](https://github.com/adriankumpf/tesla_auth/releases/latest)
- [Auth app for Tesla（iOS/macOS）](https://apps.apple.com/us/app/auth-app-for-tesla/id1552058613)
- [TeslaMate 官方 Token 文档](https://docs.teslamate.org/docs/installation/tokens)

打开 `http://localhost:4000`，在登录页填入 access token 和 refresh token。随后：

1. 打开 `http://localhost:3000`，使用账号 `admin` 和 `.env` 中的 `TESLAMATE_GRAFANA_PASSWORD` 登录。
2. 在 TeslaMate 的「Settings → URLs」中设置 Web App 和 Dashboards 地址。
3. 如果只在本机使用，可分别填写 `http://localhost:4000` 和 `http://localhost:3000`。

### 4. 创建 xtesla 只读数据库账号

等 TeslaMate 完成初始化、数据库表已经创建后执行：

```bash
docker compose -f docker-compose.teslamate.yml exec -T database \
  psql -U teslamate -d teslamate \
  -v ro_password='<与 DATABASE_PASS 相同的只读密码>' \
  < db/readonly.sql
```

脚本会创建 `teslamate_ro`，授予以下表的 `SELECT` 权限，不会授予写权限：

- `cars`
- `car_settings`
- `positions`
- `drives`
- `states`
- `charging_processes`
- `charges`
- `addresses`
- `geofences`

如果修改了 `TESLAMATE_DB_USER` 或 `TESLAMATE_DB_NAME`，需要同步调整上面的 `psql -U` 和 `-d` 参数，以及 `db/readonly.sql` 中固定的数据库名。

如果脚本提示表不存在，说明 TeslaMate 还没有完成初始化。等待 TeslaMate 页面可以正常打开后重新执行。

### 5. 启动 xtesla

二选一。

#### 方式 A：完全使用 Docker 构建（推荐首次部署）

宿主机不需要安装 Go 和 Node.js：

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
docker compose -f docker-compose.yml -f docker-compose.build.yml ps
docker compose -f docker-compose.yml -f docker-compose.build.yml logs -f --tail=100
```

首次构建需要拉取 `golang:alpine` 并安装 Node.js，耗时较长。如果 Docker Hub 或 npm / Go 依赖下载超时，可在 `.env` 中取消对应注释：

```dotenv
GO_IMAGE=docker.1ms.run/library/golang:alpine
NPM_REGISTRY=https://registry.npmmirror.com
GOPROXY=https://goproxy.cn,direct
```

然后重新执行构建命令。这三个参数只影响 Docker 构建，不会进入最终的 xtesla 运行镜像。

#### 方式 B：宿主机预编译（适合反复开发）

需要 Node.js 18+ 和 Go 1.25+：

```bash
make up
```

`make up` 会先执行前端构建和 Go 编译，再使用 `Dockerfile.runtime` 打包 Alpine 运行镜像。

### 6. 访问 xtesla

允许的访问地址：

```text
http://localhost:8088
http://127.0.0.1:8088
http://<tailscale-ip>:8088
https://<hostname>.<tailnet>.ts.net
```

直接使用宿主机局域网 IP 访问会返回 `403 Forbidden`。Tailscale Serve 会将 HTTPS 请求转发到本机 HTTP 端口：

```bash
tailscale serve --bg http://localhost:8088
```

手机加入同一个 Tailnet 后，可打开：

```text
https://<hostname>.<tailnet>.ts.net
```

具体参数以本机 Tailscale 版本为准。若页面打不开，先检查：

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml ps
curl http://localhost:8088/api/health
```

### 7. 可选：配置高德地图

在 `.env` 中填写：

```dotenv
VITE_AMAP_KEY=<Web 端 JS API Key>
VITE_AMAP_SECURITY_CODE=<Web 端安全密钥>
AMAP_WEB_SERVICE_KEY=<Web 服务 Key>
```

修改高德 Key 后必须重新构建前端：

```bash
# Docker 内构建方式
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build

# 宿主机预编译方式
make up
```

详细申请步骤见「配置高德地图」。

## 已有 TeslaMate 的部署方式

如果机器上已经有 TeslaMate：

1. 不要再次启动 `docker-compose.teslamate.yml`，避免端口和数据库冲突。
2. 确认网络名是 `teslamate_default`：

   ```bash
   docker network ls | grep teslamate_default
   ```

3. 在 `.env` 中填写现有数据库连接信息和新的只读账号密码。
4. 在现有数据库容器中执行只读账号脚本：

   ```bash
   docker exec -i teslamate-database-1 \
     psql -U teslamate -d teslamate \
     -v ro_password='<与 DATABASE_PASS 相同的只读密码>' \
     < db/readonly.sql
   ```

5. （可选）如需哨兵页面，在 `.env` 中填写微信版 TeslaMate 的 `config` 目录：

   ```dotenv
   WEMATE_DATA_DIR=/path/to/wechat-teslamate/config
   ```

   该目录会以只读方式挂载到容器的 `/wemate`，只读取 `data.db` 中的 `sentry_logs`，不会修改或上传数据。

6. 使用 `make up`、`make up-build` 或 `docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build` 启动 xtesla。

如果现有 TeslaMate 的 Compose 项目名不是 `teslamate`，网络名也会不同。只需修改 `docker-compose.yml` 末尾的 `external: true` 网络名，build 覆盖文件会继承该配置。

## 常用运维

查看状态和日志：

```bash
docker compose -f docker-compose.teslamate.yml ps
docker compose -f docker-compose.yml -f docker-compose.build.yml ps
docker compose -f docker-compose.teslamate.yml logs -f --tail=100
docker compose -f docker-compose.yml -f docker-compose.build.yml logs -f --tail=100
```

更新 TeslaMate 前先阅读官方升级说明：

```bash
docker compose -f docker-compose.teslamate.yml pull
docker compose -f docker-compose.teslamate.yml up -d
```

更新 xtesla：

```bash
git pull

# Docker 内构建方式
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build

# 宿主机预编译方式
make up
```

如果从仍使用旧 `mobile-web` service 名的版本升级，先清理一次孤儿容器再启动：

```bash
docker compose -f docker-compose.yml down --remove-orphans
```

停止服务：

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml down
docker compose -f docker-compose.teslamate.yml down
```

`down` 不会删除数据库卷。不要随意执行 `docker compose down -v`，否则会删除 PostgreSQL、Grafana 和 TeslaMate 的持久化数据。

## 常见问题

- 页面返回 `403 Forbidden`：不要使用宿主机局域网 IP；改用 `localhost`、Tailscale IP 或 `*.ts.net` 域名。
- 启动时报 `DATABASE_PASS is required`：`.env` 不存在，或 `DATABASE_PASS` 为空。xtesla 只读取 `.env` 中的白名单变量，不会继承 TeslaMate 管理员密码。
- xtesla 健康检查失败：确认 `teslamate_default` 网络存在、数据库容器健康，并且 `db/readonly.sql` 已执行。
- 端口被占用：修改 `.env` 中的 `TESLAMATE_PORT`、`GRAFANA_PORT` 或 `WEB_PORT` 后重新启动。
- Docker 构建下载依赖超时：在 `.env` 中启用 `GO_IMAGE`、`NPM_REGISTRY` 和 `GOPROXY` 镜像配置。
- 高德地图未显示：确认创建的是「Web 端（JS API）」Key，填写了安全密钥，并把域名加入白名单；修改后需要重新构建前端。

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
DATABASE_PASS=<只读密码> \
WEB_DIST=../frontend/dist \
go run ./cmd/server
```

开发时可使用 `http://localhost:5173`、`http://127.0.0.1:5173` 或 `http://localhost:8080`。

由于 PostgreSQL 没有把 `5432` 映射到宿主机，本地后端开发可暂时使用数据库容器网络 IP，或先在 `teslamate_default` 网络中运行后端容器。

## 校验

```bash
make test
make build
docker compose -f docker-compose.teslamate.yml config --quiet
docker compose -f docker-compose.yml -f docker-compose.build.yml config --quiet
docker compose -f docker-compose.yml config --quiet
```

所有 Compose 命令都需要先存在 `.env`。TeslaMate Compose 要求填写 `TESLAMATE_DB_PASS`、`TESLAMATE_ENCRYPTION_KEY` 和 `TESLAMATE_GRAFANA_PASSWORD`；xtesla Compose 配置要求填写 `DATABASE_PASS`。`--quiet` 只校验配置，不把包含密码的渲染结果打印到终端。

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
# Docker 内构建方式
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build

# 宿主机预编译方式
make up
```

高德 Key 在 Vite 构建时写入前端，不是容器运行时变量，因此修改后必须重新构建。刷新页面后，地图左上角应显示「高德地图」。

如果 Key 设置了域名白名单，需要加入 `localhost` 和你的 Tailscale 域名；仅本机调试也可以暂时移除白名单。出现 `INVALID_USER_DOMAIN` 时，优先检查该项。安全密钥会进入前端构建产物，不建议把当前明文注入方案直接用于公开互联网部署。

Docker 构建时可能提示 `VITE_AMAP_KEY` 出现在 `ARG` / `ENV` 中。这是 Vite 在构建期注入地图配置的预期行为；高德安全密钥会保留在静态前端产物里，请勿把 `.env` 或构建产物提交到公开仓库。

### 配置高德地址反查

地图使用的「Web 端（JS API）」Key 不能调用逆地理编码服务，需要在高德控制台额外创建一个「Web 服务」Key：

1. 进入「应用管理」，在同一应用中点击「添加 Key」。
2. 「服务平台」选择「Web 服务」。
3. 在 `.env` 中填写：

```dotenv
AMAP_WEB_SERVICE_KEY=你的Web服务Key
```

4. 重新启动 xtesla：

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d

# 或宿主机预编译方式
make up
```

后端通过 `/api/geocode/reverse` 代理请求，Key 不会进入前端构建产物。后端和前端都按坐标在内存中缓存地址，TTL 为 24 小时；服务或浏览器页面重启后缓存清空。未配置 Key、额度不足或请求失败时自动显示经纬度。

## API

```text
GET  /api/health
GET  /api/vehicles
GET  /api/vehicles/{id}/status
GET  /api/vehicles/{id}/activity?hours=24
GET  /api/vehicles/{id}/battery-range?start=2026-12-04&end=2026-12-10&limit=240
GET  /api/vehicles/{id}/drives?limit=20&offset=0
GET  /api/vehicles/{id}/stats?months=6
GET  /api/vehicles/{id}/calendar?year=2026&month=12
GET  /api/vehicles/{id}/tracks?start=2026-12-01&end=2026-12-03
GET  /api/vehicles/{id}/footprints
GET  /api/vehicles/{id}/sentry?days=7&limit=30&offset=0
GET  /api/vehicles/{id}/sentry?start=2026-12-05&end=2026-12-06&limit=30&offset=0
GET  /api/vehicles/{id}/charges?limit=20&offset=0&start=2026-12-01&end=2026-12-31
GET  /api/vehicles/{id}/charges/map?start=2026-12-01&end=2026-12-31
GET  /api/drives/{id}
GET  /api/charges/{id}
GET  /api/geocode/reverse?lat=<latitude>&lng=<longitude>
GET  /api/geocode/district?name=成都市
```

所有接口均无需登录。

## 数据说明

- TeslaMate 数据库中的时间按 UTC 存储，API 输出 RFC3339 UTC 时间，浏览器按手机本地时区显示。
- 车辆休眠时 TeslaMate 不会持续上报，页面展示「最后更新」并标记数据是否过期。
- 现有数据库没有车门、车窗、锁车、充电枪连接和维护模式状态；这些字段需要后续接入 Tesla Fleet API 或 Telemetry。
- 当前驻车/行驶/充电状态来自未结束的 `drives` 与 `charging_processes` 记录，在线状态来自 `states`；空调与哨兵状态优先读取 TeslaMate MQTT retained 主题，电池预热、除霜和风扇来自最新一条 `positions`。车辆离线时不再展示陈旧的空调/风扇状态，风扇仅在空调开启时展示。未在充电时页面只显示“未充电”，不会推断为“未插枪”，因为数据库没有充电枪连接字段。
- 车辆页的近 24 小时状态条按时间顺序合并 `drives` 与 `charging_processes` 区间，重叠部分不会重复计时，未被行程或充电占用的时间归为驻车；接口支持 `hours=1..72`，默认 24 小时。
- TeslaMate 的地址来自其反向地理编码结果，存储在 `addresses` 表。
- 应用不会修改或删除 TeslaMate 的行程记录；只在行程列表和当天行程中折叠展示相邻行程，日历与汇总统计仍基于原始 `drives` 记录。
- 行程合并规则：相邻行程间隔不超过 3 分钟，或间隔不超过 10 分钟且任一段距离 `<0.5km` 或时长 `<3min`；合并卡片打开完整合并详情，卡片和详情中都保留每段原始行程入口。
- 行程起终点缺失地址时，前端会请求后端的高德反向地理编码：列表优先显示简短的 AOI 地名，没有 AOI 时自动去掉省、市、区县和街道前缀；完整地址保留在悬停提示中。未配置 `AMAP_WEB_SERVICE_KEY` 或反查失败时显示经纬度。
- 车辆页的续航曲线来自 TeslaMate 的 `positions` 表，与充电会话无关：曲线只展示实际剩余续航，续航优先使用额定续航，缺失时回退理想续航；所选范围最多抽稀为 600 个点。车辆页默认展示近 7 天，悬浮提示显示实际剩余续航 km。
- 充电记录来自 TeslaMate 的 `charging_processes` 和 `charges` 表，会话汇总来自 `charging_processes`。单次详情最多返回约 360 个 `charges` 简化采样点。
- 充电地点优先使用 `charging_processes.address_id` 对应的地址；缺少地址时使用充电开始位置的经纬度，并可按行程相同的反查逻辑补全。
- 充电地图按地址加约 110 米坐标网格聚合，按充电次数从多到少排序；只统计存在经纬度的充电记录，最多返回 200 个地点。
- 配置 `VITE_AMAP_KEY` 和 `VITE_AMAP_SECURITY_CODE` 后使用高德地图 Web JS API，地图坐标会从 WGS84 转换为 GCJ-02；未配置或高德加载失败时自动回退 OpenStreetMap。
- OSM 瓦片地址可通过 `VITE_MAP_TILE_URL` 替换。
- 单次行程最多返回约 400 个抽稀轨迹点，避免手机加载数万条定位记录。
- 行程能耗指标按单段行程计算：实际损耗里程取起终点理想续航差（缺失时回退额定续航，最低为 0）；实际消耗电量按 `positions.power` 对时间积分，单段采样间隔最多按 120 秒计；平均能耗为消耗电量除以行驶里程，单位为 kWh/100km。
- 统计页能耗沿用续航损耗口径：每公里电池能量优先取有效充电记录的 `charge_energy_added / 续航增加`，缺少有效充电记录时回退 `cars.efficiency`；平均能耗为累计耗电量除以行驶里程，单位为 kWh/100km。
- 行程页与充电页均在统计卡下方提供“列表 / 地图”切换，默认列表模式；行程页切到地图模式时才按当前筛选范围加载轨迹，切换筛选时会丢弃旧的轨迹摘要。
- 轨迹范围接口最多取最近 80 段行程，每段最多约 64 个抽稀轨迹点；超出时返回 `truncated` 标记。
- 城市足迹结果在后端缓存 5 分钟；请求带 `refresh=1` 时会重新汇总。
- 城市足迹同时缓存在浏览器本地 24 小时，进入页面时先显示缓存并在后台更新；顶部刷新会清除足迹本地缓存。
- 高德城市边界在后端和浏览器各缓存 7 天，返回前会抽稀边界点，减少手机端传输和绘制耗时。
- 后端的城市边界请求会合并同一城市的并发请求，避免重复消耗高德额度。
- 顶部刷新按钮会清空 `localStorage`（保留 `xtesla:cache:district:*`）、`sessionStorage`、Cache Storage 和已注册的 Service Worker，然后整页重载。
- 到访省市基于行程起终点统计：有 TeslaMate 地址时从地址层级提取地级城市，没有地址时由后端按端点坐标走高德反查；城市地图位置取该城市端点坐标的平均值。
- 城市的到访次数按自然日合并：同一天内多段行程经过同一城市只计为一天。
- 哨兵记录来自微信版 TeslaMate 的本地 SQLite `sentry_logs`，不是 TeslaMate PostgreSQL。后端只读复制该库到 `/tmp` 后查询，按 30 分钟间隔和相同地址合并为时间段；不调用外部地图或地理编码服务，不记录地址日志。

## 安全边界

- 敏感数据规则定义在 `AGENTS.md`，适用于每次对话和每次提交。提交前运行 `./scripts/check-sensitive.sh`；首次使用可执行 `git config core.hooksPath .githooks` 启用仓库自带的提交检查。
- xtesla 没有内置登录鉴权，任何能通过允许 Host 访问端口的人都可以读取车辆数据。
- xtesla 会拒绝 Host 不是 localhost、`*.ts.net` 或 Tailscale IP 的请求；该过滤不能替代防火墙或 Tailscale ACL。
- TeslaMate 和 Grafana 默认只绑定 `127.0.0.1`，且没有 xtesla 的 Host 过滤。不要把 `4000`、`3000`、`8088` 直接暴露到公网。
- 远程访问应通过 Tailscale、VPN 或受控反向代理，并配置防火墙和 Tailscale ACL。
- 数据库只暴露给 Docker 内部网络，`5432` 不映射到宿主机。
- xtesla 容器只接收只读数据库账号、数据库名和可选的高德 Web 服务 Key，不接收 `TESLAMATE_DB_PASS`、TeslaMate 加密密钥或 Grafana 管理员密码。
- 前端不包含数据库凭据；所有查询由 Go 后端完成。
- `.env` 包含数据库密码、TeslaMate 加密密钥和 Grafana 密码，已被 `.gitignore` 忽略，不要提交。
- 宿主机预编译方式的运行镜像基于 `docker.1ms.run/library/alpine:latest`，不包含 Go 工具链和 Node.js，只包含静态二进制、前端文件、CA 证书和时区文件。
- Docker 内构建最终使用 `scratch`，进一步减少运行镜像体积和攻击面。
- 要启用真正的离线 PWA，需要 HTTPS；未配置可信 HTTPS 时只提供响应式网页和主屏幕快捷方式。
