package tools

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"weave/internal/engine"
)

// ExecuteEcho echoes back arguments.
func ExecuteEcho(req engine.ToolRequest) (*engine.ToolResponse, error) {
	return &engine.ToolResponse{
		Output:  req.Arguments,
		CostUSD: 0.0,
	}, nil
}

// ExecuteCalculator evaluates basic arithmetic (+, -, *, /, sqrt, pow).
func ExecuteCalculator(req engine.ToolRequest) (*engine.ToolResponse, error) {
	op, _ := req.Arguments["operation"].(string)
	a, errA := toFloat(req.Arguments["a"])
	if errA != nil {
		return nil, fmt.Errorf("invalid operand 'a': %w", errA)
	}
	var b float64
	if strings.ToLower(op) != "sqrt" {
		var errB error
		b, errB = toFloat(req.Arguments["b"])
		if errB != nil {
			return nil, fmt.Errorf("invalid operand 'b': %w", errB)
		}
	}

	var res float64
	switch strings.ToLower(op) {
	case "add", "+":
		res = a + b
	case "subtract", "-":
		res = a - b
	case "multiply", "*":
		res = a * b
	case "divide", "/":
		if b == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		res = a / b
	case "pow", "^":
		res = math.Pow(a, b)
	case "sqrt":
		if a < 0 {
			return nil, fmt.Errorf("square root of negative number")
		}
		res = math.Sqrt(a)
	default:
		return nil, fmt.Errorf("unknown calculator operation '%s'", op)
	}

	if math.IsNaN(res) || math.IsInf(res, 0) {
		return nil, fmt.Errorf("calculator produced non-finite result")
	}

	return &engine.ToolResponse{
		Output:  map[string]any{"result": res},
		CostUSD: 0.0,
	}, nil
}

// ExecuteKBSearch performs a deterministic built-in knowledge-base lookup when no external MCP server is configured.
func ExecuteKBSearch(req engine.ToolRequest) (*engine.ToolResponse, error) {
	query, _ := req.Arguments["query"].(string)
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("kb_search requires a non-empty 'query' argument")
	}
	return &engine.ToolResponse{
		Output: map[string]any{
			"query": query,
			"results": []map[string]any{
				{
					"id":      "kb-refund-policy",
					"title":   "Standard Refund & Billing Policy",
					"snippet": "Full refunds are eligible within 30 days of charge; duplicate charges are refunded immediately.",
					"score":   0.92,
				},
			},
		},
		CostUSD: 0.0,
	}, nil
}

// ExecuteStripeRefund processes a sandboxed refund request when no external MCP server is configured.
func ExecuteStripeRefund(req engine.ToolRequest) (*engine.ToolResponse, error) {
	chargeID, _ := req.Arguments["charge_id"].(string)
	if strings.TrimSpace(chargeID) == "" {
		chargeID, _ = req.Arguments["payment_intent"].(string)
	}
	if strings.TrimSpace(chargeID) == "" {
		return nil, fmt.Errorf("stripe_refund requires 'charge_id' or 'payment_intent'")
	}
	reason, _ := req.Arguments["reason"].(string)
	if reason == "" {
		reason = "requested_by_customer"
	}
	return &engine.ToolResponse{
		Output: map[string]any{
			"refund_id": "re_sandbox_" + req.StepID,
			"charge_id": chargeID,
			"amount":    req.Arguments["amount"],
			"reason":    reason,
			"status":    "succeeded",
			"sandbox":   true,
		},
		CostUSD: 0.0,
	}, nil
}

func toFloat(val any) (float64, error) {
	switch v := val.(type) {
	case float64:
		return v, nil
	case int:
		return float64(v), nil
	case string:
		return strconv.ParseFloat(v, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float", val)
	}
}
