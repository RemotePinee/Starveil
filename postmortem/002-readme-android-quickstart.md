# 002: README Android 快速开始命令目录名不存在且 JDK 版本与 CI 不一致

日期：2026-12-27 · 平台：Android / 文档 · 严重级别：P3 · 版本：—

## 现象

照着 README「快速开始 → Android 客户端」操作会直接失败：

- `cd starveil-android` 指向的目录在仓库里不存在（仓库名是 `Starveil`）。
- README 要求 JDK 17，但 `.github/workflows/android.yml` 的 `actions/setup-java` 使用 Java 21，注释也写明与本地 Android Studio 自带的 JBR 21 保持一致。

## 根因

README 的快速开始段落是早期复制/改名前留下的文案，没有随仓库目录改名和 CI JDK 升级同步更新，也没有机器检查把文档里的命令/版本与 CI 配置对齐。

## 修复

- `README.md`：Android 客户端要求改为 JDK 21，并注明与 CI 一致。
- `README.md`：把 `cd starveil-android` 改为 `cd Starveil`。

## 验证

- 提交时未记录自动验证；改动仅涉及 README 文案与新增复盘，未运行 Android 闸门。

## 教训

- 改仓库目录名或升级 CI 工具链版本时，同步 grep README 中的旧目录名和版本号。
- 文档里的命令与版本号应与 CI 配置保持单一真源，评审时对照 `.github/workflows/` 检查。

## 相关

- 提交：见本次提交
- 文件：`README.md`、`.github/workflows/android.yml`
