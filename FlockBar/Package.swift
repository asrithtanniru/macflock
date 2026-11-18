// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "FlockBar",
    platforms: [.macOS(.v13)],
    targets: [
        .executableTarget(name: "FlockBar", path: "Sources/FlockBar")
    ]
)
