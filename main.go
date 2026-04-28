package main

import (
	_ "embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/git-pkgs/gitignore"
	"github.com/pkg/errors"
	"go.yaml.in/yaml/v3"
)

type Config struct {
	KeyHeuristicWeight int      `yaml:"key_heuristic_weight"`
	Excludes           []string `yaml:"excludes"`
	Languages          map[string]struct {
		// Key      string   `yaml:"key"`
		Includes []string `yaml:"includes"`
		Locale   []string `yaml:"locale"`
		Hashbangs []string `yaml:"hashbangs"`
	} `yaml:"languages"`
}

//go:embed default.spellr.yml
var defaultConfigData []byte

func readConfigs() (Config, error) {
	var config Config

	// Load the default (embedded) config
	err := yaml.Unmarshal(defaultConfigData, &config)
	if err != nil {
		return Config{}, errors.Wrap(err, "failed to unmarshal default config")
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

	if repoConfig.KeyHeuristicWeight != 0 {
		config.KeyHeuristicWeight = repoConfig.KeyHeuristicWeight
	}
	config.Excludes = append(config.Excludes, repoConfig.Excludes...)
	for key, value := range repoConfig.Languages {
		if data, ok := config.Languages[key]; ok {
			// MERGE
			data.Includes = append(data.Includes, value.Includes...)
			data.Locale = append(data.Locale, value.Locale...)
			data.Hashbangs = append(data.Hashbangs, value.Hashbangs...)
			config.Languages[key] = data
		} else {
			config.Languages[key] = value
		}
	}

	return config, nil
}

func main() {
	os.Chdir("../marketplacer")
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
