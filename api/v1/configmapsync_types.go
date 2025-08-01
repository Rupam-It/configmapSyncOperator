/*
Copyright 2025.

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

package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type ConfigmapSyncSpec struct {
	SourceNamespace  string   `json:"sourceNamespace"`
	SourceConfigmap  string   `json:"sourceConfigmap"`
	TargetNamespaces []string `json:"targetNamespaces"`
	SyncInterval     string   `json:"syncInterval,omitempty"`
}

// ConfigmapSyncStatus defines the observed state of ConfigmapSync.
type ConfigmapSyncStatus struct {
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
	LastSyncTime     *metav1.Time       `json:"lastSyncTime,omitempty"`
	SyncedNamespaces []string           `json:"syncedNamespaces,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// ConfigmapSync is the Schema for the configmapsyncs API
type ConfigmapSync struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// spec defines the desired state of ConfigmapSync
	// +required
	Spec ConfigmapSyncSpec `json:"spec"`

	// status defines the observed state of ConfigmapSync
	// +optional
	Status ConfigmapSyncStatus `json:"status,omitempty,omitzero"`
}

// +kubebuilder:object:root=true

// ConfigmapSyncList contains a list of ConfigmapSync
type ConfigmapSyncList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ConfigmapSync `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ConfigmapSync{}, &ConfigmapSyncList{})
}
