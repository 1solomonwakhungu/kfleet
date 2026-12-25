package collector

import (
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// A pod that dropped all capabilities and added SYS_ADMIN back passed the pod
// security check.
func TestCapabilitiesDroppedAll(t *testing.T) {
	for _, test := range []struct {
		drop, add []corev1.Capability
		want      bool
	}{
		{drop: []corev1.Capability{"ALL"}, want: true},
		{drop: []corev1.Capability{"ALL"}, add: []corev1.Capability{"NET_BIND_SERVICE"}, want: true},
		{drop: []corev1.Capability{"ALL"}, add: []corev1.Capability{"SYS_ADMIN"}},
		{drop: []corev1.Capability{"ALL"}, add: []corev1.Capability{"NET_BIND_SERVICE", "ALL"}},
		{drop: []corev1.Capability{"NET_RAW"}},
		{},
	} {
		pod := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Name:            "app",
			SecurityContext: &corev1.SecurityContext{Capabilities: &corev1.Capabilities{Drop: test.drop, Add: test.add}},
		}}}}
		if got := podInfo(pod).CapabilitiesDroppedAll; got != test.want {
			t.Errorf("drop %v, add %v: CapabilitiesDroppedAll = %v, want %v", test.drop, test.add, got, test.want)
		}
	}
}

// kubectl rollout restart only adds a timestamp to the pod template, but the
// cluster was then reported as configured differently from its peers.
func TestConfigHashIgnoresARestart(t *testing.T) {
	hash := func(image string, annotations map[string]string) string {
		deployment := appsv1.Deployment{Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Annotations: annotations},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: image}}},
		}}}
		return deploymentInfo(deployment, time.Now()).ConfigHash
	}
	restarted := map[string]string{restartedAtAnnotation: "2026-12-25T00:00:00Z"}
	if hash("api:v1", nil) != hash("api:v1", restarted) {
		t.Error("a restart changed the configuration hash")
	}
	if restarted[restartedAtAnnotation] == "" {
		t.Error("the annotation was removed from the collected deployment")
	}
	if hash("api:v1", map[string]string{"team": "a"}) != hash("api:v1", map[string]string{"team": "a", restartedAtAnnotation: "x"}) {
		t.Error("a restart changed the configuration hash of an annotated deployment")
	}
	if hash("api:v1", nil) == hash("api:v2", nil) || hash("api:v1", nil) == hash("api:v1", map[string]string{"team": "a"}) {
		t.Error("a real change did not change the configuration hash")
	}
}
