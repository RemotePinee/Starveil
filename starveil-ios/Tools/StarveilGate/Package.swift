// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "StarveilGate",
    platforms: [.macOS(.v13)],
    targets: [
        .executableTarget(
            name: "StarveilGate",
            path: "Sources/StarveilGate"
        )
    ],
    swiftLanguageModes: [.v6]
)
