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

package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	demov1alpha1 "github.com/RonaldLePape/hello-kubernetes-operator/api/v1alpha1"
)

// HelloAppReconciler reconciles a HelloApp object
type HelloAppReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=demo.example.com,resources=helloapps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=demo.example.com,resources=helloapps/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=demo.example.com,resources=helloapps/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the HelloApp object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.23.3/pkg/reconcile
func (r *HelloAppReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	var hello demov1alpha1.HelloApp
	if err := r.Get(ctx, req.NamespacedName, &hello); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	replicas := hello.Spec.Replicas
	if replicas == 0 {
		replicas = 1
	}

	image := hello.Spec.Image
	if image == "" {
		image = "nginx:latest"
	}

	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      hello.Name + "-config",
			Namespace: hello.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, cm, func() error {
		cm.Data = map[string]string{
			"REDIS_HOST": hello.Spec.RedisHost,
			"REDIS_PORT": fmt.Sprintf("%d", hello.Spec.RedisPort),
		}

		return controllerutil.SetControllerReference(&hello, cm, r.Scheme)
	})
	if err != nil {
		return ctrl.Result{}, err
	}

	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      hello.Name,
			Namespace: hello.Namespace,
		},
	}

	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		dep.Labels = map[string]string{"app": hello.Name}

		dep.Spec.Replicas = &replicas
		dep.Spec.Selector = &metav1.LabelSelector{
			MatchLabels: map[string]string{"app": hello.Name},
		}
		dep.Spec.Template = corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{
				Labels: map[string]string{"app": hello.Name},
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{{
					Name:  "app",
					Image: image,
					Ports: []corev1.ContainerPort{{ContainerPort: 80}},
					EnvFrom: []corev1.EnvFromSource{
						{
							ConfigMapRef: &corev1.ConfigMapEnvSource{
								LocalObjectReference: corev1.LocalObjectReference{
									Name: hello.Name + "-config",
								},
							},
						},
					},
				}},
			},
		}

		return controllerutil.SetControllerReference(&hello, dep, r.Scheme)
	})

	if err != nil {
		return ctrl.Result{}, err
	}
    
	//On ne déclenche l'update que si désaccord des ReadyReplicas (sinon on boucle les Reconcile !)	
	if hello.Status.ReadyReplicas != dep.Status.ReadyReplicas {

		//On récupère ReadyReplicas depuis le Status du déployment
		hello.Status.ReadyReplicas = dep.Status.ReadyReplicas

		//On update le Status de la CR
		if err := r.Status().Update(ctx, &hello); err != nil {
			return ctrl.Result{}, err
		}

		log.Info(
        "Updated HelloApp status",
        "name", hello.Name,
        "namespace", hello.Namespace,
        "readyReplicas", dep.Status.ReadyReplicas,
    	)
	}

	log.Info("Reconciled HelloApp")

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *HelloAppReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&demov1alpha1.HelloApp{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.ConfigMap{}).
		Named("helloapp").
		Complete(r)
}
