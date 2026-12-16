# 待处理清单（Backlog / TODO）

## 交互体验与功能优化

- [x] **退出 / 关闭窗口确认弹窗增加「记住选择，下次不再提醒」功能**
  - **位置**：`frontend/src/App.tsx`（关闭确认弹窗）、`frontend/src/shared/utils/closeBehavior.ts`、`frontend/src/ui-v2/fish/FishSettingsPage.tsx`（通用与外观 → 点击关闭按钮时）
  - **状态**：已完成（支持记住最小化到托盘 / 仅退出应用 / 退出应用与浏览器，备份导入中仍强制二次确认，系统设置支持随时修改或恢复默认）。

## 后端与测试稳定性

- [x] **修复 `logger` 单测在 Windows 同毫秒时钟粒度下的偶发排序抖动**
  - **位置**：`backend/internal/logger/run_history.go`（`RunEntries`）与 `backend/internal/logger/evidence_test.go`（`TestRunHistorySurvivesOtherProfileFloodAndRetainsFault`）
  - **状态**：已完成（`RunEntries` 将受保护日志 `buf.important` 置于 `buf.entries` 之前以保证同毫秒 `sort.SliceStable` 稳定性，单测固定同毫秒时间戳并已通过 `go test -count=50` 回归验证）。
