package srv

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
)

type AnthropicRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	System    string    `json:"system,omitempty"`
	Messages  []Message `json:"messages"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AnthropicResponse struct {
	Content []ContentBlock `json:"content"`
	Error   *APIError      `json:"error,omitempty"`
}

type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type APIError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

var cachedAPIKey string

const (
	// Use exe.dev gateway by default (no API key needed)
	gatewayURL = "http://169.254.169.254/gateway/llm/anthropic/v1/messages"
	// Fallback to direct API if API key is provided
	directURL = "https://api.anthropic.com/v1/messages"
)

var apiKeyMu sync.RWMutex

func getAPIKey() string {
	apiKeyMu.RLock()
	if cachedAPIKey != "" {
		apiKeyMu.RUnlock()
		return cachedAPIKey
	}
	apiKeyMu.RUnlock()

	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()

	// Double-check after acquiring write lock
	if cachedAPIKey != "" {
		return cachedAPIKey
	}

	// First try environment variable
	cachedAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	if cachedAPIKey != "" {
		return cachedAPIKey
	}
	// Try reading from file
	data, err := os.ReadFile("/home/exedev/.anthropic_api_key")
	if err == nil {
		cachedAPIKey = strings.TrimSpace(string(data))
	}
	return cachedAPIKey
}

func resetAPIKey(newKey string) {
	apiKeyMu.Lock()
	defer apiKeyMu.Unlock()
	cachedAPIKey = newKey
}

// useGateway checks if we should use the exe.dev gateway (no API key needed)
func useGateway() bool {
	return getAPIKey() == ""
}

func callAnthropic(systemPrompt, userMessage string) (string, error) {
	req := AnthropicRequest{
		Model:     "claude-sonnet-4-20250514",
		MaxTokens: 4096,
		System:    systemPrompt,
		Messages: []Message{
			{Role: "user", Content: userMessage},
		},
	}

	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	// Determine which URL to use
	apiURL := gatewayURL
	apiKey := getAPIKey()
	if apiKey != "" {
		apiURL = directURL
	}

	httpReq, err := http.NewRequest("POST", apiURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	if apiKey != "" {
		httpReq.Header.Set("x-api-key", apiKey)
	}

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var anthropicResp AnthropicResponse
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return "", fmt.Errorf("failed to parse response: %w, body: %s", err, string(respBody))
	}

	if anthropicResp.Error != nil {
		return "", fmt.Errorf("API error: %s", anthropicResp.Error.Message)
	}

	if len(anthropicResp.Content) == 0 {
		return "", fmt.Errorf("no content in response")
	}

	return anthropicResp.Content[0].Text, nil
}

const parseRecipePrompt = `You are a recipe parsing assistant. Convert natural language recipes into structured JSON.

Output ONLY valid JSON with this exact structure:
{
  "title": "Recipe Name",
  "description": "Brief description of the dish",
  "servings": "4 servings" or "Makes 12 cookies",
  "prep_time": "15 minutes",
  "cook_time": "30 minutes",
  "ingredients": [
    {"amount": "2", "unit": "cups", "item": "flour", "notes": "sifted"},
    {"amount": "1", "unit": "tsp", "item": "salt", "notes": ""}
  ],
  "instructions": [
    "Preheat oven to 350°F.",
    "Mix dry ingredients in a large bowl.",
    "Add wet ingredients and stir until combined."
  ],
  "tags": ["dessert", "baking", "easy"]
}

Rules:
- Extract ALL ingredients, even if amounts are vague (use "to taste" or "some" if unclear)
- Break down instructions into clear, numbered steps
- Infer reasonable tags based on the recipe type
- If prep/cook time isn't specified, estimate or use "Not specified"
- Output ONLY the JSON, no other text`

const modifyRecipePrompt = `You are a recipe modification assistant. Given a structured recipe and a modification request, output the modified recipe.

The recipe will be provided as JSON. Apply the requested modification and output ONLY the modified JSON with the same structure.

Common modifications include:
- Scaling (double, halve, etc.)
- Dietary substitutions (vegan, gluten-free, etc.)
- Ingredient swaps
- Adjusting spiciness/sweetness
- Converting units

Rules:
- Maintain the exact same JSON structure
- Scale ALL ingredients proportionally when scaling
- Update servings accordingly
- Add notes about substitutions in the ingredient notes field
- Update description if the modification is significant
- Output ONLY the JSON, no other text`

type ParsedRecipe struct {
	Title        string       `json:"title"`
	Description  string       `json:"description"`
	Servings     string       `json:"servings"`
	PrepTime     string       `json:"prep_time"`
	CookTime     string       `json:"cook_time"`
	Ingredients  []Ingredient `json:"ingredients"`
	Instructions []string     `json:"instructions"`
	Tags         []string     `json:"tags"`
}

type Ingredient struct {
	Amount string `json:"amount"`
	Unit   string `json:"unit"`
	Item   string `json:"item"`
	Notes  string `json:"notes"`
}

func parseRecipeWithLLM(rawRecipe string) (*ParsedRecipe, error) {
	response, err := callAnthropic(parseRecipePrompt, rawRecipe)
	if err != nil {
		return nil, err
	}

	// Extract JSON from response (in case there's any extra text)
	jsonStart := strings.Index(response, "{")
	jsonEnd := strings.LastIndex(response, "}")
	if jsonStart == -1 || jsonEnd == -1 {
		return nil, fmt.Errorf("no JSON found in response")
	}
	jsonStr := response[jsonStart : jsonEnd+1]

	var recipe ParsedRecipe
	if err := json.Unmarshal([]byte(jsonStr), &recipe); err != nil {
		return nil, fmt.Errorf("failed to parse recipe JSON: %w", err)
	}

	return &recipe, nil
}

func modifyRecipeWithLLM(recipe *ParsedRecipe, modification string) (*ParsedRecipe, error) {
	recipeJSON, err := json.MarshalIndent(recipe, "", "  ")
	if err != nil {
		return nil, err
	}

	userMessage := fmt.Sprintf("Recipe:\n%s\n\nModification request: %s", string(recipeJSON), modification)

	response, err := callAnthropic(modifyRecipePrompt, userMessage)
	if err != nil {
		return nil, err
	}

	// Extract JSON from response
	jsonStart := strings.Index(response, "{")
	jsonEnd := strings.LastIndex(response, "}")
	if jsonStart == -1 || jsonEnd == -1 {
		return nil, fmt.Errorf("no JSON found in response")
	}
	jsonStr := response[jsonStart : jsonEnd+1]

	var modified ParsedRecipe
	if err := json.Unmarshal([]byte(jsonStr), &modified); err != nil {
		return nil, fmt.Errorf("failed to parse modified recipe JSON: %w", err)
	}

	return &modified, nil
}
