package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func main() {
	var prompt string
	flag.StringVar(&prompt, "p", "", "Prompt to send to LLM")
	flag.Parse()

	if prompt == "" {
		panic("Prompt must not be empty")
	}

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	baseUrl := os.Getenv("OPENROUTER_BASE_URL")
	if baseUrl == "" {
		baseUrl = "https://openrouter.ai/api/v1"
	}

	if apiKey == "" {
		panic("Env variable OPENROUTER_API_KEY not found")
	}

	client := openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseUrl))

	// You can use print statements as follows for debugging, they'll be visible when running tests.
	fmt.Fprintln(os.Stderr, "Logs from your program will appear here!")

	var conversation []Message

	for {
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model: "anthropic/claude-haiku-4.5",
				Messages: []openai.ChatCompletionMessageParamUnion{
					{
						OfUser: &openai.ChatCompletionUserMessageParam{
							Content: openai.ChatCompletionUserMessageParamContentUnion{
								OfString: openai.String(prompt),
							},
						},
					},
				},
				Tools: []openai.ChatCompletionToolUnionParam{
					openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
						Name:        "Read",
						Description: openai.String("Read and return the contents of a file"),
						Parameters: openai.FunctionParameters{
							"type": "object",
							"properties": map[string]any{
								"file_path": map[string]any{
									"type":        "string",
									"description": "The path to the file to read",
								},
							},
							"required": []string{"filepath"},
						},
					}),
				},
			},
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if len(resp.Choices) == 0 {
			panic("No choices in response")
		}

		conversation = append(conversation, Message{Role: string(resp.Choices[0].Message.Role), Content: resp.Choices[0].Message.Content})

		toolCalls := resp.Choices[0].Message.ToolCalls
		if len(toolCalls) > 0 {
			ExecTool(toolCalls, &conversation)
		} else {
			break
		}
	}

	fmt.Println("conversation -> ", conversation)

	fmt.Println(conversation[len(conversation)-1].Content)
}

func ExecTool(toolCalls []openai.ChatCompletionMessageToolCallUnion, conversation *[]Message) {

	for _, tool := range toolCalls {
		toolFn := tool.Function

		switch toolFn.Name {
		case "Read":
			content := ReadTool(toolFn.Arguments)
			*conversation = append(*conversation, Message{Role: "tool", Content: content})
		}
	}
}

func ReadTool(fnArgs string) string {

	var result string
	var args struct {
		FilePath string `json:"file_path"`
	}

	json.Unmarshal([]byte(fnArgs), &args)

	raw, err := os.ReadFile(args.FilePath)
	if err != nil {
		log.Fatalln(err)
	}

	result = string(raw)

	return result
}
