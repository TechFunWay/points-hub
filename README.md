# 积分管家（points-hub）

给班组和会员记积分的通用平台：积分奖惩、权益兑换、扫码记录，数据部署在自己手里。

面向工厂班组质量积分、会员积分与企业福利三套场景：成员档案与分组、积分录入与流水、扫码带出成员、
礼品 / 电子券 / 资格兑换审核、成员端积分商城与查询码轻入口；管理后台与手机端同一套页面自适应。
支持 Windows / macOS / Linux 桌面包、Docker 自托管与飞牛 NAS 安装包。

当前版本 **v0.1.0**（首个可安装版本）。

## 它解决什么问题

- 做了好事、出了质量问题，靠纸笔或 Excel 记分对不上账 —— 每笔积分都有流水：谁、哪天、因为什么、加减多少，一查就有；
- 车间没有电脑 —— 管理员手机就能录入（扫码 / 选人 / 常选事由），成员手机就能查自己的积分与明细；
- 积分能换什么说不清 —— 礼品库分实物、电子券、资格，兑换单提交即冻结积分，审核通过才发放，驳回原额返还；
- 换个场景就要改代码 —— 工厂质量、会员积分、企业福利三套场景模板 + 22 项业务配置，称谓、登录方式、负分策略后台可调。

**它不做记账与财务对账**：积分只在本应用内流转，不涉及现金、发票或税务。

## 基本信息

| 项目 | 值 |
|---|---|
| 应用名 | **积分管家** |
| 仓库 | points-hub（Gitea `techfunway/points-hub`） |
| 飞牛包名 | techfunway-points-hub |
| 默认端口 | 8915（本机日常实例 9915） |
| 技术栈 | fungo 底座 + Go / Gin / GORM / SQLite + Vue 3 / Vite |
| 当前版本 | v0.1.0 |
| 部署形态 | Windows / macOS / Linux 桌面包、Docker 镜像、飞牛 fnOS 安装包 |
| 访问入口 | 局域网直连 `http://<IP>:8915`；飞牛桌面图标走统一网关 |

## 功能一览

- **成员**：档案增删改、分组、停用、CSV 批量导入、个人二维码与查询码凭证。
- **积分**：录入（选人 / 扫码 / 常选事由）、批量录入与 CSV 导入、流水筛选、负分策略、报表导出。
- **权益与兑换**：礼品库（实物 / 电子券 / 资格）、库存与上下架、成员申请、审核发放或驳回。
- **成员端**：登录、首页（可用积分与最近流水）、明细、商城、我的兑换、我的二维码。
- **配置**：三套场景模板、22 项业务配置、系统配置（登录验证码开关、管理员安全项等）。
- **运维**：备份与恢复（支持本地上传恢复）、管理员权限、数据库迁移、匿名使用统计开关。

## 文档

- [需求规格](docs/quality-points-requirements.md)
- [方案设计](docs/quality-points-design.md)
- [详细设计](docs/quality-points-detail-design.md)
- [业务配置模块](docs/quality-points-business-config.md)
- [场景模板手册](docs/quality-points-templates.md)
- [原型与界面设计](docs/quality-points-prototype-ui.md)
- [测试计划](docs/quality-points-test-plan.md)
- [执行计划](docs/quality-points-execution-plan.md)
- [需求符合性检查表](docs/quality-points-requirement-audit.md)
- [v0.1.0 打包产物回归测试与七步验收](docs/quality-points-v0.1.0-acceptance.md)

## 前端先行开发（Mock 模式）

前端不依赖 Go 后端即可运行：`src/api.js` 按 `VITE_MOCK=1` 走 `src/mock/` 的内存接口，
数据结构与真实后端视图一致；后端就绪后不设该变量即可，页面代码零改动。

```bash
cd web && npm install
npm run dev:mock     # http://127.0.0.1:5199，Mock 数据存 localStorage，刷新不丢
npm run build:mock   # 构建 Mock 版静态包
npm run build        # 构建正式版（不打包 mock 层）
```

Mock 演示账号（仅 mock 模式登录页会提示）：

| 身份 | 账号 | 密码 |
|---|---|---|
| 超管 | admin | 12345678 |
| 管理员 | zhangyun | 12345678 |
| 用户 | W0001 | 12345678（或查询码 120000） |

Mock 数据在浏览器控制台执行 `__phMockReset()` 可恢复初始状态。

## 访问与登录

打开 `http://<主机IP>:8915/` 进入**用户登录页**；管理员从独立入口登录：

| 入口 | 谁能用 | 登录方式 | 进入的页面 |
|---|---|---|---|
| `/#/login` | 用户 | 账号 + 密码（+ 图形验证码，按系统配置）；登录页没有查询码入口 | 用户端 `/#/m` |
| `/#/q` | 用户 | 查询码（+ 图形验证码，按系统配置），只能扫入口码打开或手动输入地址 | 用户端 `/#/m` |
| `/#/a/login` | 管理员 | 管理员账号 + 密码 | 管理后台 `/#/a/overview` |
| `/#/s/<个人码令牌>` | 用户 | 扫工牌个人二维码（任何模式都可用） | 用户端 `/#/m` |

- 用户登录固定「账号 + 密码」，不再按 `credential_mode` 切换表单；密码由管理员设置、可重置。
- 登录与查询默认要过图形验证码：验证码由 `GET /pointshub/captcha` 下发，服务端一次性消费
  （用错一次即作废，需换一张），配合连续失败锁定防止暴力破解。
- **是否需要验证码由系统配置控制**：「系统管理 → 系统配置 → 安全 → 登录需要验证码」，**默认开启**
  （已有部署升级后行为不变）。关闭后管理端 `/#/a/login`、用户端 `/#/login` 与查询页 `/#/q`
  都不再显示验证码框，`POST /pointshub/auth/login`、`POST /pointshub/member/login` 同步免校验；
  连续失败锁定、锁定时长与公开面限流**不受该开关影响**，随时可以重新打开。
  扫个人码 `/#/s/<令牌>` 属持有凭证，任何情况下都不校验图形验证码（与开关无关）。
- 查询码是独立的轻量查询页 `/#/q`，登录页不放任何查询码链接；只能扫管理员打印的入口码，
  或手动在浏览器输入该地址打开。二维码里的链接就是 `http://<主机IP>:8915/#/q`。
- 扫个人码进用户端需要打印含个人码令牌的二维码（成员管理 → 二维码 / 重置凭证），
  扫码链接形如 `http://<主机IP>:8915/#/s/<令牌>`。
- 连续输错会按业务配置锁定（默认 5 次锁 15 分钟）。

## 界面截图

真实应用界面（用户端与管理端已可运行）：

![登录页](docs/screenshots/prototype-login.png)

![手机端](docs/screenshots/prototype-mobile.png)

![桌面端](docs/screenshots/prototype-desktop.png)

多主题示例（4 组品牌色 × 亮/暗/跟随系统）：

| 商城·深空青 | 外观·藏青金 | 业务配置·暗色 |
|---|---|---|
| ![商城](docs/screenshots/prototype-shop-teal.png) | ![外观](docs/screenshots/prototype-appearance-gold.png) | ![配置](docs/screenshots/prototype-config-dark.png) |

本轮前端补齐后的新增页面（Mock 数据，2026-12-13）：

| 数据概览 | 成员与二维码 | 管理员权限 |
|---|---|---|
| ![概览](docs/screenshots/admin-overview-20261213.png) | ![成员管理](docs/screenshots/admin-members-20261213.png) | ![管理员权限](docs/screenshots/admin-users-20261213.png) |

| 数据库迁移 | 我的兑换 | 我的二维码 |
|---|---|---|
| ![迁移](docs/screenshots/admin-migrate-20261213.png) | ![我的兑换](docs/screenshots/member-redemptions-20261213.png) | ![我的二维码](docs/screenshots/member-code-20261213.png) |

## 两种打开方式：局域网直连 与 飞牛统一网关

同一份程序支持两个互不重叠的入口（飞牛包两份前端都带着，装完即两者可用）：

| 入口 | 地址 | 用谁的身份 | 适用场景 |
|---|---|---|---|
| 局域网直连 | `http://<NAS或电脑IP>:8915` | 积分管家自己的账号 / 成员凭证（JWT） | 车间电脑、手机与服务器同一网段；不想接飞牛账号体系 |
| 飞牛统一网关 | 飞牛桌面图标（`/app/techfunway-points-hub/`） | 飞牛网关注入的身份；后台可点「使用飞牛 NAS 登录」 | 从飞牛桌面 / 飞牛 App 进入，复用 NAS 登录态 |

- 网关域上**不会带应用自己的 `Authorization`**（会被飞牛接入层当成它自己的会话凭证拦掉），
  登录态由服务端种的 HttpOnly 会话 Cookie 维持，飞牛 App 手机 WebView 不带 Cookie 时再补一条 `X-App-Token` 头。
- 直连端口**不注册** `/api/auth/fnos/*`，也不暴露 `/fnos-entry.html`，并且主动剥离 `X-Trim-*`；
  两边 API 路径、前端 base 与鉴权边界不重叠，未知接口一律 404，不会回落成单页应用。
- 飞牛身份只在用户**点了「使用飞牛 NAS 登录」并确认**之后才使用；账密登录与注册永不读取、不绑定飞牛身份。

## 安装与使用（零基础照着做）

### 0. 先搞懂一件事：它是网页服务

这个程序**没有桌面窗口**。启动后它会在电脑上开一个「网站」，用浏览器访问就能用。
命令行里弹出的黑窗口就是服务本体，**用的时候别关它**，关掉服务就停了。
第一次打开要先注册，**第一个注册的账号自动成为超级管理员**，之后的管理员由它在后台创建。

### 1. 选一种安装方式

| 你的情况 | 用哪个方式 | 一句话理由 |
|---|---|---|
| 有飞牛 NAS | 飞牛 fnOS（`.fpk`） | 点几下装好，开机自启，手机也能随时访问 |
| Windows 电脑，不想装环境 | Windows 包 | 解压双击即用 |
| Mac 电脑 | macOS 包 | 解压即用 |
| Linux 服务器 / 群晖容器机 | Linux 包 | 解压即用，可配 systemd 开机自启 |
| 会用 Docker | Docker | 一条命令，升级方便，数据不丢 |

### 2. Windows

1. 下载 `techfunway-points-hub-v<版本>-windows-amd64.zip`（`amd64` 就是 64 位，现在几乎都是）。
2. 右键 → **解压到当前文件夹**。不要在压缩包里直接双击运行。解压后目录里应有 `points-hub.exe`
   和 `www` 文件夹，**两个都要在、不能分开**。
3. **推荐直接双击包里的「启动.bat」**：第一次会进入交互式 setup（一路回车即用默认值，默认后台启动
   并自动打开浏览器）；配置过之后直接启动并开浏览器。想自己敲命令，就在解压目录的地址栏输入 `cmd`
   回车，执行 `points-hub.exe -data-dir .\data`。
4. 浏览器打开 `http://localhost:8915`。
5. 关闭：双击「停止.bat」；前台运行时在窗口按 `Ctrl + C` 或直接关窗口。

### 3. macOS

1. **先分清芯片**（苹果菜单 → 关于本机 → 芯片）：Apple M 系列选 `macos-arm64`，Intel 选 `macos-amd64`。
2. 双击 `.tar.gz` 自动解压，终端里 `cd` 进解压出来的目录（Finder 里把文件夹拖进终端就有路径）。
3. **第一次运行会被系统拦住**（未签名）：右键点 `points-hub` → 打开 → 再点「打开」；
   或执行 `xattr -d com.apple.quarantine points-hub`。这一步必须做，否则会被误认为文件坏了。
4. 启动：`./start.sh`（后台常驻并自动开浏览器），或直接 `./points-hub -data-dir ./data`。
5. 浏览器打开 `http://localhost:8915`；停止 `./stop.sh`，看状态 `./status.sh`。

### 4. Linux

1. 分架构：`uname -m` → `x86_64` 选 `linux-amd64`，`aarch64` 选 `linux-arm64`。
2. `tar -xzf techfunway-points-hub-v<版本>-linux-amd64.tar.gz`，`cd` 进目录。
3. `chmod +x points-hub *.sh`（不赋权会报 Permission denied）。
4. 先试跑：`./points-hub -data-dir ./data`。
5. 开机自启（systemd）：`WorkingDirectory` 与 `ExecStart` 指向解压目录，`Restart=always`，
   然后 `systemctl daemon-reload && systemctl enable --now points-hub`。
6. 开了防火墙要放行端口：`ufw allow 8915/tcp`，或 `firewall-cmd --add-port=8915/tcp --permanent && firewall-cmd --reload`。

### 5. Docker

> 多平台镜像已发布到 Docker Hub：`techfunways/points-hub:v0.1.0` 与 `:latest`（linux/amd64 + linux/arm64）。
> 下面的 compose 可直接用，也可以先 `docker pull techfunways/points-hub:v0.1.0`；想自己构建就在仓库根目录执行 `docker build -t points-hub:local .`。

```yaml
services:
  points-hub:
    image: techfunways/points-hub:v0.1.0
    ports:
      - "8915:8915"     # 左边是宿主机端口，被占用就改左边（如 18915:8915）
    volumes:
      - ./data:/data     # 数据库、上传文件、日志都在这里，删它才会丢数据
    environment:
      - TZ=Asia/Shanghai
    restart: unless-stopped
```

- 启动 `docker compose up -d`；看日志 `docker compose logs -f`；停止 `docker compose down`。
- **删容器不丢数据，删卷（`./data`）才丢**。升级：改 `image` 的 tag → `docker compose pull && docker compose up -d`。

### 6. 飞牛 fnOS

1. 下对应架构的包：`techfunway-points-hub_v<版本>_x86.fpk`（Intel/AMD 机型）或 `..._arm64.fpk`（ARM 机型）。
   不确定就在飞牛「系统设置 → 关于」看处理器。
2. 飞牛桌面 → **应用中心** → 左侧「手动安装」→「从电脑上传」选中 `.fpk` → 按向导下一步；
   已装过再传新包就是**覆盖升级**，数据不动。
3. 装完桌面出现「积分管家」图标，点它是网关入口（不用记端口）；想在局域网直连就访问 `http://<NAS_IP>:8915`。
4. 后台登录页在网关入口下会多出「使用飞牛 NAS 登录」：点了并确认才会用飞牛身份；这个飞牛账号还没绑定过管理员时，
   会用已有管理员账号密码完成绑定，不会自动凭空建一个进不去的账号。
5. 数据存在应用数据目录里，**卸载时选「保留用户数据」就不丢**；升级重装不丢。

### 7. 启动参数逐项说明

| 参数 | 默认值 | 是干什么的 | 什么时候需要改 |
|---|---|---|---|
| `-port` | `8915` | 服务监听端口，就是浏览器地址里 `:` 后面那个数 | 端口被别的程序占了才改，例如 `-port 18915` |
| `-host` | `0.0.0.0` | 监听哪些网卡。默认只监听本机 `127.0.0.1` 和局域网 IPv4 地址，**不监听 IPv6 全地址**（防止公网 IPv6 暴露端口） | 一般不用改；只想本机用填 `127.0.0.1`；需要公网可达（全部 IPv4 + IPv6 地址）就填 `0.0.0.0`（飞牛包在「运行配置 → 监听地址」填，默认留空） |
| `-data-dir` | `./data` | **所有数据都放这个目录**：数据库、上传的图片、日志 | 想把数据挪到别的盘时改；换机迁移拷的就是它 |
| `-upload-dir` | `<data-dir>/uploads` | 上传的附件单独放哪 | 一般不用改；只有要把附件和数据库分盘才改 |
| `-web-dir` | 自动探测 | 前端页面文件的目录 | 用官方包不用动；自己换部署位置时才指 |
| `-gateway-web-dir` | 同 `-web-dir` | 飞牛网关版前端目录 | 由飞牛包启动脚本传，手工改没用 |
| `-rate-limit` | `20` | 公开接口（登录、取验证码等）每 IP 每分钟上限，防刷 | 脚本批量调用或压测时临时设 `0`；生产别关 |
| `-logmode` | `release` | 日志详细程度 | 排查问题改 `debug`，看完记得改回来 |
| `-log-retention-days` | `30` | 日志保留天数，`0` 为永久保留 | 磁盘紧张调小；有留痕要求调大 |
| `-log-console` | 关 | 日志同时打到终端窗口 | 前台调试用 |
| `-cors-origin` | `*` | 允许哪些站点跨域调接口 | 只有你另做了网页要直连接口才需要收紧 |
| `-device-type` | 空 | 匿名统计用的平台标识（fnos / docker） | 不用改 |
| `-disable-stats` | 关 | 关闭匿名使用统计上报（只报版本与平台，不含业务数据） | 不想上报就带上 |
| `-reset-admin-password` | — | 把管理员密码重置为 `admin123` 后退出 | 忘记管理员密码时用，登录后立刻改掉 |
| `-version` | — | 打印版本后退出 | 核对装的是哪一版 |

### 8. 数据存在哪、怎么备份、怎么升级

- 数据都在 `-data-dir` 里：`db/`（SQLite 单文件）、`uploads/`（上传的图片附件）、`logs/`（按天分文件）。
- **备份要在应用运行时走后台「备份恢复」页**，不要在程序跑着的时候直接拷数据库文件，那样可能拿到半截数据。
- 后台支持新建备份、下载备份，也支持**把之前下载的备份文件从本地上传回来恢复**（换机、重装场景）；
  恢复前自动打一份快照，失败会回滚，不会把好数据盖坏。
- 换机迁移：新机器装同版本应用 → 停服务 → 把旧 `data` 目录整体拷过去 → 起服务；或用备份上传恢复。
- 升级：桌面版停服务 → 换新的包（`data` 不动）→ 起服务；飞牛直接在应用中心传新 `.fpk` 覆盖安装。
  数据库迁移在启动时自动执行，**装回旧版本可能起不来**，动手前先备份。

### 9. 常见问题

- **双击 exe 没反应 / 黑窗口一闪而过**：它本来就是网页服务。用包里的「启动.bat」，或按命令行启动，
  再用浏览器打开 `http://localhost:8915`。
- **浏览器打不开**：确认服务还活着（黑窗口没关）、端口对不对、地址有没有把 `localhost` 写死 ——
  手机访问必须填电脑的局域网 IP，不能写 localhost。
- **手机访问样式乱**：手机要和电脑同一网段；跨网段请走飞牛入口或自己做端口转发。
- **忘记管理员密码**：停服务后执行 `points-hub -data-dir ./data -reset-admin-password`，密码变 `admin123`，登录后立刻改掉。
- **成员说登录不上**：先确认业务配置里「成员使用方式」是查询码还是账号密码；没设过密码的成员要管理员在成员管理里设密码或重置凭证。
- **扫码提示「当前未启用个人码直接进入」**：这是「轻入口方式」配置的口径，不是故障；个人码直登只在选了「个人唯一码」时开放。
- **从飞牛桌面打开后接口报错**：网关入口下的会话由服务端 Cookie 维持，不需要也不应该手填 `IP:8915`；
  若你在飞牛 App 里手动敲了直连地址，请改回从桌面图标进入。
