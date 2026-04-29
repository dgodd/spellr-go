package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fatih/color"
	"github.com/git-pkgs/gitignore"
	"github.com/pkg/errors"
	"go.yaml.in/yaml/v3"
)

//go:embed default.spellr.yml
var defaultConfigData []byte

//go:embed wordlists
var wordlistFiles embed.FS

type Language struct {
	Key             string   `yaml:"-"`
	Addable         *bool    `yaml:"addable"`
	Includes        []string `yaml:"includes"`
	includesMatcher *gitignore.Matcher
	Locale          []string `yaml:"locale"`
	Hashbangs       []string `yaml:"hashbangs"`
	wordlist        map[string]struct{}
}

type Config struct {
	WordMinimumLength  int                 `yaml:"word_minimum_length"`
	KeyHeuristicWeight int                 `yaml:"key_heuristic_weight"`
	KeyMinimumLength   int                 `yaml:"key_minimum_length"`
	Excludes           []string            `yaml:"excludes"`
	Languages          map[string]Language `yaml:"languages"`
}

func isNil(i interface{}) bool {
	return i == nil || reflect.ValueOf(i).IsNil()
}

func (c *Config) AlwaysLangs() []*Language {
	var alwaysLangs []*Language
	for _, value := range c.Languages {
		if len(value.Includes) == 0 && len(value.Hashbangs) == 0 {
			alwaysLangs = append(alwaysLangs, &value)
		}
	}
	return alwaysLangs
}

func (c *Config) MatchingLanguages(filename string) ([]*Language, error) {
	// TODO: shebang
	var matchingLangs []*Language
	for _, value := range c.Languages {
		if !isNil(value.includesMatcher) && value.includesMatcher.Match(filename) {
			matchingLangs = append(matchingLangs, &value)
		}
	}
	return matchingLangs, nil
}

func (c *Config) init() error {
	for key, value := range c.Languages {
		value.Key = key
		value.includesMatcher = &gitignore.Matcher{}
		for _, pattern := range value.Includes {
			value.includesMatcher.AddPatterns([]byte(pattern), "")
		}
		c.Languages[key] = value
	}
	return nil
}

func (c *Config) loadWordlists(wordlistFSs ...fs.ReadFileFS) error {
	for key, language := range c.Languages {
		language.wordlist = make(map[string]struct{})
		for _, wordlistFS := range wordlistFSs {
			for _, locale := range append(language.Locale, "") {
				filename := key + ".txt"
				if locale != "" {
					filename = filepath.Join(key, locale+".txt")
				}
				txt, err := wordlistFS.ReadFile(filename)
				// fmt.Println("reading wordlist for", key, err)
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					return err
				}
				for word := range strings.SplitSeq(string(txt), "\n") {
					if word == "" {
						continue
					}
					language.wordlist[word] = struct{}{}
				}
				c.Languages[key] = language
			}
		}
	}
	return nil
}

func (c *Config) merge(other Config) {
	if other.WordMinimumLength != 0 {
		c.WordMinimumLength = other.WordMinimumLength
	}
	if other.KeyHeuristicWeight != 0 {
		c.KeyHeuristicWeight = other.KeyHeuristicWeight
	}
	if other.KeyMinimumLength != 0 {
		c.KeyMinimumLength = other.KeyMinimumLength
	}
	c.Excludes = append(c.Excludes, other.Excludes...)
	for key, value := range other.Languages {
		if data, ok := c.Languages[key]; ok {
			// MERGE
			data.Includes = append(data.Includes, value.Includes...)
			data.Locale = append(data.Locale, value.Locale...)
			data.Hashbangs = append(data.Hashbangs, value.Hashbangs...)
			for k, _ := range value.wordlist {
				data.wordlist[k] = struct{}{}
			}
			c.Languages[key] = data
		} else {
			c.Languages[key] = value
		}
	}
}

func readConfigs() (Config, error) {
	var config Config

	// Load the default (embedded) config
	err := yaml.Unmarshal(defaultConfigData, &config)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to unmarshal default config")
	}
	err = config.init()
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to init matchers")
	}

	// Read the repository config (if it exists)
	var repoConfig Config
	yamlData, err := os.ReadFile(".spellr.yml")
	if os.IsNotExist(err) {
		return config, nil
	}
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to read config")
	}
	err = yaml.Unmarshal(yamlData, &repoConfig)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to unmarshal config")
	}
	err = repoConfig.init()
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to init matchers")
	}

	// Merge the default and repository configs
	config.merge(repoConfig)

	// Load the wordlists
	wordlistFiles1A, _ := fs.Sub(wordlistFiles, "wordlists")
	wordlistFiles1B, _ := wordlistFiles1A.(fs.ReadFileFS)
	wordlistFiles2A := os.DirFS(".spellr_wordlists")
	wordlistFiles2B, _ := wordlistFiles2A.(fs.ReadFileFS)
	err = config.loadWordlists([]fs.ReadFileFS{wordlistFiles1B, wordlistFiles2B}...)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to load default wordlists")
	}
	// fmt.Println("loaded shell wordlists", len(config.Languages["shell"].wordlist))
	// fmt.Println("loaded english wordlists", len(config.Languages["english"].wordlist))

	return config, nil
}

func main() {
	// os.Chdir("../marketplacer")
	config, err := readConfigs()
	if err != nil {
		log.Fatalf("error: %v", err)
	}

	excludes := gitignore.New(".")
	for _, pattern := range config.Excludes {
		// fmt.Println("exclude:", pattern)
		excludes.AddPatterns([]byte(pattern), "")
	}

	alwaysLangs := config.AlwaysLangs()

	filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if excludes.Match(path) {
			if d.IsDir() {
				// fmt.Println("Skip DIR:", path)
				return fs.SkipDir
			} else {
				// fmt.Println("Skip FILE:", path)
				return nil
			}
		}
		if d.IsDir() {
			// fmt.Println("DIR:", path)
			return nil
		}

		matchingLangs, err := config.MatchingLanguages(path)
		if err != nil || len(matchingLangs) == 0 {
			return nil
		}

		fmt.Println("   ", path, len(matchingLangs)+len(alwaysLangs))
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tokens := tokenize(path, string(b))
		fmt.Println("   ", len(tokens), "tokens")
		findTokensMissingInLanagues(string(b), tokens, &config, append(alwaysLangs, matchingLangs...))
		fmt.Println("")
		return nil
	})
}

func isApostrophe(r rune) bool {
	return r == '\'' || r == '\u2018' || r == '\u2019'
}

func isOtherLetter(r rune) bool {
	return unicode.In(r, unicode.Lo, unicode.Lm)
}

func isWordChar(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b == '_'
}

// consumeContractions advances past zero or more [”](?:\p{Ll}{2,}|[a-rt-z]) groups.
func consumeContractions(text string, i, n int) int {
	for {
		if i >= n {
			return i
		}
		r, sz := utf8.DecodeRuneInString(text[i:])
		if !isApostrophe(r) {
			return i
		}
		j := i + sz
		if j >= n {
			return i
		}
		r2, sz2 := utf8.DecodeRuneInString(text[j:])
		if !unicode.IsLower(r2) {
			return i
		}
		k := j + sz2
		count := 1
		for k < n {
			r3, sz3 := utf8.DecodeRuneInString(text[k:])
			if !unicode.IsLower(r3) {
				break
			}
			k += sz3
			count++
		}
		if count >= 2 || (r2 >= 'a' && r2 <= 'z' && r2 != 's') {
			i = k
		} else {
			return i
		}
	}
}

// consumeUpperContractions advances past zero or more [”]\p{Lu}+ groups.
func consumeUpperContractions(text string, i, n int) int {
	for {
		if i >= n {
			return i
		}
		r, sz := utf8.DecodeRuneInString(text[i:])
		if !isApostrophe(r) {
			return i
		}
		j := i + sz
		if j >= n {
			return i
		}
		r2, sz2 := utf8.DecodeRuneInString(text[j:])
		if !unicode.IsUpper(r2) {
			return i
		}
		j += sz2
		for j < n {
			r3, sz3 := utf8.DecodeRuneInString(text[j:])
			if !unicode.IsUpper(r3) {
				break
			}
			j += sz3
		}
		i = j
	}
}

type Token struct {
	Filename  string
	FullText  string
	LineNum int
	LineStart  int
	Start int
	End   int
}

func (token *Token) ColNum() int {
	return token.Start - token.LineStart + 1
}

func (token *Token) Line() string {
	lineEnd := strings.Index(token.FullText[token.LineStart:], "\n")
	return token.FullText[token.LineStart : token.LineStart+lineEnd]
}

func (token *Token) Prefix() string {
	text := token.FullText[token.LineStart:token.Start]
	return strings.TrimLeft(text, " \t")
}

func (token *Token) Text() string {
	return token.FullText[token.Start:token.End]
}

func (token *Token) Suffix() string {
	lineEnd := strings.Index(token.FullText[token.End:], "\n")
	return token.FullText[token.End : token.End+lineEnd]
}

var CYAN = color.New(color.FgCyan).SprintfFunc()
var RED = color.New(color.FgRed).SprintFunc()

func printTokenInLine(token *Token) {
	if token.Filename == "stuff/main.go" {
		fmt.Printf(
			"%s %s%s%s\n",
			CYAN("%s:%d:%d", token.Filename, token.LineNum, token.ColNum()),
			token.Prefix(), RED(token.Text()), token.Suffix(),
		)
	}
}

func tokenize(filename, text string) [][]int {
	var tokens [][]int
	lineNum := 0
	lineStart := 0
	i := 0
	n := len(text)

	for i < n {
		r, sz := utf8.DecodeRuneInString(text[i:])
		start := i

		switch {
		case r == '\n':
			lineNum++
			lineStart = i + sz
			i += sz

		case unicode.IsUpper(r):
			j := i + sz
			// title: \p{Lu}\p{Ll}+...
			if j < n {
				r2, sz2 := utf8.DecodeRuneInString(text[j:])
				if unicode.IsLower(r2) {
					j += sz2
					for j < n {
						r3, sz3 := utf8.DecodeRuneInString(text[j:])
						if !unicode.IsLower(r3) {
							break
						}
						j += sz3
					}
					j = consumeContractions(text, j, n)
					// fmt.Println("title:", text[start:j], "line:", lineNum+1, "lineStart:", lineStart, "start:", start, "j:", j)
					// printTokenInLine(filename, text, lineStart, lineNum + 1, start - lineStart + 1, start, j)
					printTokenInLine(&Token{
						Filename:  filename,
						FullText:  text,
						LineNum:   lineNum + 1,
						LineStart: lineStart,
						Start:     start,
						End:       j,
					})

					tokens = append(tokens, []int{start, j})
					i = j
					continue
				}
			}
			// upper: \p{Lu}+(?:['']\p{Lu}+)*s?\b
			for j < n {
				r3, sz3 := utf8.DecodeRuneInString(text[j:])
				if !unicode.IsUpper(r3) {
					break
				}
				j += sz3
			}
			j = consumeUpperContractions(text, j, n)
			end := j
			if j < n && text[j] == 's' {
				k := j + 1
				if k >= n || !isWordChar(text[k]) {
					end = k
				}
			}
			if end >= n || !isWordChar(text[end]) {
				tokens = append(tokens, []int{start, end})
				i = end
			} else {
				i += sz // no word boundary; advance past this Lu and retry
			}

		case unicode.IsLower(r):
			// lower: \p{Ll}+(?:[''](...))*
			j := i + sz
			for j < n {
				r2, sz2 := utf8.DecodeRuneInString(text[j:])
				if !unicode.IsLower(r2) {
					break
				}
				j += sz2
			}
			j = consumeContractions(text, j, n)
			tokens = append(tokens, []int{start, j})
			i = j

		case isOtherLetter(r):
			// other: [\p{Lo}\p{Lm}]+
			j := i + sz
			for j < n {
				r2, sz2 := utf8.DecodeRuneInString(text[j:])
				if !isOtherLetter(r2) {
					break
				}
				j += sz2
			}
			tokens = append(tokens, []int{start, j})
			i = j

		default:
			i += sz
		}
	}

	return tokens
}

func findTokensMissingInLanagues(text string, tokens [][]int, config *Config, matchingLangs []*Language) {
	for _, t := range tokens {
		word := strings.ToLower(text[t[0]:t[1]])
		if len(word) < config.WordMinimumLength {
			continue
		}
		found := false
		for _, lang := range matchingLangs {
			if _, ok := lang.wordlist[word]; ok {
				found = true
				break
			}
		}
		if !found {
			fmt.Println("      ", word, t[0], t[1])
		}
	}
}
