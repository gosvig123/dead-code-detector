# Dead Code Detector

A smart bash script that detects unused functions, classes, and variables in Python and TypeScript/JavaScript codebases using reference counting analysis.

## Features

🔍 **Reference-Based Analysis**
- Uses Python AST parsing for accurate symbol extraction
- Counts actual references across the entire codebase
- Zero false positives from dynamic usage patterns

🎯 **Comprehensive Detection**
- **Python**: Functions, async functions, classes, top-level variables
- **TypeScript/JavaScript**: Functions, classes, const/let/var declarations

🚫 **Smart Exclusions**
- Route handlers (FastAPI, Express, NestJS, etc.)
- Test functions and test files
- Magic methods (`__init__`, `__str__`, etc.)
- Framework lifecycle methods
- Common patterns (main, constructor, etc.)

✨ **Clean Output**
- Shows filename, line number, symbol name, and type
- Color-coded results with emojis
- Generates `dead-code.md` report file
- Excludes build/dist/node_modules directories

## Installation

### Option 1: Bash Version (Recommended)

1. Download the script:
```bash
curl -o ~/.local/bin/dead-code https://raw.githubusercontent.com/krisitan/dead-code-detector/main/dead-code
chmod +x ~/.local/bin/dead-code
```

2. Add to your shell profile:
```bash
echo 'alias dead-code="$HOME/.local/bin/dead-code"' >> ~/.zshrc
source ~/.zshrc
```

### Option 2: Go Version (Faster for Large Codebases)

1. Download the files:
```bash
curl -o ~/.local/bin/dead-code-fast https://raw.githubusercontent.com/krisitan/dead-code-detector/main/dead-code-fast
curl -o ~/.local/bin/main.go https://raw.githubusercontent.com/krisitan/dead-code-detector/main/main.go
curl -o ~/.local/bin/go.mod https://raw.githubusercontent.com/krisitan/dead-code-detector/main/go.mod
chmod +x ~/.local/bin/dead-code-fast
```

2. Add to your shell profile:
```bash
echo 'alias dead-code-fast="$HOME/.local/bin/dead-code-fast"' >> ~/.zshrc
source ~/.zshrc
```

**Requirements for Go version:** Go 1.19+ installed on your system

## Usage

### Bash Version
```bash
cd /path/to/your/project
dead-code
```

### Go Version (Faster)
```bash
cd /path/to/your/project
dead-code-fast
```

Both versions produce identical output and generate the same `dead-code.md` report.

## Example Output

```
🔍 Scanning for dead code using LSP reference counting in: /path/to/project
Found: 45 TypeScript/JavaScript files, 128 Python files
✅ python3 found

🐍 Python unused code:
  📍 utils.py:15 - calculate_score (function)
  📍 models.py:42 - UserPreferences (class)
  📍 config.py:8 - DEBUG_MODE (variable)

🟦 TypeScript/JavaScript unused code:
  📍 helpers.ts:23 - formatDate (function)
  📍 types.ts:12 - ApiResponse (class)

════════════════════════════════════════
         REFERENCE-BASED ANALYSIS
════════════════════════════════════════
💀 Unused symbols found - see details above

💡 Note: This analysis uses reference counting
   • Symbols with zero references (excluding definition) are flagged
   • Dynamic usage may not be detected
════════════════════════════════════════

📄 Report saved to: /path/to/project/dead-code.md
```

## Generated Report

The script automatically creates a `dead-code.md` file in your project root:

```markdown
# Dead Code Analysis Report

Generated: Mon Jan 15 14:30:25 PST 2024
Directory: /path/to/project

## Python Unused Code

- utils.py:15 - calculate_score (function)
- models.py:42 - UserPreferences (class)
- config.py:8 - DEBUG_MODE (variable)

## Summary

💀 Unused symbols found - see details above

**Note:** This analysis uses reference counting
- Symbols with zero references (excluding definition) are flagged
- Dynamic usage may not be detected
```

## How It Works

1. **Symbol Extraction**: Uses Python's AST parser to extract functions, classes, and variables from Python files. Uses regex patterns for TypeScript/JavaScript.

2. **Reference Counting**: Searches the entire codebase for each symbol and counts references.

3. **Smart Filtering**: Automatically excludes:
   - Route handlers with decorators like `@router.post("/path")`
   - Functions with FastAPI `Depends()` dependency injection
   - Test files and test functions
   - Framework-specific patterns

4. **Accurate Results**: Only flags symbols with zero references (excluding their definition).

## Requirements

- Python 3.x (for AST parsing)
- Standard Unix tools (grep, sed, find)

## Supported Frameworks

- **Python**: FastAPI, Flask, Django REST Framework
- **JavaScript/TypeScript**: Express, Fastify, NestJS

## Contributing

Feel free to submit issues and pull requests to improve the detection accuracy and add support for more frameworks.

## License

MIT License - feel free to use and modify as needed.