// Copyright (c) 2025 coze-dev Authors
// SPDX-License-Identifier: Apache-2.0

package consumer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v2"
)

type mqEndpointYAML struct {
	Topic         string `yaml:"topic"`
	ConsumerGroup string `yaml:"consumer_group"`
}

func loadYAMLTopics(t *testing.T, path string) map[string]mqEndpointYAML {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "read %s", path)

	var full map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &full), "unmarshal %s", path)

	endpoints := make(map[string]mqEndpointYAML, len(full))
	for k, v := range full {
		m, ok := v.(map[any]any)
		if !ok {
			continue
		}
		var ep mqEndpointYAML
		if topic, ok := m["topic"].(string); ok {
			ep.Topic = topic
		}
		if cg, ok := m["consumer_group"].(string); ok {
			ep.ConsumerGroup = cg
		}
		if ep.Topic != "" {
			endpoints[k] = ep
		}
	}
	return endpoints
}

func loadSubscriptions(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "read %s", path)

	subs := make(map[string]string)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			subs[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
		}
	}
	return subs
}

func TestCrossModuleEvaluationCallbackTopicsConsistent(t *testing.T) {
	t.Parallel()

	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	// backend/modules/observability/infra/mq/consumer -> repo root (6 levels up)
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", "..", "..", "..", ".."))

	deployments := []struct {
		name              string
		evaluationYAML    string
		observabilityYAML string
		subscriptionsCfg  string
	}{
		{
			name:              "docker-compose",
			evaluationYAML:    filepath.Join(repoRoot, "release", "deployment", "docker-compose", "conf", "evaluation.yaml"),
			observabilityYAML: filepath.Join(repoRoot, "release", "deployment", "docker-compose", "conf", "observability.yaml"),
			subscriptionsCfg:  filepath.Join(repoRoot, "release", "deployment", "docker-compose", "bootstrap", "rmq-init", "init-subscription", "subscriptions.cfg"),
		},
		{
			name:              "helm-chart",
			evaluationYAML:    filepath.Join(repoRoot, "release", "deployment", "helm-chart", "umbrella", "conf", "evaluation.yaml"),
			observabilityYAML: filepath.Join(repoRoot, "release", "deployment", "helm-chart", "umbrella", "conf", "observability.yaml"),
			subscriptionsCfg:  filepath.Join(repoRoot, "release", "deployment", "helm-chart", "charts", "app", "bootstrap", "init", "rmq", "init-subscription", "subscriptions.cfg"),
		},
	}

	pairs := []struct {
		name        string
		producerKey string
		consumerKey string
	}{
		{
			name:        "online_eval_result_callback",
			producerKey: "expt_online_eval_result_rmq",
			consumerKey: "autotask_callback_mq_consumer_config",
		},
		{
			name:        "evaluator_record_correction",
			producerKey: "evaluator_record_correction_rmq",
			consumerKey: "correction_mq_consumer_config",
		},
	}

	for _, dep := range deployments {
		dep := dep
		t.Run(dep.name, func(t *testing.T) {
			t.Parallel()
			evalTopics := loadYAMLTopics(t, dep.evaluationYAML)
			obsTopics := loadYAMLTopics(t, dep.observabilityYAML)
			subs := loadSubscriptions(t, dep.subscriptionsCfg)

			for _, pair := range pairs {
				pair := pair
				t.Run(pair.name, func(t *testing.T) {
					prod, ok := evalTopics[pair.producerKey]
					require.True(t, ok, "missing producer key %q in %s", pair.producerKey, dep.evaluationYAML)

					cons, ok := obsTopics[pair.consumerKey]
					require.True(t, ok, "missing consumer key %q in %s", pair.consumerKey, dep.observabilityYAML)

					assert.Equal(t, cons.Topic, prod.Topic,
						"producer %q topic must match consumer %q topic", pair.producerKey, pair.consumerKey)
					assert.Equal(t, cons.ConsumerGroup, subs[cons.Topic],
						"topic %q must be registered with consumer group %q in %s", cons.Topic, cons.ConsumerGroup, dep.subscriptionsCfg)
				})
			}
		})
	}
}
