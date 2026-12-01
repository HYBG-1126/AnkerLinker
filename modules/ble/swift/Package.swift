// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Ble",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Ble", type: .dynamic, targets: ["Ble"])],
    dependencies: [],
    targets: [
        .target(name: "Ble"),
    ],
    swiftLanguageModes: [.v5]
)
