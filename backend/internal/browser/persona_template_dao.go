package browser

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

/*
Migration 23 — fingerprint templates and browser profile persona bindings

将以下 stmts 合入 backend/internal/database/sqlite.go 的 Migration 23。

触发器假定 browser_profiles 的主键列名为 id。
如果现有表的主键列名为 profile_id，请将 OLD.id 改为 OLD.profile_id。

stmts := []string{
	`CREATE TABLE IF NOT EXISTS fingerprint_templates (
		template_id TEXT PRIMARY KEY,
		source_product TEXT NOT NULL DEFAULT '',
		format TEXT NOT NULL DEFAULT '',
		pool TEXT NOT NULL DEFAULT '',
		os_family TEXT NOT NULL DEFAULT '',
		os_version TEXT NOT NULL DEFAULT '',
		browser_brand TEXT NOT NULL DEFAULT '',
		browser_major INTEGER NOT NULL DEFAULT 0,
		cpu_cores INTEGER NOT NULL DEFAULT 0,
		device_memory REAL NOT NULL DEFAULT 0,
		screen_width INTEGER NOT NULL DEFAULT 0,
		screen_height INTEGER NOT NULL DEFAULT 0,
		scale_factor REAL NOT NULL DEFAULT 1,
		gpu_vendor TEXT NOT NULL DEFAULT '',
		gpu_renderer TEXT NOT NULL DEFAULT '',
		gpu_vendor_family TEXT NOT NULL DEFAULT '',
		fonts_count INTEGER NOT NULL DEFAULT 0,
		core_signature TEXT NOT NULL DEFAULT '',
		exclude_reason TEXT NOT NULL DEFAULT '',
		compiled_profile_path TEXT NOT NULL DEFAULT '',
		persona_json TEXT NOT NULL DEFAULT '',
		sanitize_report_json TEXT NOT NULL DEFAULT '',
		imported_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`,

	`CREATE INDEX IF NOT EXISTS idx_fingerprint_templates_pool_os
		ON fingerprint_templates (pool, os_family)`,

	`CREATE INDEX IF NOT EXISTS idx_fingerprint_templates_gpu_family
		ON fingerprint_templates (gpu_vendor_family)`,

	`CREATE INDEX IF NOT EXISTS idx_fingerprint_templates_core_sig
		ON fingerprint_templates (core_signature)`,

	`CREATE TABLE IF NOT EXISTS browser_profile_persona_bindings (
		profile_id TEXT PRIMARY KEY,
		template_id TEXT NOT NULL DEFAULT '',
		preset TEXT NOT NULL DEFAULT 'legacy_passthrough',
		compiled_profile_path TEXT NOT NULL DEFAULT '',
		proxy_geo_sync_json TEXT NOT NULL DEFAULT '{}',
		custom_overrides_json TEXT NOT NULL DEFAULT '{}',
		lock_template_version INTEGER NOT NULL DEFAULT 0
			CHECK(lock_template_version IN (0,1)),
		preserve_host_gpu INTEGER NOT NULL DEFAULT 0
			CHECK(preserve_host_gpu IN (0,1)),
		updated_at TEXT NOT NULL DEFAULT ''
	)`,

	`CREATE INDEX IF NOT EXISTS idx_browser_profile_persona_bindings_template_id
		ON browser_profile_persona_bindings (template_id)`,

	`CREATE TRIGGER IF NOT EXISTS trg_browser_profile_persona_bindings_delete
		AFTER DELETE ON browser_profiles
		FOR EACH ROW
		BEGIN
			DELETE FROM browser_profile_persona_bindings
			WHERE profile_id = OLD.id;
		END`,
}

迁移说明：
  - 不修改 browser_profiles 的现有表结构。
  - 不为已有实例自动创建绑定记录。
  - 不对 template_id 建立级联删除外键，保留已有实例的绑定配置。
  - 额外的 bindings.template_id 索引用于绑定计数及反向查询。
*/

// FingerprintTemplateRecord 表示一条设备档案模板记录。
type FingerprintTemplateRecord struct {
	TemplateID          string  `json:"templateId"`
	SourceProduct       string  `json:"sourceProduct"`
	Format              string  `json:"format"`
	Pool                string  `json:"pool"`
	OSFamily            string  `json:"osFamily"`
	OSVersion           string  `json:"osVersion"`
	BrowserBrand        string  `json:"browserBrand"`
	BrowserMajor        int     `json:"browserMajor"`
	CPUCores            int     `json:"cpuCores"`
	DeviceMemory        float64 `json:"deviceMemory"`
	ScreenWidth         int     `json:"screenWidth"`
	ScreenHeight        int     `json:"screenHeight"`
	ScaleFactor         float64 `json:"scaleFactor"`
	GPUVendor           string  `json:"gpuVendor"`
	GPURenderer         string  `json:"gpuRenderer"`
	GPUVendorFamily     string  `json:"gpuVendorFamily"`
	FontsCount          int     `json:"fontsCount"`
	CoreSignature       string  `json:"coreSignature"`
	ExcludeReason       string  `json:"excludeReason"`
	CompiledProfilePath string  `json:"compiledProfilePath"`
	PersonaJSON         string  `json:"personaJson"`
	SanitizeReportJSON  string  `json:"sanitizeReportJson"`
	ImportedAt          string  `json:"importedAt"`
	UpdatedAt           string  `json:"updatedAt"`

	// AssignedCount 由绑定表实时统计，不参与持久化。
	AssignedCount int `json:"assignedCount"`
}

// FingerprintTemplateFilter 定义模板列表筛选及分页条件。
//
// 字符串筛选条件为空时不限制对应字段。
// Limit <= 0 表示不限制返回条数。
// Offset < 0 时按 0 处理。
type FingerprintTemplateFilter struct {
	Pool            string `json:"pool"`
	SourceProduct   string `json:"sourceProduct"`
	OSFamily        string `json:"osFamily"`
	BrowserBrand    string `json:"browserBrand"`
	GPUVendorFamily string `json:"gpuVendorFamily"`
	Search          string `json:"search"`
	Deduplicate     bool   `json:"deduplicate"`
	OnlyUnused      bool   `json:"onlyUnused"`
	Limit           int    `json:"limit"`
	Offset          int    `json:"offset"`
}

// FingerprintTemplateStats 表示模板库统计信息。
type FingerprintTemplateStats struct {
	Total         int            `json:"total"`
	P0Count       int            `json:"p0Count"`
	P1Count       int            `json:"p1Count"`
	ExcludedCount int            `json:"excludedCount"`
	UniqueP0Count int            `json:"uniqueP0Count"`
	BySource      map[string]int `json:"bySource"`
	ByGPUVendor   map[string]int `json:"byGpuVendor"`
}

// ProfilePersonaBinding 表示浏览器实例与设备档案模板之间的绑定。
//
// 未迁移的旧实例允许不存在对应绑定记录。
type ProfilePersonaBinding struct {
	ProfileID           string `json:"profileId"`
	TemplateID          string `json:"templateId"`
	Preset              string `json:"preset"`
	CompiledProfilePath string `json:"compiledProfilePath"`
	ProxyGeoSyncJSON    string `json:"proxyGeoSyncJson"`
	CustomOverridesJSON string `json:"customOverridesJson"`
	LockTemplateVersion bool   `json:"lockTemplateVersion"`
	PreserveHostGPU     bool   `json:"preserveHostGpu"`
	UpdatedAt           string `json:"updatedAt"`
}

// FingerprintTemplateDAO 定义设备档案模板数据访问接口。
type FingerprintTemplateDAO interface {
	Upsert(rec FingerprintTemplateRecord) error
	BulkUpsert(recs []FingerprintTemplateRecord) (int, error)
	Get(templateID string) (FingerprintTemplateRecord, error)
	List(filter FingerprintTemplateFilter) ([]FingerprintTemplateRecord, int, error)
	Stats() (FingerprintTemplateStats, error)
	PickUnused(pool, osFamily, preferredGPUVendor string) (FingerprintTemplateRecord, error)
	Delete(templateID string) error
	ClearAll() error
}

// ProfilePersonaBindingDAO 定义浏览器实例设备档案绑定数据访问接口。
type ProfilePersonaBindingDAO interface {
	Get(profileID string) (ProfilePersonaBinding, error)
	Upsert(binding ProfilePersonaBinding) error
	Delete(profileID string) error
	ListByTemplateID(templateID string) ([]ProfilePersonaBinding, error)
}

// SQLiteFingerprintTemplateDAO 是 FingerprintTemplateDAO 的 SQLite 实现。
type SQLiteFingerprintTemplateDAO struct {
	db *sql.DB
}

// SQLiteProfilePersonaBindingDAO 是 ProfilePersonaBindingDAO 的 SQLite 实现。
type SQLiteProfilePersonaBindingDAO struct {
	db *sql.DB
}

var (
	_ FingerprintTemplateDAO   = (*SQLiteFingerprintTemplateDAO)(nil)
	_ ProfilePersonaBindingDAO = (*SQLiteProfilePersonaBindingDAO)(nil)
)

// NewSQLiteFingerprintTemplateDAO 创建 SQLite 设备档案模板 DAO。
func NewSQLiteFingerprintTemplateDAO(db *sql.DB) *SQLiteFingerprintTemplateDAO {
	return &SQLiteFingerprintTemplateDAO{db: db}
}

// NewSQLiteProfilePersonaBindingDAO 创建 SQLite 实例设备档案绑定 DAO。
func NewSQLiteProfilePersonaBindingDAO(db *sql.DB) *SQLiteProfilePersonaBindingDAO {
	return &SQLiteProfilePersonaBindingDAO{db: db}
}

const (
	fingerprintTemplatePoolP0       = "p0_windows_chromium"
	fingerprintTemplatePoolP1       = "p1_cross_os_chromium"
	fingerprintTemplatePoolExcluded = "excluded"

	profilePersonaDefaultPreset = "legacy_passthrough"
)

// fingerprintTemplateUpsertSQL 保留已有记录的首次导入时间。
//
// 当历史记录的 imported_at 为空时，允许通过重新导入补齐。
const fingerprintTemplateUpsertSQL = `
INSERT INTO fingerprint_templates (
	template_id,
	source_product,
	format,
	pool,
	os_family,
	os_version,
	browser_brand,
	browser_major,
	cpu_cores,
	device_memory,
	screen_width,
	screen_height,
	scale_factor,
	gpu_vendor,
	gpu_renderer,
	gpu_vendor_family,
	fonts_count,
	core_signature,
	exclude_reason,
	compiled_profile_path,
	persona_json,
	sanitize_report_json,
	imported_at,
	updated_at
) VALUES (
	?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?, ?
)
ON CONFLICT(template_id) DO UPDATE SET
	source_product = excluded.source_product,
	format = excluded.format,
	pool = excluded.pool,
	os_family = excluded.os_family,
	os_version = excluded.os_version,
	browser_brand = excluded.browser_brand,
	browser_major = excluded.browser_major,
	cpu_cores = excluded.cpu_cores,
	device_memory = excluded.device_memory,
	screen_width = excluded.screen_width,
	screen_height = excluded.screen_height,
	scale_factor = excluded.scale_factor,
	gpu_vendor = excluded.gpu_vendor,
	gpu_renderer = excluded.gpu_renderer,
	gpu_vendor_family = excluded.gpu_vendor_family,
	fonts_count = excluded.fonts_count,
	core_signature = excluded.core_signature,
	exclude_reason = excluded.exclude_reason,
	compiled_profile_path = excluded.compiled_profile_path,
	persona_json = excluded.persona_json,
	sanitize_report_json = excluded.sanitize_report_json,
	imported_at = CASE
		WHEN fingerprint_templates.imported_at = ''
			THEN excluded.imported_at
		ELSE fingerprint_templates.imported_at
	END,
	updated_at = excluded.updated_at
`

// fingerprintTemplateSelectColumns 的字段顺序必须与
// scanFingerprintTemplateRecord 保持一致。
const fingerprintTemplateSelectColumns = `
	t.template_id,
	t.source_product,
	t.format,
	t.pool,
	t.os_family,
	t.os_version,
	t.browser_brand,
	t.browser_major,
	t.cpu_cores,
	t.device_memory,
	t.screen_width,
	t.screen_height,
	t.scale_factor,
	t.gpu_vendor,
	t.gpu_renderer,
	t.gpu_vendor_family,
	t.fonts_count,
	t.core_signature,
	t.exclude_reason,
	t.compiled_profile_path,
	t.persona_json,
	t.sanitize_report_json,
	t.imported_at,
	t.updated_at,
	COALESCE(a.assigned_count, 0) AS assigned_count
`

// fingerprintTemplateAssignmentJoin 按模板聚合绑定数量，避免联表产生重复模板。
const fingerprintTemplateAssignmentJoin = `
LEFT JOIN (
	SELECT
		template_id,
		COUNT(*) AS assigned_count
	FROM browser_profile_persona_bindings
	WHERE template_id <> ''
	GROUP BY template_id
) AS a ON a.template_id = t.template_id
`

const profilePersonaBindingUpsertSQL = `
INSERT INTO browser_profile_persona_bindings (
	profile_id,
	template_id,
	preset,
	compiled_profile_path,
	proxy_geo_sync_json,
	custom_overrides_json,
	lock_template_version,
	preserve_host_gpu,
	updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(profile_id) DO UPDATE SET
	template_id = excluded.template_id,
	preset = excluded.preset,
	compiled_profile_path = excluded.compiled_profile_path,
	proxy_geo_sync_json = excluded.proxy_geo_sync_json,
	custom_overrides_json = excluded.custom_overrides_json,
	lock_template_version = excluded.lock_template_version,
	preserve_host_gpu = excluded.preserve_host_gpu,
	updated_at = excluded.updated_at
`

// profilePersonaBindingSelectColumns 的字段顺序必须与
// scanProfilePersonaBinding 保持一致。
const profilePersonaBindingSelectColumns = `
	profile_id,
	template_id,
	preset,
	compiled_profile_path,
	proxy_geo_sync_json,
	custom_overrides_json,
	lock_template_version,
	preserve_host_gpu,
	updated_at
`

// personaTemplateRowScanner 同时适用于 *sql.Row 和 *sql.Rows。
type personaTemplateRowScanner interface {
	Scan(dest ...any) error
}

// personaTemplateTimestamp 返回统一的 UTC RFC3339 时间。
func personaTemplateTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func personaTemplateBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// normalizeFingerprintTemplateRecord 处理主键、时间及数据库默认值。
//
// PersonaJSON 和 SanitizeReportJSON 保留调用方提供的原始内容。
func normalizeFingerprintTemplateRecord(
	rec FingerprintTemplateRecord,
	now string,
) (FingerprintTemplateRecord, error) {
	rec.TemplateID = strings.TrimSpace(rec.TemplateID)
	if rec.TemplateID == "" {
		return FingerprintTemplateRecord{}, fmt.Errorf(
			"fingerprint template: template_id is required",
		)
	}

	if rec.ScaleFactor == 0 {
		rec.ScaleFactor = 1
	}

	if strings.TrimSpace(rec.ImportedAt) == "" {
		rec.ImportedAt = now
	}

	if strings.TrimSpace(rec.UpdatedAt) == "" {
		rec.UpdatedAt = now
	}

	return rec, nil
}

// fingerprintTemplateUpsertArgs 按 INSERT 字段顺序构造参数。
// AssignedCount 为查询字段，不参与写入。
func fingerprintTemplateUpsertArgs(rec FingerprintTemplateRecord) []any {
	return []any{
		rec.TemplateID,
		rec.SourceProduct,
		rec.Format,
		rec.Pool,
		rec.OSFamily,
		rec.OSVersion,
		rec.BrowserBrand,
		rec.BrowserMajor,
		rec.CPUCores,
		rec.DeviceMemory,
		rec.ScreenWidth,
		rec.ScreenHeight,
		rec.ScaleFactor,
		rec.GPUVendor,
		rec.GPURenderer,
		rec.GPUVendorFamily,
		rec.FontsCount,
		rec.CoreSignature,
		rec.ExcludeReason,
		rec.CompiledProfilePath,
		rec.PersonaJSON,
		rec.SanitizeReportJSON,
		rec.ImportedAt,
		rec.UpdatedAt,
	}
}

func scanFingerprintTemplateRecord(
	row personaTemplateRowScanner,
) (FingerprintTemplateRecord, error) {
	var rec FingerprintTemplateRecord

	err := row.Scan(
		&rec.TemplateID,
		&rec.SourceProduct,
		&rec.Format,
		&rec.Pool,
		&rec.OSFamily,
		&rec.OSVersion,
		&rec.BrowserBrand,
		&rec.BrowserMajor,
		&rec.CPUCores,
		&rec.DeviceMemory,
		&rec.ScreenWidth,
		&rec.ScreenHeight,
		&rec.ScaleFactor,
		&rec.GPUVendor,
		&rec.GPURenderer,
		&rec.GPUVendorFamily,
		&rec.FontsCount,
		&rec.CoreSignature,
		&rec.ExcludeReason,
		&rec.CompiledProfilePath,
		&rec.PersonaJSON,
		&rec.SanitizeReportJSON,
		&rec.ImportedAt,
		&rec.UpdatedAt,
		&rec.AssignedCount,
	)
	if err != nil {
		return FingerprintTemplateRecord{}, err
	}

	return rec, nil
}

func scanProfilePersonaBinding(
	row personaTemplateRowScanner,
) (ProfilePersonaBinding, error) {
	var binding ProfilePersonaBinding
	var lockTemplateVersion int
	var preserveHostGPU int

	err := row.Scan(
		&binding.ProfileID,
		&binding.TemplateID,
		&binding.Preset,
		&binding.CompiledProfilePath,
		&binding.ProxyGeoSyncJSON,
		&binding.CustomOverridesJSON,
		&lockTemplateVersion,
		&preserveHostGPU,
		&binding.UpdatedAt,
	)
	if err != nil {
		return ProfilePersonaBinding{}, err
	}

	binding.LockTemplateVersion = lockTemplateVersion != 0
	binding.PreserveHostGPU = preserveHostGPU != 0

	return binding, nil
}

// escapeFingerprintTemplateLike 将用户输入作为普通文本进行模糊匹配，
// 避免百分号和下划线被 SQLite LIKE 解释为通配符。
func escapeFingerprintTemplateLike(value string) string {
	return strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	).Replace(value)
}

// buildFingerprintTemplateWhere 构建模板筛选条件。
//
// SQL 字段名全部来自固定代码，用户输入仅通过占位符传递。
func buildFingerprintTemplateWhere(
	filter FingerprintTemplateFilter,
) (string, []any) {
	conditions := make([]string, 0, 7)
	args := make([]any, 0, 9)

	if value := strings.TrimSpace(filter.Pool); value != "" {
		conditions = append(conditions, "t.pool = ?")
		args = append(args, value)
	}

	if value := strings.TrimSpace(filter.SourceProduct); value != "" {
		conditions = append(conditions, "t.source_product = ?")
		args = append(args, value)
	}

	if value := strings.TrimSpace(filter.OSFamily); value != "" {
		conditions = append(conditions, "t.os_family = ?")
		args = append(args, value)
	}

	if value := strings.TrimSpace(filter.BrowserBrand); value != "" {
		conditions = append(conditions, "t.browser_brand = ?")
		args = append(args, value)
	}

	if value := strings.TrimSpace(filter.GPUVendorFamily); value != "" {
		conditions = append(conditions, "t.gpu_vendor_family = ?")
		args = append(args, value)
	}

	if value := strings.TrimSpace(filter.Search); value != "" {
		pattern := "%" + escapeFingerprintTemplateLike(value) + "%"

		conditions = append(conditions, `(
			t.template_id LIKE ? ESCAPE '\'
			OR t.gpu_renderer LIKE ? ESCAPE '\'
			OR t.gpu_vendor LIKE ? ESCAPE '\'
			OR t.browser_brand LIKE ? ESCAPE '\'
		)`)

		args = append(args, pattern, pattern, pattern, pattern)
	}

	if filter.OnlyUnused {
		conditions = append(
			conditions,
			`NOT EXISTS (
				SELECT 1
				FROM browser_profile_persona_bindings AS b
				WHERE b.template_id = t.template_id
			)`,
		)
	}

	if len(conditions) == 0 {
		return "", args
	}

	return " WHERE " + strings.Join(conditions, " AND "), args
}

// buildFingerprintTemplateCandidates 构建列表和计数共用的候选集。
//
// 先执行筛选，再按 core_signature 去重。
// 同一签名保留 imported_at 最早的记录，时间相同时按 template_id 排序。
// 空签名表示缺少可用签名，每条记录独立保留。
//
// 候选集仅包含 template_id，避免窗口排序复制完整 Persona JSON。
func buildFingerprintTemplateCandidates(
	filter FingerprintTemplateFilter,
) (string, []any) {
	where, args := buildFingerprintTemplateWhere(filter)

	if !filter.Deduplicate {
		return `
WITH candidates AS (
	SELECT t.template_id
	FROM fingerprint_templates AS t
	` + where + `
)
`, args
	}

	return `
WITH ranked AS (
	SELECT
		t.template_id,
		ROW_NUMBER() OVER (
			PARTITION BY
				t.core_signature,
				CASE
					WHEN t.core_signature = '' THEN t.template_id
					ELSE ''
				END
			ORDER BY
				t.imported_at ASC,
				t.template_id ASC
		) AS signature_rank
	FROM fingerprint_templates AS t
	` + where + `
),
candidates AS (
	SELECT template_id
	FROM ranked
	WHERE signature_rank = 1
)
`, args
}

// Upsert 新增或更新单条设备档案模板。
func (d *SQLiteFingerprintTemplateDAO) Upsert(
	rec FingerprintTemplateRecord,
) error {
	rec, err := normalizeFingerprintTemplateRecord(
		rec,
		personaTemplateTimestamp(),
	)
	if err != nil {
		return err
	}

	_, err = d.db.Exec(
		fingerprintTemplateUpsertSQL,
		fingerprintTemplateUpsertArgs(rec)...,
	)
	if err != nil {
		return fmt.Errorf(
			"upsert fingerprint template %q: %w",
			rec.TemplateID,
			err,
		)
	}

	return nil
}

// BulkUpsert 在单个事务中批量新增或更新模板。
//
// 整个批次复用预编译语句和默认时间戳。
// 任意记录失败时回滚整个事务，返回已提交数量 0。
// 成功时返回处理的输入记录条数，包含重复主键的更新操作。
func (d *SQLiteFingerprintTemplateDAO) BulkUpsert(
	recs []FingerprintTemplateRecord,
) (int, error) {
	if len(recs) == 0 {
		return 0, nil
	}

	tx, err := d.db.Begin()
	if err != nil {
		return 0, fmt.Errorf(
			"begin fingerprint template bulk upsert: %w",
			err,
		)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(fingerprintTemplateUpsertSQL)
	if err != nil {
		return 0, fmt.Errorf(
			"prepare fingerprint template bulk upsert: %w",
			err,
		)
	}
	defer stmt.Close()

	now := personaTemplateTimestamp()

	for i := range recs {
		rec, err := normalizeFingerprintTemplateRecord(recs[i], now)
		if err != nil {
			return 0, fmt.Errorf(
				"normalize fingerprint template at index %d: %w",
				i,
				err,
			)
		}

		if _, err := stmt.Exec(
			fingerprintTemplateUpsertArgs(rec)...,
		); err != nil {
			return 0, fmt.Errorf(
				"bulk upsert fingerprint template %q at index %d: %w",
				rec.TemplateID,
				i,
				err,
			)
		}
	}

	if err := stmt.Close(); err != nil {
		return 0, fmt.Errorf(
			"close fingerprint template bulk upsert statement: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf(
			"commit fingerprint template bulk upsert: %w",
			err,
		)
	}

	return len(recs), nil
}

// Get 根据模板 ID 读取完整模板及当前绑定数量。
// 模板不存在时原样返回 sql.ErrNoRows。
func (d *SQLiteFingerprintTemplateDAO) Get(
	templateID string,
) (FingerprintTemplateRecord, error) {
	templateID = strings.TrimSpace(templateID)

	const query = `
SELECT ` + fingerprintTemplateSelectColumns + `
FROM fingerprint_templates AS t
LEFT JOIN (
	SELECT
		template_id,
		COUNT(*) AS assigned_count
	FROM browser_profile_persona_bindings
	WHERE template_id = ?
	GROUP BY template_id
) AS a ON a.template_id = t.template_id
WHERE t.template_id = ?
`

	rec, err := scanFingerprintTemplateRecord(
		d.db.QueryRow(query, templateID, templateID),
	)
	if err == sql.ErrNoRows {
		return FingerprintTemplateRecord{}, sql.ErrNoRows
	}
	if err != nil {
		return FingerprintTemplateRecord{}, fmt.Errorf(
			"get fingerprint template %q: %w",
			templateID,
			err,
		)
	}

	return rec, nil
}

// List 返回当前页模板与分页前的总命中数。
//
// 总数和列表在同一读事务中查询，确保两者使用一致的数据快照。
// 去重及未使用筛选均在分页之前完成。
// 返回顺序按首次导入时间倒序、模板 ID 升序排列。
func (d *SQLiteFingerprintTemplateDAO) List(
	filter FingerprintTemplateFilter,
) ([]FingerprintTemplateRecord, int, error) {
	records := make([]FingerprintTemplateRecord, 0)

	if filter.Offset < 0 {
		filter.Offset = 0
	}

	candidates, args := buildFingerprintTemplateCandidates(filter)

	tx, err := d.db.Begin()
	if err != nil {
		return nil, 0, fmt.Errorf(
			"begin fingerprint template list: %w",
			err,
		)
	}
	defer tx.Rollback()

	countQuery := candidates + `
SELECT COUNT(*)
FROM candidates
`

	var total int
	if err := tx.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf(
			"count fingerprint templates: %w",
			err,
		)
	}

	if total == 0 || filter.Offset >= total {
		if err := tx.Commit(); err != nil {
			return nil, 0, fmt.Errorf(
				"commit fingerprint template list: %w",
				err,
			)
		}

		return records, total, nil
	}

	listQuery := candidates + `
SELECT ` + fingerprintTemplateSelectColumns + `
FROM candidates AS c
INNER JOIN fingerprint_templates AS t
	ON t.template_id = c.template_id
` + fingerprintTemplateAssignmentJoin + `
ORDER BY
	t.imported_at DESC,
	t.template_id ASC
LIMIT ? OFFSET ?
`

	limit := filter.Limit
	if limit <= 0 {
		limit = -1
	}

	listArgs := make([]any, 0, len(args)+2)
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, limit, filter.Offset)

	rows, err := tx.Query(listQuery, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf(
			"list fingerprint templates: %w",
			err,
		)
	}
	defer rows.Close()

	for rows.Next() {
		rec, err := scanFingerprintTemplateRecord(rows)
		if err != nil {
			return nil, 0, fmt.Errorf(
				"scan fingerprint template: %w",
				err,
			)
		}

		records = append(records, rec)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf(
			"iterate fingerprint templates: %w",
			err,
		)
	}

	if err := rows.Close(); err != nil {
		return nil, 0, fmt.Errorf(
			"close fingerprint template rows: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf(
			"commit fingerprint template list: %w",
			err,
		)
	}

	return records, total, nil
}

// Stats 返回模板库全量统计。
//
// UniqueP0Count 与 List 的去重规则一致，空签名记录分别计数。
// ByGPUVendor 按 gpu_vendor_family 聚合。
// BySource 和 ByGPUVendor 均统计所有池中的模板。
func (d *SQLiteFingerprintTemplateDAO) Stats() (
	FingerprintTemplateStats,
	error,
) {
	stats := FingerprintTemplateStats{
		BySource:    make(map[string]int),
		ByGPUVendor: make(map[string]int),
	}

	tx, err := d.db.Begin()
	if err != nil {
		return FingerprintTemplateStats{}, fmt.Errorf(
			"begin fingerprint template stats: %w",
			err,
		)
	}
	defer tx.Rollback()

	const summaryQuery = `
SELECT
	COUNT(*),
	COUNT(CASE WHEN pool = ? THEN 1 END),
	COUNT(CASE WHEN pool = ? THEN 1 END),
	COUNT(CASE WHEN pool = ? THEN 1 END),
	COUNT(DISTINCT CASE
		WHEN pool = ? AND core_signature <> ''
			THEN core_signature
	END)
	+
	COUNT(CASE
		WHEN pool = ? AND core_signature = ''
			THEN 1
	END)
FROM fingerprint_templates
`

	err = tx.QueryRow(
		summaryQuery,
		fingerprintTemplatePoolP0,
		fingerprintTemplatePoolP1,
		fingerprintTemplatePoolExcluded,
		fingerprintTemplatePoolP0,
		fingerprintTemplatePoolP0,
	).Scan(
		&stats.Total,
		&stats.P0Count,
		&stats.P1Count,
		&stats.ExcludedCount,
		&stats.UniqueP0Count,
	)
	if err != nil {
		return FingerprintTemplateStats{}, fmt.Errorf(
			"query fingerprint template summary: %w",
			err,
		)
	}

	const distributionQuery = `
SELECT
	'source' AS dimension,
	source_product AS category,
	COUNT(*) AS total
FROM fingerprint_templates
GROUP BY source_product

UNION ALL

SELECT
	'gpu' AS dimension,
	gpu_vendor_family AS category,
	COUNT(*) AS total
FROM fingerprint_templates
GROUP BY gpu_vendor_family
`

	rows, err := tx.Query(distributionQuery)
	if err != nil {
		return FingerprintTemplateStats{}, fmt.Errorf(
			"query fingerprint template distributions: %w",
			err,
		)
	}
	defer rows.Close()

	for rows.Next() {
		var dimension string
		var category string
		var count int

		if err := rows.Scan(&dimension, &category, &count); err != nil {
			return FingerprintTemplateStats{}, fmt.Errorf(
				"scan fingerprint template distribution: %w",
				err,
			)
		}

		switch dimension {
		case "source":
			stats.BySource[category] = count
		case "gpu":
			stats.ByGPUVendor[category] = count
		}
	}

	if err := rows.Err(); err != nil {
		return FingerprintTemplateStats{}, fmt.Errorf(
			"iterate fingerprint template distributions: %w",
			err,
		)
	}

	if err := rows.Close(); err != nil {
		return FingerprintTemplateStats{}, fmt.Errorf(
			"close fingerprint template distribution rows: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return FingerprintTemplateStats{}, fmt.Errorf(
			"commit fingerprint template stats: %w",
			err,
		)
	}

	return stats, nil
}

// PickUnused 从指定模板池及操作系统范围内选择模板。
//
// 选择优先级：
//  1. 当前绑定数量最少，未绑定模板优先。
//  2. 相同绑定数量下优先匹配首选 GPU 厂商家族或厂商名称。
//  3. 条件相同时随机选择，减少固定排序导致的集中分配。
//
// pool 为空时默认排除 excluded 池。
// osFamily 为空时不限制操作系统。
// 无候选模板时原样返回 sql.ErrNoRows。
//
// 此方法仅执行查询，不预留模板。并发调用方需要在业务层协调选择与绑定。
func (d *SQLiteFingerprintTemplateDAO) PickUnused(
	pool string,
	osFamily string,
	preferredGPUVendor string,
) (FingerprintTemplateRecord, error) {
	pool = strings.TrimSpace(pool)
	osFamily = strings.TrimSpace(osFamily)
	preferredGPUVendor = strings.TrimSpace(preferredGPUVendor)

	conditions := make([]string, 0, 2)
	args := make([]any, 0, 5)

	if pool != "" {
		conditions = append(conditions, "t.pool = ?")
		args = append(args, pool)
	} else {
		conditions = append(conditions, "t.pool <> ?")
		args = append(args, fingerprintTemplatePoolExcluded)
	}

	if osFamily != "" {
		conditions = append(conditions, "t.os_family = ?")
		args = append(args, osFamily)
	}

	query := `
WITH assignment_counts AS (
	SELECT
		template_id,
		COUNT(*) AS assigned_count
	FROM browser_profile_persona_bindings
	WHERE template_id <> ''
	GROUP BY template_id
),
picked AS (
	SELECT
		t.template_id,
		COALESCE(a.assigned_count, 0) AS assigned_count
	FROM fingerprint_templates AS t
	LEFT JOIN assignment_counts AS a
		ON a.template_id = t.template_id
	WHERE ` + strings.Join(conditions, " AND ") + `
	ORDER BY
		COALESCE(a.assigned_count, 0) ASC,
		CASE
			WHEN ? <> '' AND (
				t.gpu_vendor_family = ? COLLATE NOCASE
				OR t.gpu_vendor = ? COLLATE NOCASE
			) THEN 0
			ELSE 1
		END ASC,
		RANDOM()
	LIMIT 1
)
SELECT ` + fingerprintTemplateSelectColumns + `
FROM picked AS a
INNER JOIN fingerprint_templates AS t
	ON t.template_id = a.template_id
`

	args = append(
		args,
		preferredGPUVendor,
		preferredGPUVendor,
		preferredGPUVendor,
	)

	rec, err := scanFingerprintTemplateRecord(
		d.db.QueryRow(query, args...),
	)
	if err == sql.ErrNoRows {
		return FingerprintTemplateRecord{}, sql.ErrNoRows
	}
	if err != nil {
		return FingerprintTemplateRecord{}, fmt.Errorf(
			"pick fingerprint template for pool %q and os %q: %w",
			pool,
			osFamily,
			err,
		)
	}

	return rec, nil
}

// Delete 删除指定模板。
// 保留已有实例的绑定记录和已编译配置路径，不操作文件系统。
// 模板不存在时返回 nil。
func (d *SQLiteFingerprintTemplateDAO) Delete(templateID string) error {
	templateID = strings.TrimSpace(templateID)
	if templateID == "" {
		return fmt.Errorf(
			"delete fingerprint template: template_id is required",
		)
	}

	const query = `
DELETE FROM fingerprint_templates
WHERE template_id = ?
`

	if _, err := d.db.Exec(query, templateID); err != nil {
		return fmt.Errorf(
			"delete fingerprint template %q: %w",
			templateID,
			err,
		)
	}

	return nil
}

// ClearAll 清空模板库。
// 保留浏览器实例、实例绑定及文件系统中的已编译配置。
func (d *SQLiteFingerprintTemplateDAO) ClearAll() error {
	const query = `DELETE FROM fingerprint_templates`

	if _, err := d.db.Exec(query); err != nil {
		return fmt.Errorf(
			"clear fingerprint templates: %w",
			err,
		)
	}

	return nil
}

// Get 读取指定浏览器实例的设备档案绑定。
//
// 未找到时必须原样返回 sql.ErrNoRows，让调用方能够识别旧实例，
// 并继续使用原有启动逻辑。
func (d *SQLiteProfilePersonaBindingDAO) Get(
	profileID string,
) (ProfilePersonaBinding, error) {
	profileID = strings.TrimSpace(profileID)

	const query = `
SELECT ` + profilePersonaBindingSelectColumns + `
FROM browser_profile_persona_bindings
WHERE profile_id = ?
`

	binding, err := scanProfilePersonaBinding(
		d.db.QueryRow(query, profileID),
	)
	if err == sql.ErrNoRows {
		return ProfilePersonaBinding{}, sql.ErrNoRows
	}
	if err != nil {
		return ProfilePersonaBinding{}, fmt.Errorf(
			"get persona binding for profile %q: %w",
			profileID,
			err,
		)
	}

	return binding, nil
}

// Upsert 新增或更新浏览器实例的设备档案绑定。
//
// 允许 TemplateID 为空，以支持仅保存预设及自定义覆盖配置。
// 未提供的预设及 JSON 配置使用数据库定义的默认值。
func (d *SQLiteProfilePersonaBindingDAO) Upsert(
	binding ProfilePersonaBinding,
) error {
	binding.ProfileID = strings.TrimSpace(binding.ProfileID)
	if binding.ProfileID == "" {
		return fmt.Errorf(
			"upsert persona binding: profile_id is required",
		)
	}

	binding.TemplateID = strings.TrimSpace(binding.TemplateID)
	binding.Preset = strings.TrimSpace(binding.Preset)

	if binding.Preset == "" {
		binding.Preset = profilePersonaDefaultPreset
	}

	if strings.TrimSpace(binding.ProxyGeoSyncJSON) == "" {
		binding.ProxyGeoSyncJSON = "{}"
	}

	if strings.TrimSpace(binding.CustomOverridesJSON) == "" {
		binding.CustomOverridesJSON = "{}"
	}

	if strings.TrimSpace(binding.UpdatedAt) == "" {
		binding.UpdatedAt = personaTemplateTimestamp()
	}

	_, err := d.db.Exec(
		profilePersonaBindingUpsertSQL,
		binding.ProfileID,
		binding.TemplateID,
		binding.Preset,
		binding.CompiledProfilePath,
		binding.ProxyGeoSyncJSON,
		binding.CustomOverridesJSON,
		personaTemplateBoolInt(binding.LockTemplateVersion),
		personaTemplateBoolInt(binding.PreserveHostGPU),
		binding.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf(
			"upsert persona binding for profile %q: %w",
			binding.ProfileID,
			err,
		)
	}

	return nil
}

// Delete 删除指定实例的设备档案绑定。
// 不修改浏览器实例及模板记录，绑定不存在时返回 nil。
func (d *SQLiteProfilePersonaBindingDAO) Delete(profileID string) error {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return fmt.Errorf(
			"delete persona binding: profile_id is required",
		)
	}

	const query = `
DELETE FROM browser_profile_persona_bindings
WHERE profile_id = ?
`

	if _, err := d.db.Exec(query, profileID); err != nil {
		return fmt.Errorf(
			"delete persona binding for profile %q: %w",
			profileID,
			err,
		)
	}

	return nil
}

// ListByTemplateID 返回绑定到指定模板的全部实例配置。
// 无匹配记录时返回空切片，保证 JSON 序列化结果为 []。
func (d *SQLiteProfilePersonaBindingDAO) ListByTemplateID(
	templateID string,
) ([]ProfilePersonaBinding, error) {
	templateID = strings.TrimSpace(templateID)

	const query = `
SELECT ` + profilePersonaBindingSelectColumns + `
FROM browser_profile_persona_bindings
WHERE template_id = ?
ORDER BY
	updated_at DESC,
	profile_id ASC
`

	rows, err := d.db.Query(query, templateID)
	if err != nil {
		return nil, fmt.Errorf(
			"list persona bindings for template %q: %w",
			templateID,
			err,
		)
	}
	defer rows.Close()

	bindings := make([]ProfilePersonaBinding, 0)

	for rows.Next() {
		binding, err := scanProfilePersonaBinding(rows)
		if err != nil {
			return nil, fmt.Errorf(
				"scan persona binding for template %q: %w",
				templateID,
				err,
			)
		}

		bindings = append(bindings, binding)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate persona bindings for template %q: %w",
			templateID,
			err,
		)
	}

	return bindings, nil
}
