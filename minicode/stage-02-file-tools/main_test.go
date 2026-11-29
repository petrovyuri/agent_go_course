package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// В тесте граф вызывает только Generate. Ответ задаём для каждого маршрута.
type routeModel struct {
	model.ToolCallingChatModel
	generate func([]*schema.Message) (*schema.Message, error)
}

func (m routeModel) Generate(_ context.Context, msgs []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return m.generate(msgs)
}

func TestCompileGraphRoutes(t *testing.T) {
	const fileText = "содержимое тестового файла"
	for _, tc := range []struct {
		name      string
		useTool   bool
		want      string
		wantCalls int
	}{
		{"прямой_ответ", false, "ответ сразу", 1},
		{"чтение_файла", true, "прочитано: " + fileText, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			write(t, "note.txt", fileText)

			reader, err := utils.InferTool("read_file", "Читает файл", readFile)
			if err != nil {
				t.Fatal(err)
			}
			node, err := compose.NewToolNode(t.Context(), &compose.ToolsNodeConfig{Tools: []tool.BaseTool{reader}})
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			m := routeModel{generate: func(msgs []*schema.Message) (*schema.Message, error) {
				calls++
				last := msgs[len(msgs)-1]
				switch {
				case calls == 1 && last.Role == schema.User:
					if !tc.useTool {
						return schema.AssistantMessage("ответ сразу", nil), nil
					}
					return schema.AssistantMessage("", []schema.ToolCall{{
						ID: "read-1", Type: "function",
						Function: schema.FunctionCall{Name: "read_file", Arguments: `{"path":"note.txt"}`},
					}}), nil
				case calls == 2 && tc.useTool && last.Role == schema.Tool && last.ToolCallID == "read-1":
					return schema.AssistantMessage("прочитано: "+last.Content, nil), nil
				default:
					return nil, fmt.Errorf("неожиданный вызов модели %d, роль %s", calls, last.Role)
				}
			}}
			graph, err := compileGraph(t.Context(), m, node)
			if err != nil {
				t.Fatal(err)
			}
			got, err := graph.Invoke(t.Context(), []*schema.Message{schema.UserMessage("Запрос")})
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || got.Role != schema.Assistant || got.Content != tc.want || calls != tc.wantCalls {
				t.Fatalf("ответ модели: %v, число вызовов: %d; ожидали %q и %d", got, calls, tc.want, tc.wantCalls)
			}
		})
	}
}
