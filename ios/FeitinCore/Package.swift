// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "FeitinCore",
    platforms: [
        .iOS(.v17),
        .macOS(.v14),
    ],
    products: [
        .library(
            name: "FeitinCore",
            targets: ["FeitinCore"]
        ),
    ],
    targets: [
        .target(
            name: "FeitinCore",
            path: "Sources/FeitinCore"
        ),
        .testTarget(
            name: "FeitinCoreTests",
            dependencies: ["FeitinCore"],
            path: "Tests/FeitinCoreTests"
        ),
    ]
)
