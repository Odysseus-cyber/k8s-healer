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

// DingTalkNotifier 钉钉自定义群机器人实习
type DingTalkNotifier struct {
	client *http.Client
}

// NewDingTalkNotifier 创建钉钉机器人通知
func NewDingTalkNotifier() *DingTalkNotifier {
	return &DingTalkNotifier{
		client: &http.Client{
			Timeout: time.Second * 5,
		},
	}
}

type dingTalkMarkdown struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type dingTalkMessage struct {
	MsgType  string           `json:"msgtype"`
	Markdown dingTalkMarkdown `json:"markdown"`
}

type dingTalkResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (d *DingTalkNotifier) Send(ctx context.Context, webhookURL string, report *Report) error {
	targetURL := webhookURL

	msg := dingTalkMessage{
		MsgType: "markdown",
		Markdown: dingTalkMarkdown{
			Title: fmt.Sprintf("K8s 故障自愈告警: %s", report.PodName),
			Text:  formatDingTalkMarkdown(report),
		},
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("序列化钉钉消息失败：%w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("构造钉钉请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("发送钉钉告警失败：%w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取钉钉响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("钉钉返回非 2xx 状态码 %d：%s", resp.StatusCode, string(body))
	}

	// 钉钉业务校验失败通常仍返回 HTTP 200，必须检查 errcode
	var result dingTalkResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("解析钉钉响应 JSON 失败：%w（body: %s）", err, string(body))
	}
	if result.ErrCode != 0 {
		return fmt.Errorf("钉钉接口报错 errcode=%d, msg=%s", result.ErrCode, result.ErrMsg)
	}

	return nil
}

func formatDingTalkMarkdown(report *Report) string {
	var b strings.Builder

	fmt.Fprintf(&b, "### K8s 故障自愈报告\n\n")
	fmt.Fprintf(&b, "- **策略 / 命名空间：** %s / `%s`\n", report.PolicyName, report.Namespace)
	fmt.Fprintf(&b, "- **故障 Pod：** `%s`\n", report.PodName)
	fmt.Fprintf(&b, "- **故障 Container：** `%s`\n", report.ContainerName)
	fmt.Fprintf(&b, "- **聚合目标：** `%s`\n", report.TargetKey)
	fmt.Fprintf(&b, "- **故障类型：** **%s**\n", report.FaultType)
	fmt.Fprintf(&b, "- **自愈动作：** `%s`\n", report.ActionResult)
	fmt.Fprintf(&b, "- **时间：** %s\n\n", report.Timestamp.Format("2006-01-02 15:04:05"))

	if report.LLMSummary != "" {
		fmt.Fprintf(&b, "#### AI 根因摘要\n\n%s\n\n", report.LLMSummary)
	}

	if len(report.Events) > 0 {
		events := report.Events
		if len(events) > 6 {
			events = events[len(events)-6:]
		}
		fmt.Fprintf(&b, "#### 最近 Events （最新 %d 条）\n\n", len(events))
		for _, ev := range events {
			fmt.Fprintf(&b, "- %s\n", ev)
		}
		b.WriteString("\n")
	}

	if report.Logs != "" {
		// 直接复用 internal/notifier/llm_analyzer.go 里的 truncateTail，防止长日志刷屏或超长
		logs := truncateTail(report.Logs, 800)
		fmt.Fprintf(&b, "#### 末尾 Logs\n\n```text\n%s\n```\n", strings.TrimSpace(logs))
	}

	return b.String()
}
