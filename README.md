# AnkerLinker · 安克万连

macOS 原生的安克设备管理与扩展坞接口监控工具，使用 Go + MyGo 构建。

## 功能

- 自动发现并连接附近的安克充电器，实时查看端口电压、电流和功率。
- 控制端口开关、充电模式、屏幕亮度、熄屏时间和屏幕旋转。
- 自动识别安克雷电/USB4 扩展坞，显示工作状态、链路速率、固件和系统供电。
- 逐个显示扩展坞的物理接口，以及当前连接的电脑、显示器、USB 设备或存储卡。
- 根据系统硬件拓扑自动更新设备与接口的对应关系，无需手动校准。
- SD 与 microSD 分开显示；设备无法识别时明确标记，不猜测连接位置。
- 内嵌 3D 模型，点击接口列表可在模型上定位对应接口。
- 支持多设备管理、断线自动重连、菜单栏快速面板和窗口状态记忆。

## 运行要求

- macOS 13 或更高版本
- Apple Silicon（arm64）
- 开发需要 Go 1.27+ 和 Xcode Command Line Tools

## 开发与测试

```bash
go run .
CGO_ENABLED=0 go test ./...
go tool mygo native check modules/ble
```

## 打包 DMG

```bash
go tool mygo build
```

产物位于 `build/darwin-arm64/`：

- `AnkerLinker.app`
- `ankerlinker-<版本>-arm64.dmg`

构建会编译 Swift 蓝牙模块、进行 ad-hoc 签名，并生成应用和 DMG。


## 示例
![dock.png](resources/imgs/Example/dock.png)


## 本地数据

- `~/Library/Application Support/AnkerLinker/prefs.json`：设备列表与应用设置。
- `~/Library/Logs/AnkerLinker/connection.log`：扫描、连接和错误日志。

## 常见问题

- **无法连接设备**：充电器同一时间只能连接一个主机，请先断开手机 App 或其他电脑。
- **没有蓝牙权限**：前往「系统设置 → 隐私与安全性 → 蓝牙」允许 AnkerLinker。
- **重新打包后再次询问权限**：签名变化导致，属于正常现象。
- **更新后无法启动**：先完全退出旧版本，避免单实例锁阻止新进程。
- **Gatekeeper 拦截**：右键应用选择「打开」，或执行：

```bash
xattr -dr com.apple.quarantine /Applications/AnkerLinker.app
```

## 加群
![WeChatGroup1.png](resources/imgs/HowToReachMe/WeChatGroup1.png)

## 技术栈

Go 1.27 · MyGo v0.10 · Swift CoreBluetooth

## 许可证

本项目采用 [PolyForm Noncommercial License 1.0.0](LICENSE)。

- 允许个人学习、研究、测试及其他非商业用途。
- 商业使用需事先获得项目作者的书面授权。
