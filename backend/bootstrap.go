package backend

import (
	appconfig "ant-chrome/backend/internal/config"
	apptray "ant-chrome/backend/internal/tray"
	"errors"
	"fmt"
)

type Config = appconfig.Config
type TrayCallbacks = apptray.Callbacks

func LoadConfig(path string) (*Config, error) {
	cfg, err := appconfig.Load(path)
	if err == nil {
		if appconfig.MigrateLegacyConfig(cfg) {
			if saveErr := cfg.Save(path); saveErr != nil {
				return cfg, fmt.Errorf("配置已迁移到 v%d，但写回失败: %w", appconfig.CurrentConfigVersion, saveErr)
			}
		}
		return cfg, nil
	}
	var validationErr *appconfig.ValidationError
	if errors.As(err, &validationErr) {
		return nil, fmt.Errorf("配置校验失败: %w", err)
	}

	// A default data root would silently detach profiles on a failed upgrade.
	return nil, fmt.Errorf("无法读取原配置，已保留原文件: %w", err)
}

func DefaultConfig() *Config {
	return appconfig.DefaultConfig()
}

func RunTray(cb TrayCallbacks) {
	apptray.Run(cb)
}

func QuitTray() {
	apptray.Quit()
}
