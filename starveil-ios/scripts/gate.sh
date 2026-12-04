#!/bin/sh
# Starveil iOS 唯一质量闸门：对标根目录 ./gradlew check。
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ios_root=$(CDPATH= cd -- "$script_dir/.." && pwd)
cd "$ios_root"

resolve_swiftlint() {
    if [ -x "$HOME/DevEnv/bin/swiftlint" ]; then
        printf '%s' "$HOME/DevEnv/bin/swiftlint"
        return 0
    fi
    if command -v swiftlint >/dev/null 2>&1; then
        command -v swiftlint
        return 0
    fi
    echo "[gate] 错误: 未找到 swiftlint（优先查找 \$HOME/DevEnv/bin/swiftlint）" >&2
    return 1
}

SWIFTLINT_BIN=$(resolve_swiftlint)

echo "[gate 1/4] SwiftLint 严格检查..."
"$SWIFTLINT_BIN" lint --strict --config "$ios_root/.swiftlint.yml" "$ios_root"

echo "[gate 2/4] StarveilGate（行数/依赖图/安全基线/View.body/豁免审计）..."
swift run --package-path "$ios_root/Tools/StarveilGate" -Xswiftc -warnings-as-errors StarveilGate

echo "[gate 3/4] SwiftPM 严格并发编译与单元测试（零警告）..."
swift test --package-path "$ios_root" -Xswiftc -warnings-as-errors

if command -v xcodebuild >/dev/null 2>&1 && [ -d "$ios_root/Starveil.xcodeproj" ]; then
    echo "[gate 4/4] xcodebuild iOS 模拟器构建校验..."
    xcodebuild -project "$ios_root/Starveil.xcodeproj" \
        -scheme Starveil \
        -destination 'generic/platform=iOS Simulator' \
        CODE_SIGNING_ALLOWED=NO \
        build
else
    echo "[gate 4/4] 未检测到 Starveil.xcodeproj，跳过 xcodebuild 宿主壳校验（SwiftPM 全量已覆盖）"
fi

echo "[gate] Starveil iOS 全部闸门通过"
