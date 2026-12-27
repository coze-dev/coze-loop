// Copyright (c) 2025 coze-dev Authors
// SPDX-License-Identifier: Apache-2.0

package open_inference

import (
	"encoding/json"
	"fmt"
)

type Literal string

const (
	TextLiteral             Literal = "text"
	ImageLiteral            Literal = "image"
	ImageUrlLiteral         Literal = "image_url"
	ReasoningLiteral        Literal = "reasoning"
	ToolCallLiteral         Literal = "tool_call"
	ToolCallResponseLiteral Literal = "tool_call_response"
)

type ModelMessagePartType string

var (
	ModelMessagePartTypeText  ModelMessagePartType = "text"
	ModelMessagePartTypeImage ModelMessagePartType = "image_url"
)

func ConvertToModelInput(input interface{}) (interface{}, error) {
	// check slice
	inputSlice, ok := input.([]interface{})
	if !ok {
		return nil, fmt.Errorf("input is not a slice")
	}

	messages := make([]interface{}, 0, len(inputSlice))
	for _, item := range inputSlice {
		// check map
		msgSurface, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		msg, ok := msgSurface["message"].(map[string]interface{})
		if !ok {
			msg = msgSurface // maybe no message key, it has been a raw message
		}

		modelMsgs := convertModelMsg(msg)
		for _, m := range modelMsgs {
			messages = append(messages, m)
		}
	}

	modelInput := map[string]interface{}{
		"messages": messages,
	}

	return modelInput, nil
}

func convertModelMsg(msg map[string]interface{}) []map[string]interface{} {
	modelMsg := map[string]interface{}{
		"role": msg["role"],
	}

	if id, ok := msg["tool_call_id"].(string); ok {
		modelMsg["tool_call_id"] = id
	}

	// content
	if content, ok := msg["content"].(string); ok {
		modelMsg["content"] = content
	}
	if c, ok := msg["reasoning_content"].(string); ok {
		modelMsg["reasoning_content"] = c
	}

	// contents or parts
	var contents []interface{}
	partsKey := []string{"contents", "content", "parts"}
	for _, key := range partsKey {
		if parts, ok := msg[key].([]interface{}); ok && len(parts) > 0 {
			contents = parts
			break
		}
	}

	var toolCallResponses []map[string]interface{}

	if len(contents) > 0 {
		parts := make([]interface{}, 0, len(contents))
		toolCalls := make([]interface{}, 0)
		for _, content := range contents {
			if mc, ok := content.(map[string]interface{}); ok {
				mcContent, ok := mc["message_content"].(map[string]interface{})
				if !ok {
					mcContent = mc // maybe no message_content key, it has been a raw message
				}
				typ, _ := mcContent["type"]
				text, _ := mcContent["text"]
				if text == nil {
					text, _ = mcContent["content"]
				}
				image, _ := mcContent["image_url"]
				part := map[string]interface{}{}
				switch typ {
				case string(TextLiteral):
					part["type"] = string(ModelMessagePartTypeText)
					part["text"] = text
				case string(ImageLiteral), string(ImageUrlLiteral):
					part["type"] = string(ModelMessagePartTypeImage)
					imageMap, ok := image.(map[string]interface{})
					if ok {
						url, _ := imageMap["url"]
						part["image_url"] = map[string]interface{}{"url": url}
					}
				case string(ReasoningLiteral):
					modelMsg["reasoning_content"] = text
					part = nil
				case string(ToolCallLiteral):
					toolCallId, _ := mcContent["id"]
					toolCallName, _ := mcContent["name"]
					toolCallArguments, _ := mcContent["arguments"]
					modelCall := map[string]interface{}{
						"type": "function",
						"id":   toolCallId,
						"function": map[string]interface{}{
							"name":      toolCallName,
							"arguments": toolCallArguments,
						},
					}
					toolCalls = append(toolCalls, modelCall)
					part = nil
				case string(ToolCallResponseLiteral):
					toolCallId, _ := mcContent["id"]
					toolCallResult, _ := mcContent["response"]
					if toolCallResult == nil {
						toolCallResult, _ = mcContent["result"]
					}
					toolCallResponses = append(toolCallResponses, map[string]interface{}{
						"content":      toolCallResult,
						"tool_call_id": toolCallId,
					})
					part = nil
				default:
				}
				if part != nil {
					parts = append(parts, part)
				}
			}
		}
		if len(toolCalls) > 0 {
			modelMsg["tool_calls"] = toolCalls
		}
		if len(parts) > 0 {
			modelMsg["parts"] = parts
		}
	}

	// tool_calls
	if toolCalls, ok := msg["tool_calls"].([]interface{}); ok && len(toolCalls) > 0 {
		calls := make([]interface{}, 0, len(toolCalls))
		for _, call := range toolCalls {
			if tc, ok := call.(map[string]interface{}); ok {
				// get tool_call
				toolCall, ok := tc["tool_call"].(map[string]interface{})
				if !ok {
					toolCall = tc // maybe no tool_call key, it has been a raw tool_call
				}
				// get function from tool_call
				function, ok := toolCall["function"].(map[string]interface{})
				if !ok {
					continue
				}
				id, _ := toolCall["id"]
				modelCall := map[string]interface{}{
					"type": "function",
					"id":   id,
					"function": map[string]interface{}{
						"name": function["name"],
					},
				}
				if args, ok := function["arguments"].(string); ok {
					modelCall["function"].(map[string]interface{})["arguments"] = args
				}
				calls = append(calls, modelCall)
			}
		}
		if len(calls) > 0 {
			modelMsg["tool_calls"] = calls
		}
	}

	// When multiple tool_call_responses exist in a single message, split into
	// separate messages (OpenAI format requires one tool response per message).
	if len(toolCallResponses) > 1 {
		result := make([]map[string]interface{}, 0, len(toolCallResponses))
		for _, tcr := range toolCallResponses {
			result = append(result, map[string]interface{}{
				"role":         msg["role"],
				"content":      tcr["content"],
				"tool_call_id": tcr["tool_call_id"],
			})
		}
		return result
	}
	if len(toolCallResponses) == 1 {
		modelMsg["content"] = toolCallResponses[0]["content"]
		modelMsg["tool_call_id"] = toolCallResponses[0]["tool_call_id"]
	}

	return []map[string]interface{}{modelMsg}
}

func ConvertToModelOutput(input interface{}) (interface{}, error) {
	// check slice
	surfaces, ok := input.([]interface{})
	if !ok {
		return nil, fmt.Errorf("input is not a slice")
	}

	choices := make([]interface{}, 0, len(surfaces))
	for _, item := range surfaces {
		// check map
		surface, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		msg, ok := surface["message"].(map[string]interface{})
		if !ok {
			msg = surface // maybe no message key, it has been a raw message
		}

		modelMsgs := convertModelMsg(msg)
		for _, modelMsg := range modelMsgs {
			choice := map[string]interface{}{
				"message": modelMsg,
			}
			choices = append(choices, choice)
		}
	}

	modelOutput := map[string]interface{}{
		"choices": choices,
	}

	return modelOutput, nil
}

func AddTools2ModelInput(input interface{}, tools interface{}) (interface{}, error) {
	modelInput, ok := input.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("input is not a map")
	}

	toolsSlice, ok := tools.([]interface{})
	if !ok {
		return modelInput, nil
	}

	modelTools := make([]interface{}, 0, len(toolsSlice))

	for _, tool := range toolsSlice {
		toolMap, ok := tool.(map[string]interface{})
		if !ok {
			continue
		}
		toolData, ok := toolMap["tool"].(map[string]interface{})
		if !ok {
			continue
		}

		schemaStr, ok := toolData["json_schema"].(string)
		if !ok {
			continue
		}

		type toolSchema struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
		}
		var schema toolSchema
		if err := json.Unmarshal([]byte(schemaStr), &schema); err != nil {
			continue
		}

		// If json_schema has an extra "function" wrapper, unwrap it
		if schema.Name == "" {
			var wrapper struct {
				Function toolSchema `json:"function"`
			}
			if err := json.Unmarshal([]byte(schemaStr), &wrapper); err == nil && wrapper.Function.Name != "" {
				schema = wrapper.Function
			}
		}

		modelTool := map[string]interface{}{
			"type": "function",
			"function": map[string]interface{}{
				"name":        schema.Name,
				"description": schema.Description,
				"parameters":  schema.Parameters,
			},
		}

		modelTools = append(modelTools, modelTool)
	}

	if len(modelTools) > 0 {
		modelInput["tools"] = modelTools
	}

	return modelInput, nil
}
