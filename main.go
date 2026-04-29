package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/git-pkgs/gitignore"
	"github.com/pkg/errors"
	"go.yaml.in/yaml/v3"
)

//go:embed default.spellr.yml
var defaultConfigData []byte

//go:embed wordlists
var wordlistFiles embed.FS

type Language struct {
	Key      string   `yaml:"-"`
	Includes []string `yaml:"includes"`
	includesMatcher *gitignore.Matcher
	Locale   []string `yaml:"locale"`
	Hashbangs []string `yaml:"hashbangs"`
	wordlist map[string]struct{}
}

type Config struct {
	WordMinimumLength int      `yaml:"word_minimum_length"`
	KeyHeuristicWeight int      `yaml:"key_heuristic_weight"`
	KeyMinimumLength int      `yaml:"key_minimum_length"`
	Excludes           []string `yaml:"excludes"`
	Languages          map[string]Language `yaml:"languages"`
}

func isNil(i interface{}) bool {
   return i == nil || reflect.ValueOf(i).IsNil()
}

func (c *Config) MatchingLanguages(filename string) ([]*Language, error) {
	// TODO: shebang
	var matchingLangs []*Language
	for key, value := range c.Languages {
		if key == "english" {
			// simply add it
			matchingLangs = append(matchingLangs, &value)
			continue
		}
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

func (c *Config) loadWordlists(wordlistFS fs.ReadFileFS) error {
	// TODO: HANDLE THE DIFFERENCES BETWEEN DEFAULT AND REPO CONFIG
	// eg. we should embed the default wordlists as an FS and use that instead of CWD
	for key, value := range c.Languages {
		// TODO: LOCALES
		txt, err := wordlistFS.ReadFile(key+".txt")
		// fmt.Println("reading wordlist for", key, err)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		value.wordlist = make(map[string]struct{})
		for _, word := range strings.Split(string(txt), "\n") {
			if word == "" {
				continue
			}
			value.wordlist[word] = struct{}{}
		}
		c.Languages[key] = value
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
	wordlistFiles2, _ := fs.Sub(wordlistFiles, "wordlists")
	wordlistFiles3, _ := wordlistFiles2.(fs.ReadFileFS)
	err = config.init()
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to init matchers")
	}
	err = config.loadWordlists(wordlistFiles3)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to load default wordlists")
	}
	fmt.Println("loaded default wordlists", config.Languages["shell"].wordlist)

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
	wordlistFiles := os.DirFS(".spellr_wordlists")
	wordlistFiles3, _ = wordlistFiles.(fs.ReadFileFS)
	err = repoConfig.loadWordlists(wordlistFiles3)
	// fmt.Println("loaded wordlists", repoConfig.Languages["lorem"].wordlist)

	// Merge the default and repository configs
	config.merge(repoConfig)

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
		fmt.Println("exclude:", pattern)
		excludes.AddPatterns([]byte(pattern), "")
	}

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
			// fmt.Println("   ERR: ", err, path)
			return nil
		}

		// if filepath.Ext(path) == ".md" {
		fmt.Println("   ", path, len(matchingLangs))
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tokens := tokenize(string(b))
		fmt.Println("   ", len(tokens), "tokens")
		findTokensMissingInLanagues(string(b), tokens, &config, matchingLangs)
		fmt.Println("")
		// }
		return nil
	})
}

var (
	// [Word], [Word]Word [Word]'s [Wordn't]
	title  = `\p{Lu}\p{Ll}+(?:['’](?:\p{Ll}{2,}|[a-rt-z]))*`
	// [WORD] [WORD]Word [WORDN'T] [WORD]'S [WORD]'s [WORD]s
	upper  = `\p{Lu}+(?:['’]\p{Lu}+)*s?\b`
	// [word] [word]'s [wordn't]
	lower  = `\p{Ll}+(?:['’](?:\p{Ll}{2,}|[a-rt-z]))*`
	// for characters in [:alpha:] that aren't in [:lower:] or [:upper:] e.g. Arabic
	other  = `[\p{Lo}\p{Lm}]+`

	// Combine them into the final TERM_RE
	// TODO: Put a non capture group around each term to make the "|" better?
	termPattern = strings.Join([]string{title, upper, lower, other}, "|")
	TERM_RE     = regexp.MustCompile(termPattern)
)

func tokenize(text string) [][]int {
	tokens := TERM_RE.FindAllStringSubmatchIndex(text, -1)
	// fmt.Println("   ", len(tokens), "tokens", tokens)
	// for _, t := range tokens {
	// 	fmt.Println("      ", text[t[0]:t[1]], t[0], t[1])
	// }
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
