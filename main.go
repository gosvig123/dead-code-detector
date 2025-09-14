package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

type Symbol struct {
	Name     string `json:"name"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Type     string `json:"type"`
	RefCount int    `json:"refCount"`
}

type Result struct {
	Symbols []Symbol `json:"symbols"`
	Stats   Stats    `json:"stats"`
}

type Stats struct {
	FilesProcessed int `json:"filesProcessed"`
	SymbolsFound   int `json:"symbolsFound"`
	ProcessingTime string `json:"processingTime"`
}

type Processor struct {
	projectDir    string
	excludeTests  bool
	excludeDirs   []string
	symbols       map[string]*Symbol
	symbolsMutex  sync.RWMutex
	fileWg        sync.WaitGroup
	semaphore     chan struct{}
}

func NewProcessor(projectDir string) *Processor {
	return &Processor{
		projectDir:   projectDir,
		excludeTests: true,
		excludeDirs:  []string{"node_modules", "venv", ".venv", "dist", "build", "target", ".git"},
		symbols:      make(map[string]*Symbol),
		semaphore:    make(chan struct{}, runtime.NumCPU()*2),
	}
}

// Python symbol extraction using regex (faster than AST for simple cases)
func (p *Processor) extractPythonSymbols(filePath string) []Symbol {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}

	var symbols []Symbol
	lines := strings.Split(string(content), "\n")

	// Regex patterns for Python symbols
	funcRegex := regexp.MustCompile(`^\s*def\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*\(`)
	classRegex := regexp.MustCompile(`^\s*class\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*[\(:]`)
	varRegex := regexp.MustCompile(`^([A-Z_][A-Z0-9_]*)\s*=`)

	for lineNum, line := range lines {
		// Functions
		if matches := funcRegex.FindStringSubmatch(line); matches != nil {
			name := matches[1]
			if !strings.HasPrefix(name, "test_") && !strings.HasSuffix(name, "_test") {
				symbols = append(symbols, Symbol{
					Name: name,
					File: filePath,
					Line: lineNum + 1,
					Type: "function",
				})
			}
		}

		// Classes
		if matches := classRegex.FindStringSubmatch(line); matches != nil {
			symbols = append(symbols, Symbol{
				Name: matches[1],
				File: filePath,
				Line: lineNum + 1,
				Type: "class",
			})
		}

		// Constants/Variables
		if matches := varRegex.FindStringSubmatch(line); matches != nil {
			symbols = append(symbols, Symbol{
				Name: matches[1],
				File: filePath,
				Line: lineNum + 1,
				Type: "variable",
			})
		}
	}

	return symbols
}

// TypeScript/JavaScript symbol extraction
func (p *Processor) extractTSSymbols(filePath string) []Symbol {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}

	var symbols []Symbol
	lines := strings.Split(string(content), "\n")

	// Regex patterns for TS/JS symbols
	funcRegex := regexp.MustCompile(`(?:^|\s)function\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*\(`)
	constRegex := regexp.MustCompile(`(?:^|\s)(?:const|let|var)\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*=`)
	classRegex := regexp.MustCompile(`(?:^|\s)class\s+([a-zA-Z_][a-zA-Z0-9_]*)\s*`)

	for lineNum, line := range lines {
		// Functions
		if matches := funcRegex.FindStringSubmatch(line); matches != nil {
			name := matches[1]
			if !strings.Contains(strings.ToLower(name), "test") {
				symbols = append(symbols, Symbol{
					Name: name,
					File: filePath,
					Line: lineNum + 1,
					Type: "function",
				})
			}
		}

		// Constants/Variables
		if matches := constRegex.FindStringSubmatch(line); matches != nil {
			name := matches[1]
			if !strings.Contains(strings.ToLower(name), "test") {
				symbols = append(symbols, Symbol{
					Name: name,
					File: filePath,
					Line: lineNum + 1,
					Type: "variable",
				})
			}
		}

		// Classes
		if matches := classRegex.FindStringSubmatch(line); matches != nil {
			name := matches[1]
			if !strings.Contains(strings.ToLower(name), "test") {
				symbols = append(symbols, Symbol{
					Name: name,
					File: filePath,
					Line: lineNum + 1,
					Type: "class",
				})
			}
		}
	}

	return symbols
}

// Count references to a symbol across all files (optimized)
func (p *Processor) countReferences(symbolName string, sourceFiles []string) int {
	count := 0

	// Create word boundary regex
	pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(symbolName) + `\b`)

	// Process files sequentially to avoid creating too many goroutines
	for _, file := range sourceFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}

		matches := pattern.FindAllString(string(content), -1)
		count += len(matches)
	}

	return count - 1 // Subtract definition
}

// Find all source files
func (p *Processor) findSourceFiles() ([]string, []string) {
	var pythonFiles, tsFiles []string

	err := filepath.Walk(p.projectDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		// Skip excluded directories
		for _, excluded := range p.excludeDirs {
			if strings.Contains(path, excluded) {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}

		// Skip test files if configured
		if p.excludeTests && (strings.Contains(path, "test") || strings.Contains(path, "spec")) {
			return nil
		}

		if !info.IsDir() {
			ext := filepath.Ext(path)
			switch ext {
			case ".py":
				pythonFiles = append(pythonFiles, path)
			case ".ts", ".tsx", ".js", ".jsx":
				tsFiles = append(tsFiles, path)
			}
		}

		return nil
	})

	if err != nil {
		log.Printf("Error walking directory: %v", err)
	}

	return pythonFiles, tsFiles
}

// Process files concurrently
func (p *Processor) processFiles(files []string, extractor func(string) []Symbol) {
	for _, file := range files {
		p.fileWg.Add(1)
		go func(filePath string) {
			defer p.fileWg.Done()

			// Limit concurrent file processing
			p.semaphore <- struct{}{}
			defer func() { <-p.semaphore }()

			symbols := extractor(filePath)

			p.symbolsMutex.Lock()
			for _, symbol := range symbols {
				key := fmt.Sprintf("%s:%s", symbol.Name, symbol.File)
				p.symbols[key] = &symbol
			}
			p.symbolsMutex.Unlock()
		}(file)
	}
}

func (p *Processor) Run() Result {
	fmt.Fprintf(os.Stderr, "🔍 Scanning project: %s\n", p.projectDir)

	pythonFiles, tsFiles := p.findSourceFiles()
	allFiles := append(pythonFiles, tsFiles...)

	fmt.Fprintf(os.Stderr, "📁 Found %d Python files, %d TS/JS files\n", len(pythonFiles), len(tsFiles))

	// Early exit for very large projects
	if len(allFiles) > 5000 {
		fmt.Fprintf(os.Stderr, "⚠️  Large project detected (%d files). This may take a while...\n", len(allFiles))
	}

	// Process Python files
	if len(pythonFiles) > 0 {
		fmt.Fprintf(os.Stderr, "🔍 Extracting Python symbols...\n")
		p.processFiles(pythonFiles, p.extractPythonSymbols)
	}

	// Process TypeScript/JavaScript files
	if len(tsFiles) > 0 {
		fmt.Fprintf(os.Stderr, "🔍 Extracting TS/JS symbols...\n")
		p.processFiles(tsFiles, p.extractTSSymbols)
	}

	p.fileWg.Wait()

	fmt.Fprintf(os.Stderr, "✅ Found %d symbols across %d files\n", len(p.symbols), len(allFiles))

	// Skip reference counting for very large symbol sets
	if len(p.symbols) > 10000 {
		fmt.Fprintf(os.Stderr, "⚠️  Too many symbols (%d) for reference counting. Use a more specific directory.\n", len(p.symbols))
		return Result{
			Symbols: []Symbol{},
			Stats: Stats{
				FilesProcessed: len(allFiles),
				SymbolsFound:   len(p.symbols),
			},
		}
	}

	// Optimized: Count all references in one pass
	unusedSymbols := p.countAllReferences(allFiles)

	// Sort by file and line
	sort.Slice(unusedSymbols, func(i, j int) bool {
		if unusedSymbols[i].File == unusedSymbols[j].File {
			return unusedSymbols[i].Line < unusedSymbols[j].Line
		}
		return unusedSymbols[i].File < unusedSymbols[j].File
	})

	return Result{
		Symbols: unusedSymbols,
		Stats: Stats{
			FilesProcessed: len(allFiles),
			SymbolsFound:   len(p.symbols),
		},
	}
}

// Super optimized: Use string matching instead of regex
func (p *Processor) countAllReferences(allFiles []string) []Symbol {
	refCounts := make(map[string]int)
	symbolNames := make(map[string]string) // key -> symbol name

	// Initialize counters and symbol name lookup
	for key, symbol := range p.symbols {
		refCounts[key] = 0
		symbolNames[key] = symbol.Name
	}

	fmt.Fprintf(os.Stderr, "🔍 Processing %d files for reference counting...\n", len(allFiles))

	// Process files with progress updates
	processed := 0
	for _, file := range allFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}

		fileContent := string(content)

		// Use simple string contains for much faster searching
		for key, symbolName := range symbolNames {
			if strings.Contains(fileContent, symbolName) {
				// More precise word boundary check only if symbol is found
				wordPattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(symbolName) + `\b`)
				matches := wordPattern.FindAllString(fileContent, -1)
				refCounts[key] += len(matches)
			}
		}

		processed++
		if processed%100 == 0 {
			fmt.Fprintf(os.Stderr, "📊 Processed %d/%d files\n", processed, len(allFiles))
		}
	}

	// Find unused symbols
	var unusedSymbols []Symbol
	for key, symbol := range p.symbols {
		totalRefs := refCounts[key]
		actualRefs := totalRefs - 1 // Subtract definition

		if actualRefs <= 0 {
			symbol.RefCount = actualRefs
			unusedSymbols = append(unusedSymbols, *symbol)
		}
	}

	fmt.Fprintf(os.Stderr, "✅ Reference counting complete. Found %d unused symbols\n", len(unusedSymbols))
	return unusedSymbols
}

func main() {
	var projectDir = flag.String("dir", ".", "Project directory to analyze")
	var outputFormat = flag.String("format", "json", "Output format: json or text")
	flag.Parse()

	processor := NewProcessor(*projectDir)
	result := processor.Run()

	if *outputFormat == "json" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		encoder.Encode(result)
	} else {
		fmt.Printf("Found %d unused symbols:\n", len(result.Symbols))
		for _, symbol := range result.Symbols {
			relPath := strings.TrimPrefix(symbol.File, *projectDir+"/")
			fmt.Printf("  📍 %s:%d - %s (%s)\n", relPath, symbol.Line, symbol.Name, symbol.Type)
		}
		fmt.Printf("\nProcessed %d files, found %d total symbols\n",
			result.Stats.FilesProcessed, result.Stats.SymbolsFound)
	}
}