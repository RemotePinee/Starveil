// swift-tools-version: 6.0
import PackageDescription

let coreCommon = Target.target(
    name: "CoreCommon",
    path: "Packages/StarveilCore/Sources/CoreCommon"
)

let coreModel = Target.target(
    name: "CoreModel",
    dependencies: ["CoreCommon"],
    path: "Packages/StarveilCore/Sources/CoreModel"
)

let coreNetwork = Target.target(
    name: "CoreNetwork",
    dependencies: ["CoreModel", "CoreCommon"],
    path: "Packages/StarveilCore/Sources/CoreNetwork"
)

let coreHongguo = Target.target(
    name: "CoreHongguo",
    dependencies: ["CoreCommon"],
    path: "Packages/StarveilCore/Sources/CoreHongguo"
)

let starveilData = Target.target(
    name: "StarveilData",
    dependencies: ["CoreNetwork", "CoreModel", "CoreCommon"],
    path: "Packages/StarveilCore/Sources/CoreData"
)

let coreDesignSystem = Target.target(
    name: "CoreDesignSystem",
    dependencies: ["CoreCommon"],
    path: "Packages/StarveilCore/Sources/CoreDesignSystem",
    resources: [.process("Resources")]
)

func featureTarget(name: String, extraDeps: [Target.Dependency] = []) -> Target {
    Target.target(
        name: name,
        dependencies: ["CoreDesignSystem", "StarveilData", "CoreModel", "CoreCommon"] + extraDeps,
        path: "Packages/StarveilFeatures/Sources/\(name)"
    )
}

let featureNames = [
    "FeatureHome",
    "FeatureShortplay",
    "FeatureUser",
    "FeatureTopic",
    "FeatureLive",
    "FeaturePay",
    "FeatureRank",
    "FeatureDetail",
    "FeatureAssistant"
]

let featureTargets: [Target] = featureNames.map { featureTarget(name: $0) } + [
    featureTarget(name: "FeaturePlayer", extraDeps: ["CoreHongguo"])
]

let appKitTarget = Target.target(
    name: "StarveilAppKit",
    dependencies: [
        "CoreCommon", "CoreModel", "CoreNetwork", "CoreHongguo", "StarveilData", "CoreDesignSystem",
        "FeatureHome", "FeatureShortplay", "FeaturePlayer", "FeatureUser", "FeatureTopic",
        "FeatureLive", "FeaturePay", "FeatureRank", "FeatureDetail", "FeatureAssistant"
    ],
    path: "App/Kit"
)

let package = Package(
    name: "Starveil",
    platforms: [.iOS(.v16), .macOS(.v13)],
    products: [
        .library(name: "StarveilAppKit", targets: ["StarveilAppKit"])
    ],
    targets: [
        coreCommon,
        coreModel,
        coreNetwork,
        coreHongguo,
        starveilData,
        coreDesignSystem
    ] + featureTargets + [
        appKitTarget,
        .testTarget(
            name: "CoreCommonTests",
            dependencies: ["CoreCommon"],
            path: "Tests/CoreCommonTests"
        ),
        .testTarget(
            name: "CoreModelTests",
            dependencies: ["CoreModel"],
            path: "Tests/CoreModelTests"
        ),
        .testTarget(
            name: "CoreDesignSystemTests",
            dependencies: ["CoreDesignSystem"],
            path: "Tests/CoreDesignSystemTests"
        ),
        .testTarget(
            name: "CoreNetworkTests",
            dependencies: ["CoreNetwork", "CoreModel"],
            path: "Tests/CoreNetworkTests",
            resources: [.copy("../ContractFixtures")]
        ),
        .testTarget(
            name: "CoreDataTests",
            dependencies: ["StarveilData", "CoreModel"],
            path: "Tests/CoreDataTests"
        ),
        .testTarget(
            name: "CoreHongguoTests",
            dependencies: ["CoreHongguo"],
            path: "Tests/CoreHongguoTests"
        ),
        .testTarget(
            name: "FeaturePlayerTests",
            dependencies: ["FeaturePlayer", "CoreHongguo"],
            path: "Tests/FeaturePlayerTests"
        ),
        .testTarget(
            name: "FeaturePayTests",
            dependencies: ["FeaturePay", "StarveilAppKit", "StarveilData", "CoreNetwork", "CoreModel", "CoreCommon"],
            path: "Tests/FeaturePayTests"
        )
    ],
    swiftLanguageModes: [.v6]
)
