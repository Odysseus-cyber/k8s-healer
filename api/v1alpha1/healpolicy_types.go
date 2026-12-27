/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// HealPolicySpec defines the desired state of HealPolicy
type HealPolicySpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	// The following markers will use OpenAPI v3 schema to validate the value
	// More info: https://book.kubebuilder.io/reference/markers/crd-validation.html

	// foo is an example field of HealPolicy. Edit healpolicy_types.go to remove/update

	// 策略总开关
	// +kubebuilder:default=true
	Enabled bool `json:"enabled,omitempty"`

	// 要监听的故障类型，如 CrashLoopBackOff、OOMKilled
	// +kubebuilder:validation:MinItems=1
	FaultTypes []string `json:"faultTypes"`

	// 触发故障后的动作，如 NotifyOnly、DeletePod
	// +kubebuilder:default=notifyOnly
	Action string `json:"action"`

	// 同一 Pod 两次处理的最小冷却时间（秒）
	// +kubebuilder:default=60
	// +kubebuilder:validation:Minimum=5
	CooldownSeconds int32 `json:"cooldownSeconds,omitempty"`

	// 单个 Pod 最大连续处理次数，超过后停止处理（熔断）
	// +kubebuilder:default=3
	// +kubebuilder:validation:Minimum=1
	MaxRetries int32 `json:"maxRetries,omitempty"`

	// 告警推送 Webhook 地址（为空则不推送）
	// +optional
	WebhookURL string `json:"webhookURL,omitempty"`

	// 是否开启大模型根因摘要
	// +kubebuilder:default=false
	EnableLLMSummary bool `json:"enableLLMSummary,omitempty"`
}

type TargetHealRecord struct {
	TargetName   string      `json:"targetName"`
	FaultType    string      `json:"faultType"`
	RetryCount   int32       `json:"retryCount"`
	LastHealTime metav1.Time `json:"lastHealTime"`
}

// HealPolicyStatus defines the observed state of HealPolicy.
type HealPolicyStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// For Kubernetes API conventions, see:
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties

	// conditions represent the current state of the HealPolicy resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// 累计触发处理的总次数
	TotalHealedCount int64 `json:"totalHealedCount,omitempty"`

	// 各故障目标的防抖与重试记录
	// +optional
	Records []TargetHealRecord `json:"records,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// HealPolicy is the Schema for the healpolicies API
type HealPolicy struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of HealPolicy
	// +required
	Spec HealPolicySpec `json:"spec"`

	// status defines the observed state of HealPolicy
	// +optional
	Status HealPolicyStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// HealPolicyList contains a list of HealPolicy
type HealPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []HealPolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &HealPolicy{}, &HealPolicyList{})
		return nil
	})
}
