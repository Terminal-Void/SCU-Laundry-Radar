as you can see 这是一个纯vibe项目

不过我会根据自己的使用体验和想法反馈调节设计和架构的，也许。

# 川大洗衣雷达

面向学生的免登录洗衣房查询网页。Go 提供静态页面、只读接口和定时采样，Vue 3 + TypeScript 实现交互，SQLite 保存校园目录、实时快照和分类型历史。一个进程即可运行。

**川大三个校区，51 个楼栋或公寓分区，105 个可选区域，57 个海乐生活点位。** 2026-12-12 依据海乐附近洗衣房目录核对，首轮 57 个点位均返回状态。其余范围不代表学校全部宿舍，也不保证设备现场可用。未发布到公网。

| 校区 | 楼栋或分区 | 目录范围                                                                                                   |
| ---- | ---------: | ---------------------------------------------------------------------------------------------------------- |
| 江安 |         27 | 西园 1 至 22 舍，东园 1、2、3、6、7 舍                                                                     |
| 望江 |          8 | 北园 3 舍、8 舍 1 单元，东园 2、6、9 舍，竹林公寓，东区与西区留学生公寓                                    |
| 华西 |         16 | 东园 1 至 13 舍，西园 3 舍，留学生公寓 A、C 区；东园 6 舍开水间、9 舍各楼层、西园 3 舍女生专用点位分别展示 |

江安东园 5 个点位按园区位置及与西园 18 至 22 舍相同的运营商门店归类。11 栋有多个区域，例如华西东园 5 舍按 3 至 26 楼分组，东园 2 舍按 4 个单元分组。海乐适配器优先使用标准编号名称中的明确楼层，再参考楼层字段。东园 8 舍有一条非标准名称与楼层字段冲突，单列为“位置待确认”。整栋统计包含专用设备，选机仍需看现场标识。

## Docker 和 Podman 部署

[Dockerfile](Dockerfile) 在构建阶段编译网页和 Go 服务，运行时只需一个容器。宿主机无需安装 Go、Node.js 或数据库。以下命令均在项目根目录执行，任选一种启动方式。**同一套真实点位只运行一个采样实例**；已有本地实例时，先停止它，或使用下方的独立演示环境。

```sh
docker compose up -d --build
docker compose ps
docker compose logs -f laundry
```

Podman 已安装 Compose 提供程序时，使用 `podman compose up -d --build`。也可以直接运行镜像，使用镜像内的学校配置：

```sh
podman build -t localhost/laundry:local .
podman run -d --name laundry --restart=unless-stopped \
  -p 127.0.0.1:8093:8080 -v laundry-data:/app/data \
  localhost/laundry:local -sample-interval 10m
```

访问 [http://127.0.0.1:8093](http://127.0.0.1:8093)，存活检查为 [http://127.0.0.1:8093/healthz](http://127.0.0.1:8093/healthz)，不会触发采样。默认只允许本机访问。Compose 支持通过环境变量或项目根目录 `.env` 调整以下设置：

| 变量                        | 默认值                | 说明                                                                                                         |
| --------------------------- | --------------------- | ------------------------------------------------------------------------------------------------------------ |
| `LAUNDRY_BIND`            | `127.0.0.1`         | 宿主机监听地址；局域网可指定本机内网地址，对外服务建议使用 HTTPS 反向代理                                    |
| `LAUNDRY_PORT`            | `8093`              | 宿主机端口，容器内固定为 `8080`                                                                            |
| `LAUNDRY_SAMPLE_INTERVAL` | `10m`               | 每栋采样周期，允许 `5m` 至 `1h`，`0` 仅关闭定时采样，页面访问仍会按需刷新                              |
| `LAUNDRY_SCHOOLS`         | `./configs/schools` | 只读挂载的学校目录，需允许容器用户 `10001:10001` 读取。更改 YAML 后执行 `docker compose restart laundry` |

### Go 依赖下载超时

如果基础镜像已拉取成功，但 `RUN go mod download` 在连接 `proxy.golang.org:443` 时超时，可以只为本次构建指定国内 Go 模块代理：

```sh
LAUNDRY_GOPROXY='https://goproxy.cn|https://mirrors.aliyun.com/goproxy/' docker compose up -d --build
```

长期使用可在项目根目录 `.env` 中设置 `LAUNDRY_GOPROXY=https://goproxy.cn|https://mirrors.aliyun.com/goproxy/`。默认值为 `https://proxy.golang.org,direct`。按 [Go 模块代理规则](https://go.dev/ref/mod#environment-variables)，`|` 在超时等错误后也会尝试下一个代理，`,` 只在 HTTP 404 或 410 时回退。在命令行中用引号包住含 `|` 的值。

直接使用 Docker 或 Podman 构建时，使用 `--build-arg GOPROXY=https://goproxy.cn`。该参数只影响 Go 构建阶段，不改变基础镜像、前端依赖来源或运行时网络，也不关闭依赖校验。

### 独立试运行

使用模拟点位和单独的数据卷，不访问海乐：

```sh
LAUNDRY_SCHOOLS=./configs/demo LAUNDRY_PORT=18083 docker compose -p laundry-demo up -d --build
docker compose -p laundry-demo down
```

### 持久化和升级

Compose 将整个 `/app/data` 目录挂载为命名卷，包含 SQLite 的 `radar.db` 及其日志文件。更新代码或环境变量后重新运行 `docker compose up -d --build`。保持相同的项目名，`docker compose down` 保留数据卷，**不要加 `-v`**。直接运行 Podman 和使用 Compose 默认使用不同的卷，切换方式不会自动迁移历史。

已有本机 `data/trends.db` 时，先停止原采集服务，再在**首次启动**正式 Compose 项目前导入。以下命令需要宿主机的 SQLite 命令行工具，目标卷应为空，`cp -n` 不覆盖已有数据库：

```sh
sqlite3 data/trends.db '.backup data/laundry-import.db'
docker compose build
docker compose run --rm --no-deps --entrypoint cp -v "$PWD/data/laundry-import.db:/import.db:ro" laundry -n /import.db /app/data/radar.db
docker compose up -d
```

备份容器数据时，先执行 `docker compose stop laundry`，再用 `docker compose cp laundry:/app/data ./laundry-backup` 将整个目录备份到新的本地路径，最后执行 `docker compose start laundry`。不要直接复制运行中数据库的单个主文件。

## 本地开发

本地开发使用 Go 1.26+、Node.js 24、pnpm 12 和 Make。首次使用在仓库根目录执行：

```sh
make setup
make run
```

默认访问 [http://127.0.0.1:8080](http://127.0.0.1:8080)。启动时自动创建 `data/radar.db`、执行迁移并导入目录，随即开始错峰采样。按 Ctrl+C 停止。为延续当前本地趋势实例的历史，停止该实例后使用 `./bin/laundry -addr 127.0.0.1:8091 -db data/trends.db`。同一套点位只运行一个采样进程。

- `make demo`：在默认端口运行独立演示版，使用 `configs/demo/` 和内存数据库，不访问海乐。`-demo-history` 生成约 28 天的模拟历史，仅允许纯 `mock` 点位及 `-db :memory:`。可用 `./bin/laundry -addr 127.0.0.1:8092 -schools configs/demo -db :memory: -demo-history` 单独预览。
- `make dev-api` 和 `make dev-web`：分别在两个终端运行，默认使用 8080 和 5173 端口，Vite 代理 `/api`。运行前请停止占用 8080 的本项目实例。
- `make build`：输出 `bin/laundry` 和 `web/dist/`。运行时还需 `configs/schools/`，无需 Node.js。用 `./bin/laundry -h` 查看监听地址、数据库文件、静态目录和配置目录参数。
- `make test`：前端类型检查和构建、`go vet`、Go 竞态检测及 Playwright 浏览器测试。默认使用本机 Google Chrome，浏览器测试在 18081 端口使用独立的内存数据库，需保留演示配置。没有 Chrome 时可执行 `pnpm --dir web exec playwright install chromium` 后运行 `BROWSER_CHANNEL=chromium make test`。Go 竞态检测需要可用的 C 编译器。

## 首版范围

1. 校区、楼栋选择。多区域楼栋默认显示整栋，可选择一个或多个区域，选择框预览各区域当前类型的空闲数。只有一个区域时不显示选择框。顶部统计跟随范围和设备类型，开启只看空闲不会改变统计口径。
2. 设备详情展示运行状态、下一轮预约信息和预计结束时间。倒计时归零只表示等待确认，不推断空闲。
3. 浏览器本地保存收藏、上次选择的楼栋和每栋的查看范围。打开收藏会单独查看对应区域。不采集学号、姓名或账号凭据。提供网页应用清单与图标，不提供离线设备状态。
4. 共享采集、手动更新、过期与失败提示。故障、离线、未知、过期和已预约设备不计入空闲。
5. “空闲趋势”与实时视图共用范围和设备类型，展示最近 24 个自然小时、往日同时段有空机的概率和每周热力图。单机仅展示实时状态，不跟踪长期使用记录。

## 目录

```text
cmd/laundry/                入口、参数、运营商注册与退出处理
configs/schools/            实际点位，一校一份 YAML，当前为 scu.yaml
configs/demo/               独立的演示与测试配置
internal/config/            配置读取、标识与绑定冲突校验
internal/domain/            与运营商无关的设备观测和状态
internal/provider/mock/     模拟点位
internal/provider/haile/    海乐只读客户端、分类分页、字段转换和离线测试
internal/collector/         Provider 接口、按需采集、错峰调度、并发合并及失败退避
internal/history/           独立于数据库和运营商的时段聚合与统计
internal/store/             目录同步、快照事务、历史写入与查询
internal/store/migrations/  内嵌的 SQLite 迁移脚本
internal/api/               只读 HTTP 路由和静态文件服务
web/src/                    Vue 页面、数据请求和样式
web/src/scope.ts            按学校和楼栋恢复范围、筛选快照、判断数据完整性
web/src/ScopePicker.vue     查看范围选择和各区域空闲情况预览
web/src/trends/             历史请求、小时图、时段对比和周热力图
web/tests/                  桌面和手机视口端到端测试
```

## 数据库

完整约束见 [001_initial.sql](internal/store/migrations/001_initial.sql)、[002_history.sql](internal/store/migrations/002_history.sql) 和 [003_areas.sql](internal/store/migrations/003_areas.sql)。`PRAGMA user_version` 记录数据库版本，旧库启动时自动迁移。目录由配置管理，设备状态由采集器管理；配置不在线编辑。

| 表                  | 用途                                     | 标识与约束                                                                           |
| ------------------- | ---------------------------------------- | ------------------------------------------------------------------------------------ |
| `schools`         | 学校                                     | `id` 全局唯一                                                                      |
| `campuses`        | 校区                                     | `(school, id)`                                                                     |
| `buildings`       | 楼栋                                     | `(school, id)`，归属一个校区                                                       |
| `rooms`           | 最小可选区域，例如楼层、单元、公共洗衣房 | `(school, id)`，归属楼栋，按配置顺序排列                                           |
| `sources`         | 采集点位、成功时间和上次失败标志         | `(school, provider, point)` 唯一                                                   |
| `room_sources`    | 区域和点位的多对多绑定及运营商显示名称   | `(source, selector)` 唯一；空选择器代表整个点位                                    |
| `machines`        | 设备名称、类型、分组                     | `(source, external_id)` 唯一，内部整数 ID 用于前端                                 |
| `machine_states`  | 最新运行状态、预约状态、预计结束时间     | `machine` 为主键及外键，一台设备一条                                               |
| `history_samples` | 实际采样时间、分区分类空闲数、总数       | `(school, building, slot, room, kind)`；同一个采样窗口只写入一次，查询时按范围合并 |

每次启动在事务内重新同步校园目录，保留仍绑定点位的快照，删除已解绑点位及其设备。**配置目录要包含该实例的所有学校**。历史不跟随目录级联删除，已移除的楼栋不可查询；学校和楼栋 ID 不应复用于其他地点。变更绑定前建议先备份。单实例使用 SQLite，不应由多个采集进程共用同一文件。

## 采集与查询

后台不依赖页面访问。`-sample-interval 10m` 为默认值，允许 5 分钟至 1 小时，设为 `0` 时仅保留按需刷新和历史查询。51 栋约每 11.8 秒开始一栋，依次采集，耗时过长会使周期延长。每点位分三类查询，通常每轮 171 次上游请求，另有按需查询。关闭页面不影响采样；电脑休眠、关机、进程停止或断网期间不补造数据。长期使用应运行在常在线主机，并持久化数据库目录。

浏览器在前台时每 30 秒查询当前楼栋，切回前台也会更新；趋势页每分钟重读本地历史。同一进程内，每个点位成功更新后 60 秒内共用一份快照，手动刷新也不能绕过缓存。并发请求合并。采集失败后按 1、2、4、8、10 分钟退避。失败或距成功采集满 90 秒即标记过期。一个点位的设备与状态在同一事务内替换，空快照、重复设备 ID、分组缺失或单类请求异常不会覆盖旧快照。

只有定时器写入历史，访问和手动刷新不会增加权重。数据缺失、过期或有未知运行状态时跳过受影响的区域。故障和离线设备计入总数但不可用。统计只看滚动 28 天，启动和每天清理过期记录。以北京时间分小时，未采样显示空缺，不能解读为零空闲。

查询先核对同一采样时刻是否覆盖所选的每个区域，再按设备类型合计台数。例如 17 楼正常、18 楼采集失败时，保留 17 楼样本，但两层合计和整栋统计均跳过该时刻。18 楼没有烘干机但正常返回洗衣机时，可照常合计两层的烘干机。版本 2 的整栋记录迁移为 `room=''`，只参与整栋查询；不会分摊到楼层。分区趋势从升级后首次有效采样开始。

- `recent`：当前小时和之前 23 个自然小时，按有效采样计算平均空闲台数。
- `week`：周一至周日、每天 0 至 23 时，每格为该时段各次 `空闲台数 / 总台数` 的平均值，附样本量和天数。
- `outlook`：当前及随后 3 个小时，按往日相同钟点汇总，不含今天，不限定星期。至少覆盖 3 个不同日期，才给出 `有至少 1 台空闲的次数 / 有效采样次数`，否则 `chance` 为 `null`。这是历史频率，既不是到场保证，也不区分节假日。

2026-12-12 通过海乐附近洗衣房目录实际核对：`20585` 对应“西园1舍”，地址为“四川省成都市双流区四川大学江安校区川大路二段二号”。实测未分类查询有 40 条记录，含投放器和同名设备，不能直接统计。服务仅取 `00`、`01`、`02` 三类，按请求类别解释缺失 `categoryCode` 的记录。该次读取分别得到 19 台洗衣机、1 台洗鞋机（21 号）、1 台烘干机（12 号），全部 `floorCode=1`。设备数不写死。页面只显示内部编号、名称、类型、状态和时间，不返回海乐原始记录。

| GET 接口                                                                                                          | 内容                                                                                                             |
| ----------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `/healthz`                                                                                                      | 进程存活，不代表上游数据正常                                                                                     |
| `/api/v1/schools`                                                                                               | 学校、校区、楼栋、洗衣房目录、`demo` 标志和可选来源名称，不公开点位绑定                                        |
| `/api/v1/schools/scu/buildings/ja-xiyuan-1/rooms`                                                               | 西园 1 舍快照；学校和楼栋用目录内的 ID 替换，不存在返回 404                                                      |
| `/api/v1/schools/scu/buildings/ja-xiyuan-1/history?kind=washer`                                                 | 只读本地历史。`kind` 可为 `all`（默认）、`washer`、`dryer`、`shoe_washer`、`other`，非法类型返回 400 |
| `/api/v1/schools/scu/buildings/hx-dongyuan-5/history?kind=washer&room=hx-dongyuan-5-f17&room=hx-dongyuan-5-f18` | 17、18 楼洗衣机合并趋势。省略 `room` 为整栋，重复 ID、空 ID 和非本楼区域返回 400                               |

实时接口始终返回整栋快照，页面切换区域不触发新的上游查询。`operator` 是设备的运营商显示名称。`serverTime`、`observedAt`、`estimatedEnd` 使用 Unix 秒，`maxAge` 是有效秒数。`incomplete` 表示该区域部分数据缺失或超时。外部客户端应同时检查 `stale` 和观测时间，不能直接按 `operation=idle` 计数。时间显示按北京时间处理。

## 新学校和新运营商

新增学校时在 `configs/schools/` 下增加一个 YAML 文件，结构见 [scu.yaml](configs/schools/scu.yaml)。区域（`Room`）定义设备在哪里，绑定（`Binding`）定义设备来自哪个点位的哪个分组，查看范围（`Scope`）是学生在同一楼栋内自选的一组区域，不表示通行权限。区域 ID 用于收藏、查询和历史关联，不应改作其他地点。

下面是楼栋配置示例，`example_a`、`example_b` 为假设已注册的适配器，并非当前的真实数据源。两层共用甲的一个点位，17 楼同时有乙的设备；即使机号相同也分别展示。

```yaml
rooms:
  - id: block-f17
    name: 17 楼
    sources:
      - {provider: example_a, operator: 甲, point: "101", group: "17"}
      - {provider: example_b, operator: 乙, point: "101"}
  - id: block-f18
    name: 18 楼
    sources:
      - {provider: example_a, operator: 甲, point: "101", group: "18"}
```

`operator` 可选，默认使用适配器的显示名称。`group` 按适配器输出的字符串精确匹配，数字楼层也需要引号。一个点位可按不同分组分给多个区域，不能重复绑定同一分组，也不能与整点绑定混用。同楼同点位每轮只采集一次。

新增运营商需要实现 [collector.Provider](internal/collector/collector.go) 的 `Fetch(ctx, point)`，返回完整点位的 `[]domain.Observation`，并在 [main.go](cmd/laundry/main.go) 注册。所有分页须成功且完整才可发布；缺字段使用未知状态，不能用猜测填充空闲。未注册的运营商会导致启动失败，不会回退到模拟数据。

海乐映射参考 [jsnu-laundry-radar 的数据结构](https://github.com/xm2284/jsnu-laundry-radar/blob/4e0b3e603f2b00f60d57cf66511adbf04623b407/app/src/main/java/com/jsnu/laundry/data/api/Dto.kt) 和 [状态判断](https://github.com/xm2284/jsnu-laundry-radar/blob/4e0b3e603f2b00f60d57cf66511adbf04623b407/app/src/main/java/com/jsnu/laundry/data/model/Models.kt)。西园 1 舍已通过线上数据进行本地联调，自动化测试均使用离线样本。对外提供服务前需要确认：

1. 校方或运营商允许的只读接口、展示范围和频率。按实际额度设置采集周期、超时、失败退避和过期阈值。
2. 对照新增点位现场和官方页面，核实设备类别、编号、专用限制、故障、预约和结束时间的含义。
3. 确认 `demo=false`，配置 HTTPS、访问限流、日志和采集失败告警。
