// Copyright (c) 2025 coze-dev Authors
// SPDX-License-Identifier: Apache-2.0

package llmfactory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coze-dev/coze-loop/backend/modules/llm/domain/entity"
	"github.com/coze-dev/coze-loop/backend/modules/llm/infra/config"
	"github.com/coze-dev/coze-loop/backend/pkg/conf/viper"
)

func TestMiniMaxDeploymentExamples(t *testing.T) {
	for _, deployment := range []string{"docker-compose", "helm-chart/umbrella"} {
		t.Run(deployment, func(t *testing.T) {
			path := filepath.Join("../../../../../../release/deployment", deployment, "conf/model_config_example/minimax.yaml")
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			ctx := context.Background()
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "model_config.yaml"), append([]byte("models:\n"), data...), 0600))
			loaderFactory := viper.NewFileConfigLoaderFactory(viper.WithFactoryConfigPath(dir))
			manage, err := config.NewManage(ctx, loaderFactory)
			require.NoError(t, err)
			model, err := manage.GetModel(ctx, 2)
			require.NoError(t, err)
			require.NoError(t, model.Valid())
			require.Equal(t, entity.ProtocolMiniMax, model.Protocol)
			require.Equal(t, "https://api.minimax.io/v1", model.ProtocolConfig.BaseURL)
			require.True(t, model.SupportMultiModalInput())
			budget := model.ParamConfig.GetCommonParamDefaultVal().MaxTokens
			require.NotNil(t, budget)
			require.Equal(t, 4096, *budget)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/v1/chat/completions", r.URL.Path)
				assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
				var body struct {
					MaxTokens int             `json:"max_tokens"`
					Model     string          `json:"model"`
					Messages  json.RawMessage `json:"messages"`
				}
				if assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					assert.Equal(t, "MiniMax-M4", body.Model)
					assert.Equal(t, 4096, body.MaxTokens)
					assert.JSONEq(t, `[{"role":"user","content":[
						{"type":"text","text":"Describe this image."},
						{"type":"image_url","image_url":{"url":"https://example.com/image.png"}}
					]}]`, string(body.Messages))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Hi"}}]}`))
			}))
			defer server.Close()
			model.ProtocolConfig.BaseURL = server.URL + "/v1"
			model.ProtocolConfig.APIKey = "test-key"
			factory := &FactoryImpl{}
			chat, err := factory.CreateLLM(ctx, model, entity.WithMaxTokens(*budget))
			require.NoError(t, err)
			message := &entity.Message{Role: entity.RoleUser, MultiModalContent: []*entity.ChatMessagePart{
				{Type: entity.ChatMessagePartTypeText, Text: "Describe this image."},
				{Type: entity.ChatMessagePartTypeImageURL, ImageURL: &entity.ChatMessageImageURL{URL: "https://example.com/image.png"}},
			}}
			reply, err := chat.Generate(ctx, []*entity.Message{message})
			require.NoError(t, err)
			require.Equal(t, "Hi", reply.Content)
		})
	}
}
