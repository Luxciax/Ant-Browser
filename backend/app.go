package backend

import (
	"ant-chrome/backend/internal/automation"
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/database"
	"ant-chrome/backend/internal/launchcode"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
	"ant-chrome/backend/internal/secretstore"
	"context"
	"strings"
	"sync"
)

type quitMode uint8

const (
	quitModeFull quitMode = iota
	quitModeAppOnly
)

// App 应用结构体
type App struct {
	ctx             context.Context
	config          *config.Config
	db              *database.DB
	interceptor     *logger.MethodInterceptor
	browserMgr      *browser.Manager
	xrayMgr         *proxy.XrayManager
	clashMgr        *proxy.ClashManager
	singboxMgr      *proxy.SingBoxManager
	launchCodeSvc   *launchcode.LaunchCodeService
	launchServer    *launchcode.LaunchServer
	automationMgr   *automation.Manager
	speedScheduler  *browser.ProxySpeedScheduler
	backupScheduler *backupScheduler
	secretStore     *secretstore.Store
	workflowStore   *automation.WorkflowStore
	appRoot         string
	version         string

	forceQuit                     bool
	quitMode                      quitMode
	quitMu                        sync.RWMutex
	runtimeMu                     sync.RWMutex
	runtimeStopped                bool
	backgroundTaskCtx             context.Context
	backgroundTaskCancel          context.CancelFunc
	backgroundTasks               sync.WaitGroup
	backgroundTasksBlocked        bool
	maintenanceMu                 sync.Mutex
	bridgeMu                      sync.Mutex
	profileBridgeRefs             map[string]profileProxyBridgeRef
	deferredStartTargetsMu        sync.Mutex
	deferredStartTargets          map[string]deferredStartTargetsPlan
	automationTargetMu            sync.Mutex
	automationTargetCursor        map[string]string
	profileWindowMarkersMu        sync.Mutex
	profileWindowMarkers          map[string]*profileWindowMarker
	profileRuntimeOpsMu           sync.Mutex
	batchMu                       sync.RWMutex
	workflowSchedulerMu           sync.Mutex
	workflowActiveMu              sync.Mutex
	launchPlanMu                  sync.RWMutex
	kernelCapabilityMu            sync.Mutex
	runtimeEvidenceMu             sync.RWMutex
	profileRuntimeOps             map[string]*sync.Mutex
	browserProcessMonitors        map[string]*browserProcessMonitor
	launchReceipts                map[string]BrowserLaunchReceiptV2
	kernelBinaryDigestCache       map[string]kernelBinaryDigestCacheEntry
	runtimeEvidence               map[string]BrowserRuntimeEvidenceV2
	batchOperations               map[string]BrowserBatchOperation
	workflowActive                map[string]bool
	workflowSchedulerCancel       context.CancelFunc
	diagnosticsMu                 sync.Mutex
	browserDiagnostics            map[string]context.CancelFunc
	ipGeoGuardMu                  sync.Mutex
	ipGeoGuards                   map[string]context.CancelFunc
	incidentPersistMu             sync.Mutex
	incidentMu                    sync.Mutex
	incidents                     map[string]*diagnosticIncident
	incidentOrder                 []string
	incidentLoaded                bool
	incidentCtx                   context.Context
	incidentCancel                context.CancelFunc
	incidentWorkers               sync.WaitGroup
	incidentClosing               bool
	backupLocalConfigPathOverride string
	stopServicesOnce              sync.Once
	finalizeOnce                  sync.Once
}

// NewApp 创建新的应用实例
func NewApp(appRoot string, appVersion ...string) *App {
	version := ""
	if len(appVersion) > 0 {
		version = strings.TrimSpace(appVersion[0])
	}
	return &App{
		appRoot:                 strings.TrimSpace(appRoot),
		version:                 version,
		profileBridgeRefs:       make(map[string]profileProxyBridgeRef),
		deferredStartTargets:    make(map[string]deferredStartTargetsPlan),
		automationTargetCursor:  make(map[string]string),
		profileWindowMarkers:    make(map[string]*profileWindowMarker),
		profileRuntimeOps:       make(map[string]*sync.Mutex),
		browserProcessMonitors:  make(map[string]*browserProcessMonitor),
		launchReceipts:          make(map[string]BrowserLaunchReceiptV2),
		kernelBinaryDigestCache: make(map[string]kernelBinaryDigestCacheEntry),
		runtimeEvidence:         make(map[string]BrowserRuntimeEvidenceV2),
		batchOperations:         make(map[string]BrowserBatchOperation),
		workflowActive:          make(map[string]bool),
	}
}

func (a *App) appName() string {
	if a.config != nil {
		if name := strings.TrimSpace(a.config.App.Name); name != "" {
			return name
		}
	}
	return "Ant Browser"
}

func (a *App) appVersion() string {
	version := strings.TrimSpace(a.version)
	if version == "" {
		return "unknown"
	}
	return version
}
