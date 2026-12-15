## 本地设备指纹模板库与双内核编排

- 新增本地设备指纹模板库与 Persona 清洗/编译管线（SQLite Migration 23），支持用户自行导入本地 Kameleo K1、MoreLogin M1/M2 与 Clearcote 设备档案，自动完成 P0/P1/排除分池、SHA-256 去重与质量清洗（剔除 Windows 模板混入的 Apple 字体、修复 `1707x960` 采集机屏幕泄露、排除 `SwiftShader` 软件渲染 GPU、对齐当前内核主版本）。本发行版不包含任何第三方模板数据。
- 新增三档防风控策略预设（注册静默 / 均衡日常 / 高隔离噪声）与代理-地理自动联动（时区、WebRTC IP、地理位置随当前代理自动对齐）。
- Clearcote 内核支持完整设备档案编译及原生噪声、GPU 保真、存储配额与 TLS 画像开关；`fingerprint-chromium` 内核提供受支持参数映射、透明降级清单及 `150.0.7871.186` Canvas2D 崩溃参数防护。
- 指纹自测新增 ServiceWorker 第 5 上下文探测，验证 Window / Iframe / Worker / SharedWorker / ServiceWorker 一致性。
- 老环境零漂移保护（Legacy Freeze）：从 1.9.x / 2.0.0 升级后，存量未绑定模板的环境沿用原有启动参数与设备档案，不自动注入任何新指纹参数。

## Windows x64 升级

请先退出所有实例和主程序，备份配置及数据目录。安装版可直接安装到原目录。便携版请先解压到空目录，再更新原位置的主程序和随包代理程序，保留原配置、数据和内核。新安装需自行导入或下载浏览器内核。下载后请使用同一版本的 SHA256SUMS.txt 校验。
