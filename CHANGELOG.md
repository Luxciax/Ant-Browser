# Changelog

## 2.2.3 - 2026-12-25

- 修复常驻 CDP 诊断监控 Bug：目标销毁或分离时同步清理待响应命令并释放失败的附加状态，消除高频短命 Worker 产生的大量假超时；扩大事件缓冲至 256，默认以轻量模式（仅监控 `page`）运行。
- 修正诊断误报与耗时口径：未验证的 `Inspector.targetCrashed` 降级为 `WARN renderer.inspector_crashed`（不再误开故障单），恢复判定绑定主框架；网络事件补充 CDP 原生耗时与本地事件分发偏差字段。
- 增强浏览器 `stderr` 管道防反压：改为 512 行有界异步队列排空，避免极端输出突刺反向阻塞 Chromium 主进程。
- 修复 Canvas / ClientRects 指纹噪声显式关闭在旧 Profile、未知内核版本及默认参数合并中失效的问题。
- 系统设置「高级参数」新增「浏览器诊断与指纹噪声」面板：支持按需切换常驻 CDP 诊断模式（轻量 / 关闭 / 完整）及全局默认 Canvas / ClientRects 指纹噪声开关（新启动实例生效）。

## 2.2.2 - 2026-12-18

- 焕新品牌图标（Prism A 棱镜叠影）：统一更新应用主图标、Windows 多尺寸 `.ico`、系统托盘图标、运行实例角标底图及侧边栏品牌徽标。
- 优化环境矩阵加载速度：后端缩短全局锁范围、列表仅读启动码缓存、分组统计复用内存列表并将进程/CDP 探测移出锁外；前端新增热缓存，切页返回环境矩阵即时渲染卡片。
- 修复指纹浏览器窗口关闭后状态同步延迟：通过 Windows TCP 调试端口 PID 归属核验区分真实主进程与启动器、使用进程句柄直接监听退出、补充 `--disable-background-mode` 减少后台驻留并提前派发停止事件；前端收到事件立即秒切卡片状态并修复静默刷新竞态。

## 2.2.1 - 2026-12-16

- 精简顶栏与侧栏，将主题切换统一归口到系统设置，减少主工作区的视觉与操作干扰。
- 增强环境矩阵卡片：新增代理出口 IP 国家信息、多账号一键复制与展开、多标签展开，以及代理快捷切换。
- 退出弹窗新增「记住选择，下次不再提醒」，并在系统设置提供关闭行为开关，可随时恢复每次询问。
- 修复 logger 在 Windows 同毫秒时钟粒度下的偶发单测排序抖动，确保受保护故障事件优先保留。

## 2.2.0 - 2026-12-16

- 全面重构桌面端 UI（Scheme B+）：升级为 64px 精简图标侧边栏（Slim Icon Rail）+ 毛玻璃顶栏，统一全站 22 个业务路由（含环境矩阵、设备档案库、代理池、内核管理、扩展中心、自动化任务、工作流/RPA、运行日志、备份中心、S3 配置、通知中心及全部系统设置页）视觉语言与交互层级。
- 新增 8 套暖/冷、浅/深主题配色引擎（杏橙暖纸、焦糖奶咖、暖砂陶玫、暖炭余烬、极简冰雾、青瓷薄荷、暮色星黛、深海曜石），支持顶栏一键实时切换并跨页面完整适配 Tailwind 与 Fish 主题变量。
- 全量接入 v2.1 本地设备指纹模板库前端能力，新增独立「设备档案库」工作台页面（`/browser/templates`）并补齐 10 个 Wails Go 绑定方法。
- 全站控件与导航图标统一升级为 Phosphor Icons（Regular + 柔和双色 Duotone）体系，并引入定制几何 Ant Browser 品牌徽标，消除图标混用与视觉粗细不一。
- 修复全局 CSS 按钮层级覆盖、弹窗遮罩拦截点击、自动化脚本详情页路由参数及非 Wails 预览环境下的运行时空引用保护。

## 2.1.0 - 2026-12-15

- 新增本地设备指纹模板库（SQLite Migration 23），支持按需导入并自动清洗、分池（P0 Windows Chromium / P1 跨平台 / 排除池）与去重管理本地 Kameleo K1、MoreLogin M1/M2 及 Clearcote 原生设备档案，仓库本身不内置任何第三方模板数据。
- 新增模板自动清洗与一致性校验器：自动剥离 Windows 模板中混入的 Apple/macOS 字体、修复采集机 `1707x960@1.5` 屏幕泄露、排除 `SwiftShader` 等软件渲染 GPU 模板、按当前 Chromium 内核主版本对齐 UA/UA-CH 避免跨版本漂移。
- 新增双内核指纹编译器与三档防风控预设（注册静默 `registration_stealth` / 均衡日常 `balanced` / 高隔离噪声 `high_isolation`）：Clearcote 内核完整编译设备档案并透传原生 TLS/配额/噪声/GPU 保真开关；`fingerprint-chromium` 内核透明映射受支持参数、明确列出降级项，并对 `150.0.7871.186` 的 Canvas2D 崩溃边界进行启动参数防护。
- 新增启动期代理-地理联动（时区 / WebRTC 出口 IP / 地理位置自动对齐当前代理节点）及 ServiceWorker 5 上下文实机一致性探测。
- 严格老环境冻结（P0 Legacy Zero-Drift）：从 `v1.9.x / v2.0.0` 升级后，所有未手动重新绑定模板的存量环境保持 `launchArgs` 与既有 Clearcote 档案逐字节不变，零指纹漂移。
- 编辑器新增「设备指纹模板库」面板：支持目录导入、P0/来源/GPU/去重/未用筛选、本机 GPU 亲和度推荐、一键随机分配未用模板与老环境改前二次确认。

## 2.0.0 - 2026-12-14

- 新导入的 Clearcote 设备档案会检查文件结构和基础字段类型。遇到已损坏的同名副本时保留原文件并提示错误。
- 编辑器会保护损坏或重复的设备配置。已有档案沿用原来的读取方式。
- 修正 CPU、GPU 字段与运行证据的关联。能力清单会核对当前进程、启动记录、环境修订和内核摘要，减少旧结果误用。
- 此版本不提供 Kameleo 或 MoreLogin 研究模板的直接导入，也不包含第三方模板库。

## 1.9.9 - 2026-11-25

- 完成五阶段环境与运行体系升级：统一 Persona/EnvironmentView、LaunchPlan、内核能力清单、NetworkPolicy、生命周期、备份迁移、批量操作与运行证据模型。
- 新增可恢复 Workflow/RPA：条件、循环、变量、断点、重试、副作用保护、调度、运行历史、文件上传、iframe/shadow selector 与中断恢复。
- 完善控制面：API/MCP 权限范围、Key 轮换/撤销、回收站、备份通道同步状态、可选 antbrowser:// Windows 协议与 Network Observation。
- 新增模板兼容性证据：Windows/macOS/Linux/Android/iOS 目标模板区分 eligible 与 verified，不将缺少兼容内核的模板伪装成已验证。
- 网络观测新增 DNS/TCP/TLS/ALPN/HTTP 真实证据、SSRF 私网保护和未观测状态；JA3/JA4/QUIC/H3 等无证据字段保持 not_observed。
- 前端 Fish UI 接入环境契约、NetworkPolicy、Workflow/RPA、控制中心、网络证据、回收站与系统集成。
- Wails 升级到 v2.17.1，Go 基线升级到 1.26；React Router 升级到 7.18.6，Vite 升级到 8.3.8，并完成 Rolldown 兼容迁移。
- 前端依赖经过干净 npm ci、完整 npm audit=0 和 production build 验证；Windows Go 测试、go vet、全模块编译和完整 Wails production build 已通过。
- 新增手动 Quality Gate；修复 SecretRef 文档与备份凭据测试语义，发布配置不再以明文保存 OpenList/S3 凭据。

## 1.9.4 - 2026-10-14

- 代理导入支持单条/多条节点链接、Base64 订阅、Clash YAML/JSON、sing-box JSON，以及 VMess、VLESS、Trojan、SS、HY2、TUIC、AnyTLS 等节点格式。
- 节点导入、URL 订阅拉取和自动刷新统一解析；无法无损转换的配置明确拒绝，避免静默丢失参数。
- 修复扩展管理三点菜单在窗口右侧被裁切的问题，增加边界避让、向上展开、限高滚动、键盘操作和主题适配。
- 修复导入节点的 HTTPS 降级、IPv6 地址拼接及 TUIC 参数传递问题。

## 1.9.2 - 2026-09-19

- 修复 ScriptCat/Tampermonkey `Allow User Scripts` 重启后再次关闭的根因：正常启动、升级与 runtime 恢复不再手工重写 Chromium 自己维护的 `Secure Preferences` 扩展注册。
- Ant Browser 只维护扩展 artifact，并继续通过 `--load-extension` 交给 Chromium 自行生成和维护 location、creation_flags、manifest、保护 MAC、last_update_time 与 user_scripts_enabled。
- 删除基于 Chromium 内部 location/manifest 的稳态注册 matcher，避免把合法 `location=4` / `location=8` 状态误判为损坏后重写。
- 真实 Chromium 148 A/B 验证：旧 1.9.1 风格改写会导致正常退出后 `user_scripts_enabled` 被删除；修复后的 control 保持 `chrome.userScripts` 可用。
- 空 Profile 实机验证通过：无需预写 `Secure Preferences`，仅复制扩展 artifact + `--load-extension` 即可正常加载 ScriptCat service worker 并由 Chromium 自行注册。

## 1.9.1 - 2026-09-19

- 修复 ScriptCat/Tampermonkey `Allow User Scripts` 每次启动后重新关闭：Ant Browser 不再把 Chromium 已写回的 `location=8` command-line 扩展注册误判为损坏并重写 `Secure Preferences`。
- `user_scripts_enabled` 的 runtime-ID 迁移改为写入 Windows 上真正的受保护扩展设置 `Secure Preferences`；同时兼容 fork.7/1.9.0 曾错误写入普通 `Preferences` 的旧数据。
- 新增与真实 Chromium 148 Profile 结构一致的回归测试：`location=8`、`creation_flags=38`、无内嵌 manifest 时，启动准备不得修改扩展设置、保护 MAC 或用户脚本开关。

## 1.9.0 - 2026-09-19

- 修复插件首次迁移、runtime 索引恢复时用户脚本权限遗漏，以及安装失败回滚丢失目标 ID 数据的问题。
- 修复 sing-box 异常退出后跳过同端口恢复；修正恢复期间的引用数处理。
- 阻止运行中插件删除被拒绝后重复回滚，保护活跃 Profile；Preferences 改为原子替换。
- 防止共享/父子 Profile 目录被另一实例的回收站清理误删，修复插件配置弹窗的过期异步请求。
- Profile 导入和物理删除新增 SQLite 持久化事务恢复，覆盖异常退出、恢复再次中断、Windows 文件锁及关系记录一致性。
- 新增 Windows GitHub Actions 构建发布：运行自动化检查后生成安装包、便携包和 SHA256 校验文件。
- 升级会追加数据库 migration 18；旧版没有事务日志的残留目录仍需人工核对，真实扩展兼容与安装升级 GUI 验收尚未完成。

## 1.8.1-fork.7 - 2026-09-19

- Fixed ScriptCat/Chromium `Allow User Scripts` permission being lost after extension runtime-ID migration and browser restart by migrating `user_scripts_enabled` in `Default/Preferences`.
- Preserve an explicit permission choice already stored under the current runtime ID instead of overwriting it with legacy state.
- Retains the extension-data recovery and Xray startup hardening shipped in fork.6.

## 1.8.1-fork.6 - 2026-09-18

- ScriptCat 旧数据恢复：识别旧版 `location=8` 的 `AntiBrowserExtensions` 注册，即使当前 runtime 已标记为 `installed` 也会执行兼容修复；当新 runtime 只有 Chromium 新建的空壳存储、旧 runtime 明显包含真实数据时，先完整备份再把旧 Local/Sync Extension Settings 安全迁入新 ID。
- 插件数据保护：扩展 runtime ID 迁移遇到双方都存在真实数据时不再删除目标目录；保留新旧两份数据，避免 ScriptCat 等扩展的 Local Extension Settings、IndexedDB、Extension Scripts 被覆盖。
- 插件回滚隔离：修复单个插件安装/升级失败回滚时删除整个共享 `Extensions`、`Local Extension Settings`、`IndexedDB`、`Service Worker` 根目录的问题；现在只恢复目标插件路径，不影响其他插件。
- 实例插件同步：已单独配置插件的旧实例，会自动补入“实例快照保存之后才新安装”的全局默认插件；实例曾明确排除的旧插件保持排除。
- ScriptCat 恢复保护：继续保留 `data/extension-backups` 历史快照，避免修复流程清理已有备份；现有备份可用于后续人工恢复旧脚本数据。
- Xray 首次启动稳定性：配置预检失败继续快速失败；预检成功后的进程提前退出、SOCKS5 readiness 或 Windows 端口释放竞态会自动受控重试一次；第一次 preferred local port 失败后，第二次改用新的可用端口，避免重复撞同一端口。

## 1.8.1-fork.5 - 2026-09-18

- 生命周期一致性：统一 `stopped / starting / running / stopping / failed` 状态判定，修复状态查询、打开 URL、指纹自测和 LaunchCode 在过渡态误把实例提前标记为运行中的问题。
- 实例与配置事务：补齐 Profile Create/Update/Copy/Delete/Restore、Core、Proxy Core、Automation、Browser Settings、Bookmarks 等保存失败回滚，降低“内存已更新、磁盘/SQLite 未提交”的漂移风险。
- LaunchServer 切端口：候选服务先启动成功再停止旧服务，避免新端口失败时旧服务被提前关闭并无法恢复。
- 扩展事务：插件目录、CRX/Web Store、本地目录安装和跨 Profile 清理增加 staging/rollback，DAO 或文件步骤失败时恢复旧目录、包和 runtime 状态。
- 备份与快照：统一原子文件替换、唯一临时文件和维护锁顺序；修复定时备份与实例启动的 TOCTOU 竞态；Snapshot 恢复改为 staging 切换，并增加路径、symlink、句柄和回滚保护。
- 实例包安全：增加条目数、总解压大小、单文件大小、重复路径和 symlink 校验；导入导出的运行态统一归一为 `stopped`。
- CDP 标签页：详情页标签页改为读取真实 `/json/list` page targets，不再返回写死示例数据；正式 Wails 包在 bindings 缺失时 fail-closed，mock 仅保留给开发模式。
- 发布链：Windows Installer/Portable 发布脚本兼容 npm 12 的 remote tarball 策略，通过 `replace-registry-host=always` 做受控 registry 重写；版本统一升级为 `1.8.1-fork.5`。

## 1.8.1 - 2026-09-14

- 备份凭据迁移：OpenList Token 和 S3 访问凭据稳定保存到用户配置目录中的 `backup.local.yaml`；兼容 Windows 旧安装目录凭据迁移，避免升级或卸载后丢失配置。
- 发布安全检查：Windows 发布 staging 会主动排除 `backup.local.yaml`、本地备份文件和 S3 凭据，发布配置模板不包含实际敏感信息。
- OpenList 兼容性：连接测试和上传前改为校验远程目录，不再自动创建远程目录；兼容部分 WebDAV 服务对 `PROPFIND`、`HEAD` 等方法的限制。
- 备份稳定性：大文件打包增加读取进度；导出、导入和恢复操作增加并发等待超时，避免维护任务长期阻塞。
- 远程上传反馈：区分上传失败、元数据失败和部分成功；当 ZIP 已上传但元数据失败时保留 ZIP 并明确提示。
- 远程历史：增加元数据读取超时和并发限制；远程元数据不可用时，可根据备份文件名识别全量备份、单实例备份和多实例备份。
- 备份恢复：优化远程备份下载、恢复失败保护、备份实例筛选和排序流程。
- 交互反馈：统一备份成功、警告和错误提示，优化通知中心、Toast 和备份过程记录展示。
- 隐私展示：不再在备份页面展示本地备份目录完整路径。
- 日志与运行维护：日志页面默认显示 `INFO` 及以上级别，改善残留进程清理和异常退出后的状态处理。

## 1.8.0 - 2026-09-03

- 备份渠道：支持本地、OpenList 和 S3（含兼容服务）三种备份位置，统一上传进度与结果反馈。
- 备份范围：支持全量备份和按实例选择性备份；备份历史支持本地、OpenList、S3 三个来源切换。
- 远程历史：支持扫描远程备份列表，下载远程备份包，并从 OpenList 或 S3 历史记录恢复。
- OpenList 定时备份：支持每日执行时间、最近执行状态和失败反馈；检测到实例仍在运行时跳过本次任务。
- 凭据保护：OpenList Token 和 S3 访问凭据保存到本地敏感配置，界面默认脱敏并支持按需显示，不写入普通 `config.yaml`。
- 恢复安全：备份包增加 manifest 文件数量、大小和 SHA-256 校验，导入时校验归档路径、条目类型和解压限制。
- 恢复兼容：导入 SQLite 时保留历史字段，按当前机器归一化实例和内核路径，并按稳定 `coreId` 映射外部内核。
- 代理连接栈：明确区分 `xray` + sing-box 组合栈与独立 `mihomo` 栈，完善实例启动、测速、健康检测、预热和代理下载的统一路由。
- 设置维护：新增系统设置重置，增加定时备份配置保护，并整理根目录辅助文件和开发启动入口。

## 1.7.0 - 2026-08-17

- 实例窗口标识：Windows 运行实例使用独立窗口图标，右上角显示 1-10 / A-Z 角标，窗口标题左侧同步显示运行码。
- 实例窗口标识：任务栏图标使用白色圆角指纹底图，右上角显示实例角标，数字改用系统字体抗锯齿渲染并放大，小图标提升到 32px 高清绘制。
- 应用图标：桌面快捷方式、应用窗口与侧边栏 Logo 统一使用白色背景、蓝色指纹线稿标识。
- 全局备份与恢复：重构全量备份流程，覆盖应用配置、数据库和浏览器数据，支持合并导入，并展示阶段进度、当前组件和导出日志。
- OpenList 备份渠道：改用 Token 认证，配置按 `backup.channels.openlist` 分组，Token 仅保存到本地敏感配置 `backup.local.yaml`。
- 备份安全校验：备份清单增加文件数量、大小和 SHA-256 校验，导入时校验归档路径、条目类型和解压限制，降低损坏或异常备份包的导入风险。
- 备份数据一致性：恢复 SQLite 时保留代理指定内核、实例代理绑定、内存限制、回收站状态等迁移字段，兼容旧版本缺失列；实例和内核路径按当前机器归一化，外部内核优先按稳定 `coreId` 映射。
- 维护失败保护：浏览器进程停止失败时中止导入，不再把未完成的维护操作报告为成功。
- 通知中心：新增通知中心，支持按全部、未读、错误和警告筛选，可批量标记已读、清空通知，并从通知直接跳转到相关页面。
- 交互反馈：优化 Toast、Modal 和确认操作的进出场过渡，异步操作期间锁定重复提交，关闭应用时按动画完成后再执行最小化或退出。
- 生命周期稳定性：统一浏览器运行事件和应用退出流程，改善浏览器异常退出、停止状态、托盘操作和启动关闭阶段的状态反馈，避免退出期间继续发送运行事件。
- 退出诊断：新增应用生命周期日志、Wails 日志和 Windows 只读诊断监视器，在安装包中自动注册并在卸载时移除，用于记录进程退出、文件状态、进程树和相关日志。
- 代理兼容：修复 Clash 配置中出现 `null` 值时的导入解析失败问题。

## 1.6.0 - 2026-08-11

- 插件持久化：支持保存插件安装包、安装记录和实例插件配置，实例启动时自动恢复已配置插件。
- 插件迁移：实例备份导入后自动修复插件安装目录、安装包和运行备份路径。
- 指纹处理：跨平台画像使用宿主真实字体避免中日韩文字缺失，删除实例时同步清理指纹检测缓存。
- 窗口启动：保留配置的启动窗口尺寸，仅在超出桌面工作区时收缩。
- 设置与文档：优化启动服务端口保存按钮、应用内教程路径和 Launch API 使用说明。
- 开发资料：新增代理协议支持审计报告和 Automa 导入、读取、点击、循环及 JavaScript 导出示例。
- 应用版本升级到 1.6.0。

## 1.5.0 - 2026-07-25

- 代理增强：支持 HTTPS 代理桥接，完善代理导入、测速和连接可用性处理。
- 实例安全：增加实例删除数据审计，避免误删用户数据目录时缺少确认依据。
- 会话恢复：新增实例最近会话恢复配置，创建、复制、更新和启动流程保持一致。
- 启动服务：补充启动 API 服务端口设置，设置页可查看当前地址并保存偏好端口。
- 界面优化：精简代理池导入流程，新增代理池使用说明入口，减少页面信息堆叠。

## 1.4.0 - 2026-07-15

- VPN 优化：完善代理/VPN 检测展示，指纹检测页可直接查看配置代理、认证状态、浏览器出口 IP、ASN/网络、多源归属冲突和来源明细，避免单一 IP 库误判。
- 指纹优化：优化指纹检测页的基线、修改前后对比、自动刷新和启动逻辑；默认保留中文界面，Linux / macOS 指纹环境自动切换英文，避免缺少中文字体时出现方块字。
- 导航精简：移除控制台栏目，启动页直接进入实例列表，减少无用入口。
- 增强观测能力：提供指纹识别页面。

## 1.3.0 - 2026-06-23

- 自动化增强：完善自动化脚本能力，支持更完整的脚本导入、运行、目标实例选择和执行记录管理。
- 插件管理：新增插件包管理能力，支持插件安装、导入、启停、删除、实例限制和单实例插件配置。
- VPN 优化：优化代理/VPN 连接链路，完善 Xray、sing-box、Mihomo 等连接栈的启动、测速、检测和预热能力。
- 实例迁移：支持浏览器实例导入导出，可将实例配置和用户数据打包迁移到新环境。
- 数据保留：实例导出包包含完整浏览器用户数据目录，可保留 Cookie、LocalStorage、IndexedDB、扩展本地数据等浏览器状态。
- 代理适配：实例导入时按代理名称匹配本地同名代理，匹配不到或同名不唯一时自动清空代理。
- 批量操作：实例列表支持批量导出、批量启动、批量停止、批量删除等操作，提升多实例管理效率。
- 单例操作：单个实例的“更多”菜单新增导出入口，便于快速迁移单个实例。
- 分组管理：完善实例分组、标签、关键字等管理能力，方便按业务场景组织实例。
- 文档中心：补充启动 API、自动化、插件管理、代理配置等说明，降低接入和排查成本。
- 状态检测：增强实例运行状态、调试端口、代理健康、测速结果等状态反馈。
- 界面优化：优化实例列表、关键字展示、操作菜单和导入导出入口，减少页面拥挤和无效信息。

## 1.2.0 - 2026-05-09

- 接口调用：Launch API 补齐实例增删改查、按 code / selector 启动、runtime session / status / stop 和统一 CDP 入口，方便外部系统直接调用浏览器能力。
- 自动化接口：脚本执行支持 selector / params 覆盖和 timeoutMs 超时控制，双实例 runtime 流程支持超时取消与错误返回。
- 代理池增强：新增链式代理导入、编辑和预览能力，支持 HTTP / SOCKS5 两层链路，并优化直连代理批量导入。
- 代理检测：新增测速目标、IP 健康检测目标和桥接启动超时配置，链式代理也可以参与测速与健康检测。
- 实例启动：代理异常时支持本次直连启动，不修改实例原有代理配置；默认代理池只保留直连节点。
- 书签能力：新增 IP 检测站点默认书签，支持设置启动时自动打开，并可同步到已有未运行实例。

## 1.1.0 - 2026-03-19

- 完善 Linux 支持：补齐 Linux 环境下的开发、打包、安装、启动与运行链路，并持续修复安装版启动与退出稳定性问题。
- 补齐 macOS unsigned 内测支持：新增原生 macOS `.app` / `.zip` 打包、Darwin 运行时校验、Application Support 用户状态目录和 macOS 发布工作流。
- 新增 SOCKS 代理测试支持：SOCKS 代理能力已进入测试阶段，后续会继续验证稳定性与兼容性。
- 实验性支持接口触发浏览器：支持通过接口启动浏览器实例，便于后续接入自动化流程。
