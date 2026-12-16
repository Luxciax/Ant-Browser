import { Suspense, useEffect, useRef, useState } from "react";
import { BrowserRouter as Router } from "react-router-dom";
import { ThemeProvider } from "./shared/theme";
import { MODAL_EXIT_DURATION_MS, ToastContainer, Modal, Button, toast } from "./shared/components";
import { WarningCircle } from "./ui-v2/fish/AppIcons";
import {
  getCloseBehaviorPreference,
  setCloseBehaviorPreference,
  type CloseBehaviorPreference,
} from "./shared/utils/closeBehavior";
import { AppRoutes } from "./routes/AppRoutes";
import { lazyNamed } from "./routes/lazyNamed";
import { useNotificationStore } from "./store/notificationStore";
import { useBackupStore } from "./store/backupStore";
import { FishShell } from "./ui-v2/fish/FishShell";
import { installWailsOperationLogger } from "./utils/wailsOperationLogger";
import {
  ForceQuit as ForceQuitApp,
  QuitAppOnly as QuitAppOnlyApp,
} from "./wailsjs/go/main/App";
import {
  Environment,
  Quit,
  WindowHide,
  WindowMinimise,
} from "./wailsjs/runtime/runtime";

const QuickLaunchModal = lazyNamed(
  () => import("./modules/browser/components/QuickLaunchModal"),
  "QuickLaunchModal",
);

function useWailsNotifications() {
  const addNotification = useNotificationStore((s) => s.addNotification);

  useEffect(() => {
    const runtime = (window as any).runtime;
    if (!runtime?.EventsOn) return;

    const offCrashed = runtime.EventsOn(
      "browser:instance:crashed",
      (data: { profileId: string; profileName: string; error: string }) => {
        const action = data.profileId
          ? {
              type: "navigate" as const,
              label: "查看实例",
              path: `/browser/detail/${encodeURIComponent(data.profileId)}`,
            }
          : undefined;
        addNotification({
          type: "error",
          title: "实例异常退出",
          message: `「${data.profileName || data.profileId}」意外崩溃：${data.error}`,
          source: "runtime",
          dedupeKey: `browser:instance:crashed:${data.profileId}`,
          persistent: true,
          action,
        });
      },
    );

    const offBridgeFailed = runtime.EventsOn(
      "proxy:bridge:failed",
      (data: { profileId: string; profileName: string; error: string }) => {
        const action = data.profileId
          ? {
              type: "navigate" as const,
              label: "查看实例",
              path: `/browser/detail/${encodeURIComponent(data.profileId)}`,
            }
          : undefined;
        toast.warning(`「${data.profileName || data.profileId}」代理桥接失败，已直连启动`, 8_000, {
          title: "代理已降级直连",
          source: "runtime",
          dedupeKey: `proxy:bridge:failed:${data.profileId}`,
          persistent: true,
          action,
        });
      },
    );

    const offBridgeDied = runtime.EventsOn(
      "proxy:bridge:died",
      (data: { key: string; error: string }) => {
        addNotification({
          type: "warning",
          title: "连接池节点失效",
          message: `代理节点 ${data.key} 连接中断，相关实例可能无法访问网络`,
          source: "runtime",
          dedupeKey: `proxy:bridge:died:${data.key}`,
          persistent: true,
          action: {
            type: "navigate",
            label: "查看代理池",
            path: "/browser/proxy-pool",
          },
        });
      },
    );

    return () => {
      offCrashed?.();
      offBridgeFailed?.();
      offBridgeDied?.();
    };
  }, [addNotification]);
}

function useGlobalErrorNotifications() {
  const addNotification = useNotificationStore((s) => s.addNotification);

  useEffect(() => {
    const toMessage = (value: unknown) => {
      if (value instanceof Error) return value.message || String(value);
      if (typeof value === "string") return value;
      try {
        return JSON.stringify(value);
      } catch {
        return String(value);
      }
    };

    const handleError = (event: ErrorEvent) => {
      const message = event.message || toMessage(event.error) || "未知脚本错误";
      addNotification({
        type: "error",
        title: "前端异常",
        message,
        source: "frontend",
        dedupeKey: `frontend:error:${message.slice(0, 160)}`,
        persistent: true,
      });
    };

    const handleUnhandledRejection = (event: PromiseRejectionEvent) => {
      const message = toMessage(event.reason) || "未知 Promise 异常";
      addNotification({
        type: "error",
        title: "未处理异步异常",
        message,
        source: "frontend",
        dedupeKey: `frontend:rejection:${message.slice(0, 160)}`,
        persistent: true,
      });
    };

    window.addEventListener("error", handleError);
    window.addEventListener("unhandledrejection", handleUnhandledRejection);
    return () => {
      window.removeEventListener("error", handleError);
      window.removeEventListener("unhandledrejection", handleUnhandledRejection);
    };
  }, [addNotification]);
}

function CloseConfirmModal() {
  const [open, setOpen] = useState(false);
  const [platform, setPlatform] = useState("windows");
  const [rememberChoice, setRememberChoice] = useState(false);
  const [quittingAction, setQuittingAction] = useState<
    "app-only" | "app-and-browser" | null
  >(null);
  const closeActionTimerRef = useRef<number | null>(null);
  const platformRef = useRef("windows");
  const importInProgress = useBackupStore((s) => s.importInProgress);
  const importProgress = useBackupStore((s) => s.importProgress);
  const importMessage = useBackupStore((s) => s.importMessage);
  const supportsTray = platform === "windows";
  const quitting = quittingAction !== null;

  useEffect(() => {
    platformRef.current = platform;
  }, [platform]);

  useEffect(() => () => {
    if (closeActionTimerRef.current !== null) {
      window.clearTimeout(closeActionTimerRef.current);
    }
  }, []);

  const executeQuitAppOnlyImmediate = async () => {
    try {
      await QuitAppOnlyApp();
    } catch (error) {
      console.error("QuitAppOnly failed", error);
      setQuittingAction(null);
    }
  };

  const executeQuitAllImmediate = async () => {
    try {
      await Promise.race([
        ForceQuitApp(),
        new Promise((resolve) => setTimeout(resolve, 1200)),
      ]);
    } catch (error) {
      console.error("ForceQuit failed, falling back to runtime.Quit()", error);
    }
    Quit();
  };

  useEffect(() => {
    const runtime = (window as any).runtime;
    if (!runtime?.EventsOn) return;

    const off = runtime.EventsOn("app:request-close", () => {
      const backupImporting = useBackupStore.getState().importInProgress;
      if (!backupImporting) {
        const pref = getCloseBehaviorPreference();
        const canTray = platformRef.current === "windows";
        if (pref === "minimize" && canTray) {
          WindowHide();
          return;
        }
        if (pref === "quit-app-only") {
          void executeQuitAppOnlyImmediate();
          return;
        }
        if (pref === "quit-all") {
          void executeQuitAllImmediate();
          return;
        }
      }
      setQuittingAction(null);
      setRememberChoice(false);
      setOpen(true);
    });
    return () => {
      if (typeof off === "function") off();
    };
  }, []);

  useEffect(() => {
    const runtime = (window as any).runtime;
    if (!runtime?.Environment) return;
    let cancelled = false;

    Environment()
      .then((info) => {
        if (!cancelled && info?.platform) {
          setPlatform(info.platform);
        }
      })
      .catch(() => {});

    return () => {
      cancelled = true;
    };
  }, []);

  const closeModal = () => {
    if (quitting) return;
    setOpen(false);
  };

  const closeAfterAnimation = (action: () => void | Promise<void>) => {
    if (closeActionTimerRef.current !== null) return;

    setOpen(false);
    closeActionTimerRef.current = window.setTimeout(() => {
      closeActionTimerRef.current = null;
      void action();
    }, MODAL_EXIT_DURATION_MS);
  };

  const persistIfChecked = (pref: CloseBehaviorPreference) => {
    if (!importInProgress && rememberChoice) {
      setCloseBehaviorPreference(pref);
    }
  };

  const handleMinimize = () => {
    if (quitting) return;
    persistIfChecked("minimize");
    closeAfterAnimation(() => {
      if (supportsTray) {
        WindowHide();
        return;
      }
      WindowMinimise();
    });
  };

  const handleQuitAppOnly = () => {
    persistIfChecked("quit-app-only");
    setQuittingAction("app-only");
    closeAfterAnimation(executeQuitAppOnlyImmediate);
  };

  const handleQuitAppAndBrowsers = () => {
    persistIfChecked("quit-all");
    setQuittingAction("app-and-browser");
    closeAfterAnimation(executeQuitAllImmediate);
  };

  return (
    <Modal
      open={open}
      onClose={closeModal}
      title={importInProgress ? "关闭应用确认" : "关闭应用"}
      width={importInProgress ? "360px" : "420px"}
      closable={!quitting}
    >
      <div className="flex flex-col items-center pt-2 pb-5 px-4">
        <div
          className="w-12 h-12 rounded-full flex items-center justify-center mb-4"
          style={{
            background: importInProgress ? "var(--amber-soft, #fef3c7)" : "var(--red-soft, #fee2e2)",
            color: importInProgress ? "var(--amber, #d97706)" : "var(--red, #dc2626)",
          }}
        >
          <WarningCircle size={24} weight="duotone" />
        </div>
        {importInProgress && (
          <h3 className="text-lg font-medium text-[var(--color-text-primary)] mb-2">
            正在导入备份，是否关闭？
          </h3>
        )}
        {importInProgress ? (
          <p className="text-sm text-[var(--color-text-secondary)] text-center mb-6">
            当前正在导入备份
            {importProgress > 0 ? `（${importProgress}%）` : ""}。
            <br />
            {importMessage || "强制关闭会中断本次导入，是否仍要关闭应用？"}
          </p>
        ) : (
          <p className="mb-4 text-sm text-center text-[var(--color-text-secondary)]">
            可最小化到托盘、仅退出应用，或连同浏览器一起关闭。
          </p>
        )}

        {!importInProgress ? (
          <label
            className="w-full flex items-center gap-2.5 px-3 py-2.5 mb-4 rounded-xl cursor-pointer select-none text-xs"
            style={{
              background: "var(--surface-soft, rgba(128,128,128,0.08))",
              border: "1px solid var(--line, rgba(128,128,128,0.18))",
              color: "var(--text-2, var(--color-text-secondary))",
            }}
          >
            <input
              type="checkbox"
              checked={rememberChoice}
              disabled={quitting}
              onChange={(event) => setRememberChoice(event.target.checked)}
              style={{ width: 15, height: 15, accentColor: "var(--accent)", cursor: "pointer" }}
            />
            <span className="flex flex-col leading-snug">
              <strong style={{ color: "var(--text, var(--color-text-primary))", fontWeight: 600 }}>
                记住我的选择，下次不再提醒
              </strong>
              <span style={{ fontSize: 11, opacity: 0.78 }}>
                后续可随时在「系统设置 → 通用与外观」中修改
              </span>
            </span>
          </label>
        ) : null}

        <div
          className={`w-full ${importInProgress ? "flex gap-3" : "flex flex-col gap-2"}`}
        >
          {importInProgress ? (
            <>
              <Button
                variant="secondary"
                className="flex-1"
                onClick={closeModal}
                disabled={quitting}
              >
                继续加载
              </Button>
              <Button
                variant="danger"
                className="flex-1"
                onClick={handleQuitAppAndBrowsers}
                loading={quittingAction === "app-and-browser"}
              >
                仍要关闭
              </Button>
            </>
          ) : (
            <>
              <Button
                variant="secondary"
                className="w-full"
                onClick={supportsTray ? handleMinimize : closeModal}
                disabled={quitting}
              >
                {supportsTray ? "最小化到托盘" : "取消"}
              </Button>
              <Button
                className="w-full"
                onClick={handleQuitAppOnly}
                loading={quittingAction === "app-only"}
                disabled={quitting}
              >
                仅退出应用
              </Button>
              <Button
                variant="danger"
                className="w-full"
                onClick={handleQuitAppAndBrowsers}
                loading={quittingAction === "app-and-browser"}
                disabled={quitting}
              >
                退出应用与浏览器
              </Button>
            </>
          )}
        </div>
      </div>
    </Modal>
  );
}

function AppFrame({
  onOpenQuickLaunch,
}: {
  onOpenQuickLaunch: () => void;
}) {
  const content = (
    <Suspense
      fallback={
        <div className="bp-content">
          <div className="fish-empty">
            <strong>页面加载中</strong>
            <span>正在初始化工作台视图…</span>
          </div>
        </div>
      }
    >
      <AppRoutes />
    </Suspense>
  );

  return <FishShell onOpenQuickLaunch={onOpenQuickLaunch}>{content}</FishShell>;
}

function App() {
  useEffect(() => {
    installWailsOperationLogger();
  }, []);
  useWailsNotifications();
  useGlobalErrorNotifications();
  const [quickLaunchOpen, setQuickLaunchOpen] = useState(false);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.isComposing) return;
      if (!(event.ctrlKey || event.metaKey)) return;
      if (event.key.toLowerCase() !== "k") return;
      event.preventDefault();
      setQuickLaunchOpen((prev) => !prev);
    };

    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, []);

  return (
    <ThemeProvider>
      <Router>
        <AppFrame
          onOpenQuickLaunch={() => setQuickLaunchOpen(true)}
        />
        <ToastContainer />
        <CloseConfirmModal />
        <Suspense fallback={null}>
          {quickLaunchOpen ? (
            <QuickLaunchModal
              open={quickLaunchOpen}
              onClose={() => setQuickLaunchOpen(false)}
            />
          ) : null}
        </Suspense>
      </Router>
    </ThemeProvider>
  );
}

export default App;
