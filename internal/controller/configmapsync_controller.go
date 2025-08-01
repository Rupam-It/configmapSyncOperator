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

package controller

import (
	"context"
	"reflect"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	syncv1 "github.com/Rupam-It/configmapSyncOperator/api/v1"
)

// ConfigmapSyncReconciler reconciles a ConfigmapSync object
type ConfigmapSyncReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=sync.local.dev,resources=configmapsyncs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=sync.local.dev,resources=configmapsyncs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=sync.local.dev,resources=configmapsyncs/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *ConfigmapSyncReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// STEP 1: WATCH - Get the ConfigmapSync resource
	configSync := &syncv1.ConfigmapSync{}
	err := r.Get(ctx, req.NamespacedName, configSync)
	if err != nil {
		if errors.IsNotFound(err) {
			log.Info("ConfigmapSync resource not found. Ignoring since object must be deleted")
			return ctrl.Result{}, nil
		}
		log.Error(err, "Failed to get ConfigmapSync")
		return ctrl.Result{}, err
	}

	log.Info("Reconciling ConfigmapSync", "name", configSync.Name, "namespace", configSync.Namespace)

	// Add finalizer if not present
	if !controllerutil.ContainsFinalizer(configSync, "configmapsync.finalizer") {
		controllerutil.AddFinalizer(configSync, "configmapsync.finalizer")
		return ctrl.Result{}, r.Update(ctx, configSync)
	}

	// STEP 2: CLEAN - Handle deletion (if being deleted)
	if configSync.DeletionTimestamp != nil {
		return r.handleDeletion(ctx, configSync)
	}

	// STEP 3: SYNC - Ensure target configmaps exist and are correct
	if err := r.syncConfigMaps(ctx, configSync); err != nil {
		log.Error(err, "Failed to sync configmaps")
		return ctrl.Result{RequeueAfter: time.Minute}, err
	}

	// STEP 4: UPDATE - Schedule next reconciliation based on syncInterval
	syncInterval := 30 * time.Second // default
	if configSync.Spec.SyncInterval != "" {
		if duration, err := time.ParseDuration(configSync.Spec.SyncInterval); err == nil {
			syncInterval = duration
		}
	}

	log.Info("Successfully reconciled ConfigmapSync", "requeueAfter", syncInterval)
	return ctrl.Result{RequeueAfter: syncInterval}, nil
}

// handleDeletion cleans up synced configmaps when ConfigmapSync is deleted
func (r *ConfigmapSyncReconciler) handleDeletion(ctx context.Context, configSync *syncv1.ConfigmapSync) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	log.Info("Handling deletion of ConfigmapSync", "name", configSync.Name)

	// Clean up synced configmaps in all target namespaces
	for _, targetNamespace := range configSync.Spec.TargetNamespaces {
		targetConfigMap := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      configSync.Spec.SourceConfigmap,
				Namespace: targetNamespace,
			},
		}

		err := r.Delete(ctx, targetConfigMap)
		if err != nil && !errors.IsNotFound(err) {
			log.Error(err, "Failed to delete synced configmap", "namespace", targetNamespace)
			return ctrl.Result{}, err
		}

		log.Info("Deleted synced configmap", "namespace", targetNamespace, "name", configSync.Spec.SourceConfigmap)
	}

	// Remove finalizer so ConfigmapSync can be deleted
	controllerutil.RemoveFinalizer(configSync, "configmapsync.finalizer")
	err := r.Update(ctx, configSync)
	if err != nil {
		log.Error(err, "Failed to remove finalizer")
		return ctrl.Result{}, err
	}

	log.Info("Successfully cleaned up ConfigmapSync")
	return ctrl.Result{}, nil
}

// syncConfigMaps ensures all target configmaps exist and match the source
func (r *ConfigmapSyncReconciler) syncConfigMaps(ctx context.Context, configSync *syncv1.ConfigmapSync) error {
	log := logf.FromContext(ctx)

	// Get source configmap
	sourceConfigMap := &corev1.ConfigMap{}
	sourceKey := types.NamespacedName{
		Name:      configSync.Spec.SourceConfigmap,
		Namespace: configSync.Spec.SourceNamespace,
	}

	err := r.Get(ctx, sourceKey, sourceConfigMap)
	if err != nil {
		if errors.IsNotFound(err) {
			log.Error(err, "Source configmap not found", "source", sourceKey)
			return err
		}
		log.Error(err, "Failed to get source configmap")
		return err
	}

	log.Info("Found source configmap", "source", sourceKey, "data-keys", len(sourceConfigMap.Data))

	// Sync to each target namespace
	syncedCount := 0
	for _, targetNamespace := range configSync.Spec.TargetNamespaces {
		if err := r.syncToTargetNamespace(ctx, sourceConfigMap, targetNamespace, configSync); err != nil {
			log.Error(err, "Failed to sync to target namespace", "target", targetNamespace)
			return err
		}
		syncedCount++
	}

	// Update status
	configSync.Status.LastSyncTime = &metav1.Time{Time: time.Now()}
	configSync.Status.SyncedNamespaces = configSync.Spec.TargetNamespaces

	err = r.Status().Update(ctx, configSync)
	if err != nil {
		log.Error(err, "Failed to update status")
		return err
	}

	log.Info("Successfully synced configmaps", "syncedCount", syncedCount)
	return nil
}

// syncToTargetNamespace syncs source configmap to a single target namespace
func (r *ConfigmapSyncReconciler) syncToTargetNamespace(ctx context.Context, sourceConfigMap *corev1.ConfigMap, targetNamespace string, configSync *syncv1.ConfigmapSync) error {
	log := logf.FromContext(ctx)

	targetKey := types.NamespacedName{
		Name:      sourceConfigMap.Name,
		Namespace: targetNamespace,
	}

	// Check if target configmap already exists
	existingConfigMap := &corev1.ConfigMap{}
	err := r.Get(ctx, targetKey, existingConfigMap)

	if err != nil && errors.IsNotFound(err) {
		// Create new configmap
		targetConfigMap := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      sourceConfigMap.Name,
				Namespace: targetNamespace,
				Labels: map[string]string{
					"synced-by":          "configmapsync-operator",
					"source-namespace":   sourceConfigMap.Namespace,
					"configmapsync-name": configSync.Name,
				},
			},
			Data: sourceConfigMap.Data,
		}

		// Set owner reference for cleanup
		err = controllerutil.SetControllerReference(configSync, targetConfigMap, r.Scheme)
		if err != nil {
			log.Error(err, "Failed to set controller reference")
			return err
		}

		err = r.Create(ctx, targetConfigMap)
		if err != nil {
			log.Error(err, "Failed to create target configmap", "target", targetKey)
			return err
		}

		log.Info("Created new synced configmap", "target", targetKey)
		return nil
	} else if err != nil {
		log.Error(err, "Failed to get existing configmap")
		return err
	}

	// Update existing configmap if data has changed
	if !reflect.DeepEqual(sourceConfigMap.Data, existingConfigMap.Data) {
		existingConfigMap.Data = sourceConfigMap.Data
		existingConfigMap.Labels = map[string]string{
			"synced-by":          "configmapsync-operator",
			"source-namespace":   sourceConfigMap.Namespace,
			"configmapsync-name": configSync.Name,
		}

		err = r.Update(ctx, existingConfigMap)
		if err != nil {
			log.Error(err, "Failed to update target configmap", "target", targetKey)
			return err
		}

		log.Info("Updated existing synced configmap", "target", targetKey)
	} else {
		log.Info("Target configmap already up to date", "target", targetKey)
	}

	return nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ConfigmapSyncReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&syncv1.ConfigmapSync{}).
		Named("configmapsync").
		Complete(r)
}
