package srv

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"srv.exe.dev/db/dbgen"
)

type ParseRequest struct {
	RawRecipe string `json:"raw_recipe"`
}

type SetAPIKeyRequest struct {
	APIKey string `json:"api_key"`
}

func (s *Server) HandleCheckAPIKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	hasKey := getAPIKey() != ""
	writeJSON(w, http.StatusOK, APIResponse{Success: true, Data: map[string]interface{}{
		"has_key":     hasKey,
		"use_gateway": useGateway(),
	}})
}

func (s *Server) HandleSetAPIKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	var req SetAPIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "invalid request body"})
		return
	}

	if req.APIKey == "" {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "api_key is required"})
		return
	}

	// Save to file
	err := os.WriteFile("/home/exedev/.anthropic_api_key", []byte(req.APIKey), 0600)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to save API key: " + err.Error()})
		return
	}

	// Reset the cached key
	resetAPIKey(req.APIKey)

	writeJSON(w, http.StatusOK, APIResponse{Success: true})
}

type SaveRecipeRequest struct {
	Recipe     ParsedRecipe `json:"recipe"`
	SourceText string       `json:"source_text"`
}

type ModifyRequest struct {
	RecipeID     int64         `json:"recipe_id"`
	Modification string        `json:"modification"`
	Recipe       *ParsedRecipe `json:"recipe,omitempty"` // For modifying unsaved recipes
}

type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

func (s *Server) HandleParseRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	var req ParseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "invalid request body"})
		return
	}

	if req.RawRecipe == "" {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "raw_recipe is required"})
		return
	}

	recipe, err := parseRecipeWithLLM(req.RawRecipe)
	if err != nil {
		slog.Error("failed to parse recipe", "error", err)
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to parse recipe: " + err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, APIResponse{Success: true, Data: recipe})
}

func (s *Server) HandleSaveRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	var req SaveRecipeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "invalid request body"})
		return
	}

	ingredientsJSON, _ := json.Marshal(req.Recipe.Ingredients)
	instructionsJSON, _ := json.Marshal(req.Recipe.Instructions)
	tagsJSON, _ := json.Marshal(req.Recipe.Tags)

	now := time.Now()
	q := dbgen.New(s.DB)

	saved, err := q.CreateRecipe(r.Context(), dbgen.CreateRecipeParams{
		Title:            req.Recipe.Title,
		Description:      &req.Recipe.Description,
		Servings:         &req.Recipe.Servings,
		PrepTime:         &req.Recipe.PrepTime,
		CookTime:         &req.Recipe.CookTime,
		IngredientsJson:  string(ingredientsJSON),
		InstructionsJson: string(instructionsJSON),
		TagsJson:         ptr(string(tagsJSON)),
		SourceText:       &req.SourceText,
		CreatedAt:        now,
		UpdatedAt:        now,
	})
	if err != nil {
		slog.Error("failed to save recipe", "error", err)
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to save recipe"})
		return
	}

	writeJSON(w, http.StatusOK, APIResponse{Success: true, Data: map[string]int64{"id": saved.ID}})
}

func (s *Server) HandleListRecipes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	q := dbgen.New(s.DB)
	recipes, err := q.ListRecipes(r.Context())
	if err != nil {
		slog.Error("failed to list recipes", "error", err)
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to list recipes"})
		return
	}

	// Convert to friendlier format
	result := make([]map[string]interface{}, 0, len(recipes))
	for _, r := range recipes {
		var tags []string
		if r.TagsJson != nil {
			json.Unmarshal([]byte(*r.TagsJson), &tags)
		}
		result = append(result, map[string]interface{}{
			"id":          r.ID,
			"title":       r.Title,
			"description": r.Description,
			"servings":    r.Servings,
			"prep_time":   r.PrepTime,
			"cook_time":   r.CookTime,
			"tags":        tags,
			"created_at":  r.CreatedAt,
			"updated_at":  r.UpdatedAt,
		})
	}

	writeJSON(w, http.StatusOK, APIResponse{Success: true, Data: result})
}

func (s *Server) HandleGetRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "invalid id"})
		return
	}

	q := dbgen.New(s.DB)
	recipe, err := q.GetRecipe(r.Context(), id)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusNotFound, APIResponse{Error: "recipe not found"})
		return
	}
	if err != nil {
		slog.Error("failed to get recipe", "error", err)
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to get recipe"})
		return
	}

	// Parse JSON fields
	var ingredients []Ingredient
	var instructions []string
	var tags []string
	json.Unmarshal([]byte(recipe.IngredientsJson), &ingredients)
	json.Unmarshal([]byte(recipe.InstructionsJson), &instructions)
	if recipe.TagsJson != nil {
		json.Unmarshal([]byte(*recipe.TagsJson), &tags)
	}

	result := ParsedRecipe{
		Title:        recipe.Title,
		Description:  deref(recipe.Description),
		Servings:     deref(recipe.Servings),
		PrepTime:     deref(recipe.PrepTime),
		CookTime:     deref(recipe.CookTime),
		Ingredients:  ingredients,
		Instructions: instructions,
		Tags:         tags,
	}

	writeJSON(w, http.StatusOK, APIResponse{Success: true, Data: map[string]interface{}{
		"id":          recipe.ID,
		"recipe":      result,
		"source_text": recipe.SourceText,
		"created_at":  recipe.CreatedAt,
		"updated_at":  recipe.UpdatedAt,
	}})
}

func (s *Server) HandleDeleteRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "invalid id"})
		return
	}

	q := dbgen.New(s.DB)
	if err := q.DeleteRecipe(r.Context(), id); err != nil {
		slog.Error("failed to delete recipe", "error", err)
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to delete recipe"})
		return
	}

	writeJSON(w, http.StatusOK, APIResponse{Success: true})
}

func (s *Server) HandleModifyRecipe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, APIResponse{Error: "method not allowed"})
		return
	}

	var req ModifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "invalid request body"})
		return
	}

	if req.Modification == "" {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "modification is required"})
		return
	}

	var original *ParsedRecipe

	// If recipe is provided directly, use it; otherwise load from DB
	if req.Recipe != nil {
		original = req.Recipe
	} else if req.RecipeID > 0 {
		// Get the original recipe from database
		q := dbgen.New(s.DB)
		recipe, err := q.GetRecipe(r.Context(), req.RecipeID)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, APIResponse{Error: "recipe not found"})
			return
		}
		if err != nil {
			slog.Error("failed to get recipe", "error", err)
			writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to get recipe"})
			return
		}

		// Parse JSON fields
		var ingredients []Ingredient
		var instructions []string
		var tags []string
		json.Unmarshal([]byte(recipe.IngredientsJson), &ingredients)
		json.Unmarshal([]byte(recipe.InstructionsJson), &instructions)
		if recipe.TagsJson != nil {
			json.Unmarshal([]byte(*recipe.TagsJson), &tags)
		}

		original = &ParsedRecipe{
			Title:        recipe.Title,
			Description:  deref(recipe.Description),
			Servings:     deref(recipe.Servings),
			PrepTime:     deref(recipe.PrepTime),
			CookTime:     deref(recipe.CookTime),
			Ingredients:  ingredients,
			Instructions: instructions,
			Tags:         tags,
		}
	} else {
		writeJSON(w, http.StatusBadRequest, APIResponse{Error: "either recipe or recipe_id is required"})
		return
	}

	// Call LLM to modify
	modified, err := modifyRecipeWithLLM(original, req.Modification)
	if err != nil {
		slog.Error("failed to modify recipe", "error", err)
		writeJSON(w, http.StatusInternalServerError, APIResponse{Error: "failed to modify recipe: " + err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, APIResponse{Success: true, Data: modified})
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func ptr[T any](v T) *T {
	return &v
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
