# AnkerLinker · 安克万连

纯 vibe-coding 项目, 基于蓝牙,有线发现并控制附近安克（Anker）设备的 macOS 应用，使用 **Go + MyGo v0.10 原生 UI** 实现，蓝牙经 Swift CoreBluetooth 原生模块接入。

- **macOS 菜单栏常驻**：启动后弹出控制面板并锚定在屏幕右上角，面板失焦自动收起，点击菜单栏图标再次弹出
- **多设备管理**：首页为已添加设备列表，可同时连接多台充电器，各设备独立会话、独立遥测，卡片实时显示状态与总功率
- **雷电扩展坞支持**：自动识别接入的安克雷电/USB4 扩展坞（如 Prime Docking Station），首页「外接设备」区显示连接状态、链路速率、固件与系统供电，详情页可看端口状态
- **三层页面结构**：设备列表 → 设备详情 → 设备设置，对齐移动端安克 App 的信息架构
- **真实 A2687 遥测**：连接 160W Prime Charger 后自动完成 ECDH + AES-GCM 握手，实时读取 C1/C2/C3 电压、电流、功率与总功率
- **真实设备控制**：端口开关、充电模式、屏幕亮度、熄屏时间、屏幕旋转等设置直接下发到设备
- **断线自动重连**：设备主动断开后自动重试并恢复会话，其余设备不受影响
- **诚实占位**：未连接或设备不支持私有协议时显示 `--`，不会伪造读数

> 私有协议实现针对 Anker 160W Prime Charger（A2687，服务 `8c850001-…`）。其他安克产品需按各自 GATT 协议接入。

## 运行形态

| 项目 | 说明 |
| --- | --- |
| 运行平台 | macOS Apple Silicon（arm64），最低 macOS 13 |
| 形态 | `LSUIElement` 菜单栏应用，不占用 Dock |
| 面板 | 无边框圆角浮动窗口（380 × 660），右上角定位，失去焦点自动隐藏，Esc 收起 |
| 单实例 | `mygo.App.RequestSingleInstanceLock`，重复启动会静默退出 |

## 构建与运行

依赖：Go 1.27+、Xcode Command Line Tools。无需 cgo，Qt 与 OpenSSL 均已移除。

```bash
go run .                          # 开发运行
CGO_ENABLED=0 go test ./...       # 单元测试（含 ui.NewTester 页面冒烟测试）
go tool mygo native check modules/ble   # 校验 Swift 蓝牙模块接口
go tool mygo build                # 打包，产物在 build/darwin-arm64/
open build/darwin-arm64/AnkerLinker.app
```

`go tool mygo build` 会编译 Swift 原生模块、ad-hoc 签名并生成 `.app` 与 `.dmg`（`ankerlinker-<版本>-arm64.dmg`）。因为每次打包签名都会变化，macOS 会重新询问蓝牙权限，选择「允许」即可。

首次启动如被 Gatekeeper 拦截，可右键应用选择「打开」，或执行：

```bash
xattr -dr com.apple.quarantine /Applications/AnkerLinker.app
```

## 本地数据

| 位置 | 内容 |
| --- | --- |
| `~/Library/Application Support/AnkerLinker/prefs.json` | 已添加设备列表、本机自定义名称、每台设备的端口定时与显示设置（旧版单设备配置首次启动自动迁移） |
| `~/Library/Logs/AnkerLinker/connection.log` | 扫描、连接、握手、指令与错误日志（应用内「连接日志」同源） |

## 界面结构

| 层级 | 页面 | 内容 |
| --- | --- | --- |
| 1 | 我的设备（devices.go） | 底部 Tab 栏（设备 / 我的），已添加设备卡片列表（名称、连接状态、总功率、端口摘要），右上角 `+` 扫描附近设备添加；接有安克雷电扩展坞时显示「外接设备」区（dockCard） |
| 1 | 我的（profile.go） | 用户头、安克官方商城横幅、帮助和反馈 / 用户手册 / 设置 / 关于等菜单 |
| 2 | 设备详情（device.go） | 产品主图与充电线、端口功率汇总、实时数据曲线、端口控制、充电模式 |
| 2 | 扩展坞详情（dockpage.go） | 连接信息（模式、链路速率、固件、设备 ID）、雷电端口状态、系统供电瓦数；数据经 `system_profiler` 每 5 秒刷新 |
| 3 | 设备设置（settings.go） | 充电模式、屏幕亮度、熄屏时间、屏幕旋转、实验室功能、屏保设置、协议管理、设备名称、SN（可复制）、固件升级、恢复默认设置、删除设备 |
| - | 实时数据（realtime.go） | 总输出曲线与各端口曲线 |
| - | 连接日志（logs.go） | 会话、协议与错误日志，可复制，自动跟随末尾 |

## A2687 私有协议

连接广播 `0xff09` 服务的设备后，应用会自动识别并启动私有协议会话：

| 环节 | 说明 |
| --- | --- |
| GATT 服务 | `8c850001-0302-41c5-b46e-cf057c562025`，写入 `…0002`，通知 `…0003` |
| 帧格式 | `FF 09 + LE16 总长 + 载荷 + XOR 校验`，载荷头部 `03 00 group cmd\|0x40` |
| 加密 | 客户端生成 P-256 临时密钥对，与设备公钥做 ECDH，取共享密钥前 16 字节作 AES-128-GCM 密钥，后 12 字节作 nonce |
| 握手 | `0x0001` → `0x0003` → `0x0029`（身份）→ `0x0005` → `0x0021` → `0x0022` → `0x0027` |
| 心跳/遥测 | `0x020A`、`0x0200` 每 6 秒轮询，解析 TLV A5/A6/A7 与线缆状态码 |
| 控制 | 端口开关 `0x0207`、倒计时 `0x0209`、充电模式 `0x0206`、显示设置 `0x0202/03/04/0B/0D/0F` |

固件 v0.0.5.2 会发送未置位标志但实际加密的帧，解析层对此做了兼容。该固件在无交互约 60 秒后会主动断开蓝牙，应用会自动重连。

## 项目结构

```
├── main.go                 # 单实例锁、store 与控制器组装、启动
├── mygo.json               # 应用名、标识、版本、LSUIElement 与蓝牙权限说明
├── internal/
│   ├── anker/              # 协议核心：帧编解码、TLV、ECDH、AES-GCM、会话、控制器
│   ├── app/                # MyGo 原生 UI：主题、图标、组件与全部页面
│   ├── dock/               # 雷电/USB4 扩展坞与供电信息读取（system_profiler 轮询）
│   ├── store/              # prefs.json 读写
│   └── assets/             # 产品图、线缆图、Logo、菜单栏模板图标（go:embed）
├── modules/ble/            # 蓝牙原生模块：Go 接口 + Swift CoreBluetooth 实现
└── resources/icon.png      # 应用图标
```

## 连接排障

- **设备被占用**：充电器同一时间只能被一个主机连接。若手机安克 App 或其他电脑仍在连接，先断开再重试。
- **系统权限**：首次连接时 macOS 会请求蓝牙权限。若曾拒绝，请到「系统设置 → 隐私与安全性 → 蓝牙」重新允许 AnkerLinker。
- **重新打包后**：签名变化会再次弹出蓝牙授权，属于正常现象。
- **旧实例**：更新应用前请完全退出旧版本，否则单实例锁会让新进程直接退出。
- **设备名称**：安克设备的名称可能是序列号（如 `ASHDPPE1G19600139`），可在设置中重命名为本机名称。

## 技术栈

Go 1.27 · MyGo v0.10（原生 UI、托盘、面板窗口、单实例）· Swift CoreBluetooth（GATT 扫描、连接、通知、写入）· P-256 ECDH + AES-128-GCM（golang.org/x/crypto）
