package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/provider"
)

// gatewayResponse observes the bytes delivered to the client without changing
// them. The caller runs done after middleware has finished writing its reply.
func gatewayResponse(w http.ResponseWriter, r *http.Request, proto provider.Protocol, body []byte, run *plugin.GatewayRun) (http.ResponseWriter, func()) {
	capture := &conversationWriter{captureResponseWriter: &captureResponseWriter{
		ResponseWriter: w, full: &spool{limit: conversationBodyMax, pattern: "magpie-hook-*"},
	}}
	return capture, func() {
		defer capture.full.discard()
		if streamOf(body) {
			_ = http.NewResponseController(w).Flush()
		}
		output, err := capture.full.read()
		// a client that hangs up once it has the whole reply (Codex, on
		// response.completed) still got it: gatewayReply judges the bytes
		if err != nil || capture.full.cut() || capture.status >= 400 {
			run.Finish(r.Context(), nil, false, body)
			return
		}
		reply, err := gatewayReply(proto, output)
		var response obj
		json.Unmarshal(reply, &response)
		success := err == nil && (len(response["error"]) == 0 || string(response["error"]) == "null") && str(response, "status") != "failed" && str(response, "status") != "incomplete"
		run.Finish(r.Context(), reply, success, body)
	}
}

// gatewayReply is the reply the client got as one whole reply in its API: a
// whole body as it is, and a stream read through the protocol's decoder into
// the reply the gateway would have rendered. A Responses stream's completed
// response is the reply itself. A stream that never ended is an error.
func gatewayReply(proto provider.Protocol, body []byte) (json.RawMessage, error) {
	body = bytes.TrimSpace(body)
	if json.Valid(body) {
		var object obj
		if err := json.Unmarshal(body, &object); err != nil || object == nil {
			return nil, errors.New("invalid model reply")
		}
		return bytes.Clone(body), nil
	}
	var c collector
	var completed json.RawMessage
	items := map[int]json.RawMessage{}
	type textItem struct {
		id    string
		parts map[int]*strings.Builder
	}
	texts := map[int]*textItem{}
	decode := decoder(proto)
	ended := false
	err := readSSE(bytes.NewReader(body), func(event string, data string) error {
		if data == "[DONE]" {
			ended = true
			return nil
		}
		if !json.Valid([]byte(data)) {
			return errors.New("invalid model stream")
		}
		if proto == provider.Responses {
			var e struct {
				Type         string          `json:"type"`
				Response     json.RawMessage `json:"response"`
				Item         json.RawMessage `json:"item"`
				OutputIndex  int             `json:"output_index"`
				ContentIndex int             `json:"content_index"`
				ItemID       string          `json:"item_id"`
				Delta        string          `json:"delta"`
			}
			if json.Unmarshal([]byte(data), &e) == nil {
				// the type may be written only on the event: line; the
				// decoder reads it from the data
				if e.Type == "" {
					e.Type = event
					var m map[string]json.RawMessage
					if json.Unmarshal([]byte(data), &m) == nil && m != nil {
						m["type"], _ = json.Marshal(event)
						if b, err := json.Marshal(m); err == nil {
							data = string(b)
						}
					}
				}
				switch e.Type {
				case "response.completed", "response.incomplete":
					// an incomplete stream still ended: its response is the
					// reply, and the hook reads the status (#7760)
					var terminal map[string]json.RawMessage
					if json.Unmarshal(e.Response, &terminal) != nil || len(terminal) == 0 {
						return errors.New("invalid Responses terminal")
					}
					completed = e.Response
					if e.Type == "response.incomplete" && str(terminal, "status") != "incomplete" {
						terminal["status"] = json.RawMessage(`"incomplete"`)
						completed, _ = json.Marshal(terminal)
					}
					ended = true
				case "response.output_item.done":
					// the output the client got, for a completed response
					// that names none (#7760)
					if e.OutputIndex >= 0 && len(e.Item) > 0 && e.Item[0] == '{' {
						items[e.OutputIndex] = e.Item
					}
				case "response.output_text.delta":
					if e.OutputIndex >= 0 && e.ContentIndex >= 0 && e.Delta != "" {
						t := texts[e.OutputIndex]
						if t == nil {
							t = &textItem{id: e.ItemID, parts: map[int]*strings.Builder{}}
							texts[e.OutputIndex] = t
						}
						if t.id == "" {
							t.id = e.ItemID
						}
						if t.parts[e.ContentIndex] == nil {
							t.parts[e.ContentIndex] = new(strings.Builder)
						}
						t.parts[e.ContentIndex].WriteString(e.Delta)
					}
				}
			}
		}
		return decode(data, func(e Event) {
			if e.Kind == KStop {
				ended = true
			}
			c.add(e)
		})
	})
	if err != nil {
		return nil, err
	}
	if !ended {
		return nil, errors.New("incomplete model stream")
	}
	if c.err != "" {
		return nil, errors.New(c.err)
	}
	if completed != nil {
		for index, t := range texts {
			if _, exists := items[index]; exists {
				continue
			}
			indices := make([]int, 0, len(t.parts))
			for i := range t.parts {
				indices = append(indices, i)
			}
			sort.Ints(indices)
			content := make([]map[string]any, 0, len(indices))
			for _, i := range indices {
				content = append(content, map[string]any{"type": "output_text", "text": t.parts[i].String(), "annotations": []any{}})
			}
			message := map[string]any{"type": "message", "role": "assistant", "content": content}
			if t.id != "" {
				message["id"] = t.id
			}
			items[index], _ = json.Marshal(message)
		}
		return withStreamedOutput(completed, items), nil
	}
	res := c.finish()
	return render(proto, res, &Request{Model: res.Model}), nil
}
