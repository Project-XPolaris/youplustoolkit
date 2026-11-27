// Package youmeili 是四个内容服务（YouVideo / YouComic / YouPhoto / YouMusic）
// 共用的 Meilisearch 接入。
//
// 为什么要有这个包：四家原本各写一套，出现了三种取 client 的方式、三种
// 「能不能用」的判据，以及两种配置键名（apiKey / api_key，viper 归一化后是
// 两个不同的 key，写错那个会静默 401）。统一到这里之后只剩一个判据：Enabled()。
//
// 最重要的语义在 OnInit：**永不返回 error**。
//
// harukap 的 Run() 对插件 OnInit 返回的错误是 bootLogger.Fatal——一个可选组件
// 连不上就会让整个服务起不来。Meilisearch 是可重建的索引，不是数据源，
// 它挂了最多是搜索变差，绝不该拖垮进程。所以这里失败时只 warn，并把 Client
// 留成 nil，让所有下游的 Client == nil / Enabled() 判断自然走降级路径。
package youmeili

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/allentom/harukap"
	"github.com/meilisearch/meilisearch-go"
	log "github.com/sirupsen/logrus"
)

// ErrDisabled 由 Post 在 client 不可用时返回。调用方应视为「没有数据」而不是故障：
// 照片入库、标签落地这些写入路径不能因为 Meilisearch 关着就失败。
var ErrDisabled = errors.New("meilisearch is not enabled")

// 关闭原因。给前端做「为什么这个功能没了」的可见提示用，不要拿 Reason 做逻辑判断。
const (
	CodeOK          = "ok"
	CodeDisabled    = "disabled"    // meilisearch.enable = false
	CodeUnreachable = "unreachable" // 开了但连不上
)

// Plugin 持有共享的 Meilisearch client。
//
// 失败时 Client 恒为 nil；成功时 Code = CodeOK。任何调用点都应该先问 Enabled()，
// 而不是自己拼 Client == nil || !enable 之类的组合判断。
type Plugin struct {
	Client meilisearch.ServiceManager
	Host   string
	APIKey string
	Code   string
	Reason string

	// httpClient 只服务于 Post —— meilisearch-go v0.32.0 的 GetDocument 不能
	// 请求向量（DocumentQuery 只有 Fields），所以过滤取文档和取向量这两个接口
	// 直接发 JSON。超时限制避免一个卡住的 Meilisearch 把 reconcile 扫描拖死。
	httpClient *http.Client
}

func (p *Plugin) OnInit(e *harukap.HarukaAppEngine) error {
	cfg := e.ConfigProvider.Manager
	if !cfg.GetBool("meilisearch.enable") {
		p.Code, p.Reason = CodeDisabled, "未启用（配置 meilisearch.enable=false）"
		log.Info("meilisearch: 未启用，依赖它的功能保持关闭")
		return nil
	}
	host := cfg.GetString("meilisearch.host")
	key := cfg.GetString("meilisearch.apiKey")
	p.Host, p.APIKey = host, key
	p.httpClient = &http.Client{Timeout: 30 * time.Second}

	client := meilisearch.New(host, meilisearch.WithAPIKey(key))
	if _, err := client.Health(); err != nil {
		// 不 return error，也不把坏 client 交出去。
		p.Code, p.Reason = CodeUnreachable, fmt.Sprintf("%s 无响应", host)
		log.Warnf("meilisearch: %s 不可用，依赖它的功能暂时关闭：%v", host, err)
		return nil
	}
	p.Client, p.Code, p.Reason = client, CodeOK, ""
	log.Infof("meilisearch: 已连接 %s", host)
	return nil
}

// Enabled 是「能不能用」的唯一判据。配置开着但连不上时它是 false。
func (p *Plugin) Enabled() bool {
	return p != nil && p.Client != nil
}

// DisabledReason 返回一句可展示的中文原因；可用时返回空串。
func (p *Plugin) DisabledReason() string {
	if p.Enabled() {
		return ""
	}
	if p.Reason == "" {
		return "未启用"
	}
	return p.Reason
}

// Post 直接向 Meilisearch 的 HTTP API 发一个 JSON POST 请求。
//
// 只给 SDK 没建模的接口用（过滤取文档、取向量）；其余一律走 Client，
// 让生成类型继续做它的活。
func (p *Plugin) Post(path string, body interface{}, out interface{}) error {
	if !p.Enabled() {
		return ErrDisabled
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode %s request: %w", path, err)
	}
	url := strings.TrimSuffix(p.Host, "/") + path
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build %s request: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("post %s: %w", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read %s response: %w", path, err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("post %s: %s %s", path, resp.Status, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s response: %w", path, err)
	}
	return nil
}

// GetPluginConfig 提供配置快照给启动日志，绝不回显 key。
func (p *Plugin) GetPluginConfig() map[string]interface{} {
	return map[string]interface{}{
		"host":   p.Host,
		"apiKey": "***",
		"code":   p.Code,
		"reason": p.Reason,
	}
}
