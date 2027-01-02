
如果把解除 Finalzier 的逻辑放在 if !policy.Spec.Enabled 之后，会立刻制造出一个经典的 K8s 生产事故——**被禁用的策略永远删不掉（永久卡死在** **Terminating** **状态）**。

## 根因分析

在编写 K8s Operator 时，资源生命周期管理（Finalizer、删除清理）属于基础设施层，优先级必须高于一切业务开关（Spec.Enabled）。

业务开关只控制“要不要巡检 Pod、要不要执行自愈”，但不应该剥夺用户“正常删除这个资源”的权利。因此标准的 Reconcile 开头顺序永远是：
1. r.Get 获取对象（不存在则忽略）
2. 处理 Finalzier 与 DeletionTimestamp (确保随时能优雅删除)
3. 检查 Spec.Enabled 等业务前置条件
4. 执行核心业务逻辑
