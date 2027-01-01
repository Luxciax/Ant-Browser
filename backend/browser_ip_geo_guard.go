package backend

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"ant-chrome/backend/internal/proxy"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	xproxy "golang.org/x/net/proxy"
)

// IPRegionProfile 表示根据出口 IP 国家/区域推导出的语言与时区适配配置。
type IPRegionProfile struct {
	IP             string   `json:"ip"`
	CountryCode    string   `json:"countryCode"`
	Timezone       string   `json:"timezone"`
	Locale         string   `json:"locale"`
	Languages      []string `json:"languages"`
	AcceptLanguage string   `json:"acceptLanguage"`
}

type ipRegionDefault struct {
	Timezone       string
	Locale         string
	Languages      []string
	AcceptLanguage string
}

var countryIPRegionDefaults = map[string]ipRegionDefault{
	"US": {Timezone: "America/New_York", Locale: "en-US", Languages: []string{"en-US", "en"}, AcceptLanguage: "en-US,en;q=0.9"},
	"GB": {Timezone: "Europe/London", Locale: "en-GB", Languages: []string{"en-GB", "en"}, AcceptLanguage: "en-GB,en;q=0.9"},
	"UK": {Timezone: "Europe/London", Locale: "en-GB", Languages: []string{"en-GB", "en"}, AcceptLanguage: "en-GB,en;q=0.9"},
	"CA": {Timezone: "America/Toronto", Locale: "en-CA", Languages: []string{"en-CA", "en", "fr-CA"}, AcceptLanguage: "en-CA,en;q=0.9,fr-CA;q=0.8"},
	"AU": {Timezone: "Australia/Sydney", Locale: "en-AU", Languages: []string{"en-AU", "en"}, AcceptLanguage: "en-AU,en;q=0.9"},
	"NZ": {Timezone: "Pacific/Auckland", Locale: "en-NZ", Languages: []string{"en-NZ", "en"}, AcceptLanguage: "en-NZ,en;q=0.9"},
	"IE": {Timezone: "Europe/Dublin", Locale: "en-IE", Languages: []string{"en-IE", "en"}, AcceptLanguage: "en-IE,en;q=0.9"},
	"SG": {Timezone: "Asia/Singapore", Locale: "en-SG", Languages: []string{"en-SG", "en", "zh-SG"}, AcceptLanguage: "en-SG,en;q=0.9,zh-SG;q=0.8"},
	"HK": {Timezone: "Asia/Hong_Kong", Locale: "zh-HK", Languages: []string{"zh-HK", "zh-TW", "en-US"}, AcceptLanguage: "zh-HK,zh-TW;q=0.9,en-US;q=0.8"},
	"MO": {Timezone: "Asia/Macau", Locale: "zh-MO", Languages: []string{"zh-MO", "zh-HK", "zh-TW"}, AcceptLanguage: "zh-MO,zh-HK;q=0.9,zh-TW;q=0.8"},
	"TW": {Timezone: "Asia/Taipei", Locale: "zh-TW", Languages: []string{"zh-TW", "zh", "en-US"}, AcceptLanguage: "zh-TW,zh;q=0.9,en-US;q=0.8"},
	"CN": {Timezone: "Asia/Shanghai", Locale: "zh-CN", Languages: []string{"zh-CN", "zh", "en-US"}, AcceptLanguage: "zh-CN,zh;q=0.9,en-US;q=0.8"},
	"JP": {Timezone: "Asia/Tokyo", Locale: "ja-JP", Languages: []string{"ja-JP", "ja", "en-US"}, AcceptLanguage: "ja-JP,ja;q=0.9,en-US;q=0.8"},
	"KR": {Timezone: "Asia/Seoul", Locale: "ko-KR", Languages: []string{"ko-KR", "ko", "en-US"}, AcceptLanguage: "ko-KR,ko;q=0.9,en-US;q=0.8"},
	"DE": {Timezone: "Europe/Berlin", Locale: "de-DE", Languages: []string{"de-DE", "de", "en-US"}, AcceptLanguage: "de-DE,de;q=0.9,en-US;q=0.8"},
	"FR": {Timezone: "Europe/Paris", Locale: "fr-FR", Languages: []string{"fr-FR", "fr", "en-US"}, AcceptLanguage: "fr-FR,fr;q=0.9,en-US;q=0.8"},
	"NL": {Timezone: "Europe/Amsterdam", Locale: "nl-NL", Languages: []string{"nl-NL", "nl", "en-US"}, AcceptLanguage: "nl-NL,nl;q=0.9,en-US;q=0.8"},
	"BE": {Timezone: "Europe/Brussels", Locale: "nl-BE", Languages: []string{"nl-BE", "fr-BE", "en"}, AcceptLanguage: "nl-BE,fr-BE;q=0.9,en;q=0.8"},
	"CH": {Timezone: "Europe/Zurich", Locale: "de-CH", Languages: []string{"de-CH", "de", "fr-CH"}, AcceptLanguage: "de-CH,de;q=0.9,fr-CH;q=0.8"},
	"AT": {Timezone: "Europe/Vienna", Locale: "de-AT", Languages: []string{"de-AT", "de", "en"}, AcceptLanguage: "de-AT,de;q=0.9,en;q=0.8"},
	"IT": {Timezone: "Europe/Rome", Locale: "it-IT", Languages: []string{"it-IT", "it", "en-US"}, AcceptLanguage: "it-IT,it;q=0.9,en-US;q=0.8"},
	"ES": {Timezone: "Europe/Madrid", Locale: "es-ES", Languages: []string{"es-ES", "es", "en-US"}, AcceptLanguage: "es-ES,es;q=0.9,en-US;q=0.8"},
	"PT": {Timezone: "Europe/Lisbon", Locale: "pt-PT", Languages: []string{"pt-PT", "pt", "en-US"}, AcceptLanguage: "pt-PT,pt;q=0.9,en-US;q=0.8"},
	"BR": {Timezone: "America/Sao_Paulo", Locale: "pt-BR", Languages: []string{"pt-BR", "pt", "en-US"}, AcceptLanguage: "pt-BR,pt;q=0.9,en-US;q=0.8"},
	"MX": {Timezone: "America/Mexico_City", Locale: "es-MX", Languages: []string{"es-MX", "es", "en-US"}, AcceptLanguage: "es-MX,es;q=0.9,en-US;q=0.8"},
	"AR": {Timezone: "America/Argentina/Buenos_Aires", Locale: "es-AR", Languages: []string{"es-AR", "es", "en-US"}, AcceptLanguage: "es-AR,es;q=0.9,en-US;q=0.8"},
	"CL": {Timezone: "America/Santiago", Locale: "es-CL", Languages: []string{"es-CL", "es", "en"}, AcceptLanguage: "es-CL,es;q=0.9,en;q=0.8"},
	"CO": {Timezone: "America/Bogota", Locale: "es-CO", Languages: []string{"es-CO", "es", "en"}, AcceptLanguage: "es-CO,es;q=0.9,en;q=0.8"},
	"PE": {Timezone: "America/Lima", Locale: "es-PE", Languages: []string{"es-PE", "es", "en"}, AcceptLanguage: "es-PE,es;q=0.9,en;q=0.8"},
	"SE": {Timezone: "Europe/Stockholm", Locale: "sv-SE", Languages: []string{"sv-SE", "sv", "en"}, AcceptLanguage: "sv-SE,sv;q=0.9,en;q=0.8"},
	"NO": {Timezone: "Europe/Oslo", Locale: "nb-NO", Languages: []string{"nb-NO", "no", "en"}, AcceptLanguage: "nb-NO,no;q=0.9,en;q=0.8"},
	"DK": {Timezone: "Europe/Copenhagen", Locale: "da-DK", Languages: []string{"da-DK", "da", "en"}, AcceptLanguage: "da-DK,da;q=0.9,en;q=0.8"},
	"FI": {Timezone: "Europe/Helsinki", Locale: "fi-FI", Languages: []string{"fi-FI", "fi", "en"}, AcceptLanguage: "fi-FI,fi;q=0.9,en;q=0.8"},
	"PL": {Timezone: "Europe/Warsaw", Locale: "pl-PL", Languages: []string{"pl-PL", "pl", "en"}, AcceptLanguage: "pl-PL,pl;q=0.9,en;q=0.8"},
	"CZ": {Timezone: "Europe/Prague", Locale: "cs-CZ", Languages: []string{"cs-CZ", "cs", "en"}, AcceptLanguage: "cs-CZ,cs;q=0.9,en;q=0.8"},
	"HU": {Timezone: "Europe/Budapest", Locale: "hu-HU", Languages: []string{"hu-HU", "hu", "en"}, AcceptLanguage: "hu-HU,hu;q=0.9,en;q=0.8"},
	"RO": {Timezone: "Europe/Bucharest", Locale: "ro-RO", Languages: []string{"ro-RO", "ro", "en"}, AcceptLanguage: "ro-RO,ro;q=0.9,en;q=0.8"},
	"GR": {Timezone: "Europe/Athens", Locale: "el-GR", Languages: []string{"el-GR", "el", "en"}, AcceptLanguage: "el-GR,el;q=0.9,en;q=0.8"},
	"RU": {Timezone: "Europe/Moscow", Locale: "ru-RU", Languages: []string{"ru-RU", "ru", "en"}, AcceptLanguage: "ru-RU,ru;q=0.9,en;q=0.8"},
	"UA": {Timezone: "Europe/Kyiv", Locale: "uk-UA", Languages: []string{"uk-UA", "uk", "en"}, AcceptLanguage: "uk-UA,uk;q=0.9,en;q=0.8"},
	"TR": {Timezone: "Europe/Istanbul", Locale: "tr-TR", Languages: []string{"tr-TR", "tr", "en"}, AcceptLanguage: "tr-TR,tr;q=0.9,en;q=0.8"},
	"AE": {Timezone: "Asia/Dubai", Locale: "ar-AE", Languages: []string{"ar-AE", "ar", "en"}, AcceptLanguage: "ar-AE,ar;q=0.9,en;q=0.8"},
	"SA": {Timezone: "Asia/Riyadh", Locale: "ar-SA", Languages: []string{"ar-SA", "ar", "en"}, AcceptLanguage: "ar-SA,ar;q=0.9,en;q=0.8"},
	"IL": {Timezone: "Asia/Jerusalem", Locale: "he-IL", Languages: []string{"he-IL", "he", "en"}, AcceptLanguage: "he-IL,he;q=0.9,en;q=0.8"},
	"IN": {Timezone: "Asia/Kolkata", Locale: "en-IN", Languages: []string{"en-IN", "hi-IN", "en"}, AcceptLanguage: "en-IN,hi-IN;q=0.9,en;q=0.8"},
	"ID": {Timezone: "Asia/Jakarta", Locale: "id-ID", Languages: []string{"id-ID", "id", "en"}, AcceptLanguage: "id-ID,id;q=0.9,en;q=0.8"},
	"MY": {Timezone: "Asia/Kuala_Lumpur", Locale: "ms-MY", Languages: []string{"ms-MY", "en-MY", "zh-MY"}, AcceptLanguage: "ms-MY,en-MY;q=0.9,zh-MY;q=0.8"},
	"TH": {Timezone: "Asia/Bangkok", Locale: "th-TH", Languages: []string{"th-TH", "th", "en"}, AcceptLanguage: "th-TH,th;q=0.9,en;q=0.8"},
	"VN": {Timezone: "Asia/Ho_Chi_Minh", Locale: "vi-VN", Languages: []string{"vi-VN", "vi", "en"}, AcceptLanguage: "vi-VN,vi;q=0.9,en;q=0.8"},
	"PH": {Timezone: "Asia/Manila", Locale: "en-PH", Languages: []string{"en-PH", "fil-PH", "en"}, AcceptLanguage: "en-PH,fil-PH;q=0.9,en;q=0.8"},
	"ZA": {Timezone: "Africa/Johannesburg", Locale: "en-ZA", Languages: []string{"en-ZA", "en"}, AcceptLanguage: "en-ZA,en;q=0.9"},
	"EG": {Timezone: "Africa/Cairo", Locale: "ar-EG", Languages: []string{"ar-EG", "ar", "en"}, AcceptLanguage: "ar-EG,ar;q=0.9,en;q=0.8"},
	"NG": {Timezone: "Africa/Lagos", Locale: "en-NG", Languages: []string{"en-NG", "en"}, AcceptLanguage: "en-NG,en;q=0.9"},
	"PK": {Timezone: "Asia/Karachi", Locale: "ur-PK", Languages: []string{"ur-PK", "en-PK", "en"}, AcceptLanguage: "ur-PK,en-PK;q=0.9,en;q=0.8"},
	"BD": {Timezone: "Asia/Dhaka", Locale: "bn-BD", Languages: []string{"bn-BD", "en"}, AcceptLanguage: "bn-BD,en;q=0.9"},
	"KZ": {Timezone: "Asia/Almaty", Locale: "kk-KZ", Languages: []string{"kk-KZ", "ru-KZ", "en"}, AcceptLanguage: "kk-KZ,ru-KZ;q=0.9,en;q=0.8"},
}

// ResolveIPRegionProfile 从 IP 检测响应中解析出目标国家/区域、时区和语言配置。
// 当响应包含有效 IANA 时区时优先采用；无法识别国家与有效时区时返回错误。
func ResolveIPRegionProfile(ipData map[string]interface{}) (IPRegionProfile, error) {
	if len(ipData) == 0 {
		return IPRegionProfile{}, fmt.Errorf("出口 IP 地理信息为空")
	}

	ipAddr := firstNonEmptyIPField(ipData, "ip", "query", "ipAddress", "ip_address")
	countryCode := extractCountryCode(ipData)
	detectedTZ := firstNonEmptyIPField(ipData, "timezone", "time_zone", "tz", "timeZone")
	if detectedTZ != "" && !isValidIANATimezone(detectedTZ) {
		detectedTZ = ""
	}

	defaults, knownCountry := countryIPRegionDefaults[countryCode]
	if !knownCountry {
		if countryCode == "" || detectedTZ == "" {
			return IPRegionProfile{}, fmt.Errorf("无法根据出口 IP 确定国家/区域与时区 (country=%q, timezone=%q)", countryCode, detectedTZ)
		}
		// 未知小众国家但给出了明确的 ISO 国家码和有效 IANA 时区，构造安全默认英文区域
		locale := "en-" + countryCode
		return IPRegionProfile{
			IP:             ipAddr,
			CountryCode:    countryCode,
			Timezone:       detectedTZ,
			Locale:         locale,
			Languages:      []string{locale, "en"},
			AcceptLanguage: fmt.Sprintf("%s,en;q=0.9", locale),
		}, nil
	}

	tz := defaults.Timezone
	if detectedTZ != "" {
		tz = detectedTZ
	}
	if tz == "" {
		return IPRegionProfile{}, fmt.Errorf("无法确定国家 %s 的有效时区", countryCode)
	}

	langs := append([]string{}, defaults.Languages...)
	return IPRegionProfile{
		IP:             ipAddr,
		CountryCode:    countryCode,
		Timezone:       tz,
		Locale:         defaults.Locale,
		Languages:      langs,
		AcceptLanguage: defaults.AcceptLanguage,
	}, nil
}

func firstNonEmptyIPField(data map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if raw, ok := data[key]; ok && raw != nil {
			if s, ok := raw.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func extractCountryCode(data map[string]interface{}) string {
	for _, key := range []string{"countryCode", "country_code", "country_iso_code", "countryIso", "loc"} {
		if code := normalizeIPGeoCountryCode(firstNonEmptyIPField(data, key)); code != "" {
			return code
		}
	}
	if code := normalizeIPGeoCountryCode(firstNonEmptyIPField(data, "country")); code != "" {
		return code
	}
	return ""
}

func normalizeIPGeoCountryCode(raw string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(raw))
	if len(trimmed) != 2 {
		return ""
	}
	if trimmed[0] < 'A' || trimmed[0] > 'Z' || trimmed[1] < 'A' || trimmed[1] > 'Z' {
		return ""
	}
	return trimmed
}

func isValidIANATimezone(tz string) bool {
	trimmed := strings.TrimSpace(tz)
	if trimmed == "" || len(trimmed) > 64 {
		return false
	}
	if _, err := time.LoadLocation(trimmed); err == nil {
		return true
	}
	// 某些精简系统无 tzdata 时做基本 IANA 格式校验（Area/Location）
	if !strings.Contains(trimmed, "/") || strings.ContainsAny(trimmed, " \t\r\n") {
		return false
	}
	parts := strings.Split(trimmed, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

var (
	ipGeoFetchFunc      func(ctx context.Context, a *App, profile *BrowserProfile, effectiveProxy string) (map[string]interface{}, error)
	ipGeoCDPBaseURLFunc = func(port int) string {
		return fmt.Sprintf("http://127.0.0.1:%d", port)
	}
)

func (a *App) startBrowserIPGeoGuard(profileId string, debugPort int, effectiveProxy string) {
	if a == nil || strings.TrimSpace(profileId) == "" || debugPort <= 0 {
		return
	}
	a.stopBrowserIPGeoGuard(profileId)

	ctx, cancel := context.WithCancel(context.Background())
	a.ipGeoGuardMu.Lock()
	if a.ipGeoGuards == nil {
		a.ipGeoGuards = make(map[string]context.CancelFunc)
	}
	a.ipGeoGuards[profileId] = cancel
	a.ipGeoGuardMu.Unlock()

	go a.runBrowserIPGeoGuard(ctx, profileId, debugPort, effectiveProxy)
}

func (a *App) stopBrowserIPGeoGuard(profileId string) {
	if a == nil || strings.TrimSpace(profileId) == "" {
		return
	}
	a.ipGeoGuardMu.Lock()
	cancel := a.ipGeoGuards[profileId]
	delete(a.ipGeoGuards, profileId)
	a.ipGeoGuardMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) runBrowserIPGeoGuard(ctx context.Context, profileId string, debugPort int, effectiveProxy string) {
	log := logger.New("IPGeoGuard")
	var profileSnapshot *BrowserProfile
	if a.browserMgr != nil {
		a.browserMgr.Mutex.Lock()
		if p := a.browserMgr.Profiles[profileId]; p != nil {
			profileSnapshot = copyBrowserProfileSnapshot(p)
		}
		a.browserMgr.Mutex.Unlock()
	}

	detectCtx, detectCancel := context.WithTimeout(ctx, 18*time.Second)
	var ipData map[string]interface{}
	var detectErr error
	if ipGeoFetchFunc != nil {
		ipData, detectErr = ipGeoFetchFunc(detectCtx, a, profileSnapshot, effectiveProxy)
	} else {
		ipData, detectErr = a.fetchInstanceIPGeoInfo(detectCtx, profileSnapshot, effectiveProxy)
	}
	detectCancel()

	if ctx.Err() != nil {
		return
	}

	var region IPRegionProfile
	var blockReason string
	if detectErr != nil {
		blockReason = fmt.Sprintf("出口 IP 区域检测失败: %v", detectErr)
	} else {
		resolved, resolveErr := ResolveIPRegionProfile(ipData)
		if resolveErr != nil {
			blockReason = resolveErr.Error()
		} else {
			region = resolved
		}
	}

	if blockReason != "" {
		log.Warn("IP 区域检测未通过，准备阻断实例联网",
			logger.F("profile_id", profileId),
			logger.F("debug_port", debugPort),
			logger.F("reason", blockReason),
		)
		a.updateProfileIPGeoState(profileId, IPRegionProfile{}, true, blockReason)
		if err := maintainBrowserIPGeoCDP(ctx, debugPort, IPRegionProfile{}, true, func(reason string) {
			a.updateProfileIPGeoState(profileId, IPRegionProfile{}, true, reason)
		}); err != nil && ctx.Err() == nil {
			log.Error("通过 CDP 阻断实例联网失败",
				logger.F("profile_id", profileId),
				logger.F("debug_port", debugPort),
				logger.F("error", err.Error()),
			)
		}
		return
	}

	log.Info("IP 区域检测通过，正在应用语言与时区适配",
		logger.F("profile_id", profileId),
		logger.F("country", region.CountryCode),
		logger.F("timezone", region.Timezone),
		logger.F("locale", region.Locale),
	)
	a.updateProfileIPGeoState(profileId, region, false, "")
	if err := maintainBrowserIPGeoCDP(ctx, debugPort, region, false, func(reason string) {
		log.Warn("语言/时区适配校验未通过，已自动阻断实例联网",
			logger.F("profile_id", profileId),
			logger.F("country", region.CountryCode),
			logger.F("timezone", region.Timezone),
			logger.F("reason", reason),
		)
		a.updateProfileIPGeoState(profileId, region, true, reason)
	}); err != nil && ctx.Err() == nil {
		mismatchReason := fmt.Sprintf("无法通过 CDP 应用或校验 IP 区域语言/时区: %v", err)
		log.Warn("IP 区域 CDP 适配失败",
			logger.F("profile_id", profileId),
			logger.F("debug_port", debugPort),
			logger.F("error", err.Error()),
		)
		a.updateProfileIPGeoState(profileId, region, true, mismatchReason)
	}
}

func (a *App) fetchInstanceIPGeoInfo(ctx context.Context, profile *BrowserProfile, effectiveProxy string) (map[string]interface{}, error) {
	cfg := a.proxyIPHealthConfig()
	targetURL := proxy.DefaultIPHealthURL
	timeout := 15 * time.Second
	if cfg != nil {
		if strings.TrimSpace(cfg.URL) != "" {
			targetURL = strings.TrimSpace(cfg.URL)
		}
		if cfg.Timeout > 0 && cfg.Timeout < timeout {
			timeout = cfg.Timeout
		}
	}

	trimmedProxy := strings.TrimSpace(effectiveProxy)
	if trimmedProxy != "" && !strings.EqualFold(trimmedProxy, "direct://") {
		client, err := buildOneShotProxyGeoClient(trimmedProxy, timeout)
		if err != nil {
			return nil, err
		}
		return doIPGeoJSONRequest(ctx, client, targetURL)
	}

	if profile != nil && strings.TrimSpace(profile.ProxyId) != "" && a.browserMgr != nil {
		proxies := a.getLatestProxies()
		connectorType := a.defaultProxyConnectorType()
		return proxy.FetchIPHealthInfo(profile.ProxyId, proxies, a.xrayMgr, a.singboxMgr, a.clashMgr, connectorType, cfg)
	}

	client := &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true, IdleConnTimeout: 15 * time.Second},
		Timeout:   timeout,
	}
	return doIPGeoJSONRequest(ctx, client, targetURL)
}

func buildOneShotProxyGeoClient(proxyAddr string, timeout time.Duration) (*http.Client, error) {
	lower := strings.ToLower(strings.TrimSpace(proxyAddr))
	switch {
	case strings.HasPrefix(lower, "socks5://"):
		u, err := url.Parse(proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("SOCKS5 代理地址解析失败: %w", err)
		}
		var auth *xproxy.Auth
		if u.User != nil {
			pass, _ := u.User.Password()
			auth = &xproxy.Auth{User: u.User.Username(), Password: pass}
		}
		dialer, err := xproxy.SOCKS5("tcp", u.Host, auth, xproxy.Direct)
		if err != nil {
			return nil, fmt.Errorf("创建 SOCKS5 dialer 失败: %w", err)
		}
		ctxDialer, ok := dialer.(xproxy.ContextDialer)
		if !ok {
			return nil, fmt.Errorf("SOCKS5 dialer 不支持 ContextDialer")
		}
		return &http.Client{
			Transport: &http.Transport{
				DialContext:       ctxDialer.DialContext,
				DisableKeepAlives: true,
				IdleConnTimeout:   15 * time.Second,
			},
			Timeout: timeout,
		}, nil
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		u, err := url.Parse(proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("HTTP 代理地址解析失败: %w", err)
		}
		return &http.Client{
			Transport: &http.Transport{
				Proxy:             http.ProxyURL(u),
				DisableKeepAlives: true,
				IdleConnTimeout:   15 * time.Second,
			},
			Timeout: timeout,
		}, nil
	default:
		return nil, fmt.Errorf("不支持的实例代理协议: %s", proxyAddr)
	}
}

func doIPGeoJSONRequest(ctx context.Context, client *http.Client, targetURL string) (map[string]interface{}, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AntChrome/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("IP 地理接口返回 HTTP %d", resp.StatusCode)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析 IP 地理响应失败: %w", err)
	}
	return result, nil
}

func (a *App) updateProfileIPGeoState(profileId string, region IPRegionProfile, blocked bool, reason string) {
	if a == nil || a.browserMgr == nil {
		return
	}
	var snapshot *BrowserProfile
	a.browserMgr.Mutex.Lock()
	if p := a.browserMgr.Profiles[profileId]; p != nil {
		p.IPGeoCountry = region.CountryCode
		p.IPGeoTimezone = region.Timezone
		p.IPGeoLocale = region.Locale
		p.IPGeoBlocked = blocked
		p.IPGeoReason = reason
		if blocked {
			p.IPGeoStatus = "blocked"
			warning := fmt.Sprintf("IP 区域语言/时区校验未通过，已阻断该实例联网：%s", reason)
			if strings.TrimSpace(p.RuntimeWarning) == "" || strings.Contains(p.RuntimeWarning, "IP 区域语言/时区") {
				p.RuntimeWarning = warning
			} else {
				p.RuntimeWarning = p.RuntimeWarning + "；" + warning
			}
		} else if region.CountryCode != "" {
			p.IPGeoStatus = "matched"
		}
		snapshot = copyBrowserProfileSnapshot(p)
	}
	a.browserMgr.Mutex.Unlock()

	if snapshot != nil {
		a.emitBrowserInstanceUpdated(snapshot)
		a.emitRuntimeEvent("browser:ip-geo:status", map[string]interface{}{
			"profileId":   profileId,
			"status":      snapshot.IPGeoStatus,
			"countryCode": snapshot.IPGeoCountry,
			"timezone":    snapshot.IPGeoTimezone,
			"locale":      snapshot.IPGeoLocale,
			"blocked":     snapshot.IPGeoBlocked,
			"reason":      snapshot.IPGeoReason,
		})
	}
}

type cdpWireMessage struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpWireError   `json:"error,omitempty"`
}

type cdpWireError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type cdpGeoController struct {
	conn      *websocket.Conn
	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[int64]chan cdpWireMessage
	nextID    atomic.Int64

	stateMu  sync.Mutex
	blocked  bool
	region   IPRegionProfile
	sessions map[string]string // sessionId -> targetType
	onBlock  func(reason string)
}

func fetchBrowserCDPWebSocketURL(ctx context.Context, debugPort int) (string, error) {
	baseURL := strings.TrimRight(ipGeoCDPBaseURLFunc(debugPort), "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/json/version", nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true, Proxy: nil},
		Timeout:   5 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("CDP /json/version HTTP %d", resp.StatusCode)
	}
	var payload struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if strings.TrimSpace(payload.WebSocketDebuggerURL) == "" {
		return "", fmt.Errorf("CDP webSocketDebuggerUrl 为空")
	}
	return payload.WebSocketDebuggerURL, nil
}

func maintainBrowserIPGeoCDP(ctx context.Context, debugPort int, region IPRegionProfile, initialBlock bool, onBlock func(reason string)) error {
	wsURL, err := fetchBrowserCDPWebSocketURL(ctx, debugPort)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second, Proxy: nil}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	ctrl := &cdpGeoController{
		conn:     conn,
		pending:  make(map[int64]chan cdpWireMessage),
		blocked:  initialBlock,
		region:   region,
		sessions: make(map[string]string),
		onBlock:  onBlock,
	}

	readErrCh := make(chan error, 1)
	go func() {
		for {
			var msg cdpWireMessage
			if err := conn.ReadJSON(&msg); err != nil {
				readErrCh <- err
				return
			}
			if msg.ID > 0 {
				ctrl.pendingMu.Lock()
				ch := ctrl.pending[msg.ID]
				delete(ctrl.pending, msg.ID)
				ctrl.pendingMu.Unlock()
				if ch != nil {
					ch <- msg
				}
				continue
			}
			ctrl.handleEvent(ctx, msg)
		}
	}()

	// 开启所有现有及后续标签页/Worker 的自动附加
	if _, err := ctrl.call(ctx, "", "Target.setAutoAttach", map[string]interface{}{
		"autoAttach":             true,
		"waitForDebuggerOnStart": false,
		"flatten":                true,
	}); err != nil {
		return fmt.Errorf("Target.setAutoAttach 失败: %w", err)
	}

	select {
	case <-ctx.Done():
		return nil
	case err := <-readErrCh:
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
}

func (c *cdpGeoController) call(ctx context.Context, sessionID, method string, params interface{}) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	ch := make(chan cdpWireMessage, 1)
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()

	payload := map[string]interface{}{
		"id":     id,
		"method": method,
	}
	if params != nil {
		payload["params"] = params
	}
	if sessionID != "" {
		payload["sessionId"] = sessionID
	}

	c.writeMu.Lock()
	err := c.conn.WriteJSON(payload)
	c.writeMu.Unlock()
	if err != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	select {
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("CDP %s 错误 (%d): %s", method, resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	case <-callCtx.Done():
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return nil, callCtx.Err()
	}
}

func (c *cdpGeoController) handleEvent(ctx context.Context, msg cdpWireMessage) {
	switch msg.Method {
	case "Target.attachedToTarget":
		var evt struct {
			SessionID  string `json:"sessionId"`
			TargetInfo struct {
				Type string `json:"type"`
			} `json:"targetInfo"`
		}
		if err := json.Unmarshal(msg.Params, &evt); err != nil || evt.SessionID == "" {
			return
		}
		c.stateMu.Lock()
		c.sessions[evt.SessionID] = evt.TargetInfo.Type
		blocked := c.blocked
		region := c.region
		c.stateMu.Unlock()

		go func() {
			if blocked {
				c.enforceSessionBlock(ctx, evt.SessionID)
				return
			}
			if err := c.applyRegionToSession(ctx, evt.SessionID, evt.TargetInfo.Type, region); err != nil && ctx.Err() == nil {
				c.escalateToBlock(ctx, err.Error())
			}
		}()

	case "Target.detachedFromTarget":
		var evt struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(msg.Params, &evt); err == nil && evt.SessionID != "" {
			c.stateMu.Lock()
			delete(c.sessions, evt.SessionID)
			c.stateMu.Unlock()
		}

	case "Fetch.requestPaused":
		c.stateMu.Lock()
		blocked := c.blocked
		c.stateMu.Unlock()
		if !blocked {
			return
		}
		var evt struct {
			RequestID string `json:"requestId"`
		}
		if err := json.Unmarshal(msg.Params, &evt); err != nil || evt.RequestID == "" {
			return
		}
		go func() {
			_, _ = c.call(ctx, msg.SessionID, "Fetch.failRequest", map[string]interface{}{
				"requestId":   evt.RequestID,
				"errorReason": "BlockedByClient",
			})
		}()
	}
}

func (c *cdpGeoController) applyRegionToSession(ctx context.Context, sessionID, targetType string, region IPRegionProfile) error {
	if _, err := c.call(ctx, sessionID, "Emulation.setTimezoneOverride", map[string]interface{}{
		"timezoneId": region.Timezone,
	}); err != nil {
		return fmt.Errorf("应用时区 %s 失败: %w", region.Timezone, err)
	}
	if _, err := c.call(ctx, sessionID, "Emulation.setLocaleOverride", map[string]interface{}{
		"locale": region.Locale,
	}); err != nil {
		return fmt.Errorf("应用语言区域 %s 失败: %w", region.Locale, err)
	}
	_, _ = c.call(ctx, sessionID, "Network.enable", map[string]interface{}{})
	if region.AcceptLanguage != "" {
		_, _ = c.call(ctx, sessionID, "Network.setExtraHTTPHeaders", map[string]interface{}{
			"headers": map[string]string{
				"Accept-Language": region.AcceptLanguage,
			},
		})
	}

	// 对 page 目标做运行时一致性校验，确认生效时区与目标一致
	if targetType == "" || targetType == "page" {
		raw, err := c.call(ctx, sessionID, "Runtime.evaluate", map[string]interface{}{
			"expression":    "Intl.DateTimeFormat().resolvedOptions().timeZone",
			"returnByValue": true,
		})
		if err == nil && len(raw) > 0 {
			var evalResp struct {
				Result struct {
					Value string `json:"value"`
				} `json:"result"`
			}
			if json.Unmarshal(raw, &evalResp) == nil {
				actualTZ := strings.TrimSpace(evalResp.Result.Value)
				if actualTZ != "" && !strings.EqualFold(actualTZ, region.Timezone) {
					return fmt.Errorf("浏览器实际时区 %s 与 IP 区域目标时区 %s 不一致", actualTZ, region.Timezone)
				}
			}
		}
	}
	return nil
}

func (c *cdpGeoController) enforceSessionBlock(ctx context.Context, sessionID string) {
	_, _ = c.call(ctx, sessionID, "Network.enable", map[string]interface{}{})
	_, _ = c.call(ctx, sessionID, "Network.emulateNetworkConditions", map[string]interface{}{
		"offline":            true,
		"latency":            0,
		"downloadThroughput": 0,
		"uploadThroughput":   0,
	})
	_, _ = c.call(ctx, sessionID, "Fetch.enable", map[string]interface{}{
		"patterns": []map[string]string{{"urlPattern": "*"}},
	})
}

func (c *cdpGeoController) escalateToBlock(ctx context.Context, reason string) {
	c.stateMu.Lock()
	alreadyBlocked := c.blocked
	c.blocked = true
	sessionIDs := make([]string, 0, len(c.sessions))
	for sid := range c.sessions {
		sessionIDs = append(sessionIDs, sid)
	}
	onBlock := c.onBlock
	c.stateMu.Unlock()

	if !alreadyBlocked && onBlock != nil {
		onBlock(reason)
	}
	for _, sid := range sessionIDs {
		c.enforceSessionBlock(ctx, sid)
	}
}

// 避免未使用的 config 包导入报错
var _ = config.BrowserConnectorXray
