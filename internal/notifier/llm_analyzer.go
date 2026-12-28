package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type LLMAnalyzer struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

func NewLLMAnalyzer(baseURL, apiKey, model string) *LLMAnalyzer {
	return &LLMAnalyzer{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		client:  &http.Client{Timeout: 35 * time.Second},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

func (a *LLMAnalyzer) Summarize(ctx context.Context, report *Report) (string, error) {
	llmCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	reqBody := chatRequest{
		Model: a.model,
		Messages: []chatMessage{
			{
				Role: "system",
				Content: "你是资深 Kubernetes SRE 助手。" +
					"请基于提供的故障 Logs 和 Events，用简明中文直接输出两部分：" +
					"1. 根因分析（1-2句话）；" +
					"2. 修复建议（1-3条具体操作）。" +
					"不要输出多余寒暄。",
			},
			{
				Role:    "user",
				Content: buildPrompt(report),
			},
		},
		Temperature: 0.2,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化 LLM 请求失败：%w", err)
	}

	endpoint := a.baseURL + "/chat/completions"
	req, err := http.NewRequestWithContext(llmCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("构造 LLM 请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if a.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+a.apiKey)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("调用 LLM 接口失败：%w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取 LLM 响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("LLM 返回异常状态码 %d: %s", resp.StatusCode, string(body))
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("解析 LLM JSON 失败：%w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("LLM 返回结果为空")
	}

	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func buildPrompt(report *Report) string {
	logs := truncateTail(report.Logs, 2000)
	events := report.Events
	if len(events) > 10 {
		events = events[len(events)-10:]
	}
	return fmt.Sprintf(
		"Pod: %s (Namespace: %s)\n"+
			"Container: %s\n"+
			"故障类型：%s\n"+
			"已执行自愈动作：%s\n\n"+
			"最近 Events：\n%s\n\n末尾"+
			"Logs：\n%s",
		report.PodName,
		report.Namespace,
		report.ContainerName,
		report.FaultType,
		report.ActionResult,
		strings.Join(events, "\n"),
		logs,
	)
}

func truncateTail(s string, maxChars int) string {
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	return "...（前略）\n" + string(runes[len(runes)-maxChars:])
}
