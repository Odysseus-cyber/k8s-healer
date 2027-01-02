# 项目名称

## K8s-Healer

基于 Kubebuilder 开发的 Kubernetes 智能故障巡检与自愈 Operator。通过 CRD （自定义资源对象）`HealPolicy` 监听集群内异常 Pod，自动完成 **现场取证（日志 + 事件） -> 防抖熔断自愈 -> AI 根因分析 + 告警推送** 的运维闭环。

## 功能特性

1. **事件驱动巡检**： 通过 CRD 扩展 K8s API (`HealPolicy`)，结合 List-Watch 机制按 Namespace 策略监听容器的 `CrashLoopBackOff`、`OOMKilled`、`ImagePullBackOff` 等异常状态。

2. **故障现场留存**： 在执行自愈动作前自动采集故障现场，优先提取崩溃前（`Previous`）容器末尾日志及关联的 Pod `Events`。

3. **防抖熔断与防雪崩**： 支持 `DeletePod`、`NotifyOnly` 等响应动作；按 `OwnerReference` 与 `UID` 聚合累计键，并将冷却窗口与最大重试次数持久化至 `Status`，避免 Deployment 重建 Pod 换名引发循环删建与告警风暴。

4. **告警推送与 AI 根因摘要**: 面向接口解耦通知与分析层，支持钉钉群机器人与通用 Webhook；支持对接 OpenAI 兼容接口及本地 Ollama 生成中文根因分析与处理建议，内置超时降级保护。

5. **可观测性与生产规范**： 暴露 Prometheus 自定义指标（统计自愈、冷却及熔断次数），配置最小权限 RBAC、Finalizer 资源优雅清理、Leader Election 选主与健康探针。

## 系统主要结构

```mermaid
flowchart LR
	User["运维人员"] --> |"apply HealPolicy"| API["K8s API Server<br/>(策略 / Pod / 日志 / 事件)"]
	API <--> |"Watch · 采集 · 自愈 · 状态"| Op["k8s-healer Operator"]
	Op -->|"根因分析"| LLM["LLM<br/>(Ollama / OpenAI 兼容 API)"]
	Op -->|"告警推送好"| Notify["钉钉 / Webhook"]
	Prom["Prometheus"] --> |"抓取指标"| Op
```


## 目录主要结构

1. **api/v1alpha1/**: CRD 结构体定义（`HealPolicy`），无业务依赖。

2. **cmd/main.go**: 程序入口与依赖注入组装。

3. **internal/controller/**: 核心调谐状态机、事件监听与防抖熔断逻辑。

4. **internal/collector/**: 基于 client-go 采集故障 Pod 日志与 Events。

5. **internal/healer/**: 自愈动作执行器（如 DeletePod、NotifyOnly）。

6. **internal/notifier/**: `Notifier`(钉钉/Webhook) 与 `Analyzer`(Ollama/LLM) 扩展接口及实现。

7. **internal/metrics/**: Prometheus 自定义监控指标定义。

## 快速开始
### 依赖检查

1. Go: 1.22 及以上版本
2. Kubernetes 集群：1.24+（支持 Kind、本地虚拟机或标准集群）与 kubectl
3. Docker: 用于构建多架构镜像
4. Ollama（可选）：如需开启本地大模型根因分析，需提前拉取模型（如 ollama pull gemma3:1b）

### 构建

```bash
# 1. 生成 DeepCopy 代码、CRD 与 RBAC 清单
make generate
make manifests

# 2. 构建容器镜像（按目标节点架构选择 linux/amd64 或 linux/arm64），
# 可以通过 kubectl get nodes -o wide 确认架构
# vX.X.X: 自定义版本号，若不指定默认为 latest，可能会触发 docker hub 镜像拉取
docker buildx build --platform linux/arm64 -t k8s-healer:vX.X.X -- load .
```

### 运行

#### 方式一：本地开发调试

```
# 1. 将 CRD 安装至当前 kubeconfig 指向的集群
make install

# 2. 本地启动控制器（按需注入 LLM 与钉钉Bot 环境变量）
LLM_BASE_URL=http://192.168.1.153:11434/v1 \
LLM_MODEL=gemma3:1b \
go run ./cmd/main.go --metrics-bind-address=:8090 --metrics-secure=false
```

#### 方式二：集群内部署

1. 将镜像推送至私有/共有仓库拉取，或通过 `docker save` 到出 `tar` 包+ `scp` 全量传至 `Worker` 节点。
2. 先用`kubectl get nodes -o wide` 确认集群底层运行时是用的 `containerd://...` 还是 `docker://...`。

如果是`containerd`，使用：
```bash
ctr -n k8s.io images import /tmp/k8s-healer:vX.X.X.tar
ctr -n k8s.io images ls | grep k8s-healer
```
如果是`docker`，使用：
```bash
docker load -i /tmp/k8s-healer:vX.X.X.tar
docker images | grep k8s-healer
```
将`tar`包离线导入集群节点。

3. 如需在集群内启动 AI 分析或钉钉Bot，在 
[config/manager/](./config/manager/) 中配置 `LLM_BASE_RUL` 、`LLM_MODEL` 等环境变量（敏感密钥建议通过 Secret 引用）。
4. 执行部署并查看控制控制日志：

```bash
make deploy IMG=k8s-healer:vX.X.X
kubectl logs -n k8s-healer-system deploy/k8s-healer-controller-manager -f
```

## 使用指南

### 1. 创建自愈策略
在目标业务命名空间下创建 `HealPolicy` 资源（例如 `healpolicy-demo.yaml`）

```yaml
apiVersion: healer.ops.io/v1alpha1
kind: HealPolicy
metadata:
  name: demo-policy
  namespace: default
spec:
  enabled: true
  faultTypes:
    - CrashLoopBackOff
    - OOMKilled
    - ImagePullBackOff
  action: DeletePod      # 可选：NotifyOnly | DeletePod
  cooldownSeconds: 60    # 同一故障目标的冷却窗口（秒）
  maxRetries: 3          # 最大连续自愈次数，超限后熔断
  webhookURL: ""         # 钉钉Bot Webhook URL
  enableLLMSummary: true # 是否开启大模型根因摘要
```

应用策略并查看运行状态：

```bash
kubectl apply -f healpolicy-demo.yaml
kubectl -n default get healpolicy
```

### 2. 暂停与卸载

```bash
# 临时暂停某条策略
kubectl -n default patch healpolicy demo-policy --type=merge -p '{"spec":{"enabled":false}}'

# 彻底卸载（注意：因包含 Finalizer, 请先删除所有 HealPolicyu 实例再卸载控制器）
kubectl delete healpolicy --all -A
make undeploy
make uninstall
```

## 项目实施中所遇到的问题与解决方案

详见项目仓库: [docs/M1-6](./docs/)

## 项目所存在的问题及后续改进规划

1. 未运用 Lable 和 Field 字段优化 List&Watch 与 API Server 之间的通信和反序列化开销；

2. 未运用 DeltaTransform 来优化 Infromer 与 cache.Store 之间的内存开销；

3. 未运用 Predicate 来优化 EventHandler 与 WorkQueue 之间的作业开销；

4. 未运用 FieldIndex 来优化 Worker 与 cache.Store 之间的 Query 和 Deepcopy 开销。

5. 本项目 Reconcile 中包含 Webhook 和 模型调用功能，涉及外部网络访问，因此不适用于大规模集群，因为可能会因为网络的不稳定而导致 Reconcile 堆积阻塞无法及时完成调谐作业。


后续准备，单独开发一个平台，来实现数据面和控制面解耦合，将需要网络访问的业务功能，移至数据面异步执行，控制面专注 Reconcile 逻辑，使得网络访问业务不影响 Reconcile 核心业务。
## 许可证

本项目基于 [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0) 开源协议发布