# Recipe Manager

An AI-powered recipe management app that parses natural language recipes into structured format and allows one-off modifications.

## Features

- **AI Recipe Parsing**: Paste any recipe in natural language and AI will structure it with:
  - Title and description
  - Servings, prep time, cook time
  - Structured ingredients (amount, unit, item, notes)
  - Step-by-step instructions
  - Auto-generated tags

- **Recipe Management**: Save, browse, and delete recipes

- **AI Modifications**: Make one-off modifications to recipes without changing the original:
  - "make it vegan"
  - "double the recipe"
  - "make it gluten-free"
  - "reduce sugar by half"
  - "convert to metric"

## Tech Stack

- **Backend**: Go with SQLite database
- **AI**: Claude (Anthropic) via exe.dev gateway
- **Frontend**: Vanilla JavaScript with embedded CSS

## Running

The app is configured as a systemd service:

```bash
sudo systemctl start recipe-app
sudo systemctl status recipe-app
```

## Access

- Local: http://localhost:8000
- Public: https://foxtrot-hotel.exe.xyz:8000

## API Endpoints

- `POST /api/parse` - Parse natural language recipe
- `GET /api/recipes` - List all recipes
- `GET /api/recipe?id=N` - Get specific recipe
- `POST /api/recipe/save` - Save a recipe
- `DELETE /api/recipe/delete?id=N` - Delete a recipe
- `POST /api/recipe/modify` - Modify a recipe with AI
- `GET /api/config/check-key` - Check API key status
- `POST /api/config/set-key` - Set Anthropic API key

## Configuration

The app uses the exe.dev LLM gateway by default (no API key needed).

To use your own Anthropic API key:
1. Go to Settings in the web UI
2. Enter your API key from console.anthropic.com
3. Click "Save Key"

## License

MIT
