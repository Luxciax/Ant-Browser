package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/logger"
	"encoding/json"
	"fmt"
	"strings"
)

type BrowserFingerprintCheckResult struct {
	ProfileId   string                         `json:"profileId"`
	Status      string                         `json:"status"`
	Issues      []string                       `json:"issues"`
	Limitations []string                       `json:"limitations"`
	Runtime     BrowserFingerprintRuntimeInfo  `json:"runtime"`
	Expected    BrowserFingerprintExpectedInfo `json:"expected"`
}

type BrowserFingerprintRuntimeInfo struct {
	AvailWidth          int                           `json:"availWidth"`
	AvailHeight         int                           `json:"availHeight"`
	Worker              *BrowserFingerprintWorkerInfo `json:"worker,omitempty"`
	Iframe              *BrowserFingerprintWorkerInfo `json:"iframe,omitempty"`
	SharedWorker        *BrowserFingerprintWorkerInfo `json:"sharedWorker,omitempty"`
	ServiceWorker       BrowserFingerprintContextStatus `json:"serviceWorker"`
	Language            string                        `json:"language"`
	Languages           []string                      `json:"languages"`
	Timezone            string                        `json:"timezone"`
	HardwareConcurrency int                           `json:"hardwareConcurrency"`
	DeviceMemory        float64                       `json:"deviceMemory"`
	MaxTouchPoints      int                           `json:"maxTouchPoints"`
	DoNotTrack          string                        `json:"doNotTrack"`
	MediaDeviceCount    int                           `json:"mediaDeviceCount"`
	Platform            string                        `json:"platform"`
	UserAgent           string                        `json:"userAgent"`
	UserAgentData       string                        `json:"userAgentData"`
	Webdriver           bool                          `json:"webdriver"`
	ScreenWidth         int                           `json:"screenWidth"`
	ScreenHeight        int                           `json:"screenHeight"`
	ColorDepth          int                           `json:"colorDepth"`
	InnerWidth          int                           `json:"innerWidth"`
	InnerHeight         int                           `json:"innerHeight"`
	OuterWidth          int                           `json:"outerWidth"`
	OuterHeight         int                           `json:"outerHeight"`
	DevicePixelRatio    float64                       `json:"devicePixelRatio"`
	WebGLVendor         string                        `json:"webglVendor"`
	WebGLRenderer       string                        `json:"webglRenderer"`
	CanvasHash          string                        `json:"canvasHash"`
	AudioHash           string                        `json:"audioHash"`
	ClientRectsHash     string                        `json:"clientRectsHash"`
	Plugins             []string                      `json:"plugins"`
}

type BrowserFingerprintContextStatus struct {
	Applicable          bool     `json:"applicable"`
	Executed            bool     `json:"executed"`
	Language            string   `json:"language,omitempty"`
	Languages           []string `json:"languages,omitempty"`
	Timezone            string   `json:"timezone,omitempty"`
	HardwareConcurrency int      `json:"hardwareConcurrency,omitempty"`
	Platform            string   `json:"platform,omitempty"`
	UserAgent           string   `json:"userAgent,omitempty"`
	Error               string   `json:"error,omitempty"`
}


type BrowserFingerprintExpectedInfo struct {
	ScreenWidth         string `json:"screenWidth"`
	ScreenHeight        string `json:"screenHeight"`
	AvailWidth          string `json:"availWidth"`
	AvailHeight         string `json:"availHeight"`
	DevicePixelRatio    string `json:"devicePixelRatio"`
	Language            string `json:"language"`
	AcceptLanguage      string `json:"acceptLanguage"`
	Timezone            string `json:"timezone"`
	HardwareConcurrency string `json:"hardwareConcurrency"`
	DeviceMemory        string `json:"deviceMemory"`
	ColorDepth          string `json:"colorDepth"`
	TouchPoints         string `json:"touchPoints"`
	WindowSize          string `json:"windowSize"`
	Brand               string `json:"brand"`
	BrandVersion        string `json:"brandVersion"`
	Platform            string `json:"platform"`
	PlatformVersion     string `json:"platformVersion"`
	Seed                string `json:"seed"`
	DisableSpoofing     string `json:"disableSpoofing"`
	WebRTCPolicy        string `json:"webrtcPolicy"`
	DoNotTrack          string `json:"doNotTrack"`
	MediaDevices        string `json:"mediaDevices"`
	CanvasNoise         string `json:"canvasNoise"`
	AudioNoise          string `json:"audioNoise"`
	ClientRectsNoise    string `json:"clientRectsNoise"`
	FontList            string `json:"fontList"`
	WebGLVendor         string `json:"webglVendor"`
	WebGLRenderer       string `json:"webglRenderer"`
}

func (a *App) BrowserProfileFingerprintCheck(profileId string) (*BrowserFingerprintCheckResult, error) {
	result, _, err := a.checkFingerprintWithEvidence(profileId)
	return result, err
}

func (a *App) checkFingerprintWithEvidence(profileId string) (*BrowserFingerprintCheckResult, *BrowserRuntimeEvidenceV2, error) {
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return nil, nil, fmt.Errorf("实例 ID 不能为空")
	}

	unlock := a.lockProfileRuntimeOperation(profileId)
	defer unlock()
	profile, err := a.fingerprintCheckRuntimeProfileSnapshot(profileId, detectBrowserRuntimeByUserDataDir, browserDebugPortReady)
	if err != nil {
		return nil, nil, err
	}
	if browser.NormalizeProfileRuntimeState(profile) != browser.RuntimeRunning || !profile.DebugReady || profile.DebugPort <= 0 {
		return nil, nil, fmt.Errorf("实例未处于可自测状态，请先启动实例并等待调试端口就绪")
	}
	if err := probeBrowserDebugPort(profile.DebugPort, browserDebugProbeTimeout); err != nil {
		return nil, nil, fmt.Errorf("实例调试端口不可用，请重启实例后再试: %w", err)
	}

	runtimeInfo, err := evaluateBrowserFingerprintRuntime(profile.DebugPort)
	if err != nil {
		return nil, nil, err
	}
	expected := a.fingerprintExpectedForProfile(profile.ProfileId, profile, a.fingerprintCheckExpectedArgsFromProfile(profile))
	status, issues := assessFingerprintRuntime(runtimeInfo, expected)
	logger.New("Fingerprint").Info("基础指纹自测完成", logger.F("profile_id", profile.ProfileId), logger.F("status", status), logger.F("issues", issues))
	result := &BrowserFingerprintCheckResult{
		ProfileId: profile.ProfileId,
		Status:    status, Issues: issues, Limitations: []string{"仅验证基础配置及受支持上下文一致性，不代表第三方检测认证", "Service Worker 仅在存在受控探测端点时执行；Canvas/Audio/WebRTC、字体、跨平台完整性仍需专项实测"},
		Runtime:  runtimeInfo,
		Expected: expected,
	}
	evidence := buildRuntimeEvidenceV2(result)
	a.attachRuntimeEvidenceContext(&evidence, profile)
	a.storeRuntimeEvidence(evidence)
	return result, &evidence, nil
}

func (a *App) fingerprintCheckRuntimeProfileSnapshot(profileId string, detector func(string) (browserRuntimeDetection, bool), debugPortReady func(int) bool) (*BrowserProfile, error) {
	if a == nil || a.browserMgr == nil {
		return nil, fmt.Errorf("浏览器管理器未初始化")
	}
	profileId = strings.TrimSpace(profileId)
	if profileId == "" {
		return nil, fmt.Errorf("实例 ID 不能为空")
	}
	if detector == nil {
		detector = detectBrowserRuntimeByUserDataDir
	}
	if debugPortReady == nil {
		debugPortReady = browserDebugPortReady
	}

	a.browserMgr.Mutex.Lock()

	profile := a.browserMgr.Profiles[profileId]
	if profile == nil {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("实例不存在: %s", profileId)
	}
	a.ensureProfileLaunchCode(profile)
	if shouldDetectExternalBrowserRuntime(profile) {
		userDataDir := a.browserMgr.ResolveUserDataDir(profile)
		if detection, ok := detector(userDataDir); ok && detection.DebugReady {
			a.markProfileRunningLocked(profileId, profile, nil, detection.PID, detection.DebugPort, true, "")
			logger.New("Browser").Warn("指纹自测前发现同一用户数据目录浏览器已运行，已同步实例状态",
				logger.F("profile_id", profileId),
				logger.F("user_data_dir", userDataDir),
				logger.F("pid", detection.PID),
				logger.F("debug_port", detection.DebugPort),
			)
		}
	}
	probeDebugPort := 0
	if browser.NormalizeProfileRuntimeState(profile) == browser.RuntimeRunning && profile.Running && !profile.DebugReady && profile.DebugPort > 0 {
		probeDebugPort = profile.DebugPort
	}
	snapshot := copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()

	debugReadyChanged := false
	if probeDebugPort > 0 && debugPortReady(probeDebugPort) {
		a.browserMgr.Mutex.Lock()
		profile = a.browserMgr.Profiles[profileId]
		if profile == nil {
			a.browserMgr.Mutex.Unlock()
			return nil, fmt.Errorf("实例不存在: %s", profileId)
		}
		if profile != nil && browser.NormalizeProfileRuntimeState(profile) == browser.RuntimeRunning && profile.Running && profile.DebugPort == probeDebugPort && !profile.DebugReady {
			a.markProfileDebugReadyLocked(profile, probeDebugPort)
			debugReadyChanged = true
			logger.New("Browser").Warn("指纹自测前发现调试端口已就绪，已同步实例调试状态",
				logger.F("profile_id", profileId),
				logger.F("debug_port", probeDebugPort),
			)
		}
		snapshot = copyBrowserProfileSnapshot(profile)
		a.browserMgr.Mutex.Unlock()
	}
	if debugReadyChanged && snapshot != nil && snapshot.DebugReady {
		if a.launchServer != nil {
			a.launchServer.SetActiveProfile(snapshot)
		}
		a.emitBrowserInstanceUpdated(snapshot)
	}
	return snapshot, nil
}

func browserDebugPortReady(debugPort int) bool {
	return debugPort > 0 && probeBrowserDebugPort(debugPort, browserDebugProbeTimeout) == nil
}

func evaluateBrowserFingerprintRuntime(debugPort int) (BrowserFingerprintRuntimeInfo, error) {
	const expression = `(async function(){
  function hashString(input) {
    var hash = 2166136261;
    var text = String(input || '');
    for (var i = 0; i < text.length; i++) {
      hash ^= text.charCodeAt(i);
      hash += (hash << 1) + (hash << 4) + (hash << 7) + (hash << 8) + (hash << 24);
    }
    return ('00000000' + (hash >>> 0).toString(16)).slice(-8);
  }
  function canvasHash() {
    var canvas = document.createElement('canvas');
    canvas.width = 280;
    canvas.height = 80;
    var ctx = canvas.getContext('2d');
    if (!ctx) return '';
    ctx.textBaseline = 'top';
    ctx.font = '16px Arial';
    ctx.fillStyle = '#f60';
    ctx.fillRect(4, 4, 120, 32);
    ctx.fillStyle = '#069';
    ctx.fillText('ant fingerprint 自测', 8, 10);
    ctx.strokeStyle = 'rgba(120, 60, 200, .8)';
    ctx.arc(160, 40, 28, 0, Math.PI * 2, true);
    ctx.stroke();
    return hashString(canvas.toDataURL());
  }
  async function audioHash() {
    try {
      var AudioContextCtor = window.OfflineAudioContext || window.webkitOfflineAudioContext;
      if (!AudioContextCtor) return '';
      var context = new AudioContextCtor(1, 44100, 44100);
      var oscillator = context.createOscillator();
      var compressor = context.createDynamicsCompressor();
      oscillator.type = 'triangle';
      oscillator.frequency.value = 10000;
      compressor.threshold.value = -50;
      compressor.knee.value = 40;
      compressor.ratio.value = 12;
      compressor.attack.value = 0;
      compressor.release.value = 0.25;
      oscillator.connect(compressor);
      compressor.connect(context.destination);
      oscillator.start(0);
      var buffer = await context.startRendering();
      var data = buffer.getChannelData(0).slice(4500, 5000);
      return hashString(Array.prototype.map.call(data, function (value) { return value.toFixed(6); }).join(','));
    } catch (e) {
      return '';
    }
  }
  function clientRectsHash() {
    var node = document.createElement('div');
    node.style.cssText = 'position:absolute;left:-9999px;top:-9999px;width:180px;font:13px Arial;line-height:17px;';
    node.textContent = 'ant fingerprint client rects check';
    document.body.appendChild(node);
    var rects = Array.prototype.map.call(node.getClientRects(), function (rect) {
      return [rect.x, rect.y, rect.width, rect.height].map(function (value) { return Number(value).toFixed(3); }).join(':');
    }).join('|');
    document.body.removeChild(node);
    return hashString(rects);
  }
  async function mediaDeviceCount() {
    try {
      if (!navigator.mediaDevices || !navigator.mediaDevices.enumerateDevices) return 0;
      var devices = await navigator.mediaDevices.enumerateDevices();
      return devices ? devices.length : 0;
    } catch (e) {
      return 0;
    }
  }
  function contextSnapshot(target) {
    return {
      applicable: true,
      executed: true,
      language: target.navigator.language || '',
      languages: Array.prototype.slice.call(target.navigator.languages || []),
      timezone: (target.Intl.DateTimeFormat().resolvedOptions() || {}).timeZone || '',
      hardwareConcurrency: target.navigator.hardwareConcurrency || 0,
      platform: target.navigator.platform || '',
      userAgent: target.navigator.userAgent || ''
    };
  }
  async function iframeInfo() {
    var frame;
    try {
      frame = document.createElement('iframe');
      frame.style.display = 'none';
      frame.src = 'about:blank';
      document.documentElement.appendChild(frame);
      var value = contextSnapshot(frame.contentWindow);
      frame.remove();
      return value;
    } catch (e) {
      if (frame) frame.remove();
      return {applicable:true, executed:false, error:'Iframe probe failed'};
    }
  }
  async function workerInfo() {
    if (typeof Worker === 'undefined') return {applicable:false, executed:false, error:'Worker unavailable'};
    return new Promise(function(resolve) {
      var worker, url, timer;
      function finish(value) { clearTimeout(timer); if(worker) worker.terminate(); if(url) URL.revokeObjectURL(url); resolve(value); }
      try {
        url = URL.createObjectURL(new Blob(["postMessage({applicable:true,executed:true,language:navigator.language,languages:Array.from(navigator.languages),timezone:Intl.DateTimeFormat().resolvedOptions().timeZone,hardwareConcurrency:navigator.hardwareConcurrency,platform:navigator.platform,userAgent:navigator.userAgent})"], {type:'text/javascript'}));
        worker = new Worker(url);
        worker.onmessage = function(e) { finish(e.data); };
        worker.onerror = function() { finish({applicable:true,executed:false,error:'Worker blocked or failed'}); };
        timer = setTimeout(function() { finish({applicable:true,executed:false,error:'Worker timeout'}); }, 1000);
      } catch(e) { finish({applicable:true,executed:false,error:'Worker unavailable or restricted by CSP'}); }
    });
  }
  async function sharedWorkerInfo() {
    if (typeof SharedWorker === 'undefined') return {applicable:false, executed:false, error:'SharedWorker unavailable'};
    return new Promise(function(resolve) {
      var worker, url, timer;
      function finish(value) { clearTimeout(timer); try { if(worker && worker.port) worker.port.close(); } catch(e){} if(url) URL.revokeObjectURL(url); resolve(value); }
      try {
        url = URL.createObjectURL(new Blob(["onconnect=function(e){var p=e.ports[0];p.postMessage({applicable:true,executed:true,language:navigator.language,languages:Array.from(navigator.languages),timezone:Intl.DateTimeFormat().resolvedOptions().timeZone,hardwareConcurrency:navigator.hardwareConcurrency,platform:navigator.platform,userAgent:navigator.userAgent});}"], {type:'text/javascript'}));
        worker = new SharedWorker(url);
        worker.port.onmessage = function(e) { finish(e.data); };
        worker.port.onmessageerror = function() { finish({applicable:true,executed:false,error:'SharedWorker message failed'}); };
        worker.port.start();
        timer = setTimeout(function() { finish({applicable:true,executed:false,error:'SharedWorker timeout'}); }, 1000);
      } catch(e) { finish({applicable:true,executed:false,error:'SharedWorker blocked or failed'}); }
    });
  }
  async function serviceWorkerInfo() {
    var applicable = window.isSecureContext === true && navigator.serviceWorker != null;
    if (!applicable) return {applicable:false, executed:false, error:'ServiceWorker not applicable in this context'};
    return new Promise(function(resolve) {
      var settled = false;
      function done(val) { if (!settled) { settled = true; clearTimeout(guard); resolve(val); } }
      var guard = setTimeout(function() { done({applicable:true, executed:false, error:'ServiceWorker probe timeout'}); }, 2000);
      (async function() {
        try {
          var probeUrl = '/ant-sw-probe.js';
          var head = await fetch(probeUrl, {cache:'no-store'});
          if (!head || !head.ok) { done({applicable:true, executed:false, error:'Controlled ServiceWorker probe endpoint required'}); return; }
          var reg = await navigator.serviceWorker.register(probeUrl, {scope:'/'});
          var sw = reg.active || reg.waiting || reg.installing;
          if (sw && sw.state !== 'activated') {
            await new Promise(function(res) {
              var timer = setTimeout(res, 1200);
              sw.addEventListener('statechange', function() {
                if (sw.state === 'activated' || sw.state === 'redundant') { clearTimeout(timer); res(); }
              });
            });
          }
          var target = reg.active || navigator.serviceWorker.controller;
          if (!target) { done({applicable:true, executed:false, error:'ServiceWorker did not activate'}); return; }
          var snapshot = await new Promise(function(res) {
            var ch = new MessageChannel();
            var timer = setTimeout(function() { res({applicable:true, executed:false, error:'ServiceWorker message timeout'}); }, 1200);
            ch.port1.onmessage = function(ev) { clearTimeout(timer); res(ev.data); };
            target.postMessage({type:'ant-fp-probe'}, [ch.port2]);
          });
          try { await reg.unregister(); } catch(e) {}
          done(snapshot);
        } catch (e) {
          done({applicable:true, executed:false, error:'Controlled ServiceWorker probe endpoint required'});
        }
      })();
    });
  }
  async function mediaDeviceCountSafe() {
    return Promise.race([mediaDeviceCount(), new Promise(function(r) { setTimeout(function() { r(0); }, 1000); })]);
  }
  async function audioHashSafe() {
    return Promise.race([audioHash(), new Promise(function(r) { setTimeout(function() { r(''); }, 1500); })]);
  }
  var iframe = await iframeInfo();
  var worker = await workerInfo();
  var sharedWorker = await sharedWorkerInfo();
  var serviceWorker = await serviceWorkerInfo();
  var mediaCount = await mediaDeviceCountSafe();
  var audioVal = await audioHashSafe();
  var gl = document.createElement('canvas').getContext('webgl') || document.createElement('canvas').getContext('experimental-webgl');
  var debug = gl && gl.getExtension('WEBGL_debug_renderer_info');
  return JSON.stringify({
    worker: worker,
    iframe: iframe,
    sharedWorker: sharedWorker,
    serviceWorker: serviceWorker,
    language: navigator.language || '',
    languages: Array.prototype.slice.call(navigator.languages || []),
    timezone: (Intl.DateTimeFormat().resolvedOptions() || {}).timeZone || '',
    hardwareConcurrency: navigator.hardwareConcurrency || 0,
    deviceMemory: navigator.deviceMemory || 0,
    maxTouchPoints: navigator.maxTouchPoints || 0,
    doNotTrack: navigator.doNotTrack || '',
    mediaDeviceCount: mediaCount,
    platform: navigator.platform || '',
    userAgent: navigator.userAgent || '',
    userAgentData: navigator.userAgentData ? JSON.stringify({brands: navigator.userAgentData.brands || [], mobile: navigator.userAgentData.mobile, platform: navigator.userAgentData.platform || ''}) : '',
    webdriver: navigator.webdriver === true,
    availWidth: screen.availWidth || 0,
    availHeight: screen.availHeight || 0,
    screenWidth: screen.width || 0,
    screenHeight: screen.height || 0,
    colorDepth: screen.colorDepth || 0,
    innerWidth: window.innerWidth || 0,
    innerHeight: window.innerHeight || 0,
    outerWidth: window.outerWidth || 0,
    outerHeight: window.outerHeight || 0,
    devicePixelRatio: window.devicePixelRatio || 0,
    webglVendor: debug ? gl.getParameter(debug.UNMASKED_VENDOR_WEBGL) : '',
    webglRenderer: debug ? gl.getParameter(debug.UNMASKED_RENDERER_WEBGL) : '',
    canvasHash: canvasHash(),
    audioHash: audioVal,
    clientRectsHash: clientRectsHash(),
    plugins: Array.prototype.map.call(navigator.plugins || [], function (plugin) { return plugin.name || ''; })
  });
})()`

	result, err := cdpCall(debugPort, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"returnByValue": true,
		"awaitPromise":  true,
		"timeout":       3000,
	})
	if err != nil {
		return BrowserFingerprintRuntimeInfo{}, fmt.Errorf("指纹自测失败: %w", err)
	}

	value, ok := nestedString(result, "result", "value")
	if !ok || strings.TrimSpace(value) == "" {
		return BrowserFingerprintRuntimeInfo{}, fmt.Errorf("指纹自测失败：CDP 未返回有效结果")
	}
	var runtimeInfo BrowserFingerprintRuntimeInfo
	if err := json.Unmarshal([]byte(value), &runtimeInfo); err != nil {
		return BrowserFingerprintRuntimeInfo{}, fmt.Errorf("指纹自测结果解析失败: %w", err)
	}
	return runtimeInfo, nil
}

func buildBrowserFingerprintExpected(args []string) BrowserFingerprintExpectedInfo {
	normalizedArgs := normalizeBrowserLanguageArgs(args)
	return BrowserFingerprintExpectedInfo{
		Language:            browserArgValue(normalizedArgs, "--lang"),
		AcceptLanguage:      browserArgValue(normalizedArgs, "--accept-lang"),
		Timezone:            browserArgValue(normalizedArgs, "--timezone"),
		HardwareConcurrency: browserArgValue(normalizedArgs, "--fingerprint-hardware-concurrency"),
		DeviceMemory:        "",
		ColorDepth:          "",
		TouchPoints:         "",
		WindowSize:          browserArgValue(normalizedArgs, "--window-size"),
		Brand:               browserArgValue(normalizedArgs, "--fingerprint-brand"),
		BrandVersion:        browserArgValue(normalizedArgs, "--fingerprint-brand-version"),
		Platform:            browserArgValue(normalizedArgs, "--fingerprint-platform"),
		PlatformVersion:     browserArgValue(normalizedArgs, "--fingerprint-platform-version"),
		Seed:                browserArgValue(normalizedArgs, "--fingerprint"),
		DisableSpoofing:     browserArgValue(normalizedArgs, "--disable-spoofing"),
		WebRTCPolicy:        browserWebRTCPolicy(normalizedArgs),
		DoNotTrack:          "",
		MediaDevices:        "",
		CanvasNoise:         browserFingerprintExpectedSwitch(normalizedArgs, "--fingerprinting-canvas-image-data-noise", "--fingerprint-canvas-noise"),
		AudioNoise:          "",
		ClientRectsNoise:    browserFingerprintExpectedSwitch(normalizedArgs, "--fingerprinting-client-rects-noise", "--fingerprint-client-rects-noise"),
		FontList:            "",
		WebGLVendor:         "",
		WebGLRenderer:       "",
	}
}

func browserFingerprintExpectedSwitch(args []string, flagKey string, valueKey string) string {
	flagIndex := browserLastArgIndexWithKey(args, flagKey)
	valueIndex := browserLastArgIndexWithKey(args, valueKey)
	if flagIndex < 0 && valueIndex < 0 {
		return ""
	}
	if flagIndex > valueIndex {
		if browserFingerprintArgEnabled(args[flagIndex]) {
			return "1"
		}
		return ""
	}
	if browserFingerprintArgEnabled(args[valueIndex]) {
		return "1"
	}
	return ""
}

func browserLastArgIndexWithKey(args []string, key string) int {
	key = strings.ToLower(strings.TrimSpace(key))
	for index := len(args) - 1; index >= 0; index-- {
		arg := strings.TrimSpace(args[index])
		if browserFingerprintArgKey(arg) == key {
			return index
		}
	}
	return -1
}

func browserFingerprintFontList(args []string) string {
	if value := browserArgValue(args, "--fingerprint-font-list"); value != "" {
		return value
	}
	return browserArgValue(args, "--fingerprint-fonts")
}

func browserWebRTCPolicy(args []string) string {
	for _, arg := range args {
		if strings.TrimSpace(arg) == "--disable-non-proxied-udp" {
			return "disable_non_proxied_udp"
		}
	}
	return browserArgValue(args, "--webrtc-ip-handling-policy")
}

func nestedString(root map[string]any, keys ...string) (string, bool) {
	var current any = root
	for _, key := range keys {
		object, ok := current.(map[string]any)
		if !ok {
			return "", false
		}
		current, ok = object[key]
		if !ok {
			return "", false
		}
	}
	value, ok := current.(string)
	return value, ok
}
