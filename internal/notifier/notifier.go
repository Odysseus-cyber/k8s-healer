package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Report 结构化故障诊断报告（发给 Webhook 的最终 JSON 载荷）
type Report struct {
	PolicyName    string    `json:"policyName"`
	Namespace     string    `json:"namespace"`
	PodName       string    `json:"podName"`
	ContainerName string    `json:"containerName"`
	TargetKey     string    `json:"targetKey"`
	FaultType     string    `json:"faultType"`
	ActionResult  string    `json:"actionResult"`
	Logs          string    `json:"logs"`
	Events        []string  `json:"events"`
	LLMSummary    string    `json:"llmSummary"`
	Timestamp     time.Time `json:"timestamp"`
}

// Notifier 告警推送接口（后续可扩展钉钉、飞书、Slack 等实现）
type Notifier interface {
	Send(ctx context.Context, webhookURL string, report *Report) error
}

// Analyzer 大模型根因分析扩展口（后续可无缝替换为 Gemini/OpenAI/Ollama 实现）
type Analyzer interface {
	Summarize(ctx context.Context, report *Report) (string, error)
}

// 通用 HTTP Webhook 实现
type WebhookNotifier struct {
	client *http.Client
}

func NewWebhookNotifier() *WebhookNotifier {
	return &WebhookNotifier{
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

func (w *WebhookNotifier) Send(ctx context.Context, webhookURL string, report *Report) error {
	payload, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("序列化报告失败：%w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("发送 Webhhok 失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Webhook 返回非 2xx 状态码：%d", resp.StatusCode)
	}
	return nil
}

// 默认的大模型分析桩（无需 API Key 即可跑通链路）
type StubAnalyzer struct{}

func NewStubAnalyzer() *StubAnalyzer {
	return &StubAnalyzer{}
}

func (s *StubAnalyzer) Summarize(ctx context.Context, report *Report) (string, error) {
	// 预留扩展口：未来在这里组装 Prompt 调用大模型 API
	return fmt.Sprintf("[AI 根因摘要占位] Pod %s 发生 %s，已执行 %s，共采集到 %d 条事件。",
		report.PodName, report.FaultType, report.ActionResult, len(report.Events)), nil
}
