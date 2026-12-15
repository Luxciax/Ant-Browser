package backend

import (
	"ant-chrome/backend/internal/persona"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const maxFingerprintProfileBytes = 5 * 1024 * 1024

type FingerprintProfileImportResult struct {
	FilePath      string `json:"filePath"`
	ConvertedFrom string `json:"convertedFrom,omitempty"`
	TemplateID    string `json:"templateId,omitempty"`
}

func readFingerprintProfile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("读取设备 Profile: %w", err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxFingerprintProfileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxFingerprintProfileBytes {
		return nil, fmt.Errorf("设备 Profile JSON 超过 5 MiB")
	}
	var object map[string]json.RawMessage
	if err = json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, fmt.Errorf("设备 Profile 必须是 JSON 对象")
	}
	return raw, nil
}

// Encodes the raw JSON exactly as the SDK's gzipSync(raw, {level: 9}).toString('base64').
func encodeFingerprintProfile(path string) (string, error) {
	raw, err := readFingerprintProfile(path)
	if err != nil {
		return "", err
	}
	return encodeFingerprintProfileBytes(raw)
}

// Only new imports use the format gate. Existing references keep their original bytes.
func validateProfileImport(raw []byte) error {
	if !utf8.Valid(raw) {
		return fmt.Errorf("设备档案必须使用 UTF-8 编码")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) == 0 {
		return fmt.Errorf("设备档案不能为空")
	}
	if fields["templates"] != nil {
		return fmt.Errorf("不支持将模板目录汇总文件直接导入为单个设备档案，请使用模板库目录导入功能")
	}
	if fields["template_id"] != nil ||
		(fields["schema_version"] != nil && (fields["fixed"] != nil || fields["flags_preview"] != nil)) {
		return fmt.Errorf("检测到研究模板格式，请通过自动转换导入通道处理")
	}
	recognized := false
	for _, key := range []string{"navigator", "screen"} {
		value, exists := fields[key]
		if !exists {
			continue
		}
		var obj map[string]json.RawMessage
		if json.Unmarshal(value, &obj) != nil || len(obj) == 0 {
			return fmt.Errorf("设备档案的 %s 必须是非空对象", key)
		}
		if key == "navigator" {
			for _, field := range []string{"platform", "userAgent", "language"} {
				entry, ok := obj[field]
				if !ok {
					continue
				}
				var text string
				if json.Unmarshal(entry, &text) != nil || strings.TrimSpace(text) == "" {
					return fmt.Errorf("设备档案的 navigator.%s 必须是非空文本", field)
				}
				recognized = true
			}
			continue
		}
		for _, field := range []string{"width", "height"} {
			entry, ok := obj[field]
			if !ok {
				continue
			}
			var n int
			if json.Unmarshal(entry, &n) != nil || n <= 0 {
				return fmt.Errorf("设备档案的 screen.%s 必须是正整数", field)
			}
			recognized = true
		}
	}
	if value, ok := fields["hardware_concurrency"]; ok {
		var count int
		if json.Unmarshal(value, &count) != nil || count <= 0 {
			return fmt.Errorf("设备档案的 hardware_concurrency 必须是正整数")
		}
		recognized = true
	}
	if value, ok := fields["device_memory"]; ok {
		var n float64
		if json.Unmarshal(value, &n) != nil || n <= 0 {
			return fmt.Errorf("设备档案的 device_memory 必须是正数")
		}
		recognized = true
	}
	if !recognized {
		return fmt.Errorf("无法识别设备档案结构，未保存文件")
	}
	return nil
}

func encodeFingerprintProfileBytes(raw []byte) (string, error) {
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err = writer.Write(raw); err != nil {
		return "", err
	}
	if err = writer.Close(); err != nil {
		return "", err
	}
	payload := base64.StdEncoding.EncodeToString(buffer.Bytes())
	if len(payload) > 24000 {
		return "", fmt.Errorf("设备 Profile 编码后超过安全命令行长度，请缩小采集 JSON")
	}
	return payload, nil
}

func (a *App) importFingerprintProfileFile(sourcePath string) (*FingerprintProfileImportResult, error) {
	raw, err := readFingerprintProfile(sourcePath)
	if err != nil {
		return nil, err
	}
	convertedFrom := ""
	templateID := ""
	if err = validateProfileImport(raw); err != nil {
		// Automatically sanitize & compile supported K1/M1/M2 single templates into Clearcote Profile JSON.
		if p, parseErr := persona.ParseTemplateBytes(raw, filepath.Base(sourcePath)); parseErr == nil {
			if p.Pool == persona.PoolExcluded {
				return nil, fmt.Errorf("该模板属于排除池（%s），无法导入桌面 Chromium 内核", p.ExcludeReason)
			}
			clean, _ := persona.Sanitize(p, persona.SanitizeOptions{TrimWhitespace: true, CoreMajor: 150})
			vres := persona.Validate(clean, persona.ValidateOptions{CoreMajor: 150})
			if !vres.OK {
				return nil, fmt.Errorf("模板清洗后仍存在一致性错误：%s", vres.Errors[0].Message)
			}
			compiled, compErr := persona.CompileClearcote(clean, persona.CompileOptions{
				Preset:        persona.PresetBalanced,
				CoreMajor:     150,
				HostGPUVendor: detectHostGPUVendor(),
			})
			if compErr != nil {
				return nil, fmt.Errorf("模板转换为 Clearcote 设备档案失败: %w", compErr)
			}
			raw = compiled.ProfileJSON
			convertedFrom = string(clean.Format)
			templateID = clean.TemplateID
		} else {
			return nil, err
		}
	}
	if _, err = encodeFingerprintProfileBytes(raw); err != nil {
		return nil, err
	}
	directory := a.resolveAppPath(filepath.Join("data", "fingerprint-profiles"))
	if err = os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	destination := filepath.Join(directory, fmt.Sprintf("%x.json", sha256.Sum256(raw)))
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		info, statErr := os.Lstat(destination)
		if statErr != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("无法确认已有设备档案，未覆盖原文件")
		}
		existing, readErr := readFingerprintProfile(destination)
		if readErr != nil || !bytes.Equal(existing, raw) {
			return nil, fmt.Errorf("已有设备档案内容异常，未覆盖原文件")
		}
		return &FingerprintProfileImportResult{FilePath: destination, ConvertedFrom: convertedFrom, TemplateID: templateID}, nil
	}
	if err != nil {
		return nil, err
	}
	_, writeErr := file.Write(raw)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(destination)
	}
	if writeErr != nil {
		return nil, writeErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return &FingerprintProfileImportResult{FilePath: destination, ConvertedFrom: convertedFrom, TemplateID: templateID}, nil
}

func (a *App) BrowserFingerprintProfileImport() (*FingerprintProfileImportResult, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("文件选择器未初始化")
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: "导入真实设备 Fingerprint Profile", Filters: []wailsruntime.FileFilter{{DisplayName: "Fingerprint Profile JSON", Pattern: "*.json"}}})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	return a.importFingerprintProfileFile(path)
}

func prepareClearcoteProfileArgs(rawArgs, launchArgs []string) ([]string, error) {
	stored, err := readClearcoteStoredConfig(rawArgs)
	if err != nil {
		return nil, err
	}
	if stored.Mode == "auto" {
		return launchArgs, nil
	}
	if stored.FingerprintProfile == nil || stored.FingerprintProfile.FilePath == "" {
		if stored.Mode == "profile" {
			return nil, fmt.Errorf("请选择真实设备 Profile JSON")
		}
		return launchArgs, nil
	}
	if stored.FingerprintProfile.Source != "file" {
		return nil, fmt.Errorf("不支持的设备 Profile 来源")
	}
	payload, err := encodeFingerprintProfile(stored.FingerprintProfile.FilePath)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(launchArgs)+1)
	for _, arg := range launchArgs {
		if browserFingerprintArgKey(arg) != "--fingerprint-profile" {
			result = append(result, arg)
		}
	}
	return append(result, "--fingerprint-profile="+payload), nil
}
