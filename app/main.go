package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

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

	conversation := []openai.ChatCompletionMessageParamUnion{
		{
			OfUser: &openai.ChatCompletionUserMessageParam{
				Content: openai.ChatCompletionUserMessageParamContentUnion{
					OfString: openai.String(prompt),
				},
			},
		},
	}

	for {
		resp, err := client.Chat.Completions.New(context.Background(),
			openai.ChatCompletionNewParams{
				Model:    "anthropic/claude-haiku-4.5",
				Messages: conversation,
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
							"required": []string{"file_path"},
						},
					}),
					openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
						Name:        "Write",
						Description: openai.String("Write content to a file"),
						Parameters: openai.FunctionParameters{
							"type": "object",
							"properties": map[string]any{
								"file_path": map[string]any{
									"type":        "string",
									"description": "The path to the file to read",
								},
								"content": map[string]any{
									"type":        "string",
									"description": "The content to write to the file",
								},
							},
							"required": []string{"file_path", "content"},
						},
					}),
					openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
						Name:        "Bash",
						Description: openai.String("Execute a shell command"),
						Parameters: openai.FunctionParameters{
							"type": "object",
							"properties": map[string]any{
								"command": map[string]any{
									"type":        "string",
									"description": "The command to execute",
								},
							},
							"required": []string{"command"},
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

		assistantMsg := resp.Choices[0].Message
		conversation = append(conversation, openai.ChatCompletionMessageParamUnion{
			OfAssistant: &openai.ChatCompletionAssistantMessageParam{
				Content: openai.ChatCompletionAssistantMessageParamContentUnion{
					OfString: openai.String(assistantMsg.Content),
				},
				ToolCalls: assistantMsg.ToAssistantMessageParam().ToolCalls,
			},
		})

		toolCalls := assistantMsg.ToolCalls
		if len(toolCalls) > 0 {
			ExecTool(toolCalls, &conversation)
		} else {
			break
		}
	}
	if len(conversation) > 0 {
		lastMsg := conversation[len(conversation)-1].OfAssistant
		if lastMsg != nil {
			if lastMsg.Content.OfString.Valid() {

				fmt.Print(lastMsg.Content.OfString.Value)
			}
		}
	}

}

func ExecTool(toolCalls []openai.ChatCompletionMessageToolCallUnion, conversation *[]openai.ChatCompletionMessageParamUnion) {

	for _, tool := range toolCalls {
		toolFn := tool.Function

		var content string

		switch toolFn.Name {
		case "Read":
			content = ReadTool(toolFn.Arguments)

		case "Write":
			content = WriteTool(toolFn.Arguments)

		case "Bash":
			content = BashTool(toolFn.Arguments)
		}

		*conversation = append(*conversation, openai.ChatCompletionMessageParamUnion{
			OfTool: &openai.ChatCompletionToolMessageParam{
				ToolCallID: tool.ID,
				Content: openai.ChatCompletionToolMessageParamContentUnion{
					OfString: openai.String(content),
				},
			},
		})
	}
}

func BashTool(fnArgs string) string {
	var args struct {
		Command string `json:"command"`
	}

	if err := json.Unmarshal([]byte(fnArgs), &args); err != nil {
		fmt.Printf("Error parsing arguments: %v", err)
	}

	cmd := exec.Command("bash", "-c", args.Command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return err.Error()
	}
	return string(output)
}

func WriteTool(fnArgs string) string {

	var args struct {
		FilePath string `json:"file_path"`
		Content  string `json:"content"`
	}

	if err := json.Unmarshal([]byte(fnArgs), &args); err != nil {
		fmt.Printf("Error parsing arguments: %v", err)
	}

	dir := filepath.Dir(args.FilePath)
	if dir != "." {
		if err := os.MkdirAll(dir, os.FileMode(os.O_WRONLY)|os.FileMode(os.O_RDONLY)|os.FileMode(os.O_TRUNC)); err != nil {
			fmt.Printf("Error creating directory: %v", err)
		}
	}
	err := os.WriteFile(args.FilePath, []byte(args.Content), 0644)

	if err != nil {
		return fmt.Sprintf("Error writing file: %v", err)
	}

	return args.Content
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
