package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"weave/internal/graph"
)

func effectiveRunBudgets(g *graph.WorkflowGraph) *graph.Budgets {
	if g.Budgets != nil {
		return g.Budgets
	}
	if g.Defaults != nil {
		return g.Defaults.Budgets
	}
	return nil
}

func effectiveNodeBudgets(g *graph.WorkflowGraph, node *graph.Node) *graph.Budgets {
	if node.Budgets != nil {
		return node.Budgets
	}
	if g.Defaults != nil {
		return g.Defaults.Budgets
	}
	return nil
}

func effectiveNodeRetry(g *graph.WorkflowGraph, node *graph.Node) *graph.RetryPolicy {
	if node.Retry != nil {
		return node.Retry
	}
	if g.Defaults != nil {
		return g.Defaults.Retry
	}
	return nil
}

func (e *Engine) executeAgentNode(ctx context.Context, g *graph.WorkflowGraph, runID, stepID string, node *graph.Node, step *StepState) error {
	state, err := e.store.GetRunState(ctx, runID)
	if err != nil {
		return err
	}

	// 1. Gather state reads
	stateReads := make(map[string]any)
	for _, readKey := range node.Reads {
		if val, ok := state.State[readKey]; ok {
			stateReads[readKey] = val
		}
	}

	// 2. Prepare tools definitions
	toolDefs := make([]ToolDefinition, 0, len(node.Tools))
	for _, tName := range node.Tools {
		toolDefs = append(toolDefs, ToolDefinition{
			Name:        tName,
			Description: fmt.Sprintf("Tool %s", tName),
			SideEffects: node.Permissions != nil && node.Permissions.SideEffects,
		})
	}

	// Enforce input_schema if declared
	if len(node.InputSchema) > 0 && !isOutputSchemaSatisfied(step.Input, node.InputSchema) {
		return e.handleStepFailure(ctx, g, runID, stepID, node, step, "step input does not satisfy node.input_schema")
	}

	nodeBudgets := effectiveNodeBudgets(g, node)
	runBudgets := effectiveRunBudgets(g)

	maxTurns := 6
	if nodeBudgets != nil && nodeBudgets.MaxTurns > 0 {
		maxTurns = nodeBudgets.MaxTurns
	}

	var history []LLMMessage
	var lastOutput any
	stepTokens := 0
	stepCostUSD := 0.0

	// 3. Agent turn loop
	for turn := 1; turn <= maxTurns; turn++ {
		if turn > 1 {
			if refreshed, err := e.store.GetRunState(ctx, runID); err == nil {
				state = refreshed
			}
		}
		// Budget pre-call check
		if err := CheckRunBudgetPreCall(state.Usage, runBudgets, 500, 0.005, state.Usage.StartedAt, e.clock.Now()); err != nil {
			return e.terminateBudgetExceeded(ctx, runID, err.Error())
		}
		if err := CheckStepBudget(turn, stepTokens, stepCostUSD, nodeBudgets); err != nil {
			return e.handleStepFailure(ctx, g, runID, stepID, node, step, fmt.Sprintf("step budget exceeded: %v", err))
		}

		modelCfg := graph.ModelConfig{Provider: "mock", Name: "mock-llm"}
		if node.Model != nil {
			modelCfg = *node.Model
		}

		req := LLMRequest{
			Model:         modelCfg,
			SystemPrompt:  node.SystemPrompt,
			Input:         step.Input,
			StateSnapshot: stateReads,
			Tools:         toolDefs,
			History:       history,
		}

		// Emit LLMRequested
		reqPayload, _ := json.Marshal(map[string]any{
			"turn":   turn,
			"model":  modelCfg.Name,
			"prompt": node.SystemPrompt,
		})
		_ = e.AppendEvent(ctx, Event{
			ID:        e.idGen.NewID(),
			RunID:     runID,
			StepID:    stepID,
			NodeID:    node.ID,
			Timestamp: e.clock.Now(),
			Type:      EventLLMRequested,
			Payload:   reqPayload,
		})

		resp, err := e.llm.Call(ctx, req)
		if err != nil {
			return e.handleStepFailure(ctx, g, runID, stepID, node, step, fmt.Sprintf("LLM call failed: %v", err))
		}

		stepTokens += resp.InputTokens + resp.OutputTokens
		stepCostUSD += resp.CostUSD

		// Emit LLMResponded
		respPayload, _ := json.Marshal(map[string]any{
			"turn":          turn,
			"input_tokens":  resp.InputTokens,
			"output_tokens": resp.OutputTokens,
			"cost_usd":      resp.CostUSD,
			"content":       resp.Content,
			"tool_calls":    resp.ToolCalls,
		})
		_ = e.AppendEvent(ctx, Event{
			ID:        e.idGen.NewID(),
			RunID:     runID,
			StepID:    stepID,
			NodeID:    node.ID,
			Timestamp: e.clock.Now(),
			Type:      EventLLMResponded,
			Payload:   respPayload,
		})

		// Post-call run budget check
		if err := e.checkPostCallRunBudgets(ctx, runID, g); err != nil {
			return err
		}

		// 4. Handle tool calls if returned
		if len(resp.ToolCalls) > 0 {
			history = append(history, LLMMessage{
				Role:      "assistant",
				Content:   resp.Content,
				ToolCalls: resp.ToolCalls,
			})

			for _, tc := range resp.ToolCalls {
				// Tool requested event
				tReqPayload, _ := json.Marshal(tc)
				_ = e.AppendEvent(ctx, Event{
					ID:        e.idGen.NewID(),
					RunID:     runID,
					StepID:    stepID,
					NodeID:    node.ID,
					Timestamp: e.clock.Now(),
					Type:      EventToolRequested,
					Payload:   tReqPayload,
				})

				// SMELL-7 fix: Verify tool is authorized on this node
				toolAllowed := false
				for _, allowedTool := range node.Tools {
					if allowedTool == tc.ToolName {
						toolAllowed = true
						break
					}
				}
				if !toolAllowed || (tc.ToolName == "http_request" && (node.Permissions == nil || !node.Permissions.Network)) {
					unauthMsg := fmt.Sprintf("tool '%s' is not declared or permitted for node '%s'", tc.ToolName, node.ID)
					if toolAllowed {
						unauthMsg = fmt.Sprintf("network permission required to call 'http_request' on node '%s'", node.ID)
					}
					unauthPayload, _ := json.Marshal(map[string]any{
						"tool_id": tc.ID,
						"name":    tc.ToolName,
						"error":   unauthMsg,
					})
					_ = e.AppendEvent(ctx, Event{
						ID:        e.idGen.NewID(),
						RunID:     runID,
						StepID:    stepID,
						NodeID:    node.ID,
						Timestamp: e.clock.Now(),
						Type:      EventToolResponded,
						Payload:   unauthPayload,
					})
					history = append(history, LLMMessage{
						Role:       "tool",
						Content:    fmt.Sprintf(`{"error": %q}`, unauthMsg),
						ToolCallID: tc.ID,
					})
					continue
				}

				var args map[string]any
				if tc.Arguments != "" {
					_ = json.Unmarshal([]byte(tc.Arguments), &args)
				}
				if args == nil {
					args = make(map[string]any)
				}

				toolResp, toolErr := e.toolRunner.Execute(ctx, ToolRequest{
					RunID:          runID,
					StepID:         stepID,
					ToolName:       tc.ToolName,
					Arguments:      args,
					IdempotencyKey: fmt.Sprintf("%s-%s-%s", runID, stepID, tc.ID),
				})

				// SMELL-6 fix: Guard against nil toolResp to prevent panic on tool failure
				var toolOutput any
				var toolCost float64
				var toolErrStr string
				if toolErr != nil {
					toolErrStr = toolErr.Error()
				}
				if toolResp != nil {
					toolOutput = toolResp.Output
					toolCost = toolResp.CostUSD
				} else {
					toolOutput = map[string]any{"error": toolErrStr}
				}

				stepCostUSD += toolCost

				tRespPayload, _ := json.Marshal(map[string]any{
					"tool_id": tc.ID,
					"name":    tc.ToolName,
					"output":  toolOutput,
					"error":   toolErrStr,
					"cost":    toolCost,
				})
				_ = e.AppendEvent(ctx, Event{
					ID:        e.idGen.NewID(),
					RunID:     runID,
					StepID:    stepID,
					NodeID:    node.ID,
					Timestamp: e.clock.Now(),
					Type:      EventToolResponded,
					Payload:   tRespPayload,
				})

				outStr, _ := json.Marshal(toolOutput)
				history = append(history, LLMMessage{
					Role:       "tool",
					Content:    string(outStr),
					ToolCallID: tc.ID,
				})
			}
			continue
		}

		// 5. Final output handling & schema validation
		var parsedOutput any
		trimmedContent := strings.TrimSpace(resp.Content)
		if strings.HasPrefix(trimmedContent, "{") || strings.HasPrefix(trimmedContent, "[") {
			if err := json.Unmarshal([]byte(trimmedContent), &parsedOutput); err != nil {
				parsedOutput = map[string]any{"raw": trimmedContent}
			}
		} else {
			parsedOutput = map[string]any{"text": trimmedContent}
		}

		lastOutput = parsedOutput

		// Schema validation check
		if len(node.OutputSchema) > 0 {
			if !isOutputSchemaSatisfied(parsedOutput, node.OutputSchema) {
				invalPayload, _ := json.Marshal(map[string]any{
					"turn":   turn,
					"output": parsedOutput,
					"schema": string(node.OutputSchema),
				})
				_ = e.AppendEvent(ctx, Event{
					ID:        e.idGen.NewID(),
					RunID:     runID,
					StepID:    stepID,
					NodeID:    node.ID,
					Timestamp: e.clock.Now(),
					Type:      EventValidationOutputInvalid,
					Payload:   invalPayload,
				})

				// If we have turns left, add a repair turn
				if turn < maxTurns {
					history = append(history, LLMMessage{
						Role:    "assistant",
						Content: resp.Content,
					})
					history = append(history, LLMMessage{
						Role:    "user",
						Content: fmt.Sprintf("Your output did not match the required schema: %s. Please fix and output strictly valid JSON matching this schema.", string(node.OutputSchema)),
					})
					continue
				}

				return e.handleStepFailure(ctx, g, runID, stepID, node, step, "invalid_output: schema validation failed after max turns")
			}
		}

		// Valid output reached!
		break
	}

	// 6. Apply state writes under per-run lock so parallel branches do not clobber reducers
	if outMap, ok := lastOutput.(map[string]any); ok && len(node.Writes) > 0 {
		rmu := e.runMu(runID)
		rmu.Lock()
		freshState, stateErr := e.store.GetRunState(ctx, runID)
		if stateErr != nil {
			rmu.Unlock()
			return stateErr
		}
		for _, writeKey := range node.Writes {
			if val, exists := outMap[writeKey]; exists {
				stateDecl := g.State[writeKey]
				currentVal := freshState.State[writeKey]
				newVal, redErr := ApplyReducer(stateDecl.Reducer, currentVal, val)
				if redErr != nil {
					rmu.Unlock()
					return e.handleStepFailure(ctx, g, runID, stepID, node, step, fmt.Sprintf("reducer error on key '%s': %v", writeKey, redErr))
				}
				freshState.State[writeKey] = newVal

				writePayload, _ := json.Marshal(map[string]any{
					"key":   writeKey,
					"value": newVal,
				})
				if err := e.AppendEvent(ctx, Event{
					ID:        e.idGen.NewID(),
					RunID:     runID,
					StepID:    stepID,
					NodeID:    node.ID,
					Timestamp: e.clock.Now(),
					Type:      EventStateWritten,
					Payload:   writePayload,
				}); err != nil {
					rmu.Unlock()
					return err
				}
			}
		}
		rmu.Unlock()
	}

	// 7. Mark StepSucceeded
	succPayload, _ := json.Marshal(map[string]any{"output": lastOutput})
	succEv := Event{
		ID:        e.idGen.NewID(),
		RunID:     runID,
		StepID:    stepID,
		NodeID:    node.ID,
		Timestamp: e.clock.Now(),
		Type:      EventStepSucceeded,
		Payload:   succPayload,
	}
	if err := e.AppendEvent(ctx, succEv); err != nil {
		return err
	}

	// 8. Progress to downstream edges
	return e.progressOutgoingEdges(ctx, g, runID, stepID, node, lastOutput, true)
}

// isOutputSchemaSatisfied performs recursive validation of the output value against the declared JSON Schema.
func isOutputSchemaSatisfied(output any, schemaBytes []byte) bool {
	var schemaMap map[string]any
	if err := json.Unmarshal(schemaBytes, &schemaMap); err != nil {
		return true // If schema is malformed, don't block execution
	}
	return validateValueAgainstSchema(output, schemaMap)
}

func validateValueAgainstSchema(val any, schema map[string]any) bool {
	// 1. Validate Type
	if typeDecl, ok := schema["type"].(string); ok {
		switch strings.ToLower(typeDecl) {
		case "object":
			m, isMap := val.(map[string]any)
			if !isMap {
				return false
			}
			// Check required keys
			if required, ok := schema["required"].([]any); ok {
				for _, req := range required {
					if reqStr, ok := req.(string); ok {
						if _, exists := m[reqStr]; !exists {
							return false
						}
					}
				}
			}
			// Check properties recursively
			if props, ok := schema["properties"].(map[string]any); ok {
				for propName, propSchema := range props {
					if propSchemaMap, ok := propSchema.(map[string]any); ok {
						if propVal, exists := m[propName]; exists {
							if !validateValueAgainstSchema(propVal, propSchemaMap) {
								return false
							}
						}
					}
				}
			}

		case "array":
			arr, isArr := val.([]any)
			if !isArr {
				return false
			}
			// Check items schema
			if itemSchema, ok := schema["items"].(map[string]any); ok {
				for _, item := range arr {
					if !validateValueAgainstSchema(item, itemSchema) {
						return false
					}
				}
			}

		case "string":
			s, isStr := val.(string)
			if !isStr {
				return false
			}
			if minL, ok := schema["minLength"].(float64); ok && float64(len(s)) < minL {
				return false
			}
			if maxL, ok := schema["maxLength"].(float64); ok && float64(len(s)) > maxL {
				return false
			}

		case "number":
			switch val.(type) {
			case float64, float32, int, int64, int32:
				// valid number
			default:
				return false
			}

		case "integer":
			switch v := val.(type) {
			case int, int64, int32:
				// valid integer
			case float64:
				if v != float64(int64(v)) {
					return false
				}
			default:
				return false
			}

		case "boolean":
			if _, isBool := val.(bool); !isBool {
				return false
			}
		}
	} else {
		// If no type specified, but required fields present, check them if value is object
		if required, ok := schema["required"].([]any); ok {
			if m, isMap := val.(map[string]any); isMap {
				for _, req := range required {
					if reqStr, ok := req.(string); ok {
						if _, exists := m[reqStr]; !exists {
							return false
						}
					}
				}
			} else {
				return false
			}
		}
	}

	// 2. Validate Enum
	if enumVals, ok := schema["enum"].([]any); ok {
		matched := false
		for _, ev := range enumVals {
			if fmt.Sprintf("%v", ev) == fmt.Sprintf("%v", val) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	return true
}

func shouldRetryError(retryPolicy *graph.RetryPolicy, errMsg string) bool {
	if retryPolicy == nil || len(retryPolicy.RetryOn) == 0 {
		return true
	}
	lowerErr := strings.ToLower(errMsg)
	for _, pattern := range retryPolicy.RetryOn {
		if strings.Contains(lowerErr, strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}

func (e *Engine) handleStepFailure(ctx context.Context, g *graph.WorkflowGraph, runID, stepID string, node *graph.Node, step *StepState, errMsg string) error {
	retryPolicy := effectiveNodeRetry(g, node)
	maxAttempts := 1
	if retryPolicy != nil && retryPolicy.MaxAttempts > 1 {
		maxAttempts = retryPolicy.MaxAttempts
	}

	if step.Attempt < maxAttempts && shouldRetryError(retryPolicy, errMsg) {
		if retryPolicy != nil && retryPolicy.InitialIntervalSeconds > 0 && retryPolicy.Backoff != "none" {
			delay := time.Duration(retryPolicy.InitialIntervalSeconds * float64(time.Second))
			if retryPolicy.Backoff == "exponential" && step.Attempt > 1 {
				delay = delay << uint(step.Attempt-1)
			}
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		// Emit StepRetried
		retryEv := Event{
			ID:        e.idGen.NewID(),
			RunID:     runID,
			StepID:    stepID,
			NodeID:    node.ID,
			Timestamp: e.clock.Now(),
			Type:      EventStepRetried,
			Payload:   json.RawMessage(fmt.Sprintf(`{"attempt": %d, "error": %q}`, step.Attempt, errMsg)),
		}
		_ = e.AppendEvent(ctx, retryEv)

		// Create new step ready attempt
		nextStepID := e.idGen.NewID()
		readyPayload, _ := json.Marshal(map[string]any{
			"node_id": node.ID,
			"attempt": step.Attempt + 1,
			"input":   step.Input,
		})
		readyEv := Event{
			ID:        e.idGen.NewID(),
			RunID:     runID,
			StepID:    nextStepID,
			NodeID:    node.ID,
			Timestamp: e.clock.Now(),
			Type:      EventStepReady,
			Payload:   readyPayload,
		}
		_ = e.AppendEvent(ctx, readyEv)

		return e.ExecuteStep(ctx, runID, nextStepID)
	}

	// Retries exhausted: emit StepFailed
	failPayload, _ := json.Marshal(map[string]any{
		"error":   errMsg,
		"attempt": step.Attempt,
	})
	failEv := Event{
		ID:        e.idGen.NewID(),
		RunID:     runID,
		StepID:    stepID,
		NodeID:    node.ID,
		Timestamp: e.clock.Now(),
		Type:      EventStepFailed,
		Payload:   failPayload,
	}
	_ = e.AppendEvent(ctx, failEv)

	// Check on_failure edges
	hasFailureEdge := false
	for _, edge := range g.Edges {
		if edge.From == node.ID && edge.Kind == graph.EdgeKindOnFailure {
			hasFailureEdge = true
			break
		}
	}

	if hasFailureEdge {
		return e.progressOutgoingEdges(ctx, g, runID, stepID, node, map[string]any{"error": errMsg}, false)
	}

	// Terminate run as failed
	runFailPayload, _ := json.Marshal(map[string]any{
		"step_id": stepID,
		"node_id": node.ID,
		"error":   errMsg,
	})
	runFailEv := Event{
		ID:        e.idGen.NewID(),
		RunID:     runID,
		Timestamp: e.clock.Now(),
		Type:      EventRunFailed,
		Payload:   runFailPayload,
	}
	return e.AppendEvent(ctx, runFailEv)
}
