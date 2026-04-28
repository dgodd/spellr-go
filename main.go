package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/git-pkgs/gitignore"
	"github.com/pkg/errors"
	"go.yaml.in/yaml/v3"
)

//go:embed default.spellr.yml
var defaultConfigData []byte

//go:embed wordlists
var wordlistFiles embed.FS

type Config struct {
	KeyHeuristicWeight int      `yaml:"key_heuristic_weight"`
	Excludes           []string `yaml:"excludes"`
	Languages          map[string]struct {
		// Key      string   `yaml:"key"`
		Includes []string `yaml:"includes"`
		Locale   []string `yaml:"locale"`
		Hashbangs []string `yaml:"hashbangs"`
		Wordlist map[string]struct{} `yaml:"-"`
	} `yaml:"languages"`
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
		value.Wordlist = make(map[string]struct{})
		for _, word := range strings.Split(string(txt), "\n") {
			if word == "" {
				continue
			}
			value.Wordlist[word] = struct{}{}
		}
		c.Languages[key] = value
	}
	return nil
}

func (c *Config) merge(other Config) {
	if other.KeyHeuristicWeight != 0 {
		c.KeyHeuristicWeight = other.KeyHeuristicWeight
	}
	c.Excludes = append(c.Excludes, other.Excludes...)
	for key, value := range other.Languages {
		if data, ok := c.Languages[key]; ok {
			// MERGE
			data.Includes = append(data.Includes, value.Includes...)
			data.Locale = append(data.Locale, value.Locale...)
			data.Hashbangs = append(data.Hashbangs, value.Hashbangs...)
			for k, _ := range value.Wordlist {
				data.Wordlist[k] = struct{}{}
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
	err = config.loadWordlists(wordlistFiles3)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to load default wordlists")
	}
	fmt.Println("loaded default wordlists", config.Languages["shell"].Wordlist)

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
	wordlistFiles := os.DirFS(".spellr_wordlists")
	wordlistFiles3, _ = wordlistFiles.(fs.ReadFileFS)
	err = repoConfig.loadWordlists(wordlistFiles3)
	// fmt.Println("loaded wordlists", repoConfig.Languages["lorem"].Wordlist)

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
		// if filepath.Ext(path) == ".md" {
		fmt.Println("   ", path)
		// }
		return nil
	})
}
